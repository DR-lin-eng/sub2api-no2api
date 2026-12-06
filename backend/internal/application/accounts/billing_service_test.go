//go:build unit

package accounts

import (
	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
)

func newTestBillingService() *appbilling.BillingService {
	return appbilling.NewBillingService(&config.Config{}, nil)
}
