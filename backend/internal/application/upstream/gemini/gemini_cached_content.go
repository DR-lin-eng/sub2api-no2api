package gemini

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/geminicache"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/leaderlock"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	"github.com/google/uuid"
)

var (
	ErrGeminiCachedContentNotFound    = errors.New("gemini cached content not found")
	ErrGeminiCachedContentUnavailable = errors.New("the account holding this cached content is temporarily unavailable")
	ErrGeminiCachedContentBusy        = errors.New("cached content is being updated; retry shortly")
	ErrGeminiCachedContentLimit       = errors.New("too many active cached contents for this API key")
	ErrGeminiCachedContentNoAccount   = errors.New("no available Gemini account supports explicit context caching")
	ErrGeminiCachedContentPersist     = errors.New("failed to persist cached content")
)

// GeminiCachedContentRequestError is a client error with a Google style message.
type GeminiCachedContentRequestError struct{ Message string }

func (e *GeminiCachedContentRequestError) Error() string { return e.Message }

// GeminiCachedContentUpstreamError carries a non-retryable upstream rejection.
type GeminiCachedContentUpstreamError struct {
	StatusCode int
	Body       []byte
}

func (e *GeminiCachedContentUpstreamError) Error() string {
	return fmt.Sprintf("gemini cachedContents upstream error: %d", e.StatusCode)
}

// GeminiCachedContentService orchestrates explicit context caches.
type GeminiCachedContentService struct {
	repo        ports.GeminiCachedContentRepository
	accountRepo ports.AccountRepository
	gateway     GeminiCacheAccountSelector
	compat      *GeminiMessagesCompatService
	locks       leaderlock.LeaderLockCache
	cfg         *config.Config
	now         func() time.Time
}

func NewGeminiCachedContentService(repo ports.GeminiCachedContentRepository, accountRepo ports.AccountRepository, gateway GeminiCacheAccountSelector, compat *GeminiMessagesCompatService, locks leaderlock.LeaderLockCache, cfg *config.Config) *GeminiCachedContentService {
	return &GeminiCachedContentService{repo: repo, accountRepo: accountRepo, gateway: nilcontract.Normalize(gateway), compat: compat, locks: locks, cfg: cfg, now: time.Now}
}

// Enabled reports whether the explicit cache endpoints and bindings are active.
func (s *GeminiCachedContentService) Enabled() bool {
	return s != nil && s.repo != nil && s.cfg != nil && s.cfg.Gateway.GeminiCachedContent.Enabled
}

func (s *GeminiCachedContentService) maxTTL() time.Duration {
	if s.cfg != nil && s.cfg.Gateway.GeminiCachedContent.MaxTTLSeconds > 0 {
		return time.Duration(s.cfg.Gateway.GeminiCachedContent.MaxTTLSeconds) * time.Second
	}
	return domain.GeminiCachedContentDefaultMaxTTL
}

func (s *GeminiCachedContentService) maxActive() int {
	if s.cfg != nil && s.cfg.Gateway.GeminiCachedContent.MaxActivePerAPIKey > 0 {
		return s.cfg.Gateway.GeminiCachedContent.MaxActivePerAPIKey
	}
	return domain.GeminiCachedContentDefaultMaxActive
}

func isOfficialGeminiAPIBaseURL(raw string) bool {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return true
	}
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && strings.EqualFold(u.Hostname(), domain.GeminiOfficialAPIHost)
}

// IsGeminiExplicitCacheAccount reports whether the account can hold explicit caches:
// AI Studio API keys, Vertex service accounts, and opted-in third-party API key upstreams.
func IsGeminiExplicitCacheAccount(a *domain.Account) bool {
	if a == nil || a.Platform != domain.PlatformGemini {
		return false
	}
	switch a.Type {
	case domain.AccountTypeServiceAccount:
		return a.IsVertexServiceAccount() && strings.TrimSpace(a.VertexProjectID()) != ""
	case domain.AccountTypeAPIKey:
		if strings.TrimSpace(a.GetCredential("api_key")) == "" {
			return false
		}
		return isOfficialGeminiAPIBaseURL(a.GetCredential("base_url")) || a.GeminiExplicitCacheUpstreamEnabled()
	}
	return false
}

// isGeminiBoundCacheGateway reports a third-party gateway upstream: its errors
// for a bound cache describe the upstream pool, not this local account.
func isGeminiBoundCacheGateway(a *domain.Account) bool {
	return a != nil && a.GeminiExplicitCacheUpstreamEnabled() && !isOfficialGeminiAPIBaseURL(a.GetCredential("base_url"))
}

