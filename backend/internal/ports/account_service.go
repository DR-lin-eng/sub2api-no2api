package ports

import (
	"context"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/pagination"
)

type AccountRepository interface {
	Create(ctx context.Context, account *domain.Account) error
	GetByID(ctx context.Context, id int64) (*domain.Account, error)
	// GetByIDs fetches accounts by IDs in a single query.
	// It should return all accounts found (missing IDs are ignored).
	GetByIDs(ctx context.Context, ids []int64) ([]*domain.Account, error)
	// ExistsByID 检查账号是否存在，仅返回布尔值，用于删除前的轻量级存在性检查
	ExistsByID(ctx context.Context, id int64) (bool, error)
	// GetByCRSAccountID finds an account previously synced from CRS.
	// Returns (nil, nil) if not found.
	GetByCRSAccountID(ctx context.Context, crsAccountID string) (*domain.Account, error)
	// FindByExtraField 根据 extra 字段中的键值对查找账号
	FindByExtraField(ctx context.Context, key string, value any) ([]domain.Account, error)
	// ListCRSAccountIDs returns a map of crs_account_id -> local account ID
	// for all accounts that have been synced from CRS.
	ListCRSAccountIDs(ctx context.Context) (map[string]int64, error)
	Update(ctx context.Context, account *domain.Account) error
	Delete(ctx context.Context, id int64) error

	List(ctx context.Context, params pagination.PaginationParams) ([]domain.Account, *pagination.PaginationResult, error)
	ListWithFilters(ctx context.Context, params pagination.PaginationParams, platform, accountType, status, search string, groupID int64, privacyMode string) ([]domain.Account, *pagination.PaginationResult, error)
	// ListAllWithFilters 返回符合过滤条件的全部账号（不分页），用于账号列表页
	// 计算 OpenAI 调度分数的过滤范围池。
	ListAllWithFilters(ctx context.Context, platform, accountType, status, search string, groupID int64, privacyMode string) ([]domain.Account, error)
	ListByGroup(ctx context.Context, groupID int64) ([]domain.Account, error)
	ListActive(ctx context.Context) ([]domain.Account, error)
	ListByPlatform(ctx context.Context, platform string) ([]domain.Account, error)

	UpdateLastUsed(ctx context.Context, id int64) error
	BatchUpdateLastUsed(ctx context.Context, updates map[int64]time.Time) error
	SetError(ctx context.Context, id int64, errorMsg string) error
	ClearError(ctx context.Context, id int64) error
	SetSchedulable(ctx context.Context, id int64, schedulable bool) error
	AutoPauseExpiredAccounts(ctx context.Context, now time.Time) (int64, error)
	BindGroups(ctx context.Context, accountID int64, groupIDs []int64) error

	ListSchedulable(ctx context.Context) ([]domain.Account, error)
	ListSchedulableByGroupID(ctx context.Context, groupID int64) ([]domain.Account, error)
	ListSchedulableByPlatform(ctx context.Context, platform string) ([]domain.Account, error)
	ListSchedulableByGroupIDAndPlatform(ctx context.Context, groupID int64, platform string) ([]domain.Account, error)
	ListSchedulableByPlatforms(ctx context.Context, platforms []string) ([]domain.Account, error)
	ListSchedulableByGroupIDAndPlatforms(ctx context.Context, groupID int64, platforms []string) ([]domain.Account, error)
	ListSchedulableUngroupedByPlatform(ctx context.Context, platform string) ([]domain.Account, error)
	ListSchedulableUngroupedByPlatforms(ctx context.Context, platforms []string) ([]domain.Account, error)
	// ListModelAvailabilityCandidates returns accounts that are enabled by
	// persistent configuration (active + schedulable) for model-support
	// diagnosis. It deliberately does not filter transient runtime state such
	// as rate-limit, overload, temporary-unschedulable, or expiry windows.
	// When groupID is nil, includeGrouped controls whether the query scans all
	// matching accounts or only accounts without a group binding.
	ListModelAvailabilityCandidates(ctx context.Context, groupID *int64, platforms []string, includeGrouped bool) ([]domain.Account, error)

	SetRateLimited(ctx context.Context, id int64, resetAt time.Time) error
	SetModelRateLimit(ctx context.Context, id int64, scope string, resetAt time.Time, reason ...string) error
	SetOverloaded(ctx context.Context, id int64, until time.Time) error
	SetTempUnschedulable(ctx context.Context, id int64, until time.Time, reason string) error
	ClearTempUnschedulable(ctx context.Context, id int64) error
	ClearRateLimit(ctx context.Context, id int64) error
	ClearAntigravityQuotaScopes(ctx context.Context, id int64) error
	ClearModelRateLimits(ctx context.Context, id int64) error
	UpdateSessionWindow(ctx context.Context, id int64, start, end *time.Time, status string) error
	// UpdateSessionWindowEnd 仅更新 5h 窗口的结束时间，不动 start / status。
	// 用于 active poll 拿到新 ResetsAt 后回写，避免覆盖请求路径上记录的 status。
	UpdateSessionWindowEnd(ctx context.Context, id int64, end time.Time) error
	UpdateExtra(ctx context.Context, id int64, updates map[string]any) error
	BulkUpdate(ctx context.Context, ids []int64, updates domain.AccountBulkUpdate) (int64, error)
	// IncrementQuotaUsed 原子递增 API Key 账号的配额用量（总/日/周）
	IncrementQuotaUsed(ctx context.Context, id int64, amount float64) error
	// ResetQuotaUsed 重置 API Key 账号所有维度的配额用量为 0
	ResetQuotaUsed(ctx context.Context, id int64) error
	// RevertProxyFallback 将账号的 proxy_id 切回 proxy_fallback_origin_id，并清空 origin 字段。
	// 仅当 proxy_fallback_origin_id IS NOT NULL 时更新，否则视为账号不存在（返回 ErrAccountNotFound）。
	RevertProxyFallback(ctx context.Context, accountID int64) error
	// ListShadowsByParent 返回指定父账号的影子账号；当前实现仅查 quota_dimension='spark'（唯一预设）。
	// ⚠️ 新增影子维度时：须更新此函数（或新增维度专用列举），并检查所有调用点（级联删除/一母一影校验/type 守卫），否则会静默漏掉新维度。
	ListShadowsByParent(ctx context.Context, parentID int64) ([]*domain.Account, error)
}

