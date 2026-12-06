//go:build unit

package gateway

import (
	"context"
	"testing"
	"time"

	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"

	gocache "github.com/patrickmn/go-cache"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestRetiredOpenAISubscriptionModelScopesUpstreamAccount(t *testing.T) {
	oauth := &domain.Account{Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth}
	setup := &domain.Account{Platform: domain.PlatformOpenAI, Type: domain.AccountTypeSetupToken}
	apiKey := &domain.Account{Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey}

	require.True(t, domain.IsRetiredOpenAISubscriptionModel(oauth, "gpt5.5"))
	require.True(t, domain.IsRetiredOpenAISubscriptionModel(setup, "gpt-5.5-pro"))
	require.False(t, domain.IsRetiredOpenAISubscriptionModel(apiKey, "gpt-5.5"))
	require.False(t, domain.IsRetiredOpenAISubscriptionModel(oauth, "gpt-5.6"))
}

func TestRetiredOpenAIModelFilteringKeepsMixedAPIKeySupport(t *testing.T) {
	oauth := domain.Account{Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth}
	apiKey := domain.Account{Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey}
	models := filterRetiredOpenAIModelIDs([]domain.Account{oauth, apiKey}, []string{"gpt-5.5", "gpt-5.6"})
	require.Equal(t, []string{"gpt-5.5", "gpt-5.6"}, models)

	onlyOAuth := filterRetiredOpenAIModelIDs([]domain.Account{oauth}, []string{"gpt-5.5", "gpt-5.6"})
	require.Equal(t, []string{"gpt-5.6"}, onlyOAuth)
}

func TestAccountModelSupportRejectsRetiredSubscriptionTarget(t *testing.T) {
	account := &domain.Account{Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth}
	require.False(t, account.IsModelSupportedForRequest("gpt-5.5", "gpt-5.5"))
	require.True(t, account.IsModelSupportedForRequest("gpt-5.6", "gpt-5.6"))
}

func TestRetirementMappingKeepsReplacementAndBlocksRetiredAlias(t *testing.T) {
	account := &domain.Account{Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, Credentials: map[string]any{
		"model_mapping":         map[string]any{"gpt-5.5": "gpt-6.1-sol", "legacy": "gpt-5.5", "gpt-6.1-sol": "gpt-6.1-sol"},
		"compact_model_mapping": map[string]any{"gpt-6.1-sol": "gpt-5.5"},
	}}
	require.True(t, account.IsModelSupported("gpt-5.5"))
	require.False(t, account.IsModelSupported("legacy"))
	require.False(t, domain.SupportsOpenAIRequestModel(account, "gpt-6.1-sol", "", true))
	body := []byte(`{"revision":"keep","models":[{"slug":"gpt-5.5","future":true},{"slug":"gpt-6.1-sol","future":true}]}`)
	manifest := &CodexModelsManifest{Body: body, ETag: `"raw"`}
	projected, err := ProjectCodexModelsManifestForAccount(manifest, account, &domain.Group{}, "")
	require.NoError(t, err)
	require.Equal(t, body, manifest.Body)
	require.Equal(t, "keep", gjson.GetBytes(projected.Body, "revision").String())
	require.NotContains(t, string(projected.Body), `"slug":"legacy"`)
	require.Contains(t, string(projected.Body), `"slug":"gpt-5.5"`)
	require.NotEqual(t, manifest.ETag, projected.ETag)
}

func TestRetirementRoutingSkipsSubscriptionInBothSchedulers(t *testing.T) {
	for _, advanced := range []bool{false, true} {
		t.Run(schedulerModeName(advanced), func(t *testing.T) {
			appscheduler.ResetOpenAIAdvancedSchedulerSettingCacheForTest()
			groupID := int64(990901)
			oauth := domain.Account{ID: 9901, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, Status: domain.StatusActive, Schedulable: true, Concurrency: 1, Priority: 0}
			apiKey := domain.Account{ID: 9902, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey, Status: domain.StatusActive, Schedulable: true, Concurrency: 1, Priority: 10}
			svc := newUnknownModelRoutingService([]domain.Account{oauth, apiKey}, advanced)
			selection, _, err := svc.SelectAccountWithScheduler(context.Background(), &groupID, "", "", "gpt-5.5", nil, domain.OpenAIUpstreamTransportAny, false)
			require.NoError(t, err)
			require.NotNil(t, selection)
			require.Equal(t, apiKey.ID, selection.Account.ID)
		})
	}
}

func TestRetirementEmptyModelCatalogStaysAuthoritativeInCache(t *testing.T) {
	groupID := int64(990902)
	repo := &modelsListAccountRepoStub{byGroup: map[int64][]domain.Account{groupID: {{ID: 9903, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, Credentials: map[string]any{"model_mapping": map[string]any{"legacy": "gpt-5.5"}}}}}}
	svc := &GatewayService{accountRepo: repo, modelsListCache: gocache.New(time.Minute, time.Minute), modelsListCacheTTL: time.Minute}
	for i := 0; i < 2; i++ {
		models := svc.GetAvailableModels(context.Background(), &groupID, domain.PlatformOpenAI)
		require.NotNil(t, models, "empty retirement result must not resurrect platform defaults")
		require.Empty(t, models)
	}
}

func TestRetirementPassthroughManifestPreservesNonRetiredBytes(t *testing.T) {
	account := &domain.Account{Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, Extra: map[string]any{"openai_passthrough": true}}
	body := []byte("{\n \"models\":[{\"slug\":\"gpt-6.1-sol\",\"future\":\"keep\"}]\n}")
	manifest := &CodexModelsManifest{Body: body, ETag: `"raw"`}
	projected, err := ProjectCodexModelsManifestForAccount(manifest, account, &domain.Group{}, "")
	require.NoError(t, err)
	require.Equal(t, body, projected.Body)
	require.Equal(t, manifest.ETag, projected.ETag)
}
