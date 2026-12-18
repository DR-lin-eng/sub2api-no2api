package openaivideo

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
)

type reserveResult int

const (
	reserveOK reserveResult = iota
	reserveOwnerLimit
	reserveStoreFull
)

func (s *Store) effectiveUserLimitsLocked() (int64, int) {
	maxBytes := s.maxUserBytes
	if maxBytes <= 0 {
		maxBytes = s.maxOwnerBytes
	}
	maxFiles := s.maxUserFiles
	if maxFiles <= 0 {
		maxFiles = s.maxOwnerFiles
	}
	return maxBytes, maxFiles
}

func (s *Store) reserve(owner OwnerHash, n int64) reserveResult {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sweepLocked(s.now())
	if n <= 0 {
		return reserveStoreFull
	}
	var mine ownerUsage
	if u := s.owners[owner]; u != nil {
		mine = *u
	}
	if mine.files >= s.maxOwnerFiles || n > s.maxOwnerBytes-mine.bytes {
		return reserveOwnerLimit
	}
	var userMine ownerUsage
	if uu := s.users[owner.userHash]; uu != nil {
		userMine = *uu
	}
	maxUserBytes, maxUserFiles := s.effectiveUserLimitsLocked()
	if userMine.files >= maxUserFiles || n > maxUserBytes-userMine.bytes {
		return reserveOwnerLimit
	}
	if n > s.maxTotal-s.used || len(s.files)+s.retained+s.pending >= s.maxFiles {
		return reserveStoreFull
	}
	s.pending++
	s.chargeLocked(owner, n, 1)
	return reserveOK
}

func (s *Store) release(owner OwnerHash, n int64) {
	s.mu.Lock()
	s.pending--
	s.chargeLocked(owner, -n, -1)
	s.mu.Unlock()
}

func (s *Store) reserveExtra(owner OwnerHash, n int64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	u := s.owners[owner]
	uu := s.users[owner.userHash]
	maxUserBytes, _ := s.effectiveUserLimitsLocked()
	if n <= 0 || n > s.maxTotal-s.used || u == nil || n > s.maxOwnerBytes-u.bytes || uu == nil || n > maxUserBytes-uu.bytes {
		return false
	}
	s.chargeLocked(owner, n, 0)
	return true
}

func (s *Store) releaseExtra(owner OwnerHash, n int64) {
	s.mu.Lock()
	s.chargeLocked(owner, -n, 0)
	s.mu.Unlock()
}

func (s *Store) chargeLocked(owner OwnerHash, bytes int64, files int) {
	s.used += bytes
	u := s.owners[owner]
	if u == nil {
		u = &ownerUsage{}
		s.owners[owner] = u
	}
	u.bytes += bytes
	u.files += files
	if u.bytes == 0 && u.files == 0 {
		delete(s.owners, owner)
	}

	uu := s.users[owner.userHash]
	if uu == nil {
		uu = &ownerUsage{}
		s.users[owner.userHash] = uu
	}
	uu.bytes += bytes
	uu.files += files
	if uu.bytes == 0 && uu.files == 0 {
		delete(s.users, owner.userHash)
	}
}