// AdminAccountOAuthQuotaListService is an optional extension of AdminService
// for the paginated account-list OAuth quota filter. Keeping it separate from
// AdminService preserves compatibility with existing service test doubles and
// integrations that do not need this filter.
type AdminAccountOAuthQuotaListService interface {
	ListAccountsWithOAuthQuotaFilter(
		ctx context.Context,
		page, pageSize int,
		platform, accountType, status, search string,
		groupID int64,
		privacyMode, sortBy, sortOrder, oauthQuotaFilter string,
	) ([]domain.Account, int64, error)
}

// AdminAccountFeatureListService is the combined paginated filter extension.
// It keeps feature predicates in SQL so totals and page boundaries remain
// correct for large account pools.
type AdminAccountFeatureListService interface {
	ListAccountsWithFeatureFilters(
		ctx context.Context,
		page, pageSize int,
		platform, accountType, status, search string,
		groupID int64,
		privacyMode, sortBy, sortOrder, oauthQuotaFilter, excelBPSFilter string,
	) ([]domain.Account, int64, error)
}

// AdminAccountOAuthPlanListService is the combined paginated filter extension
// for the OpenAI OAuth plan selector. It accepts the other account-list feature
// filters so all predicates stay in SQL and pagination remains correct.
type AdminAccountOAuthPlanListService interface {
	ListAccountsWithPlanTypeFilter(
		ctx context.Context,
		page, pageSize int,
		platform, accountType, status, search string,
		groupID int64,
		privacyMode, sortBy, sortOrder, oauthQuotaFilter, excelBPSFilter, planTypeFilter string,
	) ([]domain.Account, int64, error)
}

type AdminAccountFeatureSchedulerFilterService interface {
	ListAccountsForSchedulerScoreFilterWithFeatureFilters(
		ctx context.Context,
		platform, accountType, status, search string,
		groupID int64,
		privacyMode, oauthQuotaFilter, excelBPSFilter string,
	) ([]domain.Account, error)
}

type AdminAccountOAuthPlanSchedulerFilterService interface {
	ListAccountsForSchedulerScoreFilterWithPlanType(
		ctx context.Context,
		platform, accountType, status, search string,
		groupID int64,
		privacyMode, oauthQuotaFilter, excelBPSFilter, planTypeFilter string,
	) ([]domain.Account, error)
}

// AdminAccountOAuthQuotaSchedulerFilterService is the unpaged counterpart
// used when the optional scheduler-score column is shown on the account page.
type AdminAccountOAuthQuotaSchedulerFilterService interface {
	ListAccountsForSchedulerScoreFilterWithOAuthQuota(
		ctx context.Context,
		platform, accountType, status, search string,
		groupID int64,
		privacyMode, oauthQuotaFilter string,
	) ([]domain.Account, error)
}

type AccountDuplicateRepository interface {
	// CreateWithAccountGroups atomically persists an account, its exact group priorities,
	// and the scheduler outbox event for the new routing snapshot.
	CreateWithAccountGroups(ctx context.Context, account *domain.Account, groups []domain.AccountGroup) error
}

// AccountBillingSettingsRepository applies an admin edit without overwriting
// a rate synchronized after the edit form was loaded.
type AccountBillingSettingsRepository interface {
	UpdateWithAccountBillingSettings(ctx context.Context, account *domain.Account, settings domain.AccountBillingSettingsUpdate) error
}

// AdminAccountRepository makes the account-duplication write capability an explicit
// construction dependency without forcing read-only gateway test doubles to implement it.
type AdminAccountRepository interface {
	AccountRepository
	AccountDuplicateRepository
	AccountBillingSettingsRepository
}