func geminiExplicitCacheAccountMaxTTL(a *domain.Account, global time.Duration) time.Duration {
	if !isGeminiBoundCacheGateway(a) {
		return global
	}
	seconds := a.GetCredentialAsInt64(domain.GeminiExplicitCacheUpstreamMaxTTLCredentialKey)
	if seconds > 0 && time.Duration(seconds)*time.Second < global {
		return time.Duration(seconds) * time.Second
	}
	return global
}

type geminiCachedContentBoundKey struct{}

// WithGeminiCachedContentBound marks a request pinned to a cache-holding account.
func WithGeminiCachedContentBound(ctx context.Context) context.Context {
	return context.WithValue(ctx, geminiCachedContentBoundKey{}, true)
}

func geminiCachedContentBound(ctx context.Context) bool {
	bound, _ := ctx.Value(geminiCachedContentBoundKey{}).(bool)
	return bound
}

// ParseCreate validates a client create body.
func (s *GeminiCachedContentService) ParseCreate(body []byte) (*geminicache.CreateRequest, error) {
	req, err := geminicache.ParseCreateRequest(body, s.now(), s.maxTTL(), IsSafeGeminiModelPathSegment)
	if err != nil {
		return nil, &GeminiCachedContentRequestError{Message: err.Error()}
	}
	return req, nil
}

// GeminiCachedContentCreateInput is a validated, authorized create request.
type GeminiCachedContentCreateInput struct {
	APIKey  *domain.APIKey
	Request *geminicache.CreateRequest
	// RoutedModel is the model after channel mapping, used for scheduling.
	RoutedModel string
}

// Create creates the cache on one eligible account and persists the binding.
// The binding is persisted before success is reported; if persistence fails
// the upstream cache is deleted so no unbilled, unreachable cache remains.
func (s *GeminiCachedContentService) Create(ctx context.Context, in GeminiCachedContentCreateInput) (*ports.GeminiCachedContent, *domain.Account, error) {
	apiKey := in.APIKey
	count, err := s.repo.CountActiveForAPIKey(ctx, apiKey.ID, s.now())
	if err != nil {
		return nil, nil, err
	}
	if count >= s.maxActive() {
		return nil, nil, ErrGeminiCachedContentLimit
	}
	publicID, err := geminicache.NewPublicID()
	if err != nil {
		return nil, nil, err
	}
	excluded := make(map[int64]struct{})
	var lastErr = ErrGeminiCachedContentNoAccount
	attempts := 0
	for i := 0; i < domain.GeminiCachedContentCreateMaxSelection && attempts < domain.GeminiCachedContentCreateMaxAttempts; i++ {
		selection, selErr := s.gateway.SelectAccountForCachedContent(ctx, apiKey.GroupID, "", in.RoutedModel, excluded, "", 0)
		if attempts == 0 && errors.Is(selErr, domain.ErrChannelModelRestricted) {
			return nil, nil, selErr
		}
		if selErr != nil || selection == nil || selection.Account == nil {
			break
		}
		account := selection.Account
		excluded[account.ID] = struct{}{}
		release := func() {
			if selection.ReleaseFunc != nil {
				selection.ReleaseFunc()
			}
		}
		if !selection.Acquired || !IsGeminiExplicitCacheAccount(account) {
			release()
			continue
		}
		ttl, ok := in.Request.TTLForLimit(geminiExplicitCacheAccountMaxTTL(account, s.maxTTL()))
		if !ok {
			release()
			continue
		}
		attempts++
		upstreamModel := account.GetMappedModel(in.RoutedModel)
		status, respBody, upErr := s.compat.createCachedContentUpstream(ctx, account, upstreamModel, in.Request, publicID, ttl)
		release()
		if upErr != nil {
			lastErr = upErr
			if ctx.Err() != nil {
				return nil, nil, ctx.Err()
			}
			continue
		}
		if status >= 400 {
			if status == 429 || status >= 500 {
				lastErr = &GeminiCachedContentUpstreamError{StatusCode: status, Body: respBody}
				continue
			}
			return nil, account, &GeminiCachedContentUpstreamError{StatusCode: status, Body: respBody}
		}
		meta := geminicache.ParseUpstreamMeta(respBody)
		if !geminicache.ValidUpstreamName(meta.Name) {
			lastErr = fmt.Errorf("gemini cachedContents upstream returned invalid name")
			continue
		}
		now := s.now()
		record := &ports.GeminiCachedContent{
			PublicID:        publicID,
			UserID:          apiKey.UserID,
			APIKeyID:        apiKey.ID,
			GroupID:         geminiCachedContentGroupID(apiKey),
			AccountID:       account.ID,
			UpstreamName:    meta.Name,
			Model:           in.Request.Model,
			UpstreamModel:   upstreamModel,
			DisplayName:     in.Request.DisplayName,
			TotalTokenCount: meta.TotalTokenCount,
			ExpireTime:      geminicache.ClampExpire(meta.ExpireTime, now.Add(ttl)),
		}
		persistCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), domain.GeminiCachedContentPersistTimeout)
		created, persistErr := s.repo.CreateBounded(persistCtx, record, s.maxActive(), now)
		cancel()
		if persistErr != nil || !created {
			s.deleteUpstreamBestEffort(ctx, account, meta.Name)
			if persistErr != nil {
				return nil, nil, fmt.Errorf("%w: %v", ErrGeminiCachedContentPersist, persistErr)
			}
			return nil, nil, ErrGeminiCachedContentLimit
		}
		return record, account, nil
	}
	return nil, nil, lastErr
}

