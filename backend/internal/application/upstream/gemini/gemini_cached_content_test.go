//go:build unit

package gemini

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

type geminiCachedContentRepoFake struct {
	records []*ports.GeminiCachedContent
}

func (f *geminiCachedContentRepoFake) CreateBounded(_ context.Context, r *ports.GeminiCachedContent, _ int, _ time.Time) (bool, error) {
	r.ID = int64(len(f.records) + 1)
	f.records = append(f.records, r)
	return true, nil
}

func (f *geminiCachedContentRepoFake) CountActiveForAPIKey(context.Context, int64, time.Time) (int, error) {
	return len(f.records), nil
}

func (f *geminiCachedContentRepoFake) GetActiveForOwner(_ context.Context, apiKeyID int64, publicID string, _ time.Time) (*ports.GeminiCachedContent, error) {
	for _, r := range f.records {
		if r.APIKeyID == apiKeyID && r.PublicID == publicID {
			return r, nil
		}
	}
	return nil, nil
}

func (f *geminiCachedContentRepoFake) ListActiveForOwner(_ context.Context, apiKeyID, groupID int64, _ time.Time, beforeID int64, limit int) ([]*ports.GeminiCachedContent, error) {
	var out []*ports.GeminiCachedContent
	for i := len(f.records) - 1; i >= 0 && len(out) < limit; i-- {
		r := f.records[i]
		if r.APIKeyID == apiKeyID && r.GroupID == groupID && (beforeID == 0 || r.ID < beforeID) {
			out = append(out, r)
		}
	}
	return out, nil
}

func (f *geminiCachedContentRepoFake) UpdateExpireTime(context.Context, int64, time.Time) error {
	return nil
}

func (f *geminiCachedContentRepoFake) SoftDelete(context.Context, int64) error { return nil }

func newGeminiCachedContentTestService(repo ports.GeminiCachedContentRepository) *GeminiCachedContentService {
	cfg := &config.Config{}
	cfg.Gateway.GeminiCachedContent.Enabled = true
	return NewGeminiCachedContentService(repo, nil, nil, nil, nil, cfg)
}

func TestIsGeminiExplicitCacheAccount(t *testing.T) {
	official := &domain.Account{Platform: domain.PlatformGemini, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{"api_key": "k"}}
	require.True(t, IsGeminiExplicitCacheAccount(official))
	require.False(t, isGeminiBoundCacheGateway(official))

	thirdParty := &domain.Account{Platform: domain.PlatformGemini, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{"api_key": "k", "base_url": "https://relay.example.com"}}
	require.False(t, IsGeminiExplicitCacheAccount(thirdParty), "third-party upstream requires opt-in")
	thirdParty.Credentials[domain.GeminiExplicitCacheUpstreamCredentialKey] = true
	thirdParty.Credentials[domain.GeminiExplicitCacheUpstreamMaxTTLCredentialKey] = float64(600)
	require.True(t, IsGeminiExplicitCacheAccount(thirdParty))
	require.True(t, isGeminiBoundCacheGateway(thirdParty))
	require.Equal(t, 10*time.Minute, geminiExplicitCacheAccountMaxTTL(thirdParty, time.Hour))
	require.Equal(t, time.Hour, geminiExplicitCacheAccountMaxTTL(official, time.Hour))

	oauth := &domain.Account{Platform: domain.PlatformGemini, Type: domain.AccountTypeOAuth, Credentials: map[string]any{"api_key": "k"}}
	require.False(t, IsGeminiExplicitCacheAccount(oauth))
	require.False(t, IsGeminiExplicitCacheAccount(&domain.Account{Platform: domain.PlatformAntigravity, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{"api_key": "k"}}))
}

func TestBoundCacheGatewayFailoverError_SameAccountRetryOnlyInPoolMode(t *testing.T) {
	pool := &domain.Account{Platform: domain.PlatformGemini, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{"api_key": "k", "pool_mode": true}}
	err := boundCacheGatewayFailoverError(pool, http.StatusTooManyRequests, []byte(`{}`))
	require.True(t, err.RetryableOnSameAccount)
	require.Equal(t, domain.GatewayFailureScopeRequest, err.Scope)

	plain := &domain.Account{Platform: domain.PlatformGemini, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{"api_key": "k"}}
	err = boundCacheGatewayFailoverError(plain, http.StatusTooManyRequests, []byte(`{}`))
	require.False(t, err.RetryableOnSameAccount)
}

