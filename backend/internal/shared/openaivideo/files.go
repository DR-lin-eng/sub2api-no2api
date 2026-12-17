package openaivideo

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/binary"
	"errors"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// DefaultMaxFileBytes bounds a single uploaded MP4 file (32 MiB).
	DefaultMaxFileBytes int64 = 32 << 20
	// DefaultMaxTotalBytes bounds stored plus in-flight upload memory (128 MiB).
	DefaultMaxTotalBytes int64 = 128 << 20
	// DefaultMaxFiles bounds the total number of stored plus pending files.
	DefaultMaxFiles = 1024
	// DefaultMaxOwnerBytes bounds one caller's stored plus in-flight bytes (64 MiB)
	// so a single caller cannot exhaust the shared staging budget.
	DefaultMaxOwnerBytes int64 = 64 << 20
	// DefaultMaxOwnerFiles bounds one caller's stored plus in-flight uploads.
	DefaultMaxOwnerFiles = 64
	// DefaultMaxWorkingBytes bounds shared in-flight memory across concurrent
	// video_read requests for MCP frame reads, decoded frame data URLs,
	// multi-turn replay documents, payload transformations, and SSE turn buffers.
	DefaultMaxWorkingBytes int64 = 128 << 20
	// DefaultMaxActiveReads bounds the number of concurrent in-flight video_read
	// inspection loops per instance so unpooled JSON/HTTP scratch allocations
	// remain strictly bounded.
	DefaultMaxActiveReads = 8
	// DefaultTTL is how long an uploaded MP4 remains readable in memory.
	DefaultTTL = 15 * time.Minute
	// DefaultUploadTimeout bounds the total wall-clock read duration of one
	// upload so slow trickling chunked streams cannot pin staging quota.
	DefaultUploadTimeout = 2 * time.Minute

	filePurpose        = "user_data"
	fileIDPrefix       = "file-"
	fileIDRandomBytes  = 16
	multipartOverhead  = 1 << 20
	maxPurposeBytes    = 64
	maxFilenameBytes   = 255
	defaultFilename    = "video.mp4"
	sweepTimerSlack    = time.Second
	maxMultipartFields = 8
)

var (
	errTooLarge           = errors.New("file too large")
	errContentLenMismatch = errors.New("body exceeds declared Content-Length")
	errUploadTimeout      = errors.New("upload timed out")
)

// OwnerHash identifies the authenticated caller who staged a video file.
// File ownership is isolated per API key (keyHash), while userHash aggregates
// staging quotas across all API keys belonging to the same user.
type OwnerHash struct {
	keyHash  [sha256.Size]byte
	userHash [sha256.Size]byte
}

func (o OwnerHash) matches(other OwnerHash) bool {
	return subtle.ConstantTimeCompare(o.keyHash[:], other.keyHash[:]) == 1 &&
		subtle.ConstantTimeCompare(o.userHash[:], other.userHash[:]) == 1
}

// DeriveOwnerHash derives length-prefixed SHA-256 caller and user hashes from
// the authenticated user ID, API key ID, and API key secret. It fails closed if
// any component is missing.
func DeriveOwnerHash(userID, apiKeyID int64, apiKey string) (OwnerHash, bool) {
	var owner OwnerHash
	if userID <= 0 || apiKeyID <= 0 || strings.TrimSpace(apiKey) == "" {
		return owner, false
	}
	userPart := strconv.FormatInt(userID, 10)
	keyIDPart := strconv.FormatInt(apiKeyID, 10)
	h := sha256.New()
	var n [8]byte
	for _, part := range []string{"sub2api-openai-video-owner-v1", userPart, keyIDPart, apiKey} {
		binary.BigEndian.PutUint64(n[:], uint64(len(part)))
		_, _ = h.Write(n[:])
		_, _ = h.Write([]byte(part))
	}
	_ = h.Sum(owner.keyHash[:0])

	uh := sha256.New()
	for _, part := range []string{"sub2api-openai-video-user-v1", userPart} {
		binary.BigEndian.PutUint64(n[:], uint64(len(part)))
		_, _ = uh.Write(n[:])
		_, _ = uh.Write([]byte(part))
	}
	_ = uh.Sum(owner.userHash[:0])
	return owner, true
}

