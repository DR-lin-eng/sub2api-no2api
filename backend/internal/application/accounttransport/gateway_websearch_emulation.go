package accounttransport

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

func ResolveAccountProxyURL(account *domain.Account) string {
	if account.ProxyID != nil && account.Proxy != nil {
		return account.Proxy.URL()
	}
	return ""
}