func TestGeminiCachedContentResolveBinding(t *testing.T) {
	groupID := int64(7)
	apiKey := &domain.APIKey{ID: 3, GroupID: &groupID}
	repo := &geminiCachedContentRepoFake{}
	svc := newGeminiCachedContentTestService(repo)

	binding, err := svc.ResolveBinding(context.Background(), apiKey, []byte(`{"contents":[]}`))
	require.NoError(t, err)
	require.Nil(t, binding)

	_, err = svc.ResolveBinding(context.Background(), apiKey, []byte(`{"cachedContent":"cachedContents/unknown"}`))
	require.ErrorIs(t, err, ErrGeminiCachedContentNotFound)

	repo.records = append(repo.records, &ports.GeminiCachedContent{ID: 1, PublicID: "abc", APIKeyID: 3, GroupID: 8})
	_, err = svc.ResolveBinding(context.Background(), apiKey, []byte(`{"cachedContent":"cachedContents/abc"}`))
	require.ErrorIs(t, err, ErrGeminiCachedContentNotFound, "group change must not reuse caches")

	var reqErr *GeminiCachedContentRequestError
	_, err = svc.ResolveBinding(context.Background(), apiKey, []byte(`{"cached_content":"cachedContents/abc"}`))
	require.ErrorAs(t, err, &reqErr)

	disabled := NewGeminiCachedContentService(repo, nil, nil, nil, nil, &config.Config{})
	binding, err = disabled.ResolveBinding(context.Background(), apiKey, []byte(`{"cachedContent":"cachedContents/abc"}`))
	require.NoError(t, err)
	require.Nil(t, binding, "disabled feature keeps current pass-through routing")
}

func TestGeminiCachedContentListPagination(t *testing.T) {
	groupID := int64(7)
	apiKey := &domain.APIKey{ID: 3, GroupID: &groupID}
	repo := &geminiCachedContentRepoFake{}
	for i := 1; i <= 5; i++ {
		repo.records = append(repo.records, &ports.GeminiCachedContent{ID: int64(i), PublicID: "c", APIKeyID: 3, GroupID: 7})
	}
	svc := newGeminiCachedContentTestService(repo)
	page, next, err := svc.List(context.Background(), apiKey, 2, "")
	require.NoError(t, err)
	require.Equal(t, []int64{5, 4}, []int64{page[0].ID, page[1].ID})
	require.NotEmpty(t, next)
	page, next, err = svc.List(context.Background(), apiKey, 2, next)
	require.NoError(t, err)
	require.Equal(t, []int64{3, 2}, []int64{page[0].ID, page[1].ID})
	page, next, err = svc.List(context.Background(), apiKey, 2, next)
	require.NoError(t, err)
	require.Len(t, page, 1)
	require.Empty(t, next)
	_, _, err = svc.List(context.Background(), apiKey, 2, "bad!")
	var reqErr *GeminiCachedContentRequestError
	require.ErrorAs(t, err, &reqErr)
}

func TestGeminiCachedContentCreateResultBillsCacheCreation(t *testing.T) {
	result := GeminiCachedContentCreateResult(&ports.GeminiCachedContent{PublicID: "abc", TotalTokenCount: 4096, Model: "m", UpstreamModel: "u"}, time.Second, 0)
	require.Equal(t, "gcache:create:abc", result.RequestID)
	require.Equal(t, 4096, result.Usage.CacheCreationInputTokens)
	require.Zero(t, result.Usage.InputTokens)
	require.Zero(t, result.Usage.CacheReadInputTokens)
}

type geminiCacheMutationRepo struct {
	geminiCachedContentRepoFake
}

func (r *geminiCacheMutationRepo) GetActiveForOwner(ctx context.Context, apiKeyID int64, publicID string, now time.Time) (*ports.GeminiCachedContent, error) {
	record, err := r.geminiCachedContentRepoFake.GetActiveForOwner(ctx, apiKeyID, publicID, now)
	if err != nil || record == nil {
		return nil, err
	}
	copy := *record
	return &copy, nil
}

