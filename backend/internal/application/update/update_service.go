package update

import (
	"archive/zip"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/sysutil"

	"archive/tar"
	"bufio"
	"compress/gzip"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/rasp"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
)

const (
	updateCacheKey = "update_check_cache"
	updateCacheTTL = 1200 // 20 minutes
	githubRepo     = "DR-lin-eng/sub2api-no2api"

	// UpdateSigningPublicKey is the repository release key committed in
	// deploy/update-signing-public-key.txt. The private key only exists in the
	// UPDATE_SIGNING_PRIVATE_KEY repository secret.
	UpdateSigningPublicKey = "qIaPYg58Rs/41W/Vvpw7Kt49nMP0MxVjuSBDPsZNjgE="

	// Security: allowed download domains for updates
	allowedDownloadHost = "github.com"
	allowedAssetHost    = "objects.githubusercontent.com"

	// Security: max download size (500MB)
	maxDownloadSize = 500 * 1024 * 1024

	// Rollback: expose at most the 3 most recent versions older than current
	maxRollbackVersions = 3
	// Fetch a few extra releases so filtering (current/newer/prerelease) still leaves enough candidates
	rollbackFetchPageSize = 15
)

// UpdateService handles software updates
type UpdateService struct {
	cache          ports.UpdateCache
	githubClient   ports.GitHubReleaseClient
	currentVersion string
	buildType      string // "source" for manual builds, "release" for CI builds
}

// NewUpdateService creates a new UpdateService
func NewUpdateService(cache ports.UpdateCache, githubClient ports.GitHubReleaseClient, version, buildType string) *UpdateService {
	return &UpdateService{
		cache:          cache,
		githubClient:   githubClient,
		currentVersion: version,
		buildType:      buildType,
	}
}

// CheckUpdate checks for available updates
func (s *UpdateService) CheckUpdate(ctx context.Context, force bool) (*domain.UpdateInfo, error) {
	// Try cache first
	if !force {
		if cached, err := s.getFromCache(ctx); err == nil && cached != nil {
			return cached, nil
		}
	}

	// Fetch from GitHub
	info, err := s.fetchLatestRelease(ctx)
	if err != nil {
		// Return cached on error
		if cached, cacheErr := s.getFromCache(ctx); cacheErr == nil && cached != nil {
			cached.Warning = "Using cached data: " + err.Error()
			return cached, nil
		}
		return &domain.UpdateInfo{
			CurrentVersion: s.currentVersion,
			LatestVersion:  s.currentVersion,
			HasUpdate:      false,
			Warning:        err.Error(),
			BuildType:      s.buildType,
		}, nil
	}

	// Cache result
	s.saveToCache(ctx, info)
	return info, nil
}

// PerformUpdate downloads and applies the update
// Uses atomic file replacement pattern for safe in-place updates
func (s *UpdateService) PerformUpdate(ctx context.Context) error {
	// Applying an update must not use CheckUpdate's availability fallback. A
	// stale cache is useful for the version badge, but treating a failed live
	// release lookup as "already up to date" hides a real update failure.
	info, err := s.fetchLatestRelease(ctx)
	if err != nil {
		return fmt.Errorf("fetch latest release: %w", err)
	}

	if !info.HasUpdate {
		return domain.ErrNoUpdateAvailable
	}

	return s.applyReleaseAssets(ctx, info.ReleaseInfo.Assets)
}

// ResolveReleaseVersion freezes a rollout target. Empty and "latest" resolve
// once through the live latest-release endpoint; explicit versions must exist
// in the recent stable release set.
func (s *UpdateService) ResolveReleaseVersion(ctx context.Context, requested string) (string, error) {
	target := strings.TrimPrefix(strings.TrimSpace(requested), "v")
	if target == "" || strings.EqualFold(target, "latest") {
		info, err := s.fetchLatestRelease(ctx)
		if err != nil {
			return "", fmt.Errorf("fetch latest release: %w", err)
		}
		return strings.TrimPrefix(info.LatestVersion, "v"), nil
	}
	release, err := s.findStableRelease(ctx, target)
	if err != nil {
		return "", err
	}
	return strings.TrimPrefix(release.TagName, "v"), nil
}