// Store keeps short-lived uploaded MP4 videos in memory only. Bytes never touch
// disk, are addressed by an opaque random ID, and are visible only to the
// caller identity that uploaded them. Global, per-user, and per-caller limits
// count in-flight reservations, stored files, and leased removals.
type Store struct {
	mu             sync.Mutex
	files          map[string]*storedFile
	owners         map[OwnerHash]*ownerUsage
	users          map[[sha256.Size]byte]*ownerUsage
	used           int64 // stored bytes plus in-flight reservations and leased removals
	workingUsed    int64 // shared in-flight frame + replay + transform + response working bytes
	activeReads    int   // active concurrent video_read working leases
	pending        int   // in-flight upload reservations
	retained       int   // unlinked files still held by active request leases
	maxFile        int64
	maxTotal       int64
	maxFiles       int
	maxOwnerBytes  int64
	maxOwnerFiles  int
	maxUserBytes   int64 // 0 means follow maxOwnerBytes
	maxUserFiles   int   // 0 means follow maxOwnerFiles
	maxWorking     int64
	maxActiveReads int
	ttl            time.Duration
	uploadTimeout  time.Duration
	now            func() time.Time
	timer          *time.Timer
	stopped        bool
}

type ownerUsage struct {
	bytes int64
	files int
}

type storedFile struct {
	owner    OwnerHash
	data     []byte
	size     int64 // accounted bytes (buffer capacity)
	filename string
	created  time.Time
	expires  time.Time
	refs     int
	removed  bool
}

// NewStore returns a Store with the default staging limits.
func NewStore() *Store {
	return newStore(DefaultMaxFileBytes, DefaultMaxTotalBytes, DefaultMaxFiles, DefaultTTL)
}

func newStore(maxFile, maxTotal int64, maxFiles int, ttl time.Duration) *Store {
	return &Store{
		files:          make(map[string]*storedFile),
		owners:         make(map[OwnerHash]*ownerUsage),
		users:          make(map[[sha256.Size]byte]*ownerUsage),
		maxFile:        maxFile,
		maxTotal:       maxTotal,
		maxFiles:       maxFiles,
		maxOwnerBytes:  DefaultMaxOwnerBytes,
		maxOwnerFiles:  DefaultMaxOwnerFiles,
		maxWorking:     DefaultMaxWorkingBytes,
		maxActiveReads: DefaultMaxActiveReads,
		ttl:            ttl,
		uploadTimeout:  DefaultUploadTimeout,
		now:            time.Now,
	}
}

type workingLeaseKey struct{}

// WorkingLease tracks shared working memory reserved by one in-flight
// video_read request across all concurrently live buffers: MCP response read
// buffers, decoded frame data URLs, mutable multi-turn replay document state,
// serialized turn/final payloads, outbound JSON transformation buffers, and
// inbound inference SSE response buffers. Overlapping buffers are reserved
// before allocation and released only after each buffer is no longer retained.
type WorkingLease struct {
	store           *Store
	mu              sync.Mutex
	slotHeld        bool
	readHeld        int64
	framesHeld      int64
	docHeld         int64
	turnPayloadHeld int64
	transformHeld   int64
	inferRespHeld   int64
}

// NewWorkingLease creates a per-request working-memory lease backed by s.
func (s *Store) NewWorkingLease() *WorkingLease {
	if s == nil {
		return nil
	}
	return &WorkingLease{store: s}
}

// AcquireWorkingLease reserves one active concurrent video_read execution slot
// and returns a WorkingLease backed by s.
func (s *Store) AcquireWorkingLease() (*WorkingLease, error) {
	if s == nil {
		return nil, NewMemoryLimitError()
	}
	s.mu.Lock()
	limit := s.maxActiveReads
	if limit <= 0 {
		limit = DefaultMaxActiveReads
	}
	if s.activeReads >= limit {
		s.mu.Unlock()
		return nil, NewMemoryLimitError()
	}
	s.activeReads++
	s.mu.Unlock()
	return &WorkingLease{store: s, slotHeld: true}, nil
}

