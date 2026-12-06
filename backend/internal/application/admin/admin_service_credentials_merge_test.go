//go:build unit

package admin

import (
	"context"
	"testing"

	openaiupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/openai"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

type updateAccountCredsRepoStub struct {
	testutil.MockAccountRepoForGemini
	account     *domain.Account
	updateCalls int
}

func (r *updateAccountCredsRepoStub) GetByID(ctx context.Context, id int64) (*domain.Account, error) {
	return r.account, nil
}

func (r *updateAccountCredsRepoStub) Update(ctx context.Context, account *domain.Account) error {
	r.updateCalls++
	r.account = account
	return nil
}

func TestUpdateAccount_PreservesSensitiveCredsWhenIncomingOmits(t *testing.T) {
	accountID := int64(202)
	repo := &updateAccountCredsRepoStub{
		account: &domain.Account{
			ID:       accountID,
			Platform: domain.PlatformAnthropic,
			Type:     domain.AccountTypeOAuth,
			Status:   domain.StatusActive,
			Credentials: map[string]any{
				"refresh_token": "rt-existing",
				"access_token":  "at-existing",
				"id_token":      "id-existing",
				"base_url":      "https://old.example.com",
			},
		},
	}
	svc := &adminServiceImpl{accountRepo: repo}

	// 模拟前端编辑：仅修改 base_url，没有传 token（脱敏后前端 spread 拿不到敏感键）
	updated, err := svc.UpdateAccount(context.Background(), accountID, &UpdateAccountInput{
		Credentials: map[string]any{
			"base_url": "https://new.example.com",
		},
	})

	require.NoError(t, err)
	require.NotNil(t, updated)
	require.Equal(t, 1, repo.updateCalls)

	// 敏感键应保留
	require.Equal(t, "rt-existing", repo.account.Credentials["refresh_token"])
	require.Equal(t, "at-existing", repo.account.Credentials["access_token"])
	require.Equal(t, "id-existing", repo.account.Credentials["id_token"])
	// 非敏感键被替换
	require.Equal(t, "https://new.example.com", repo.account.Credentials["base_url"])
}

func TestUpdateAccount_ExplicitNewTokenOverwrites(t *testing.T) {
	accountID := int64(203)
	repo := &updateAccountCredsRepoStub{
		account: &domain.Account{
			ID:       accountID,
			Platform: domain.PlatformAnthropic,
			Type:     domain.AccountTypeOAuth,
			Status:   domain.StatusActive,
			Credentials: map[string]any{
				"refresh_token": "rt-old",
				"api_key":       "sk-old",
			},
		},
	}
	svc := &adminServiceImpl{accountRepo: repo}

	updated, err := svc.UpdateAccount(context.Background(), accountID, &UpdateAccountInput{
		Credentials: map[string]any{
			"refresh_token": "rt-new",
			// api_key 没传 → 应保留旧值
		},
	})
	require.NoError(t, err)
	require.NotNil(t, updated)

	require.Equal(t, "rt-new", repo.account.Credentials["refresh_token"])
	require.Equal(t, "sk-old", repo.account.Credentials["api_key"])
}

func TestUpdateAccount_EmptyCredentialsSkipsUpdate(t *testing.T) {
	accountID := int64(204)
	repo := &updateAccountCredsRepoStub{
		account: &domain.Account{
			ID:       accountID,
			Platform: domain.PlatformAnthropic,
			Type:     domain.AccountTypeOAuth,
			Status:   domain.StatusActive,
			Credentials: map[string]any{
				"refresh_token": "rt-existing",
			},
		},
	}
	svc := &adminServiceImpl{accountRepo: repo}

	_, err := svc.UpdateAccount(context.Background(), accountID, &UpdateAccountInput{
		Credentials: map[string]any{}, // len == 0 → 闸门跳过
		Name:        "renamed",
	})
	require.NoError(t, err)

	require.Equal(t, "rt-existing", repo.account.Credentials["refresh_token"], "空 credentials 不应触碰已有 token")
	require.Equal(t, "renamed", repo.account.Name)
}

func TestUpdateAccount_PreservesOAuthModelCapabilitySnapshotWhenExtraIsReplaced(t *testing.T) {
	accountID := int64(205)
	repo := &updateAccountCredsRepoStub{
		account: &domain.Account{
			ID:       accountID,
			Platform: domain.PlatformOpenAI,
			Type:     domain.AccountTypeOAuth,
			Status:   domain.StatusActive,
			Extra: map[string]any{
				domain.OAuthSupportedModelsExtraKey:                 []any{"gpt-5.5"},
				openaiupstream.OAuthSupportedModelsSyncedAtExtraKey: "2026-08-24T00:00:00Z",
			},
		},
	}
	svc := &adminServiceImpl{accountRepo: repo}

	updated, err := svc.UpdateAccount(context.Background(), accountID, &UpdateAccountInput{
		Extra: map[string]any{"window_cost_limit": 10.0},
	})
	require.NoError(t, err)
	require.Equal(t, []any{"gpt-5.5"}, updated.Extra[domain.OAuthSupportedModelsExtraKey])
	require.Equal(t, "2026-08-24T00:00:00Z", updated.Extra[openaiupstream.OAuthSupportedModelsSyncedAtExtraKey])
	require.Equal(t, 10.0, updated.Extra["window_cost_limit"])
}