// InstallVersion installs one exact stable release. Cluster rollouts use this
// instead of resolving "latest" independently on every node.
func (s *UpdateService) InstallVersion(ctx context.Context, version string) error {
	target := strings.TrimPrefix(strings.TrimSpace(version), "v")
	if target == "" {
		return domain.ErrReleaseVersionNotFound
	}
	if NormalizeReleaseVersion(s.currentVersion) == target {
		return nil
	}
	release, err := s.findStableRelease(ctx, target)
	if err != nil {
		return err
	}
	return s.applyReleaseAssets(ctx, releaseAssets(release))
}

func (s *UpdateService) findStableRelease(ctx context.Context, target string) (*domain.GitHubRelease, error) {
	releases, err := s.githubClient.FetchRecentReleases(ctx, githubRepo, 100)
	if err != nil {
		return nil, err
	}
	for _, release := range releases {
		if release == nil || release.Draft || release.Prerelease {
			continue
		}
		if strings.TrimPrefix(release.TagName, "v") == target {
			return release, nil
		}
	}
	return nil, domain.ErrReleaseVersionNotFound.WithMetadata(map[string]string{"version": target})
}

func releaseAssets(release *domain.GitHubRelease) []domain.ReleaseAsset {
	if release == nil {
		return nil
	}
	assets := make([]domain.ReleaseAsset, len(release.Assets))
	for i, asset := range release.Assets {
		assets[i] = domain.ReleaseAsset{
			Name:        asset.Name,
			DownloadURL: asset.BrowserDownloadURL,
			Size:        asset.Size,
		}
	}
	return assets
}

// applyReleaseAssets downloads the platform archive from the given release assets,
// verifies its checksum, and atomically swaps the running binary.
// Shared by PerformUpdate (latest) and RollbackToVersion (specific older version).
func (s *UpdateService) applyReleaseAssets(ctx context.Context, releaseAssets []domain.ReleaseAsset) error {
	// Find matching archive and checksum for current platform
	archiveName := s.getArchiveName()
	var downloadURL string
	var checksumURL string
	var signatureURL string

	for _, asset := range releaseAssets {
		if strings.Contains(asset.Name, archiveName) && !strings.HasSuffix(asset.Name, ".txt") {
			downloadURL = asset.DownloadURL
		}
		if asset.Name == "checksums.txt" {
			checksumURL = asset.DownloadURL
		}
		if asset.Name == "checksums.txt.sig" {
			signatureURL = asset.DownloadURL
		}
	}

	if downloadURL == "" {
		return fmt.Errorf("no compatible release found for %s/%s", runtime.GOOS, runtime.GOARCH)
	}

	// SECURITY: Validate download URL is from trusted domain
	if err := validateDownloadURL(downloadURL); err != nil {
		return fmt.Errorf("invalid download URL: %w", err)
	}
	if checksumURL == "" {
		return fmt.Errorf("release is missing checksums.txt")
	}
	if err := validateDownloadURL(checksumURL); err != nil {
		return fmt.Errorf("invalid checksum URL: %w", err)
	}
	if signatureURL == "" {
		return fmt.Errorf("release is missing checksums.txt.sig")
	}
	if err := validateDownloadURL(signatureURL); err != nil {
		return fmt.Errorf("invalid checksum signature URL: %w", err)
	}
	if strings.TrimSpace(UpdateSigningPublicKey) == "" {
		return fmt.Errorf("update signing public key is not configured")
	}

	// Get current executable path
	exePath, err := sysutil.TargetExecutableFile("")
	if err != nil {
		return fmt.Errorf("resolve executable path: %w", err)
	}

	exeDir := filepath.Dir(exePath)

	// Create temp directory in the SAME directory as executable
	// This ensures os.Rename is atomic (same filesystem)
	tempDir, err := os.MkdirTemp(exeDir, ".sub2api-update-*")
	if err != nil {
		return fmt.Errorf("failed to create temp dir: %w", err)
	}
	defer func() { _ = os.RemoveAll(tempDir) }()

	// Download archive
	archivePath := filepath.Join(tempDir, filepath.Base(downloadURL))
	if err := s.downloadFile(ctx, downloadURL, archivePath); err != nil {
		return fmt.Errorf("download failed: %w", err)
	}

	// Verify the signed checksum manifest before trusting the archive digest.
	checksumData, err := s.githubClient.FetchReleaseFile(ctx, checksumURL, 1<<20)
	if err != nil {
		return fmt.Errorf("failed to download checksums: %w", err)
	}
	signatureData, err := s.githubClient.FetchReleaseFile(ctx, signatureURL, ed25519.SignatureSize)
	if err != nil {
		return fmt.Errorf("failed to download checksum signature: %w", err)
	}
	if err := verifySignedChecksumManifest(checksumData, signatureData); err != nil {
		return fmt.Errorf("checksum signature verification failed: %w", err)
	}
	if err := verifyChecksumData(archivePath, checksumData); err != nil {
		return fmt.Errorf("checksum verification failed: %w", err)
	}

	// Extract binary from archive
	extractedName := "sub2api"
	if runtime.GOOS == "windows" {
		extractedName += ".exe"
	}
	newBinaryPath := filepath.Join(tempDir, extractedName)
	if err := s.extractBinary(ctx, archivePath, newBinaryPath); err != nil {
		return fmt.Errorf("extraction failed: %w", err)
	}

	// Set executable permission before replacement
	if err := os.Chmod(newBinaryPath, 0755); err != nil {
		return fmt.Errorf("chmod failed: %w", err)
	}

	// Execute a smoke check only after validating the signed manifest and archive.
	if err := sysutil.VerifyBinaryRunnable(ctx, newBinaryPath); err != nil {
		return fmt.Errorf("binary verification failed: %w", err)
	}
	// Atomic replacement using rename pattern:
	// 1. Rename current -> backup (atomic on Unix)
	// 2. Rename new -> current (atomic on Unix, same filesystem)
	// If step 2 fails, restore backup
	backupPath := exePath + ".backup"

	// Remove old backup if exists
	if err := os.Remove(backupPath); err != nil && !os.IsNotExist(err) {
		if moveErr := os.Rename(backupPath, fmt.Sprintf("%s.old.%d", backupPath, time.Now().UnixNano())); moveErr != nil {
			return fmt.Errorf("move old backup: %w", moveErr)
		}
	}

	// Step 1: Move current binary to backup
	if err := os.Rename(exePath, backupPath); err != nil {
		return fmt.Errorf("backup failed: %w", err)
	}

	// Step 2: Move new binary to target location (atomic, same filesystem)
	if err := os.Rename(newBinaryPath, exePath); err != nil {
		// Restore backup on failure
		if restoreErr := os.Rename(backupPath, exePath); restoreErr != nil {
			return fmt.Errorf("replace failed and restore failed: %w (restore error: %v)", err, restoreErr)
		}
		return fmt.Errorf("replace failed (restored backup): %w", err)
	}

	// Success - backup file is kept for rollback capability
	// It will be cleaned up on next successful update
	return nil
}

