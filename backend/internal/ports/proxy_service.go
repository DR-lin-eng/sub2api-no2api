package ports

import (
	"context"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/pagination"
)

type ProxyRepository interface {
	Create(ctx context.Context, proxy *domain.Proxy) error
	GetByID(ctx context.Context, id int64) (*domain.Proxy, error)
	ListByIDs(ctx context.Context, ids []int64) ([]domain.Proxy, error)
	Update(ctx context.Context, proxy *domain.Proxy) error
	Delete(ctx context.Context, id int64) error

	List(ctx context.Context, params pagination.PaginationParams) ([]domain.Proxy, *pagination.PaginationResult, error)
	ListWithFilters(ctx context.Context, params pagination.PaginationParams, protocol, status, search string) ([]domain.Proxy, *pagination.PaginationResult, error)
	ListWithFiltersAndAccountCount(ctx context.Context, params pagination.PaginationParams, protocol, status, search string) ([]domain.ProxyWithAccountCount, *pagination.PaginationResult, error)
	ListActive(ctx context.Context) ([]domain.Proxy, error)
	ListActiveWithAccountCount(ctx context.Context) ([]domain.ProxyWithAccountCount, error)

	ExistsByHostPortAuth(ctx context.Context, host string, port int, username, password string) (bool, error)
	CountAccountsByProxyID(ctx context.Context, proxyID int64) (int64, error)
	ListAccountSummariesByProxyID(ctx context.Context, proxyID int64) ([]domain.ProxyAccountSummary, error)

	SweepExpiredProxies(ctx context.Context, now time.Time) (changed int64, err error)
	ListAllForFallback(ctx context.Context) ([]domain.Proxy, error)
	CountExpired(ctx context.Context) (int64, error)
	CountExpiringSoon(ctx context.Context, now time.Time) (int64, error)
}
