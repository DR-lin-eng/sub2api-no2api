package admin

import (
	"context"
	"testing"

	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/stretchr/testify/require"
)

func TestSeedanceAccountCreateEditAndBulk(t *testing.T) {
	const base = "https://ark.cn-beijing.volces.com/api/v3"
	ctx := context.Background()
	repo := &upstreamBillingProbeAccountRepo{}
	svc := &adminServiceImpl{accountRepo: repo}
	acc, err := svc.CreateAccount(ctx, &CreateAccountInput{
		Name: "Seedance", Platform: domain.PlatformMultimodal, Type: domain.AccountTypeAPIKey, SkipDefaultGroupBind: true,
		Credentials: map[string]any{"media_protocol": "ark", "base_url": base, "api_key": "fixture"},
	})
	require.NoError(t, err)
	require.True(t, acc.IsArkMediaAccount())
	updated, err := svc.UpdateAccount(ctx, acc.ID, &UpdateAccountInput{Credentials: map[string]any{
		"base_url": base, "model_mapping": map[string]any{"seedance": "ep-video"},
	}})
	require.NoError(t, err)
	require.Equal(t, "fixture", updated.GetCredential("api_key"))
	require.True(t, updated.IsArkMediaAccount())
	require.Equal(t, "ep-video", updated.GetMappedModel("seedance"))
	require.Empty(t, updated.SeedanceModelDefaults())

	_, err = svc.BulkUpdateAccounts(ctx, &gatewaycore.BulkUpdateAccountsInput{
		AccountIDs: []int64{acc.ID}, Credentials: map[string]any{"base_url": "https://ark.cn-beijing.volces.com/v1"},
	})
	require.Error(t, err)
	require.Empty(t, repo.bulkUpdates)
	updated, err = svc.UpdateAccount(ctx, acc.ID, &UpdateAccountInput{Credentials: map[string]any{
		"base_url": "https://relay.example/v1", "media_protocol": "relay", "api_key": "relay-fixture",
	}})
	require.NoError(t, err)
	require.False(t, updated.IsArkMediaAccount())
	require.Equal(t, "relay-fixture", updated.GetCredential("api_key"))
}

func TestThirdPartyVideoAccountCreateEditAndBulk(t *testing.T) {
	repo := &upstreamBillingProbeAccountRepo{}
	svc := &adminServiceImpl{accountRepo: repo}
	const base = "https://video.example/v1"
	acc, err := svc.CreateAccount(t.Context(), &CreateAccountInput{
		Name: "Video", Platform: domain.PlatformMultimodal, Type: domain.AccountTypeAPIKey, SkipDefaultGroupBind: true,
		Credentials: map[string]any{"media_protocol": "third_party_video", "base_url": base, "api_key": "fixture"},
	})
	require.NoError(t, err)
	updated, err := svc.UpdateAccount(t.Context(), acc.ID, &UpdateAccountInput{Credentials: map[string]any{"base_url": base}})
	require.NoError(t, err)
	require.True(t, updated.IsThirdPartyVideoProvider())
	require.False(t, updated.IsArkMediaAccount())
	require.Equal(t, "fixture", updated.GetCredential("api_key"))
	_, err = svc.BulkUpdateAccounts(t.Context(), &gatewaycore.BulkUpdateAccountsInput{AccountIDs: []int64{acc.ID}, Credentials: map[string]any{"base_url": "https://user:pwd@video.example"}})
	require.Error(t, err)
	require.Empty(t, repo.bulkUpdates)
}

func TestSeedanceAccountRejectsInvalidSettings(t *testing.T) {
	for _, credentials := range []map[string]any{
		{"media_protocol": "unknown"},
		{"media_protocol": true},
		{"media_protocol": "ark", "base_url": "https://ark.cn-beijing.volces.com/api/v3"},
		{"media_protocol": "ark", "api_key": "fixture"},
		{"media_protocol": "ark", "api_key": "fixture", "base_url": "https://ark.cn-beijing.volces.com/api/v3/contents/generations/tasks"},
	} {
		_, err := BuildAccountForCreate(&CreateAccountInput{Platform: domain.PlatformMultimodal, Type: domain.AccountTypeAPIKey, Credentials: credentials}, nil)
		require.Error(t, err)
	}
	_, err := BuildAccountForCreate(&CreateAccountInput{Platform: domain.PlatformMultimodal, Type: domain.AccountTypeOAuth, Credentials: map[string]any{
		"media_protocol": "ark", "api_key": "fixture", "base_url": "https://ark.cn-beijing.volces.com/api/v3",
	}}, nil)
	require.Error(t, err)
}