// Rollback restores the previous version
func (s *UpdateService) Rollback() error {
	exePath, err := sysutil.TargetExecutableFile("")
	if err != nil {
		return fmt.Errorf("resolve executable path: %w", err)
	}

	backupFile := exePath + ".backup"
	if _, err := os.Stat(backupFile); os.IsNotExist(err) {
		return fmt.Errorf("no backup found")
	}

	if err := sysutil.VerifyBinaryForCurrentPlatform(backupFile); err != nil {
		return fmt.Errorf("backup verification: %w", err)
	}
	// Unix can atomically replace the active pathname. Stage only where required.
	if runtime.GOOS == "windows" {
		staging := exePath + ".rollback-old"
		if err := os.Rename(exePath, staging); err != nil {
			return err
		}
		if err := os.Rename(backupFile, exePath); err != nil {
			if restoreErr := os.Rename(staging, exePath); restoreErr != nil {
				return fmt.Errorf("rollback failed: %w (restore: %v)", err, restoreErr)
			}
			return err
		}
		_ = os.Remove(staging)
		return nil
	}
	// Replace current with backup
	if err := os.Rename(backupFile, exePath); err != nil {
		return fmt.Errorf("rollback failed: %w", err)
	}

	return nil
}

// ListRollbackVersions returns up to maxRollbackVersions release versions that are
// strictly older than the current version (the current version itself is excluded),
// newest first. Draft and prerelease entries are skipped.
func (s *UpdateService) ListRollbackVersions(ctx context.Context) ([]domain.RollbackVersion, error) {
	releases, err := s.fetchRollbackCandidates(ctx)
	if err != nil {
		return nil, err
	}

	versions := make([]domain.RollbackVersion, 0, len(releases))
	for _, r := range releases {
		versions = append(versions, domain.RollbackVersion{
			Version:     strings.TrimPrefix(r.TagName, "v"),
			PublishedAt: r.PublishedAt,
			HTMLURL:     r.HTMLURL,
		})
	}
	return versions, nil
}