func (r *geminiCacheMutationRepo) UpdateExpireTime(_ context.Context, _ int64, expiry time.Time) error {
	r.records[0].ExpireTime = expiry
	return nil
}

type geminiCacheMutationAccountRepo struct{ ports.AccountRepository }

func (geminiCacheMutationAccountRepo) GetByID(_ context.Context, id int64) (*domain.Account, error) {
	return &domain.Account{ID: id, Platform: domain.PlatformGemini, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{"api_key": "fixture"}}, nil
}

type geminiCacheMutationUpstream struct {
	ports.HTTPUpstream
	now     time.Time
	started chan struct{}
	reply   chan struct{}
}

func (u geminiCacheMutationUpstream) Do(req *http.Request, _ string, _ int64, _ int) (*http.Response, error) {
	var payload struct{ TTL string }
	if err := json.NewDecoder(req.Body).Decode(&payload); err != nil {
		return nil, err
	}
	ttl, err := time.ParseDuration(payload.TTL)
	if err != nil {
		return nil, err
	}
	if ttl == 2*time.Hour {
		close(u.started)
		select {
		case <-u.reply:
		case <-req.Context().Done():
			return nil, req.Context().Err()
		}
	}
	body := fmt.Sprintf(`{"expireTime":%q}`, u.now.Add(ttl).Format(time.RFC3339))
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
}

func TestGeminiCachedContentPatchBillsOnlyNewStorageAcrossInstances(t *testing.T) {
	now := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)
	repo := &geminiCacheMutationRepo{geminiCachedContentRepoFake{records: []*ports.GeminiCachedContent{{
		ID: 1, PublicID: "abc", UpstreamName: "cachedContents/abc", APIKeyID: 2, AccountID: 3,
		TotalTokenCount: 1000, ExpireTime: now.Add(time.Hour),
	}}}}
	locks := &testutil.RedeemLeaseStub{}
	upstream := geminiCacheMutationUpstream{now: now, started: make(chan struct{}), reply: make(chan struct{})}
	cfg := &config.Config{}
	cfg.Gateway.GeminiCachedContent.Enabled = true
	cfg.Gateway.GeminiCachedContent.StorageBillingEnabled = true
	compat := &GeminiMessagesCompatService{cfg: cfg, httpUpstream: upstream}
	first := NewGeminiCachedContentService(repo, geminiCacheMutationAccountRepo{}, nil, compat, locks, cfg)
	second := NewGeminiCachedContentService(repo, geminiCacheMutationAccountRepo{}, nil, compat, locks, cfg)
	first.now, second.now = func() time.Time { return now }, func() time.Time { return now }
	key := &domain.APIKey{ID: 2}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	type outcome struct {
		hours float64
		err   error
	}
	done := make(chan outcome, 1)
	go func() {
		record, _, delta, err := first.Patch(ctx, key, "abc", []byte(`{"ttl":"7200s"}`), "ttl")
		done <- outcome{hours: first.ExtendStorageTokenHours(record, delta), err: err}
	}()
	select {
	case <-upstream.started:
	case <-ctx.Done():
		t.Fatal("first upstream mutation did not start")
	}
	_, _, _, err := second.Patch(ctx, key, "cachedContents/abc", []byte(`{"ttl":"10800s"}`), "ttl")
	require.ErrorIs(t, err, ErrGeminiCachedContentBusy)
	require.ErrorIs(t, second.Delete(ctx, key, "abc"), ErrGeminiCachedContentBusy)
	close(upstream.reply)
	initial := <-done
	require.NoError(t, initial.err)
	record, _, delta, err := second.Patch(ctx, key, "cachedContents/abc", []byte(`{"ttl":"10800s"}`), "ttl")
	require.NoError(t, err)
	require.Equal(t, now.Add(3*time.Hour), record.ExpireTime)
	require.Equal(t, 1000.0, initial.hours)
	require.Equal(t, 1000.0, second.ExtendStorageTokenHours(record, delta))
}
