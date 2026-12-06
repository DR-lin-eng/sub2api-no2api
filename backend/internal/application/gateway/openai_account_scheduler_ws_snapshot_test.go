//go:build unit

package gateway

import (
	"context"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"

	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	"github.com/stretchr/testify/require"
)

func TestOpenAIGatewayService_SelectAccountWithScheduler_UsesWSPassthroughSnapshotFlags(t *testing.T) {
	ctx := context.Background()
	groupID := int64(10105)
	account := &domain.Account{
		ID:          35001,
		Platform:    domain.PlatformOpenAI,
		Type:        domain.AccountTypeOAuth,
		Status:      domain.StatusActive,
		Schedulable: true,
		Concurrency: 10,
		GroupIDs:    []int64{groupID},
		Extra: map[string]any{
			"openai_oauth_responses_websockets_v2_mode": domain.OpenAIWSIngressModePassthrough,
		},
	}

	snapshotCache := &openAISnapshotCacheStub{
		snapshotAccounts: []*domain.Account{account},
		accountsByID:     map[int64]*domain.Account{account.ID: account},
	}
	cfg := &config.Config{}
	cfg.Gateway.OpenAIWS.Enabled = true
	cfg.Gateway.OpenAIWS.OAuthEnabled = true
	cfg.Gateway.OpenAIWS.APIKeyEnabled = true
	cfg.Gateway.OpenAIWS.ResponsesWebsocketsV2 = true
	cfg.Gateway.OpenAIWS.ModeRouterV2Enabled = true
	cfg.Gateway.OpenAIWS.IngressModeDefault = domain.OpenAIWSIngressModeCtxPool

	svc := &OpenAIGatewayService{
		accountRepo:        schedulerTestOpenAIAccountRepo{accounts: []domain.Account{*account}},
		cache:              &schedulerTestGatewayCache{},
		cfg:                cfg,
		rateLimitService:   nilcontract.Normalize[GatewayRateLimitPolicy](newOpenAIAdvancedSchedulerRateLimitService("true")),
		schedulerSnapshot:  nilcontract.Normalize[GatewaySchedulerSnapshotReader](scheduler.NewSchedulerSnapshotService(snapshotCache, nil, nil, nil, nil)),
		concurrencyService: nilcontract.Normalize[GatewayConcurrency](scheduler.NewConcurrencyService(schedulerTestConcurrencyCache{})),
	}

	selection, decision, err := svc.SelectAccountWithScheduler(
		ctx,
		&groupID,
		"",
		"session_hash_ws_passthrough",
		"gpt-5.1",
		nil,
		domain.OpenAIUpstreamTransportResponsesWebsocketV2,
		false,
	)
	require.NoError(t, err)
	require.NotNil(t, selection)
	require.NotNil(t, selection.Account)
	require.Equal(t, account.ID, selection.Account.ID)
	require.Equal(t, appsettings.OpenAIAccountScheduleLayerLoadBalance, decision.Layer)
}