// RollbackToVersion downloads and installs a specific older version.
// The target must be one of the versions returned by ListRollbackVersions;
// anything else (including the current version) is rejected.
func (s *UpdateService) RollbackToVersion(ctx context.Context, version string) error {
	target := strings.TrimPrefix(strings.TrimSpace(version), "v")
	if target == "" {
		return domain.ErrRollbackVersionNotAllowed
	}

	releases, err := s.fetchRollbackCandidates(ctx)
	if err != nil {
		return err
	}

	var match *domain.GitHubRelease
	for _, r := range releases {
		if strings.TrimPrefix(r.TagName, "v") == target {
			match = r
			break
		}
	}
	if match == nil {
		return domain.ErrRollbackVersionNotAllowed
	}

	return s.applyReleaseAssets(ctx, releaseAssets(match))
}

// fetchRollbackCandidates fetches recent releases and keeps the newest
// maxRollbackVersions entries strictly older than the current version.
func (s *UpdateService) fetchRollbackCandidates(ctx context.Context) ([]*domain.GitHubRelease, error) {
	releases, err := s.githubClient.FetchRecentReleases(ctx, githubRepo, rollbackFetchPageSize)
	if err != nil {
		return nil, err
	}

	seen := make(map[string]bool, len(releases))
	candidates := make([]*domain.GitHubRelease, 0, maxRollbackVersions)
	for _, r := range releases {
		if r == nil || r.Draft || r.Prerelease {
			continue
		}
		v := strings.TrimPrefix(r.TagName, "v")
		if v == "" || seen[v] {
			continue
		}
		// Only versions strictly older than current (also excludes current itself)
		if compareVersions(v, s.currentVersion) >= 0 {
			continue
		}
		seen[v] = true
		candidates = append(candidates, r)
	}

	sort.SliceStable(candidates, func(i, j int) bool {
		return compareVersions(
			strings.TrimPrefix(candidates[i].TagName, "v"),
			strings.TrimPrefix(candidates[j].TagName, "v"),
		) > 0
	})

	if len(candidates) > maxRollbackVersions {
		candidates = candidates[:maxRollbackVersions]
	}
	return candidates, nil
}

func (s *UpdateService) fetchLatestRelease(ctx context.Context) (*domain.UpdateInfo, error) {
	release, err := s.githubClient.FetchLatestRelease(ctx, githubRepo)
	if err != nil {
		return nil, err
	}

	latestVersion := strings.TrimPrefix(release.TagName, "v")

	assets := make([]domain.ReleaseAsset, len(release.Assets))
	for i, a := range release.Assets {
		assets[i] = domain.ReleaseAsset{
			Name:        a.Name,
			DownloadURL: a.BrowserDownloadURL,
			Size:        a.Size,
		}
	}

	return &domain.UpdateInfo{
		CurrentVersion: s.currentVersion,
		LatestVersion:  latestVersion,
		HasUpdate:      compareVersions(s.currentVersion, latestVersion) < 0,
		ReleaseInfo: &domain.ReleaseInfo{
			Name:        release.Name,
			Body:        release.Body,
			PublishedAt: release.PublishedAt,
			HTMLURL:     release.HTMLURL,
			Assets:      assets,
		},
		Cached:    false,
		BuildType: s.buildType,
	}, nil
}

func (s *UpdateService) downloadFile(ctx context.Context, downloadURL, dest string) error {
	return s.githubClient.DownloadFile(ctx, downloadURL, dest, maxDownloadSize)
}

func (s *UpdateService) getArchiveName() string {
	osName := runtime.GOOS
	arch := runtime.GOARCH
	return fmt.Sprintf("%s_%s", osName, arch)
}

// validateDownloadURL checks if the URL is from an allowed domain
// SECURITY: This prevents SSRF and ensures downloads only come from trusted GitHub domains
func validateDownloadURL(rawURL string) error {
	parsedURL, err := url.Parse(rawURL)
	if err != nil {
		return fmt.Errorf("invalid URL: %w", err)
	}

	// Must be HTTPS
	if parsedURL.Scheme != "https" {
		return fmt.Errorf("only HTTPS URLs are allowed")
	}

	// Check against allowed hosts
	host := parsedURL.Host
	// GitHub release URLs can be from github.com or objects.githubusercontent.com
	if host != allowedDownloadHost &&
		!strings.HasSuffix(host, "."+allowedDownloadHost) &&
		host != allowedAssetHost &&
		!strings.HasSuffix(host, "."+allowedAssetHost) {
		return fmt.Errorf("download from untrusted host: %s", host)
	}

	return nil
}

