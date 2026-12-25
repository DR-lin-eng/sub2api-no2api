package gateway

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/modelcatalog"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/gin-gonic/gin"
	gocache "github.com/patrickmn/go-cache"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

type sharedCatalogRepo struct {
	modelsListAccountRepoStub
	platformCalls int
}

func (r *sharedCatalogRepo) ListSchedulableByPlatform(ctx context.Context, platform string) ([]domain.Account, error) {
	r.platformCalls++
	return r.all, nil
}

func TestSharedSimpleCatalogKeepsCompositeGroupScope(t *testing.T) {
	groupID := int64(5)
	account := func(id int64, model string) domain.Account {
		return domain.Account{ID: id, Platform: domain.PlatformOpenCodeGo, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{"model_mapping": map[string]any{model: model}}}
	}
	repo := &sharedCatalogRepo{modelsListAccountRepoStub: modelsListAccountRepoStub{all: []domain.Account{account(1, "global")}, byGroup: map[int64][]domain.Account{5: {account(2, "local")}}}}
	service := &GatewayService{cfg: &config.Config{RunMode: config.RunModeSimple}, accountRepo: repo, modelsListCache: gocache.New(time.Minute, time.Minute), modelsListCacheTTL: time.Minute}
	require.Equal(t, []string{"global"}, service.GetAvailableModels(t.Context(), &groupID, domain.PlatformOpenCodeGo))
	require.Equal(t, []string{"global"}, service.GetAvailableModels(t.Context(), &groupID, domain.PlatformOpenCodeGo))
	require.Equal(t, 1, repo.platformCalls)
	catalog, err := service.GroupModelCatalog(t.Context(), &groupID)
	require.NoError(t, err)
	require.Equal(t, []string{"local"}, catalog[domain.PlatformOpenCodeGo])
	service.cfg.SimpleMode.GroupIsolation = true
	require.Equal(t, []string{"local"}, service.GetAvailableModels(t.Context(), &groupID, domain.PlatformOpenCodeGo))
}

func TestLocalCodexTiersKeepSharedPriority(t *testing.T) {
	makeAccount := func(id int64, tiers string) domain.Account {
		return domain.Account{ID: id, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{"model_mapping": map[string]any{"alias": "target"}}, Extra: map[string]any{"model_metadata_overrides": map[string]modelcatalog.Descriptor{"target": {"service_tiers": json.RawMessage(tiers)}}}}
	}
	accounts := []domain.Account{makeAccount(1, `[{"id":"priority","name":"Fast"},{"id":"ultrafast","name":"Ultra"}]`), makeAccount(2, `[{"id":"priority","name":"Priority"}]`)}
	body, err := buildLocalCodexModelsManifestBody([]string{"alias"}, accounts)
	require.NoError(t, err)
	require.JSONEq(t, `[{"id":"priority","name":"Fast"}]`, gjson.GetBytes(body, "models.0.service_tiers").Raw)
}

func TestNoImageOutputDoesNotConsumeImageCharge(t *testing.T) {
	service := &OpenAIGatewayService{}
	resolved := &domain.ResolvedPricing{Mode: domain.BillingModeImage, DefaultPerRequestPrice: 3}
	for _, turns := range [][]domain.OpenAITurnUsage{nil, {{}}} {
		cost, _, err := service.calculateResultTokenCost(t.Context(), &domain.OpenAIForwardResult{TurnUsages: turns}, &domain.APIKey{Group: &domain.Group{ID: 1}}, "alias", 1, nil, domain.UsageTokens{InputTokens: 1000, OutputTokens: 100}, "", "", true, false, resolved)
		require.NoError(t, err)
		require.Zero(t, cost.TotalCost)
		require.Zero(t, cost.ActualCost)
		require.Equal(t, string(domain.BillingModeImage), cost.BillingMode)
	}
}

func TestCountTokensRequestErrorKeepsStructuredDetails(t *testing.T) {
	service := &GatewayService{}
	response := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(response)
	body := []byte(`{"type":"error","error":{"type":"invalid_request_error","message":"tools.0.custom.strict: Input should be a valid boolean"},"request_id":"req_1"}`)
	service.countTokensUpstreamError(c, &domain.Account{Platform: domain.PlatformAnthropic, Type: domain.AccountTypeAPIKey}, 400, body, false, "Upstream request failed")
	require.Equal(t, 400, response.Code)
	require.JSONEq(t, string(body), response.Body.String())
}