func (s *GeminiCachedContentService) deleteUpstreamBestEffort(ctx context.Context, account *domain.Account, upstreamName string) {
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), domain.GeminiCachedContentPersistTimeout)
	defer cancel()
	_, _, _ = s.compat.deleteCachedContentUpstream(cleanupCtx, account, upstreamName)
}

// GeminiCachedContentBinding pins a generate request to the cache-holding account.
type GeminiCachedContentBinding struct {
	Record  *ports.GeminiCachedContent
	Account *domain.Account
	// Body is the request body with the reference rewritten to the upstream name.
	Body []byte
}

// ResolveBinding returns the binding for a request referencing a gateway
// cache, or nil when the body has no reference or the feature is disabled.
func (s *GeminiCachedContentService) ResolveBinding(ctx context.Context, apiKey *domain.APIKey, body []byte) (*GeminiCachedContentBinding, error) {
	if !s.Enabled() || apiKey == nil {
		return nil, nil
	}
	ref, err := geminicache.FindReference(body)
	if err != nil {
		return nil, &GeminiCachedContentRequestError{Message: err.Error()}
	}
	if ref == nil {
		return nil, nil
	}
	record, err := s.lookup(ctx, apiKey, ref.Name)
	if err != nil {
		return nil, err
	}
	account, err := s.accountRepo.GetByID(ctx, record.AccountID)
	if err != nil || account == nil {
		if errors.Is(err, domain.ErrAccountNotFound) {
			return nil, ErrGeminiCachedContentNotFound
		}
		return nil, ErrGeminiCachedContentUnavailable
	}
	if !IsGeminiExplicitCacheAccount(account) || !account.IsSchedulableWithContext(ctx) ||
		(record.GroupID > 0 && !slices.Contains(account.GroupIDs, record.GroupID)) {
		return nil, ErrGeminiCachedContentUnavailable
	}
	rewritten, err := geminicache.RewriteReference(body, ref, record.UpstreamName)
	if err != nil {
		return nil, &GeminiCachedContentRequestError{Message: "invalid cachedContent reference"}
	}
	return &GeminiCachedContentBinding{Record: record, Account: account, Body: rewritten}, nil
}

func (s *GeminiCachedContentService) lookup(ctx context.Context, apiKey *domain.APIKey, name string) (*ports.GeminiCachedContent, error) {
	publicID, ok := geminicache.ParsePublicID(name)
	if !ok {
		return nil, ErrGeminiCachedContentNotFound
	}
	record, err := s.repo.GetActiveForOwner(ctx, apiKey.ID, publicID, s.now())
	if err != nil {
		return nil, err
	}
	if record == nil || record.GroupID != geminiCachedContentGroupID(apiKey) {
		return nil, ErrGeminiCachedContentNotFound
	}
	return record, nil
}

// Get returns an active cache owned by the API key.
func (s *GeminiCachedContentService) Get(ctx context.Context, apiKey *domain.APIKey, name string) (*ports.GeminiCachedContent, error) {
	return s.lookup(ctx, apiKey, name)
}