func (s *Store) commit(owner OwnerHash, data []byte, filename string, reserved int64) (string, *storedFile, bool) {
	id, errID := newFileID()
	if errID != nil {
		return "", nil, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	s.sweepLocked(now)
	if len(s.files)+s.retained >= s.maxFiles {
		return "", nil, false
	}
	if _, exists := s.files[id]; exists {
		return "", nil, false
	}
	entry := &storedFile{
		owner:    owner,
		data:     data,
		size:     int64(cap(data)),
		filename: filename,
		created:  now,
		expires:  now.Add(s.ttl),
	}
	s.files[id] = entry
	s.pending--
	s.chargeLocked(owner, entry.size-reserved, 0)
	s.scheduleLocked()
	return id, entry, true
}

// Acquire returns the bytes of a live file owned by the caller together with an
// idempotent release lease. Deleting or expiring a leased file unlinks its ID
// immediately, while owner and global memory quotas are refunded only after the
// last active lease is released.
func (s *Store) Acquire(owner OwnerHash, hasOwner bool, id string) ([]byte, func(), bool) {
	data, _, release, ok := s.AcquireWithFilename(owner, hasOwner, id)
	return data, release, ok
}

// AcquireWithFilename behaves like Acquire and also returns the sanitized
// filename supplied with the upload. The filename is used only by upstream
// multipart relays and never affects ownership or quota accounting.
func (s *Store) AcquireWithFilename(owner OwnerHash, hasOwner bool, id string) ([]byte, string, func(), bool) {
	if s == nil || !hasOwner || !validStoreFileID(id) {
		return nil, "", nil, false
	}
	s.mu.Lock()
	entry := s.files[id]
	if entry == nil || !entry.owner.matches(owner) {
		s.mu.Unlock()
		return nil, "", nil, false
	}
	if !s.now().Before(entry.expires) {
		s.removeLocked(id)
		s.mu.Unlock()
		return nil, "", nil, false
	}
	entry.refs++
	data := entry.data
	filename := entry.filename
	s.mu.Unlock()
	return data, filename, sync.OnceFunc(func() {
		s.releaseLease(entry)
	}), true
}

func (s *Store) releaseLease(entry *storedFile) {
	if s == nil || entry == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if entry.refs <= 0 {
		return
	}
	entry.refs--
	if entry.refs == 0 && entry.removed {
		s.retained--
		entry.data = nil
		s.chargeLocked(entry.owner, -entry.size, -1)
	}
}

// HasFile reports whether id currently refers to a live, unexpired file owned
// by the authenticated caller.
func (s *Store) HasFile(owner OwnerHash, hasOwner bool, id string) bool {
	if s == nil || !hasOwner || !validStoreFileID(id) {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	entry := s.files[id]
	if entry == nil || !entry.owner.matches(owner) {
		return false
	}
	if !s.now().Before(entry.expires) {
		s.removeLocked(id)
		return false
	}
	return true
}

// Lookup returns the bytes of a live file owned by the caller without holding a
// request lease. Request forwarding paths should use Acquire instead.
func (s *Store) Lookup(owner OwnerHash, hasOwner bool, id string) ([]byte, bool) {
	if s == nil || !hasOwner || !validStoreFileID(id) {
		return nil, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	entry := s.files[id]
	if entry == nil || !entry.owner.matches(owner) {
		return nil, false
	}
	if !s.now().Before(entry.expires) {
		s.removeLocked(id)
		return nil, false
	}
	return entry.data, true
}

// Delete handles DELETE /v1/files/:file_id. Files owned by another caller are
// reported as not found.
func (s *Store) Delete(c *gin.Context, owner OwnerHash, hasOwner bool) {
	if !hasOwner {
		writeFileError(c, http.StatusUnauthorized, "authentication_error", "invalid_api_key", "", "Authenticated caller identity is required")
		return
	}
	if s == nil {
		writeFileError(c, http.StatusNotFound, "invalid_request_error", "file_not_found", "file_id", "No such File object")
		return
	}
	id := c.Param("file_id")
	deleted := false
	if validStoreFileID(id) {
		s.mu.Lock()
		s.sweepLocked(s.now())
		if entry := s.files[id]; entry != nil && entry.owner.matches(owner) {
			s.removeLocked(id)
			deleted = true
		}
		s.mu.Unlock()
	}
	if !deleted {
		writeFileError(c, http.StatusNotFound, "invalid_request_error", "file_not_found", "file_id", "No such File object")
		return
	}
	doc := newStringDoc(`{"id":"","object":"file","deleted":true}`)
	if errSet := doc.Set("id", id); errSet != nil {
		writeFileError(c, http.StatusInternalServerError, "server_error", "", "", "Failed to build response")
		return
	}
	c.Data(http.StatusOK, "application/json", doc.Bytes())
}

func (s *Store) removeLocked(id string) {
	if entry := s.files[id]; entry != nil {
		delete(s.files, id)
		entry.removed = true
		if entry.refs == 0 {
			entry.data = nil
			s.chargeLocked(entry.owner, -entry.size, -1)
		} else {
			s.retained++
		}
	}
}

func (s *Store) sweepLocked(now time.Time) {
	for id, entry := range s.files {
		if !now.Before(entry.expires) {
			s.removeLocked(id)
		}
	}
}

func (s *Store) scheduleLocked() {
	if s.stopped || s.timer != nil || len(s.files) == 0 {
		return
	}
	var next time.Time
	for _, entry := range s.files {
		if next.IsZero() || entry.expires.Before(next) {
			next = entry.expires
		}
	}
	s.timer = time.AfterFunc(next.Sub(s.now())+sweepTimerSlack, s.onTimer)
}

func (s *Store) onTimer() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.timer = nil
	s.sweepLocked(s.now())
	s.scheduleLocked()
}

func newFileID() (string, error) {
	var b [fileIDRandomBytes]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return fileIDPrefix + hex.EncodeToString(b[:]), nil
}

func validStoreFileID(id string) bool {
	if len(id) != len(fileIDPrefix)+2*fileIDRandomBytes || !strings.HasPrefix(id, fileIDPrefix) {
		return false
	}
	for _, ch := range id[len(fileIDPrefix):] {
		if (ch < '0' || ch > '9') && (ch < 'a' || ch > 'f') {
			return false
		}
	}
	return true
}

func sanitizeFilename(name string) string {
	if i := strings.LastIndexAny(name, `/\`); i >= 0 {
		name = name[i+1:]
	}
	name = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || r == utf8.RuneError {
			return -1
		}
		return r
	}, name)
	for len(name) > maxFilenameBytes {
		_, size := utf8.DecodeLastRuneInString(name)
		name = name[:len(name)-size]
	}
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == ".." {
		return defaultFilename
	}
	// Detach from any larger multipart header backing allocation.
	return strings.Clone(name)
}

func writeFileError(c *gin.Context, status int, errType, code, param, message string) {
	doc := newStringDoc(`{"error":{"message":"","type":"","param":null,"code":null}}`)
	_ = doc.Set("error.message", message)
	_ = doc.Set("error.type", errType)
	if param != "" {
		_ = doc.Set("error.param", param)
	}
	if code != "" {
		_ = doc.Set("error.code", code)
	}
	c.Data(status, "application/json", doc.Bytes())
	c.Abort()
}
