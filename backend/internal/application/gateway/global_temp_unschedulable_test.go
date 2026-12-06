//go:build unit

package gateway

import (
	"context"
	"testing"
	"time"

	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	grokupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/grok"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestGlobalTempUnschedulableDisabledClearsOnlyTaggedRuntimeBlock(t *testing.T) {
	repo := testutil.NewSettingRepositoryStub()
	repo.Data[domain.SettingKeyGlobalTempUnschedulableEnabled] = "false"
	settingSvc := appsettings.NewSettingService(repo, &config.Config{})
	require.NoError(t, settingSvc.LoadGlobalTempUnschedulableSetting(context.Background()))

	svc := &OpenAIGatewayService{settingService: nilcontract.Normalize[GatewaySettingsReader](settingSvc)}
	tempAccount := &domain.Account{ID: 501, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth}
	svc.BlockAccountScheduling(tempAccount, time.Now().Add(time.Minute), "transport_error")
	require.False(t, svc.IsOpenAIAccountRuntimeBlocked(tempAccount))

	rateLimitedAccount := &domain.Account{ID: 502, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth}
	svc.BlockAccountScheduling(rateLimitedAccount, time.Now().Add(time.Minute), "429")
	require.True(t, svc.IsOpenAIAccountRuntimeBlocked(rateLimitedAccount))
}

func TestGlobalTempUnschedulableDisabledSkipsGrokCredentialTransientMutation(t *testing.T) {
	settingRepo := testutil.NewSettingRepositoryStub()
	settingRepo.Data[domain.SettingKeyGlobalTempUnschedulableEnabled] = "false"
	settingSvc := appsettings.NewSettingService(settingRepo, &config.Config{})
	require.NoError(t, settingSvc.LoadGlobalTempUnschedulableSetting(context.Background()))

	account := testutil.ExpiredGrokOAuthAccountForCredentialTest(503)
	repo := &testutil.TokenRefreshAccountRepo{}
	repo.AccountsByID = map[int64]*domain.Account{account.ID: account}
	svc := &OpenAIGatewayService{accountRepo: repo, settingService: nilcontract.Normalize[GatewaySettingsReader](settingSvc)}

	token, err := svc.applyGrokCredentialAccountFailure(context.Background(), account, grokupstream.GrokCredentialFailureClass{
		Scope:     domain.GatewayFailureScopeAccount,
		Reason:    domain.GrokCredentialReasonRefreshTransient,
		Action:    domain.NextAccountRetry,
		Transient: true,
	})

	require.NoError(t, err)
	require.Empty(t, token)
	require.Zero(t, repo.SetTempUnschedCalls)
	require.False(t, svc.IsOpenAIAccountRuntimeBlocked(account))
}