func verifyChecksumData(filePath string, checksumData []byte) error {
	// Calculate file hash
	f, err := os.Open(filePath)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	actualHash := hex.EncodeToString(h.Sum(nil))

	// Find expected hash in checksums file
	fileName := filepath.Base(filePath)
	scanner := bufio.NewScanner(strings.NewReader(string(checksumData)))
	for scanner.Scan() {
		line := scanner.Text()
		parts := strings.Fields(line)
		if len(parts) == 2 && parts[1] == fileName {
			if parts[0] == actualHash {
				return nil
			}
			return fmt.Errorf("checksum mismatch: expected %s, got %s", parts[0], actualHash)
		}
	}

	return fmt.Errorf("checksum not found for %s", fileName)
}

func verifySignedChecksumManifest(checksumData, signatureData []byte) error {
	return verifySignedChecksumManifestWithPublicKey(checksumData, signatureData, UpdateSigningPublicKey)
}

func verifySignedChecksumManifestWithPublicKey(checksumData, signatureData []byte, publicKey string) error {
	publicKeyData, err := base64.StdEncoding.DecodeString(strings.TrimSpace(publicKey))
	if err != nil {
		return fmt.Errorf("invalid base64 public key: %w", err)
	}
	if len(publicKeyData) != ed25519.PublicKeySize {
		return fmt.Errorf("invalid public key length: %d", len(publicKeyData))
	}
	if len(signatureData) != ed25519.SignatureSize {
		return fmt.Errorf("invalid signature length: %d", len(signatureData))
	}
	if !ed25519.Verify(ed25519.PublicKey(publicKeyData), checksumData, signatureData) {
		return fmt.Errorf("signature does not match checksums.txt")
	}
	return nil
}

