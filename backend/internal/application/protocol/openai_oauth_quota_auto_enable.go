package protocol

import (
	"context"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

const OpenAIOAuthQuotaAutoEnableBatchSize = 500

type OpenAIOAuthQuotaAutoEnableRepository interface {
	AutoEnableOpenAIOAuthAccountIfMarked(ctx context.Context, accountID int64) (bool, error)
	AutoEnableOpenAIOAuthAccountsAfterQuotaReset(ctx context.Context, now time.Time, limit int) ([]int64, error)
}

func IsOpenAIOAuthFailureCircuitAutoDisabled(account *domain.Account) bool {
	if account == nil || account.Platform != domain.PlatformOpenAI || account.Type != domain.AccountTypeOAuth ||
		account.Status != domain.StatusActive || account.Schedulable || account.Extra == nil {
		return false
	}
	if account.AutoPauseOnExpired && account.ExpiresAt != nil && !time.Now().Before(*account.ExpiresAt) {
		return false
	}
	source, _ := account.Extra[AccountAutoEnableSourceExtraKey].(string)
	return source == AccountAutoEnableSourceOpenAIOAuthFailure
}
