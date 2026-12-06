package ports

import (
	"context"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// QuotaFetcher 额度获取接口，各平台实现此接口
type QuotaFetcher interface {
	// CanFetch 检查是否可以获取此账户的额度
	CanFetch(account *domain.Account) bool
	// FetchQuota 获取账户额度信息
	FetchQuota(ctx context.Context, account *domain.Account, proxyURL string) (*domain.QuotaResult, error)
}