func (s *UpdateService) extractBinary(ctx context.Context, archivePath, destPath string) error {
	if strings.HasSuffix(strings.ToLower(archivePath), ".zip") {
		return extractBinaryFromZip(ctx, archivePath, destPath)
	}
	f, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()

	var reader io.Reader = f

	// Handle gzip compression
	if strings.HasSuffix(archivePath, ".gz") || strings.HasSuffix(archivePath, ".tar.gz") || strings.HasSuffix(archivePath, ".tgz") {
		gzr, err := gzip.NewReader(f)
		if err != nil {
			return err
		}
		defer func() { _ = gzr.Close() }()
		reader = gzr
	}

	// Handle tar archive
	if strings.Contains(archivePath, ".tar") {
		tr := tar.NewReader(reader)
		for {
			hdr, err := tr.Next()
			if err == io.EOF {
				break
			}
			if err != nil {
				return err
			}

			if err := rasp.Current().CheckArchiveEntry(ctx, hdr.Name, hdr.Typeflag == tar.TypeLink || hdr.Typeflag == tar.TypeSymlink); err != nil {
				return err
			}
			// SECURITY: Prevent Zip Slip / Path Traversal attack
			// Only allow files with safe base names, no directory traversal
			baseName := filepath.Base(hdr.Name)

			// Check for path traversal attempts
			if strings.Contains(hdr.Name, "..") {
				return fmt.Errorf("path traversal attempt detected: %s", hdr.Name)
			}

			// Validate the entry is a regular file
			if hdr.Typeflag != tar.TypeReg {
				continue // Skip directories and special files
			}

			// Only extract the specific binary we need
			if baseName == "sub2api" || baseName == "sub2api.exe" {
				// Additional security: limit file size (max 500MB)
				const maxBinarySize = 500 * 1024 * 1024
				if hdr.Size > maxBinarySize {
					return fmt.Errorf("binary too large: %d bytes (max %d)", hdr.Size, maxBinarySize)
				}

				out, err := os.Create(destPath)
				if err != nil {
					return err
				}

				// Use LimitReader to prevent decompression bombs
				limited := io.LimitReader(tr, maxBinarySize)
				if _, err := io.Copy(out, limited); err != nil {
					_ = out.Close()
					return err
				}
				if err := out.Close(); err != nil {
					return err
				}
				return nil
			}
		}
		return fmt.Errorf("binary not found in archive")
	}

	// Direct copy for non-tar files (with size limit)
	const maxBinarySize = 500 * 1024 * 1024
	out, err := os.Create(destPath)
	if err != nil {
		return err
	}

	limited := io.LimitReader(reader, maxBinarySize)
	if _, err := io.Copy(out, limited); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

func (s *UpdateService) getFromCache(ctx context.Context) (*domain.UpdateInfo, error) {
	data, err := s.cache.GetUpdateInfo(ctx)
	if err != nil {
		return nil, err
	}

	var cached struct {
		Latest      string              `json:"latest"`
		ReleaseInfo *domain.ReleaseInfo `json:"release_info"`
		Timestamp   int64               `json:"timestamp"`
	}
	if err := json.Unmarshal([]byte(data), &cached); err != nil {
		return nil, err
	}

	if time.Now().Unix()-cached.Timestamp > updateCacheTTL {
		return nil, fmt.Errorf("cache expired")
	}

	return &domain.UpdateInfo{
		CurrentVersion: s.currentVersion,
		LatestVersion:  cached.Latest,
		HasUpdate:      compareVersions(s.currentVersion, cached.Latest) < 0,
		ReleaseInfo:    cached.ReleaseInfo,
		Cached:         true,
		BuildType:      s.buildType,
	}, nil
}

func (s *UpdateService) saveToCache(ctx context.Context, info *domain.UpdateInfo) {
	cacheData := struct {
		Latest      string              `json:"latest"`
		ReleaseInfo *domain.ReleaseInfo `json:"release_info"`
		Timestamp   int64               `json:"timestamp"`
	}{
		Latest:      info.LatestVersion,
		ReleaseInfo: info.ReleaseInfo,
		Timestamp:   time.Now().Unix(),
	}

	data, _ := json.Marshal(cacheData)
	_ = s.cache.SetUpdateInfo(ctx, string(data), time.Duration(updateCacheTTL)*time.Second)
}

// compareVersions compares two semantic versions
func compareVersions(current, latest string) int {
	currentParts := parseVersion(current)
	latestParts := parseVersion(latest)

	for i := 0; i < 3; i++ {
		if currentParts[i] < latestParts[i] {
			return -1
		}
		if currentParts[i] > latestParts[i] {
			return 1
		}
	}
	return 0
}

func parseVersion(v string) [3]int {
	v = strings.TrimPrefix(v, "v")
	if suffixIndex := strings.IndexAny(v, "-+"); suffixIndex >= 0 {
		v = v[:suffixIndex]
	}
	parts := strings.Split(v, ".")
	result := [3]int{0, 0, 0}
	for i := 0; i < len(parts) && i < 3; i++ {
		if parsed, err := strconv.Atoi(parts[i]); err == nil {
			result[i] = parsed
		}
	}
	return result
}

func extractBinaryFromZip(ctx context.Context, archivePath, destPath string) error {
	zr, err := zip.OpenReader(archivePath)
	if err != nil {
		return err
	}
	defer func() { _ = zr.Close() }()

	const maxBinarySize = 500 * 1024 * 1024
	for _, entry := range zr.File {
		if err := rasp.Current().CheckArchiveEntry(ctx, entry.Name, entry.Mode()&os.ModeSymlink != 0); err != nil {
			return err
		}
		cleanName := strings.ReplaceAll(entry.Name, "\\", "/")
		if !filepath.IsLocal(cleanName) || strings.Contains(cleanName, "..") {
			return fmt.Errorf("path traversal attempt detected: %s", entry.Name)
		}
		if entry.FileInfo().IsDir() || !entry.Mode().IsRegular() {
			continue
		}
		baseName := filepath.Base(cleanName)
		if baseName != "sub2api" && baseName != "sub2api.exe" {
			continue
		}
		if entry.UncompressedSize64 > uint64(maxBinarySize) {
			return fmt.Errorf("binary too large: %d bytes (max %d)", entry.UncompressedSize64, maxBinarySize)
		}

		rc, err := entry.Open()
		if err != nil {
			return err
		}
		out, err := os.Create(destPath)
		if err != nil {
			_ = rc.Close()
			return err
		}
		limited := io.LimitReader(rc, maxBinarySize+1)
		written, copyErr := io.Copy(out, limited)
		_ = rc.Close()
		if copyErr != nil {
			_ = out.Close()
			return copyErr
		}
		if written > maxBinarySize {
			_ = out.Close()
			return fmt.Errorf("binary exceeds maximum allowed size (%d bytes)", maxBinarySize)
		}
		return out.Close()
	}
	return fmt.Errorf("binary not found in zip archive")
}
