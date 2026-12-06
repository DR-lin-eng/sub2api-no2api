package gateway

import (
	"context"
	"maps"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/openai"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	"github.com/stretchr/testify/require"
)

type usageSyncRepository struct {
	ports.AccountRepository
	mu       sync.Mutex
	accounts map[int64]*domain.Account
	writes   atomic.Int64
}

func (r *usageSyncRepository) GetByID(_ context.Context, id int64) (*domain.Account, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if a := r.accounts[id]; a != nil {
		clone := *a
		clone.Extra = maps.Clone(a.Extra)
		clone.Credentials = maps.Clone(a.Credentials)
		return &clone, nil
	}
	return nil, domain.ErrAccountNotFound
}

func (r *usageSyncRepository) ListByPlatform(ctx context.Context, _ string) ([]domain.Account, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var result []domain.Account
	for _, account := range r.accounts {
		clone := *account
		clone.Credentials = maps.Clone(account.Credentials)
		clone.Extra = maps.Clone(account.Extra)
		result = append(result, clone)
	}
	return result, ctx.Err()
}

func (r *usageSyncRepository) UpdateExtra(_ context.Context, id int64, updates map[string]any) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	a := r.accounts[id]
	if a == nil {
		return domain.ErrAccountNotFound
	}
	if a.Extra == nil {
		a.Extra = make(map[string]any)
	}
	maps.Copy(a.Extra, updates)
	r.writes.Add(1)
	return nil
}

func normalUsageSyncAccount(id int64) *domain.Account {
	return &domain.Account{ID: id, Status: domain.StatusActive, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth,
		Credentials: map[string]any{"chatgpt_account_id": "acct-41", "chatgpt_user_id": "user-41", "access_token": "fixture-token"}}
}

func TestOpenAIUsageActivityOnlyModelSendTriggersImmediateSync(t *testing.T) {
	f := struct {
		repo   *usageSyncRepository
		syncer *openai.OpenAIUsageSyncService
	}{
		repo:   &usageSyncRepository{accounts: map[int64]*domain.Account{41: normalUsageSyncAccount(41)}},
		syncer: openai.NewOpenAIUsageSyncService(nil, nil),
	}
	t.Cleanup(f.syncer.Stop)
	s := &OpenAIGatewayService{accountRepo: f.repo, usageSync: nilcontract.Normalize[GatewayUsageActivityNotifier](f.syncer), httpUpstream: &quotaAccountTransportCapture{responseBody: `{"ok":true}`}}
	a, err := f.repo.GetByID(context.Background(), 41)
	require.NoError(t, err)
	for _, path := range []string{"/backend-api/wham/usage", "/backend-api/codex/models"} {
		req, err := http.NewRequest(http.MethodGet, "https://chatgpt.com"+path, nil)
		require.NoError(t, err)
		resp, err := s.doAccountHTTPUpstream(req, "", a)
		require.NoError(t, err)
		_ = resp.Body.Close()
		require.True(t, f.syncer.LastActivity(41, time.Time{}).IsZero())
	}
	req, err := http.NewRequest(http.MethodPost, "https://chatgpt.com/backend-api/codex/responses", strings.NewReader(`{"model":"fixture"}`))
	require.NoError(t, err)
	resp, err := s.doAccountHTTPUpstream(req, "", a)
	require.NoError(t, err)
	_ = resp.Body.Close()
	require.False(t, f.syncer.LastActivity(41, time.Time{}).IsZero(), "activity starts on send, before completion/billing")
}
