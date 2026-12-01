//go:build unit

package service

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/stretchr/testify/require"
)

type geminiCachedContentRepoFake struct {
	records []*GeminiCachedContent
}

func (f *geminiCachedContentRepoFake) CreateBounded(_ context.Context, r *GeminiCachedContent, _ int, _ time.Time) (bool, error) {
	r.ID = int64(len(f.records) + 1)
	f.records = append(f.records, r)
	return true, nil
}
func (f *geminiCachedContentRepoFake) CountActiveForAPIKey(context.Context, int64, time.Time) (int, error) {
	return len(f.records), nil
}
func (f *geminiCachedContentRepoFake) GetActiveForOwner(_ context.Context, apiKeyID int64, publicID string, _ time.Time) (*GeminiCachedContent, error) {
	for _, r := range f.records {
		if r.APIKeyID == apiKeyID && r.PublicID == publicID {
			return r, nil
		}
	}
	return nil, nil
}
func (f *geminiCachedContentRepoFake) ListActiveForOwner(_ context.Context, apiKeyID, groupID int64, _ time.Time, beforeID int64, limit int) ([]*GeminiCachedContent, error) {
	var out []*GeminiCachedContent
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

func newGeminiCachedContentTestService(repo GeminiCachedContentRepository) *GeminiCachedContentService {
	cfg := &config.Config{}
	cfg.Gateway.GeminiCachedContent.Enabled = true
	return NewGeminiCachedContentService(repo, nil, nil, nil, cfg)
}

func TestIsGeminiExplicitCacheAccount(t *testing.T) {
	official := &Account{Platform: PlatformGemini, Type: AccountTypeAPIKey, Credentials: map[string]any{"api_key": "k"}}
	require.True(t, IsGeminiExplicitCacheAccount(official))
	require.False(t, isGeminiBoundCacheGateway(official))

	thirdParty := &Account{Platform: PlatformGemini, Type: AccountTypeAPIKey, Credentials: map[string]any{"api_key": "k", "base_url": "https://relay.example.com"}}
	require.False(t, IsGeminiExplicitCacheAccount(thirdParty), "third-party upstream requires opt-in")
	thirdParty.Credentials[GeminiExplicitCacheUpstreamCredentialKey] = true
	thirdParty.Credentials[GeminiExplicitCacheUpstreamMaxTTLCredentialKey] = float64(600)
	require.True(t, IsGeminiExplicitCacheAccount(thirdParty))
	require.True(t, isGeminiBoundCacheGateway(thirdParty))
	require.Equal(t, 10*time.Minute, geminiExplicitCacheAccountMaxTTL(thirdParty, time.Hour))
	require.Equal(t, time.Hour, geminiExplicitCacheAccountMaxTTL(official, time.Hour))

	oauth := &Account{Platform: PlatformGemini, Type: AccountTypeOAuth, Credentials: map[string]any{"api_key": "k"}}
	require.False(t, IsGeminiExplicitCacheAccount(oauth))
	require.False(t, IsGeminiExplicitCacheAccount(&Account{Platform: PlatformAntigravity, Type: AccountTypeAPIKey, Credentials: map[string]any{"api_key": "k"}}))
}

func TestBoundCacheGatewayFailoverError_SameAccountRetryOnlyInPoolMode(t *testing.T) {
	pool := &Account{Platform: PlatformGemini, Type: AccountTypeAPIKey, Credentials: map[string]any{"api_key": "k", "pool_mode": true}}
	err := boundCacheGatewayFailoverError(pool, http.StatusTooManyRequests, []byte(`{}`))
	require.True(t, err.RetryableOnSameAccount)
	require.Equal(t, GatewayFailureScopeRequest, err.Scope)

	plain := &Account{Platform: PlatformGemini, Type: AccountTypeAPIKey, Credentials: map[string]any{"api_key": "k"}}
	err = boundCacheGatewayFailoverError(plain, http.StatusTooManyRequests, []byte(`{}`))
	require.False(t, err.RetryableOnSameAccount)
}

func TestGeminiCachedContentResolveBinding(t *testing.T) {
	groupID := int64(7)
	apiKey := &APIKey{ID: 3, GroupID: &groupID}
	repo := &geminiCachedContentRepoFake{}
	svc := newGeminiCachedContentTestService(repo)

	binding, err := svc.ResolveBinding(context.Background(), apiKey, []byte(`{"contents":[]}`))
	require.NoError(t, err)
	require.Nil(t, binding)

	_, err = svc.ResolveBinding(context.Background(), apiKey, []byte(`{"cachedContent":"cachedContents/unknown"}`))
	require.ErrorIs(t, err, ErrGeminiCachedContentNotFound)

	repo.records = append(repo.records, &GeminiCachedContent{ID: 1, PublicID: "abc", APIKeyID: 3, GroupID: 8})
	_, err = svc.ResolveBinding(context.Background(), apiKey, []byte(`{"cachedContent":"cachedContents/abc"}`))
	require.ErrorIs(t, err, ErrGeminiCachedContentNotFound, "group change must not reuse caches")

	var reqErr *GeminiCachedContentRequestError
	_, err = svc.ResolveBinding(context.Background(), apiKey, []byte(`{"cached_content":"cachedContents/abc"}`))
	require.ErrorAs(t, err, &reqErr)

	disabled := NewGeminiCachedContentService(repo, nil, nil, nil, &config.Config{})
	binding, err = disabled.ResolveBinding(context.Background(), apiKey, []byte(`{"cachedContent":"cachedContents/abc"}`))
	require.NoError(t, err)
	require.Nil(t, binding, "disabled feature keeps current pass-through routing")
}

func TestGeminiCachedContentListPagination(t *testing.T) {
	groupID := int64(7)
	apiKey := &APIKey{ID: 3, GroupID: &groupID}
	repo := &geminiCachedContentRepoFake{}
	for i := 1; i <= 5; i++ {
		repo.records = append(repo.records, &GeminiCachedContent{ID: int64(i), PublicID: "c", APIKeyID: 3, GroupID: 7})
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
	result := GeminiCachedContentCreateResult(&GeminiCachedContent{PublicID: "abc", TotalTokenCount: 4096, Model: "m", UpstreamModel: "u"}, time.Second, 0)
	require.Equal(t, "gcache:create:abc", result.RequestID)
	require.Equal(t, 4096, result.Usage.CacheCreationInputTokens)
	require.Zero(t, result.Usage.InputTokens)
	require.Zero(t, result.Usage.CacheReadInputTokens)
}
