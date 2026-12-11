package admin

import (
	"context"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestNormalizeOpenAIAutoResetCreditExtra(t *testing.T) {
	t.Run("历史账号默认关闭", func(t *testing.T) {
		account := &domain.Account{Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth}
		config := domain.ResolveOpenAIAutoResetCreditConfig(account)
		require.False(t, config.Enabled)
		require.Equal(t, 1.0, config.Threshold5h)
		require.Equal(t, 1.0, config.Threshold7d)
		require.False(t, config.Disabled5h)
		require.False(t, config.Disabled7d)
	})

	t.Run("开启时补齐两个百分百阈值并剥离运行态", func(t *testing.T) {
		extra, err := NormalizeOpenAIAutoResetCreditExtra(domain.PlatformOpenAI, domain.AccountTypeOAuth, false, map[string]any{
			domain.OpenAIAutoResetCreditEnabledExtraKey: true,
			domain.OpenAIAutoResetCreditStateExtraKey:   map[string]any{"status": "success"},
		})
		require.NoError(t, err)
		require.Equal(t, 1.0, extra[domain.OpenAIAutoResetCredit5hThresholdExtraKey])
		require.Equal(t, 1.0, extra[domain.OpenAIAutoResetCredit7dThresholdExtraKey])
		require.NotContains(t, extra, domain.OpenAIAutoResetCreditStateExtraKey)
	})

	t.Run("只选择7d触发条件", func(t *testing.T) {
		extra, err := NormalizeOpenAIAutoResetCreditExtra(domain.PlatformOpenAI, domain.AccountTypeOAuth, false, map[string]any{
			domain.OpenAIAutoResetCreditEnabledExtraKey:     true,
			domain.OpenAIAutoResetCredit5hDisabledExtraKey:  true,
			domain.OpenAIAutoResetCredit7dDisabledExtraKey:  false,
			domain.OpenAIAutoResetCredit7dThresholdExtraKey: 1.0,
		})
		require.NoError(t, err)
		config := domain.ResolveOpenAIAutoResetCreditConfig(&domain.Account{Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, Extra: extra})
		require.True(t, config.Disabled5h)
		require.False(t, config.Disabled7d)
	})

	t.Run("开启时必须选择至少一个条件", func(t *testing.T) {
		_, err := NormalizeOpenAIAutoResetCreditExtra(domain.PlatformOpenAI, domain.AccountTypeOAuth, false, map[string]any{
			domain.OpenAIAutoResetCreditEnabledExtraKey:    true,
			domain.OpenAIAutoResetCredit5hDisabledExtraKey: true,
			domain.OpenAIAutoResetCredit7dDisabledExtraKey: true,
		})
		require.Error(t, err)
	})

	t.Run("阈值和账号类型严格校验", func(t *testing.T) {
		_, err := NormalizeOpenAIAutoResetCreditExtra(domain.PlatformOpenAI, domain.AccountTypeOAuth, false, map[string]any{
			domain.OpenAIAutoResetCreditEnabledExtraKey:     true,
			domain.OpenAIAutoResetCredit5hThresholdExtraKey: 0.0009,
		})
		require.Error(t, err)

		_, err = NormalizeOpenAIAutoResetCreditExtra(domain.PlatformOpenAI, domain.AccountTypeOAuth, true, map[string]any{
			domain.OpenAIAutoResetCreditEnabledExtraKey: true,
		})
		require.Error(t, err)

		_, err = NormalizeOpenAIAutoResetCreditExtra(domain.PlatformOpenAI, domain.AccountTypeOAuth, false, map[string]any{
			domain.OpenAIAutoResetCredit5hDisabledExtraKey: "true",
		})
		require.Error(t, err)

		_, err = NormalizeOpenAIAutoResetCreditExtra(domain.PlatformOpenAI, domain.AccountTypeAPIKey, false, map[string]any{
			domain.OpenAIAutoResetCredit5hDisabledExtraKey: true,
		})
		require.Error(t, err)

		disabledBoth, err := NormalizeOpenAIAutoResetCreditExtra(domain.PlatformOpenAI, domain.AccountTypeOAuth, false, map[string]any{
			domain.OpenAIAutoResetCreditEnabledExtraKey:    false,
			domain.OpenAIAutoResetCredit5hDisabledExtraKey: true,
			domain.OpenAIAutoResetCredit7dDisabledExtraKey: true,
		})
		require.NoError(t, err)
		require.Empty(t, stripOpenAIAutoResetCreditManagedExtra(disabledBoth, true))
	})
}

func TestAutoResetPartialPatchCannotDisableFinalCondition(t *testing.T) {
	a := &domain.Account{Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, Extra: map[string]any{domain.OpenAIAutoResetCreditEnabledExtraKey: true, domain.OpenAIAutoResetCredit5hDisabledExtraKey: true}}
	require.Error(t, validateOpenAIAutoResetCreditPatch(a, map[string]any{domain.OpenAIAutoResetCredit7dDisabledExtraKey: true}))
	require.NoError(t, validateOpenAIAutoResetCreditPatch(a, map[string]any{domain.OpenAIAutoResetCreditEnabledExtraKey: false, domain.OpenAIAutoResetCredit7dDisabledExtraKey: true}))
	a.Type = domain.AccountTypeAPIKey
	require.Error(t, validateOpenAIAutoResetCreditPatch(a, map[string]any{domain.OpenAIAutoResetCreditEnabledExtraKey: true}))
}

func TestUpdateAccountExtraAutoResetAcceptsLegacyNullExtra(t *testing.T) {
	repo := &autoResetNullExtraRepo{account: &domain.Account{ID: 1, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth}}
	svc := &adminServiceImpl{accountRepo: repo}
	require.NotPanics(t, func() {
		require.NoError(t, svc.UpdateAccountExtra(context.Background(), 1, map[string]any{domain.OpenAIAutoResetCreditEnabledExtraKey: true}))
	})
	require.Equal(t, 1, repo.updateExtraCalls)
	require.Nil(t, repo.account.Extra, "validation must not mutate the loaded snapshot")
}

type autoResetNullExtraRepo struct {
	ports.AccountRepository
	account          *domain.Account
	updateExtraCalls int
}

func (r *autoResetNullExtraRepo) GetByID(context.Context, int64) (*domain.Account, error) {
	return r.account, nil
}
func (r *autoResetNullExtraRepo) UpdateExtra(context.Context, int64, map[string]any) error {
	r.updateExtraCalls++
	return nil
}
