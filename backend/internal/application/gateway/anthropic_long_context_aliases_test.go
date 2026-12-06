package gateway

import (
	"context"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/modelcatalog"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"

	gocache "github.com/patrickmn/go-cache"
	"github.com/stretchr/testify/require"
)

func TestGetAvailableModelsAnthropicLongContextAliases(t *testing.T) {
	groupID := int64(93)
	snapshot := map[string]any{
		"version": modelcatalog.Version,
		"models": map[string]any{
			"upstream-long":  map[string]any{"context_window": 1_000_000},
			"upstream-short": map[string]any{"context_window": 200_000},
			"hidden":         map[string]any{"context_window": 1_000_000},
		},
	}
	accounts := []domain.Account{{
		ID: 931, Platform: domain.PlatformAnthropic, Type: domain.AccountTypeAPIKey,
		Credentials: map[string]any{"model_mapping": map[string]any{
			"public":      "upstream-long",
			"short":       "upstream-short",
			"already[1m]": "upstream-long",
			"wild-*":      "upstream-long",
		}},
		Extra: map[string]any{modelcatalog.ExtraKey: snapshot},
	}}
	newService := func(enabled bool) *GatewayService {
		cfg := &config.Config{}
		cfg.Gateway.AnthropicLongContextModelAliases = enabled
		return &GatewayService{
			accountRepo:        &modelsListAccountRepoStub{byGroup: map[int64][]domain.Account{groupID: accounts}},
			cfg:                cfg,
			modelsListCache:    gocache.New(time.Minute, time.Minute),
			modelsListCacheTTL: time.Minute,
		}
	}

	disabled := newService(false).GetAvailableModels(context.Background(), &groupID, domain.PlatformAnthropic)
	require.Equal(t, []string{"already[1m]", "public", "short", "wild-*"}, disabled)

	enabled := newService(true).GetAvailableModels(context.Background(), &groupID, domain.PlatformAnthropic)
	require.Equal(t, []string{"already[1m]", "public", "public[1m]", "short", "wild-*"}, enabled)
}

func TestAddAnthropicLongContextAliasesIgnoresOtherPlatformsAndMissingSnapshots(t *testing.T) {
	set := map[string]struct{}{"public": {}}
	addAnthropicLongContextAliases(set, &domain.Account{Platform: domain.PlatformOpenAI, Credentials: map[string]any{
		"model_mapping": map[string]any{"public": "public"},
	}, Extra: map[string]any{modelcatalog.ExtraKey: map[string]any{
		"version": modelcatalog.Version,
		"models":  map[string]any{"public": map[string]any{"context_window": 1_000_000}},
	}}})
	addAnthropicLongContextAliases(set, &domain.Account{Platform: domain.PlatformAnthropic, Credentials: map[string]any{
		"model_mapping": map[string]any{"public": "public"},
	}})
	require.Len(t, set, 1)
}