// List pages active caches of the API key, newest first.
func (s *GeminiCachedContentService) List(ctx context.Context, apiKey *domain.APIKey, pageSize int, pageToken string) ([]*ports.GeminiCachedContent, string, error) {
	if pageSize <= 0 {
		pageSize = geminicache.ListDefaultPageSize
	}
	pageSize = min(pageSize, geminicache.ListMaxPageSize)
	var beforeID int64
	if pageToken != "" {
		raw, err := base64.RawURLEncoding.DecodeString(pageToken)
		id, convErr := strconv.ParseInt(strings.TrimPrefix(string(raw), domain.GeminiCachedContentPageTokenPrefix), 10, 64)
		if err != nil || convErr != nil || !strings.HasPrefix(string(raw), domain.GeminiCachedContentPageTokenPrefix) || id <= 0 {
			return nil, "", &GeminiCachedContentRequestError{Message: "invalid page token"}
		}
		beforeID = id
	}
	records, err := s.repo.ListActiveForOwner(ctx, apiKey.ID, geminiCachedContentGroupID(apiKey), s.now(), beforeID, pageSize+1)
	if err != nil {
		return nil, "", err
	}
	next := ""
	if len(records) > pageSize {
		records = records[:pageSize]
		next = base64.RawURLEncoding.EncodeToString([]byte(domain.GeminiCachedContentPageTokenPrefix + strconv.FormatInt(records[pageSize-1].ID, 10)))
	}
	return records, next, nil
}

// lockCachedContent serializes upstream mutations across gateway instances.
// Reload after taking the lease so billing uses the last persisted expiration.
func (s *GeminiCachedContentService) lockCachedContent(ctx context.Context, apiKey *domain.APIKey, name string) (*ports.GeminiCachedContent, func(), error) {
	record, err := s.lookup(ctx, apiKey, name)
	if err != nil {
		return nil, nil, err
	}
	if s.locks == nil {
		return nil, nil, ErrGeminiCachedContentUnavailable
	}
	key := "gemini:cached-content:mutation:" + strconv.FormatInt(record.ID, 10)
	owner := uuid.NewString()
	lockCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	// Leave time for a detached persistence attempt after the operation deadline.
	acquired, err := s.locks.TryAcquireLeaderLock(lockCtx, key, owner, domain.GeminiCachedContentMutationTimeout+2*domain.GeminiCachedContentPersistTimeout)
	cancel()
	if err != nil {
		return nil, nil, ErrGeminiCachedContentUnavailable
	}
	if !acquired {
		return nil, nil, ErrGeminiCachedContentBusy
	}
	release := func() {
		releaseCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer cancel()
		_ = s.locks.ReleaseLeaderLock(releaseCtx, key, owner)
	}
	record, err = s.lookup(ctx, apiKey, name)
	if err != nil {
		release()
		return nil, nil, err
	}
	return record, release, nil
}

// Patch updates the expiration upstream first, then locally, under one lease.
func (s *GeminiCachedContentService) Patch(ctx context.Context, apiKey *domain.APIKey, name string, body []byte, updateMask string) (*ports.GeminiCachedContent, *domain.Account, time.Duration, error) {
	ctx, cancelMutation := context.WithTimeout(ctx, domain.GeminiCachedContentMutationTimeout)
	defer cancelMutation()
	record, release, err := s.lockCachedContent(ctx, apiKey, name)
	if err != nil {
		return nil, nil, 0, err
	}
	defer release()
	account, err := s.boundAccount(ctx, record)
	if err != nil {
		return nil, nil, 0, err
	}
	ttl, err := geminicache.ParsePatchRequest(body, updateMask, s.now(), geminiExplicitCacheAccountMaxTTL(account, s.maxTTL()))
	if err != nil {
		return nil, nil, 0, &GeminiCachedContentRequestError{Message: err.Error()}
	}
	status, respBody, err := s.compat.patchCachedContentUpstream(ctx, account, record.UpstreamName, ttl)
	if err != nil {
		return nil, nil, 0, ErrGeminiCachedContentUnavailable
	}
	if status >= 400 {
		if geminicache.IsNotFound(status, respBody) {
			_ = s.softDelete(ctx, record.ID)
			return nil, nil, 0, ErrGeminiCachedContentNotFound
		}
		return nil, nil, 0, &GeminiCachedContentUpstreamError{StatusCode: status, Body: respBody}
	}
	now := s.now()
	expire := geminicache.ClampExpire(geminicache.ParseUpstreamMeta(respBody).ExpireTime, now.Add(ttl))
	persistCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), domain.GeminiCachedContentPersistTimeout)
	defer cancel()
	if err := s.repo.UpdateExpireTime(persistCtx, record.ID, expire); err != nil {
		return nil, nil, 0, fmt.Errorf("%w: %v", ErrGeminiCachedContentPersist, err)
	}
	extension := expire.Sub(record.ExpireTime)
	record.ExpireTime = expire
	record.UpdatedAt = now
	return record, account, extension, nil
}

