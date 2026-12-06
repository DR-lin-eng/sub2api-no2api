//go:build unit

package scheduler

import (
	"context"
	"net/http"
	"testing"
	"time"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

type ollama429RepoStub struct {
	testutil.RateLimitAccountRepoStub
	account *domain.Account
}

func (r *ollama429RepoStub) GetByID(context.Context, int64) (*domain.Account, error) {
	return r.account, nil
}

func newOllama429Account(snapshot *gatewayprotocol.OllamaCloudUsageSnapshot) *domain.Account {
	account := &domain.Account{
		ID: 701, Platform: domain.PlatformKimi, Type: domain.AccountTypeAPIKey, Status: domain.StatusActive, Schedulable: true,
		Credentials: map[string]any{"base_url": "https://ollama.com", "api_key": "k"},
		Extra:       map[string]any{},
	}
	if snapshot != nil {
		account.Extra[appsettings.OllamaCloudUsageSnapshotExtraKey] = snapshot
	}
	return account
}

func TestHandleOllamaCloudUsage429(t *testing.T) {
	now := time.Now()
	fetched := now.Add(-time.Minute)
	reset := now.Add(3 * time.Hour).UTC().Truncate(time.Second)
	exhausted := &gatewayprotocol.OllamaCloudUsageSnapshot{
		Status: gatewayprotocol.OllamaCloudUsageStatusOK, FetchedAt: &fetched,
		Data: &gatewayprotocol.OllamaCloudUsageData{
			FiveHour: &gatewayprotocol.OllamaCloudUsageWindow{UsedPercent: 100, ResetAt: &reset},
			SevenDay: &gatewayprotocol.OllamaCloudUsageWindow{UsedPercent: 40},
		},
	}
	enabled := &config.Config{}
	enabled.Gateway.OllamaCloudUsage429Cooldown = true

	t.Run("disabled keeps existing handling", func(t *testing.T) {
		repo := &ollama429RepoStub{account: newOllama429Account(exhausted)}
		svc := NewRateLimitService(repo, nil, &config.Config{}, nil, nil)
		require.False(t, svc.handleOllamaCloudUsage429(context.Background(), repo.account, http.Header{}))
		require.Zero(t, repo.RateLimitedCalls)
	})

	t.Run("exhausted window cools until its reset", func(t *testing.T) {
		repo := &ollama429RepoStub{account: newOllama429Account(exhausted)}
		svc := NewRateLimitService(repo, nil, enabled, nil, nil)
		// The scheduler copy may lack the usage snapshot; the row is authoritative.
		require.True(t, svc.handleOllamaCloudUsage429(context.Background(), newOllama429Account(nil), http.Header{}))
		require.Equal(t, 1, repo.RateLimitedCalls)
		require.True(t, repo.LastRateLimitedResetAt.Equal(reset))
	})

	t.Run("existing later reset is not shortened", func(t *testing.T) {
		account := newOllama429Account(exhausted)
		later := reset.Add(time.Hour)
		account.RateLimitResetAt = &later
		repo := &ollama429RepoStub{account: account}
		svc := NewRateLimitService(repo, nil, enabled, nil, nil)
		require.True(t, svc.handleOllamaCloudUsage429(context.Background(), account, http.Header{}))
		require.True(t, repo.LastRateLimitedResetAt.Equal(later))
	})

	for name, snapshot := range map[string]*gatewayprotocol.OllamaCloudUsageSnapshot{
		"missing snapshot": nil,
		"not exhausted": {Status: gatewayprotocol.OllamaCloudUsageStatusOK, FetchedAt: &fetched, Data: &gatewayprotocol.OllamaCloudUsageData{
			FiveHour: &gatewayprotocol.OllamaCloudUsageWindow{UsedPercent: 99, ResetAt: &reset},
		}},
		"stale snapshot": func() *gatewayprotocol.OllamaCloudUsageSnapshot {
			old := now.Add(-2 * time.Hour)
			return &gatewayprotocol.OllamaCloudUsageSnapshot{Status: gatewayprotocol.OllamaCloudUsageStatusOK, FetchedAt: &old, Data: exhausted.Data}
		}(),
		"exhausted without reset": {Status: gatewayprotocol.OllamaCloudUsageStatusOK, FetchedAt: &fetched, Data: &gatewayprotocol.OllamaCloudUsageData{
			FiveHour: &gatewayprotocol.OllamaCloudUsageWindow{UsedPercent: 100},
		}},
	} {
		t.Run(name+" falls through", func(t *testing.T) {
			repo := &ollama429RepoStub{account: newOllama429Account(snapshot)}
			svc := NewRateLimitService(repo, nil, enabled, nil, nil)
			require.False(t, svc.handleOllamaCloudUsage429(context.Background(), repo.account, http.Header{}))
			require.Zero(t, repo.RateLimitedCalls)
		})
	}

	t.Run("non ollama account is ignored", func(t *testing.T) {
		account := newOllama429Account(exhausted)
		account.Credentials["base_url"] = "https://api.moonshot.cn"
		repo := &ollama429RepoStub{account: account}
		svc := NewRateLimitService(repo, nil, enabled, nil, nil)
		require.False(t, svc.handleOllamaCloudUsage429(context.Background(), account, http.Header{}))
	})
}