// WorkingUsed returns the current shared working-memory bytes reserved across
// active video_read requests.
func (s *Store) WorkingUsed() int64 {
	if s == nil {
		return 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.workingUsed
}

// WithWorkingLease attaches a shared working-memory lease to ctx.
func WithWorkingLease(ctx context.Context, lease *WorkingLease) context.Context {
	if lease == nil {
		return ctx
	}
	return context.WithValue(ctx, workingLeaseKey{}, lease)
}

// WorkingLeaseFromContext returns the request's WorkingLease, if any.
func WorkingLeaseFromContext(ctx context.Context) *WorkingLease {
	if ctx == nil {
		return nil
	}
	lease, _ := ctx.Value(workingLeaseKey{}).(*WorkingLease)
	return lease
}

// AddReadBytes reserves delta bytes for an in-flight MCP response buffer.
func (l *WorkingLease) AddReadBytes(delta int64) error {
	if l == nil || l.store == nil || delta <= 0 {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.store.reserveWorking(delta) {
		return NewMemoryLimitError()
	}
	l.readHeld += delta
	return nil
}

// ReleaseReadBytes refunds delta bytes from an replaced MCP response buffer
// once its contents have been copied into the new backing array.
func (l *WorkingLease) ReleaseReadBytes(delta int64) {
	if l == nil || l.store == nil || delta <= 0 {
		return
	}
	l.mu.Lock()
	refund := min(delta, l.readHeld)
	l.readHeld -= refund
	l.mu.Unlock()
	if refund > 0 {
		l.store.releaseWorking(refund)
	}
}

// ClearReadBytes refunds the MCP response buffer reservation once the raw MCP
// payload slice is no longer live.
func (l *WorkingLease) ClearReadBytes() {
	if l == nil || l.store == nil {
		return
	}
	l.mu.Lock()
	refund := l.readHeld
	l.readHeld = 0
	l.mu.Unlock()
	if refund > 0 {
		l.store.releaseWorking(refund)
	}
}

// AddFrameBytes reserves delta bytes for decoded frame data-URL strings before
// allocating them (independent of any still-live MCP read buffer).
func (l *WorkingLease) AddFrameBytes(delta int64) error {
	if l == nil || l.store == nil || delta <= 0 {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.store.reserveWorking(delta) {
		return NewMemoryLimitError()
	}
	l.framesHeld += delta
	return nil
}

// ReleaseFrameBytes refunds delta bytes from a frame batch that failed before
// being retained on the turn.
func (l *WorkingLease) ReleaseFrameBytes(delta int64) {
	if l == nil || l.store == nil || delta <= 0 {
		return
	}
	l.mu.Lock()
	refund := min(delta, l.framesHeld)
	l.framesHeld -= refund
	l.mu.Unlock()
	if refund > 0 {
		l.store.releaseWorking(refund)
	}
}

// EnsureFramesRetained ensures at least totalBytes are reserved for retained
// frame slices (covering custom Viewer implementations in tests).
func (l *WorkingLease) EnsureFramesRetained(totalBytes int64) error {
	if l == nil || l.store == nil || totalBytes <= 0 {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	diff := totalBytes - l.framesHeld
	if diff <= 0 {
		return nil
	}
	if !l.store.reserveWorking(diff) {
		return NewMemoryLimitError()
	}
	l.framesHeld = totalBytes
	return nil
}

// SetDocBytes updates the working-memory reservation for the live multi-turn
// JSON document before initial parsing or compaction.
func (l *WorkingLease) SetDocBytes(n int64) error {
	if l == nil || l.store == nil {
		return nil
	}
	if n < 0 {
		n = 0
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	diff := n - l.docHeld
	if diff > 0 {
		if !l.store.reserveWorking(diff) {
			return NewMemoryLimitError()
		}
		l.docHeld = n
		return nil
	}
	if diff < 0 {
		refund := -diff
		l.docHeld = n
		l.store.releaseWorking(refund)
	}
	return nil
}

// AddDocBytes reserves additional bytes before appending replay items and
// extracted frames into the live multi-turn JSON document.
func (l *WorkingLease) AddDocBytes(delta int64) error {
	if l == nil || l.store == nil || delta <= 0 {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.store.reserveWorking(delta) {
		return NewMemoryLimitError()
	}
	l.docHeld += delta
	return nil
}

// SetTurnPayloadBytes updates the temporary reservation for a serialized turn
// or final response payload while the source JSON document is still live.
func (l *WorkingLease) SetTurnPayloadBytes(n int64) error {
	if l == nil || l.store == nil {
		return nil
	}
	if n < 0 {
		n = 0
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	diff := n - l.turnPayloadHeld
	if diff > 0 {
		if !l.store.reserveWorking(diff) {
			return NewMemoryLimitError()
		}
		l.turnPayloadHeld = n
		return nil
	}
	if diff < 0 {
		refund := -diff
		l.turnPayloadHeld = n
		l.store.releaseWorking(refund)
	}
	return nil
}

// SetTransformBytes updates the working-memory reservation for outbound turn
// payload transformation and prepared request buffers.
func (l *WorkingLease) SetTransformBytes(n int64) error {
	if l == nil || l.store == nil {
		return nil
	}
	if n < 0 {
		n = 0
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	diff := n - l.transformHeld
	if diff > 0 {
		if !l.store.reserveWorking(diff) {
			return NewMemoryLimitError()
		}
		l.transformHeld = n
		return nil
	}
	if diff < 0 {
		refund := -diff
		l.transformHeld = n
		l.store.releaseWorking(refund)
	}
	return nil
}

// SetInferResponseBytes updates the working-memory reservation for the active
// upstream inference turn response buffer.
func (l *WorkingLease) SetInferResponseBytes(n int64) error {
	if l == nil || l.store == nil {
		return nil
	}
	if n < 0 {
		n = 0
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	diff := n - l.inferRespHeld
	if diff > 0 {
		if !l.store.reserveWorking(diff) {
			return NewMemoryLimitError()
		}
		l.inferRespHeld = n
		return nil
	}
	if diff < 0 {
		refund := -diff
		l.inferRespHeld = n
		l.store.releaseWorking(refund)
	}
	return nil
}

// ReleaseAll refunds all remaining working bytes and any active-read slot held
// by this lease.
func (l *WorkingLease) ReleaseAll() {
	if l == nil || l.store == nil {
		return
	}
	l.mu.Lock()
	refund := l.readHeld + l.framesHeld + l.docHeld + l.turnPayloadHeld + l.transformHeld + l.inferRespHeld
	releaseSlot := l.slotHeld
	l.slotHeld = false
	l.readHeld = 0
	l.framesHeld = 0
	l.docHeld = 0
	l.turnPayloadHeld = 0
	l.transformHeld = 0
	l.inferRespHeld = 0
	l.mu.Unlock()
	if refund > 0 || releaseSlot {
		l.store.releaseWorkingAndSlot(refund, releaseSlot)
	}
}

func (s *Store) reserveWorking(n int64) bool {
	if s == nil || n <= 0 {
		return true
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	limit := s.maxWorking
	if limit <= 0 {
		limit = DefaultMaxWorkingBytes
	}
	if n > limit-s.workingUsed {
		return false
	}
	s.workingUsed += n
	return true
}

func (s *Store) releaseWorking(n int64) {
	s.releaseWorkingAndSlot(n, false)
}

func (s *Store) releaseWorkingAndSlot(n int64, releaseSlot bool) {
	if s == nil || (n <= 0 && !releaseSlot) {
		return
	}
	s.mu.Lock()
	if n > 0 {
		s.workingUsed -= n
		if s.workingUsed < 0 {
			s.workingUsed = 0
		}
	}
	if releaseSlot && s.activeReads > 0 {
		s.activeReads--
	}
	s.mu.Unlock()
}

// ActiveReads returns the number of currently held video_read execution slots.
func (s *Store) ActiveReads() int {
	if s == nil {
		return 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.activeReads
}

// Stop halts any background expiry timer owned by the store.
func (s *Store) Stop() {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.stopped = true
	if s.timer != nil {
		s.timer.Stop()
		s.timer = nil
	}
	s.mu.Unlock()
}