// Delete removes the cache upstream, then the local binding.
func (s *GeminiCachedContentService) Delete(ctx context.Context, apiKey *domain.APIKey, name string) error {
	ctx, cancelMutation := context.WithTimeout(ctx, domain.GeminiCachedContentMutationTimeout)
	defer cancelMutation()
	record, release, err := s.lockCachedContent(ctx, apiKey, name)
	if err != nil {
		return err
	}
	defer release()
	account, err := s.boundAccount(ctx, record)
	if errors.Is(err, ErrGeminiCachedContentNotFound) {
		return s.softDelete(ctx, record.ID)
	}
	if err != nil {
		return err
	}
	status, respBody, err := s.compat.deleteCachedContentUpstream(ctx, account, record.UpstreamName)
	if err != nil {
		return ErrGeminiCachedContentUnavailable
	}
	if status >= 400 && !geminicache.IsNotFound(status, respBody) {
		return &GeminiCachedContentUpstreamError{StatusCode: status, Body: respBody}
	}
	return s.softDelete(ctx, record.ID)
}

func (s *GeminiCachedContentService) softDelete(ctx context.Context, id int64) error {
	persistCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), domain.GeminiCachedContentPersistTimeout)
	defer cancel()
	return s.repo.SoftDelete(persistCtx, id)
}

// boundAccount loads the holder for management calls; deleted accounts mean
// the cache is gone, other failures are temporary.
func (s *GeminiCachedContentService) boundAccount(ctx context.Context, record *ports.GeminiCachedContent) (*domain.Account, error) {
	account, err := s.accountRepo.GetByID(ctx, record.AccountID)
	if errors.Is(err, domain.ErrAccountNotFound) || (err == nil && account == nil) {
		return nil, ErrGeminiCachedContentNotFound
	}
	if err != nil || !IsGeminiExplicitCacheAccount(account) {
		return nil, ErrGeminiCachedContentUnavailable
	}
	return account, nil
}

// GeminiCachedContentView renders the client visible resource.
func GeminiCachedContentView(record *ports.GeminiCachedContent) map[string]any {
	view := map[string]any{
		"name":          record.PublicName(),
		"model":         "models/" + record.Model,
		"usageMetadata": map[string]any{"totalTokenCount": record.TotalTokenCount},
		"createTime":    record.CreatedAt.UTC().Format(time.RFC3339Nano),
		"updateTime":    record.UpdatedAt.UTC().Format(time.RFC3339Nano),
		"expireTime":    record.ExpireTime.UTC().Format(time.RFC3339Nano),
	}
	if record.DisplayName != "" {
		view["displayName"] = record.DisplayName
	}
	return view
}

// GeminiCachedContentCreateResult builds the usage result of a creation:
// the cached prompt is billed once as cache creation input tokens, plus the
// prepaid storage when storage billing is on.
func GeminiCachedContentCreateResult(record *ports.GeminiCachedContent, duration time.Duration, storageTokenHours float64) *domain.ForwardResult {
	return &domain.ForwardResult{
		RequestID:              geminicache.CreateUsageRequestID(record.PublicID),
		Usage:                  domain.ClaudeUsage{CacheCreationInputTokens: int(record.TotalTokenCount)},
		Model:                  record.Model,
		UpstreamModel:          record.UpstreamModel,
		Duration:               duration,
		CacheStorageTokenHours: storageTokenHours,
	}
}

// GeminiCachedContentExtendResult bills only the storage a TTL extension adds.
func GeminiCachedContentExtendResult(record *ports.GeminiCachedContent, duration time.Duration, storageTokenHours float64) *domain.ForwardResult {
	return &domain.ForwardResult{
		RequestID:              geminicache.ExtendUsageRequestID(record.PublicID, record.ExpireTime.Unix()),
		Model:                  record.Model,
		UpstreamModel:          record.UpstreamModel,
		Duration:               duration,
		CacheStorageTokenHours: storageTokenHours,
	}
}

func geminiCachedContentGroupID(apiKey *domain.APIKey) int64 {
	if apiKey == nil || apiKey.GroupID == nil {
		return 0
	}
	return *apiKey.GroupID
}

type GeminiCacheAccountSelector interface {
	SelectAccountForCachedContent(ctx context.Context, groupID *int64, sessionHash string, requestedModel string, excludedIDs map[int64]struct{}, metadataUserID string, sub2apiUserID int64) (*domain.GeminiCachedAccountSelection, error)
}
