package scheduler

import (
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

const KimiConcurrentRequestLimitMessage = "You've reached your concurrent request limit. Please wait for your ongoing requests to finish and try again."

func isKimiConcurrencyLimit403(account *domain.Account, message string) bool {
	return account != nil && account.Platform == domain.PlatformKimi &&
		strings.TrimSpace(message) == KimiConcurrentRequestLimitMessage
}
