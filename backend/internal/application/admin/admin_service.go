package admin

import (
	"context"
	"net/http"
	"time"

	dbent "github.com/DR-lin-eng/sub2api-no2api/ent"
	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/identity"
	routing "github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
)

// AdminService interface defines admin management operations
type AdminService interface {
	// User management
	ListUsers(ctx context.Context, page, pageSize int, filters domain.UserListFilters, sortBy, sortOrder string) ([]domain.User, int64, error)
	SearchUsers(ctx context.Context, keyword string, limit int, includeDeleted bool) ([]domain.User, error)
	GetUser(ctx context.Context, id int64) (*domain.User, error)
	GetUserIncludeDeleted(ctx context.Context, id int64) (*domain.User, error)
	CreateUser(ctx context.Context, input *CreateUserInput) (*domain.User, error)
	UpdateUser(ctx context.Context, id int64, input *UpdateUserInput) (*domain.User, error)
	DeleteUser(ctx context.Context, id int64) error
	UpdateUserBalance(ctx context.Context, userID int64, balance float64, operation string, notes string) (*domain.User, error)
	BatchUpdateConcurrency(ctx context.Context, userIDs []int64, value int, mode string) (int, error)
	BatchUpdateLimits(ctx context.Context, userIDs []int64, concurrency, rpmLimit *int, schedulingTier *domain.RequestSchedulingTier, actorAdminID int64) (int, error)
	GetUserAPIKeys(ctx context.Context, userID int64, page, pageSize int, sortBy, sortOrder string) ([]domain.APIKey, int64, error)
	GetUserUsageStats(ctx context.Context, userID int64, period string) (any, error)
	GetUserRPMStatus(ctx context.Context, userID int64) (*UserRPMStatus, error)
	// GetUserBalanceHistory returns paginated balance/concurrency change records for a user.
	// codeType is optional - pass empty string to return all types.
	// Also returns totalRecharged (sum of all positive balance top-ups).
	GetUserBalanceHistory(ctx context.Context, userID int64, page, pageSize int, codeType string) ([]domain.RedeemCode, int64, float64, error)
	BindUserAuthIdentity(ctx context.Context, userID int64, input AdminBindAuthIdentityInput) (*AdminBoundAuthIdentity, error)

	FindActiveUsersByBlacklistedEmails(ctx context.Context, emails []string) ([]domain.User, error)
	BatchDisableUsers(ctx context.Context, userIDs []int64) (int, error)

	// Group management
	ListGroups(ctx context.Context, page, pageSize int, platform, status, search string, isExclusive *bool, sortBy, sortOrder string) ([]domain.Group, int64, error)
	GetAllGroups(ctx context.Context) ([]domain.Group, error)
	GetAllGroupsByPlatform(ctx context.Context, platform string) ([]domain.Group, error)
	// GetAllGroupsIncludingInactive returns all groups regardless of status (active + disabled),
	// ordered by sort_order then id. Used by the API Key group filter dropdown.
	GetAllGroupsIncludingInactive(ctx context.Context) ([]domain.Group, error)
	GetGroup(ctx context.Context, id int64) (*domain.Group, error)
	GetGroupModelsListCandidates(ctx context.Context, id int64, platform string) ([]string, error)
	CreateGroup(ctx context.Context, input *CreateGroupInput) (*domain.Group, error)
	// DuplicateGroup creates an inactive independent copy of a group's configuration
	// and account bindings while preserving each binding's priority.
	DuplicateGroup(ctx context.Context, id int64, actorScope, operationKey string) (*domain.Group, error)
	// RecoverDuplicateGroup returns a previously committed copy for an ambiguous retry.
	// It never creates a group.
	RecoverDuplicateGroup(ctx context.Context, id int64, actorScope, operationKey string) (*domain.Group, error)
	UpdateGroup(ctx context.Context, id int64, input *UpdateGroupInput) (*domain.Group, error)
	DeleteGroup(ctx context.Context, id int64) error
	ListCompositeRoutes(ctx context.Context, groupID int64) ([]domain.CompositeModelRoute, error)
	CreateCompositeRoute(ctx context.Context, groupID int64, input routing.CompositeRouteInput) (*domain.CompositeModelRoute, error)
	UpdateCompositeRoute(ctx context.Context, groupID, routeID int64, input routing.CompositeRouteInput) (*domain.CompositeModelRoute, error)
	DeleteCompositeRoute(ctx context.Context, groupID, routeID int64) error
	PreviewCompositeRoute(ctx context.Context, groupID int64, input routing.CompositeRoutePreviewRequest) (*routing.CompositeRouteDecision, error)
	GetGroupAPIKeys(ctx context.Context, groupID int64, page, pageSize int) ([]domain.APIKey, int64, error)
	GetGroupRateMultipliers(ctx context.Context, groupID int64) ([]domain.UserGroupRateEntry, error)
	ClearGroupRateMultipliers(ctx context.Context, groupID int64) error
	BatchSetGroupRateMultipliers(ctx context.Context, groupID int64, entries []domain.GroupRateMultiplierInput) error
	ClearGroupRPMOverrides(ctx context.Context, groupID int64) error
	BatchSetGroupRPMOverrides(ctx context.Context, groupID int64, entries []domain.GroupRPMOverrideInput) error
	UpdateGroupSortOrders(ctx context.Context, updates []domain.GroupSortOrderUpdate) error

	// API Key management (admin)
	AdminUpdateAPIKeyGroupID(ctx context.Context, keyID int64, groupID *int64) (*AdminUpdateAPIKeyGroupIDResult, error)
	AdminResetAPIKeyRateLimitUsage(ctx context.Context, keyID int64) (*domain.APIKey, error)

	// ReplaceUserGroup 替换用户的专属分组：授予新分组权限、迁移 Key、移除旧分组权限
	ReplaceUserGroup(ctx context.Context, userID, oldGroupID, newGroupID int64) (*ReplaceUserGroupResult, error)

	// Account management
	ListAccounts(ctx context.Context, page, pageSize int, platform, accountType, status, search string, groupID int64, privacyMode string, sortBy, sortOrder string) ([]domain.Account, int64, error)
	// ListAccountsForSchedulerScoreFilter 返回符合过滤条件的全部账号（不分页），
	// 作为账号列表页计算 OpenAI 调度分数的过滤范围池。
	ListAccountsForSchedulerScoreFilter(ctx context.Context, platform, accountType, status, search string, groupID int64, privacyMode string) ([]domain.Account, error)
	// ListOpenAISchedulableAccountsForSchedulerScore 返回指定分组（nil 为未分组）内
	// 可调度的 OpenAI 账号，用于按组计算调度分数。
	ListOpenAISchedulableAccountsForSchedulerScore(ctx context.Context, groupID *int64) ([]domain.Account, error)
	GetAccount(ctx context.Context, id int64) (*domain.Account, error)
	GetAccountsByIDs(ctx context.Context, ids []int64) ([]*domain.Account, error)
	CreateAccount(ctx context.Context, input *CreateAccountInput) (*domain.Account, error)
	// DuplicateAccount creates an independent account from an existing account's configuration.
	// First-class runtime columns are intentionally reset by the normal account creation path.
	DuplicateAccount(ctx context.Context, id int64, actorScope, operationKey string) (*domain.Account, error)
	// RecoverDuplicateAccount returns a previously committed duplicate for an ambiguous retry.
	// It never creates an account.
	RecoverDuplicateAccount(ctx context.Context, id int64, actorScope, operationKey string) (*domain.Account, error)
	UpdateAccount(ctx context.Context, id int64, input *UpdateAccountInput) (*domain.Account, error)
	// UpdateAccountExtra 仅对 Extra 做 JSONB 增量合并（key 级覆盖），不会影响其它字段或运行态键。
	// 用于刷新流程持久化 account_uuid / org_uuid 等少量键，避免被全量快照覆盖。
	UpdateAccountExtra(ctx context.Context, id int64, updates map[string]any) error
	DeleteAccount(ctx context.Context, id int64) error
	BatchDeleteAccounts(ctx context.Context, ids []int64) (*AccountBatchDeleteResult, error)
	RefreshAccountCredentials(ctx context.Context, id int64) (*domain.Account, error)
	ClearAccountError(ctx context.Context, id int64) (*domain.Account, error)
	SetAccountError(ctx context.Context, id int64, errorMsg string) error
	// EnsureOpenAIPrivacy 检查 OpenAI OAuth 账号 privacy_mode，未设置则尝试关闭训练数据共享并持久化。
	EnsureOpenAIPrivacy(ctx context.Context, account *domain.Account) string
	// EnsureAntigravityPrivacy 检查 Antigravity OAuth 账号 privacy_mode，未设置则调用 setUserSettings 并持久化。
	EnsureAntigravityPrivacy(ctx context.Context, account *domain.Account) string
	// ForceOpenAIPrivacy 强制重新设置 OpenAI OAuth 账号隐私，无论当前状态。
	ForceOpenAIPrivacy(ctx context.Context, account *domain.Account) string
	// ForceAntigravityPrivacy 强制重新设置 Antigravity OAuth 账号隐私，无论当前状态。
	ForceAntigravityPrivacy(ctx context.Context, account *domain.Account) string
	SetAccountSchedulable(ctx context.Context, id int64, schedulable bool) (*domain.Account, error)
	BulkUpdateAccounts(ctx context.Context, input *gatewaycore.BulkUpdateAccountsInput) (*BulkUpdateAccountsResult, error)
	CheckMixedChannelRisk(ctx context.Context, currentAccountID int64, currentAccountPlatform string, groupIDs []int64) error
	// RevertAccountProxyFallback 将账号的 proxy_id 切回 proxy_fallback_origin_id，并清空 origin 字段。
	// 若账号不存在返回 ErrAccountNotFound；若账号存在但不在 fallback 状态，返回 ErrAccountNotInFallback。
	RevertAccountProxyFallback(ctx context.Context, id int64) error
	// CreateShadow 为指定 OpenAI OAuth 母账号创建 spark 维度影子账号（一母一影）。
	// 影子账号不持凭据（Credentials 恒为空），透传母账号凭据；继承母账号的 ProxyID。
	CreateShadow(ctx context.Context, parentID int64, opts ShadowOptions) (*domain.Account, error)

	// Proxy management
	ListProxies(ctx context.Context, page, pageSize int, protocol, status, search string, sortBy, sortOrder string) ([]domain.Proxy, int64, error)
	ListProxiesWithAccountCount(ctx context.Context, page, pageSize int, protocol, status, search string, sortBy, sortOrder string) ([]domain.ProxyWithAccountCount, int64, error)
	GetAllProxies(ctx context.Context) ([]domain.Proxy, error)
	GetAllProxiesWithAccountCount(ctx context.Context) ([]domain.ProxyWithAccountCount, error)
	GetProxy(ctx context.Context, id int64) (*domain.Proxy, error)
	GetProxiesByIDs(ctx context.Context, ids []int64) ([]domain.Proxy, error)
	CreateProxy(ctx context.Context, input *CreateProxyInput) (*domain.Proxy, error)
	UpdateProxy(ctx context.Context, id int64, input *UpdateProxyInput) (*domain.Proxy, error)
	DeleteProxy(ctx context.Context, id int64) error
	BatchDeleteProxies(ctx context.Context, ids []int64) (*ProxyBatchDeleteResult, error)
	GetProxyAccounts(ctx context.Context, proxyID int64) ([]domain.ProxyAccountSummary, error)
	CheckProxyExists(ctx context.Context, host string, port int, username, password string) (bool, error)
	TestProxy(ctx context.Context, id int64) (*ProxyTestResult, error)
	CheckProxyQuality(ctx context.Context, id int64) (*ProxyQualityCheckResult, error)
	GetProxyAutoAssignmentSettings(ctx context.Context) (*appsettings.ProxyAutoAssignmentSettings, error)
	UpdateProxyAutoAssignmentSettings(ctx context.Context, settings *appsettings.ProxyAutoAssignmentSettings) (*appsettings.ProxyAutoAssignmentSettings, error)
	RebalanceProxyAssignments(ctx context.Context) (int64, error)

	// Redeem code management
	ListRedeemCodes(ctx context.Context, page, pageSize int, codeType, status, search string, sortBy, sortOrder string) ([]domain.RedeemCode, int64, error)
	GetRedeemCode(ctx context.Context, id int64) (*domain.RedeemCode, error)
	GetRedeemCodesByIDs(ctx context.Context, ids []int64) ([]domain.RedeemCode, error)
	GenerateRedeemCodes(ctx context.Context, input *GenerateRedeemCodesInput) ([]domain.RedeemCode, error)
	DeleteRedeemCode(ctx context.Context, id int64) error
	BatchDeleteRedeemCodes(ctx context.Context, ids []int64) (int64, error)
	ExpireRedeemCode(ctx context.Context, id int64) (*domain.RedeemCode, error)
	ResetAccountQuota(ctx context.Context, id int64) error
}

// CreateUserInput represents input for creating a new user via admin operations.
type CreateUserInput struct {
	Email          string
	Password       string
	Username       string
	Notes          string
	Role           string // 空字符串表示使用默认角色(user);admin/user 或已有权限组 ID
	Balance        *float64
	Concurrency    int
	RPMLimit       int
	SchedulingTier *domain.RequestSchedulingTier
	AllowedGroups  []int64
	// RestrictPublicGroups 为 true 时公开分组也需落在 AllowedGroups 中。
	RestrictPublicGroups bool
	// ActorAdminID 执行本次操作的管理员ID(来自JWT)，仅用于权限敏感操作的审计日志。
	ActorAdminID int64
}

type UpdateUserInput struct {
	Email          string
	Password       string
	Username       *string
	Notes          *string
	Role           string   // 空字符串表示"未提供"(不修改);admin/user 或已有权限组 ID
	Balance        *float64 // 使用指针区分"未提供"和"设置为0"
	Concurrency    *int     // 使用指针区分"未提供"和"设置为0"
	RPMLimit       *int     // 使用指针区分"未提供"和"设置为0"
	SchedulingTier *domain.RequestSchedulingTier
	Status         string
	AllowedGroups  *[]int64 // 使用指针区分"未提供"和"设置为空数组"
	// RestrictPublicGroups 使用指针区分"未提供"和显式开关。
	RestrictPublicGroups *bool
	// GroupRates 用户专属分组倍率配置
	// map[groupID]*rate，nil 表示删除该分组的专属倍率
	GroupRates map[int64]*float64
	// ActorAdminID 执行本次操作的管理员ID(来自JWT)，仅用于权限敏感操作的审计日志。
	ActorAdminID int64
}

type AdminBindAuthIdentityInput struct {
	ProviderType    string
	ProviderKey     string
	ProviderSubject string
	Issuer          *string
	Metadata        map[string]any
	Channel         *AdminBindAuthIdentityChannelInput
}

type AdminBindAuthIdentityChannelInput struct {
	Channel        string
	ChannelAppID   string
	ChannelSubject string
	Metadata       map[string]any
}

type AdminBoundAuthIdentity struct {
	UserID          int64                          `json:"user_id"`
	ProviderType    string                         `json:"provider_type"`
	ProviderKey     string                         `json:"provider_key"`
	ProviderSubject string                         `json:"provider_subject"`
	VerifiedAt      *time.Time                     `json:"verified_at,omitempty"`
	Issuer          *string                        `json:"issuer,omitempty"`
	Metadata        map[string]any                 `json:"metadata"`
	CreatedAt       time.Time                      `json:"created_at"`
	UpdatedAt       time.Time                      `json:"updated_at"`
	Channel         *AdminBoundAuthIdentityChannel `json:"channel,omitempty"`
}

type AdminBoundAuthIdentityChannel struct {
	Channel        string         `json:"channel"`
	ChannelAppID   string         `json:"channel_app_id"`
	ChannelSubject string         `json:"channel_subject"`
	Metadata       map[string]any `json:"metadata"`
	CreatedAt      time.Time      `json:"created_at"`
	UpdatedAt      time.Time      `json:"updated_at"`
}

type CreateGroupInput struct {
	Name             string
	Description      string
	I18n             domain.GroupI18n
	Platform         string
	RateMultiplier   float64
	IsExclusive      bool
	SubscriptionType string   // standard/subscription
	DailyLimitUSD    *float64 // 日限额 (USD)
	WeeklyLimitUSD   *float64 // 周限额 (USD)
	MonthlyLimitUSD  *float64 // 月限额 (USD)
	// nil defaults to true so old clients preserve pre-feature long-context billing.
	LongContextPricingEnabled *bool
	// nil defaults to true so old clients keep the official DeepSeek peak window.
	DeepSeekPeakPricingEnabled *bool
	ModelPricing               []domain.ChannelModelPricing
	// 图片生成权限与计费配置
	AllowImageGeneration         bool
	IsImageGenerationGroup       bool
	OpenAIForceImageTool         bool
	AllowBatchImageGeneration    bool
	ImageCountBilling            bool
	ImageRateIndependent         bool
	ImageRateMultiplier          *float64
	BatchImageDiscountMultiplier *float64
	BatchImageHoldMultiplier     *float64
	VideoRateIndependent         bool
	VideoRateMultiplier          *float64
	// 高峰时段倍率配置（PeakRateMultiplier 为 nil 时按 1.0 处理）
	PeakRateEnabled      bool
	PeakStart            string
	PeakEnd              string
	PeakRateMultiplier   *float64
	ProfitControlEnabled bool
	ProfitMinMargin      *float64
	ProfitSafetyBuffer   *float64
	ImagePrice1K         *float64
	ImagePrice2K         *float64
	ImagePrice4K         *float64
	ImagePrice8K         *float64
	VideoPrice480P       *float64
	VideoPrice720P       *float64
	VideoPrice1080P      *float64
	// Codex alpha/search 网页搜索单次价格（USD/次，仅 openai 平台使用）；nil/负数按默认价 0.01 处理
	WebSearchPricePerCall *float64
	SearchPricePer1k      *float64
	ClaudeCodeOnly        bool   // 仅允许 Claude Code 客户端
	IsDistillationGroup   bool   // 蒸馏分组：无缓存、快速失败、分段 session ID
	FallbackGroupID       *int64 // 降级分组 ID
	// 无效请求兜底分组 ID（仅 anthropic 平台使用）
	FallbackGroupIDOnInvalidRequest *int64
	// 模型路由配置（仅 anthropic 平台使用）
	ModelRouting        map[string][]int64
	ModelRoutingEnabled bool // 是否启用模型路由
	MCPXMLInject        *bool
	// 支持的模型系列（仅 antigravity 平台使用）
	SupportedModelScopes []string
	// OpenAI Messages 调度配置（仅 openai 平台使用）
	AllowMessagesDispatch       bool
	AllowLive                   bool
	DefaultMappedModel          string
	RequireOAuthOnly            bool
	RequirePrivacySet           bool
	MessagesDispatchModelConfig domain.OpenAIMessagesDispatchModelConfig
	CodexModelsManifestConfig   *domain.GroupCodexModelsManifestConfig
	ModelsListConfig            domain.GroupModelsListConfig
	ModelAllowlist              domain.GroupRuntimeModelAllowlist
	// RPMLimit 分组 RPM 上限（0 = 不限制）
	RPMLimit int
	// MaxReasoningEffort OpenAI/Codex 请求的推理强度上限，空字符串表示不限制。
	MaxReasoningEffort string
	// ReasoningEffortMappings OpenAI/Codex 推理强度精确映射。
	ReasoningEffortMappings     []domain.ReasoningEffortMapping
	MaxReasoningEffortOverLimit string
	ForceOpenAIFast             bool
	ForceOpenAIUltrafast        bool
	FreeOpenAIFast              bool
	// 从指定分组复制账号（创建分组后在同一事务内绑定）
	CopyAccountsFromGroupIDs []int64
}

type UpdateGroupInput struct {
	Name                       string
	Description                *string
	I18n                       *domain.GroupI18n // nil 表示不修改；非 nil 整体替换
	Platform                   string
	RateMultiplier             *float64 // 使用指针以支持设置为0
	IsExclusive                *bool
	Status                     string
	SubscriptionType           string   // standard/subscription
	DailyLimitUSD              *float64 // 日限额 (USD)
	WeeklyLimitUSD             *float64 // 周限额 (USD)
	MonthlyLimitUSD            *float64 // 月限额 (USD)
	LongContextPricingEnabled  *bool
	DeepSeekPeakPricingEnabled *bool
	ModelPricing               *[]domain.ChannelModelPricing
	// 图片生成权限与计费配置
	AllowImageGeneration         *bool
	IsImageGenerationGroup       *bool
	OpenAIForceImageTool         *bool
	AllowBatchImageGeneration    *bool
	ImageCountBilling            *bool
	ImageRateIndependent         *bool
	ImageRateMultiplier          *float64
	BatchImageDiscountMultiplier *float64
	BatchImageHoldMultiplier     *float64
	VideoRateIndependent         *bool
	VideoRateMultiplier          *float64
	// 高峰时段倍率配置（nil 表示不修改）
	PeakRateEnabled      *bool
	PeakStart            *string
	PeakEnd              *string
	PeakRateMultiplier   *float64
	ProfitControlEnabled *bool
	ProfitMinMargin      *float64
	ProfitSafetyBuffer   *float64
	ImagePrice1K         *float64
	ImagePrice2K         *float64
	ImagePrice4K         *float64
	ImagePrice8K         *float64
	VideoPrice480P       *float64
	VideoPrice720P       *float64
	VideoPrice1080P      *float64
	// Codex alpha/search 网页搜索单次价格（USD/次）；nil 表示不修改，负数表示清除回默认价 0.01
	WebSearchPricePerCall *float64
	SearchPricePer1k      *float64
	ClaudeCodeOnly        *bool  // 仅允许 Claude Code 客户端
	IsDistillationGroup   *bool  // 蒸馏分组：无缓存、快速失败、分段 session ID
	FallbackGroupID       *int64 // 降级分组 ID
	// 无效请求兜底分组 ID（仅 anthropic 平台使用）
	FallbackGroupIDOnInvalidRequest *int64
	// 模型路由配置（仅 anthropic 平台使用）
	ModelRouting        map[string][]int64
	ModelRoutingEnabled *bool // 是否启用模型路由
	MCPXMLInject        *bool
	// 支持的模型系列（仅 antigravity 平台使用）
	SupportedModelScopes *[]string
	// OpenAI Messages 调度配置（仅 openai 平台使用）
	AllowMessagesDispatch       *bool
	AllowLive                   *bool
	DefaultMappedModel          *string
	RequireOAuthOnly            *bool
	RequirePrivacySet           *bool
	MessagesDispatchModelConfig *domain.OpenAIMessagesDispatchModelConfig
	CodexModelsManifestConfig   *domain.GroupCodexModelsManifestConfig
	ModelsListConfig            *domain.GroupModelsListConfig
	ModelAllowlist              *domain.GroupRuntimeModelAllowlist
	// RPMLimit 分组 RPM 上限（0 = 不限制），nil 表示未提供不改动。
	RPMLimit *int
	// MaxReasoningEffort 空字符串表示清除上限；nil 表示未提供不改动。
	MaxReasoningEffort *string
	// ReasoningEffortMappings nil 表示不修改，空数组表示清空，非空数组表示替换。
	ReasoningEffortMappings     *[]domain.ReasoningEffortMapping
	MaxReasoningEffortOverLimit *string
	ForceOpenAIFast             *bool
	ForceOpenAIUltrafast        *bool
	FreeOpenAIFast              *bool
	// 从指定分组复制账号（同步操作：先清空当前分组的账号绑定，再绑定源分组的账号）
	CopyAccountsFromGroupIDs []int64
}

type CreateAccountInput struct {
	Name               string
	Notes              *string
	Platform           string
	Type               string
	Credentials        map[string]any
	Extra              map[string]any
	ProxyID            *int64
	Concurrency        int
	Priority           int
	RateMultiplier     *float64 // 账号计费倍率（>=0，允许 0）
	LoadFactor         *int
	GroupIDs           []int64
	ExpiresAt          *int64
	AutoPauseOnExpired *bool
	ProbeEnabled       *bool
	// SkipDefaultGroupBind prevents auto-binding to platform default group when GroupIDs is empty.
	SkipDefaultGroupBind bool
	// SkipMixedChannelCheck skips the mixed channel risk check when binding groups.
	// This should only be set when the caller has explicitly confirmed the risk.
	SkipMixedChannelCheck bool
}

// ShadowOptions is the input for CreateShadow.
// The shadow holds no credentials — the scheduler transparently delegates to the parent account's tokens.
type ShadowOptions struct {
	Name        string
	Priority    int
	Concurrency int
	GroupIDs    []int64
}

type UpdateAccountInput struct {
	Name                  string
	Notes                 *string
	Type                  string // Account type: oauth, setup-token, apikey
	Credentials           map[string]any
	Extra                 map[string]any
	ProxyID               *int64
	Concurrency           *int     // 使用指针区分"未提供"和"设置为0"
	Priority              *int     // 使用指针区分"未提供"和"设置为0"
	RateMultiplier        *float64 // 账号计费倍率（>=0，允许 0）
	LoadFactor            *int
	Status                string
	GroupIDs              *[]int64
	ExpiresAt             *int64
	AutoPauseOnExpired    *bool
	ProbeEnabled          *bool
	RateSyncEnabled       *bool
	GroupSyncEnabled      *bool
	SkipMixedChannelCheck bool // 跳过混合渠道检查（用户已确认风险）
}

// ErrExcelBPSBulkTargetChanged aborts a BPS batch if any target becomes
// ineligible between validation and the SQL update.
var ErrExcelBPSBulkTargetChanged = infraerrors.New(http.StatusConflict, "EXCEL_BPS_TARGET_CHANGED", "Excel BPS targets changed during bulk update; refresh the account list and retry")

// BulkUpdateAccountResult captures the result for a single account update.
type BulkUpdateAccountResult struct {
	AccountID int64  `json:"account_id"`
	Success   bool   `json:"success"`
	Error     string `json:"error,omitempty"`
}

// AdminUpdateAPIKeyGroupIDResult is the result of AdminUpdateAPIKeyGroupID.
type AdminUpdateAPIKeyGroupIDResult struct {
	APIKey                 *domain.APIKey
	AutoGrantedGroupAccess bool   // true if a new exclusive group permission was auto-added
	GrantedGroupID         *int64 // the group ID that was auto-granted
	GrantedGroupName       string // the group name that was auto-granted
}

// ReplaceUserGroupResult 分组替换操作的结果
type ReplaceUserGroupResult struct {
	MigratedKeys int64 // 迁移的 Key 数量
}

// UserRPMStatus describes a user's current per-minute RPM usage.
type UserRPMStatus struct {
	UserRPMUsed  int                  `json:"user_rpm_used"`
	UserRPMLimit int                  `json:"user_rpm_limit"`
	PerGroup     []UserGroupRPMStatus `json:"per_group"`
}

// UserGroupRPMStatus describes current per-minute RPM usage for one user/group pair.
type UserGroupRPMStatus struct {
	GroupID   int64  `json:"group_id"`
	GroupName string `json:"group_name"`
	Used      int    `json:"used"`
	Limit     int    `json:"limit"`
	Source    string `json:"source"` // "group" | "override"
}

// BulkUpdateAccountsResult is the aggregated response for bulk updates.
type BulkUpdateAccountsResult struct {
	Success                   int                       `json:"success"`
	Failed                    int                       `json:"failed"`
	SuccessIDs                []int64                   `json:"success_ids"`
	FailedIDs                 []int64                   `json:"failed_ids"`
	Results                   []BulkUpdateAccountResult `json:"results"`
	LongContextInheritedCount int                       `json:"long_context_inherited_count,omitempty"`
}

type CreateProxyInput struct {
	Name           string
	Protocol       string
	Host           string
	Port           int
	Username       string
	Password       string
	ExpiresAt      *time.Time
	FallbackMode   string
	BackupProxyID  *int64
	ExpiryWarnDays int
	// SkipAutoRebalance lets trusted batch import paths converge once after the batch.
	SkipAutoRebalance bool
}

type UpdateProxyInput struct {
	Name           string
	Protocol       string
	Host           string
	Port           int
	Username       *string
	Password       *string
	Status         string
	ExpiresAt      *time.Time
	ClearExpiresAt bool
	FallbackMode   string
	BackupProxyID  *int64
	ClearBackupID  bool
	ExpiryWarnDays *int
	// SkipAutoRebalance lets trusted batch import paths converge once after the batch.
	SkipAutoRebalance bool
}

type GenerateRedeemCodesInput struct {
	Count          int
	Type           string
	Value          float64
	GroupID        *int64 // 订阅类型专用：关联的分组ID
	ValidityDays   int    // 订阅类型专用：有效天数
	ExpiresAt      *time.Time
	MaxUses        *int // 0 means unlimited; nil defaults to 1 for backward compatibility
	MaxUsesPerUser *int
}

type ProxyBatchDeleteResult struct {
	DeletedIDs []int64                   `json:"deleted_ids"`
	Skipped    []ProxyBatchDeleteSkipped `json:"skipped"`
}

type ProxyBatchDeleteSkipped struct {
	ID     int64  `json:"id"`
	Reason string `json:"reason"`
}

// ProxyTestResult represents the result of testing a proxy
type ProxyTestResult struct {
	Success     bool   `json:"success"`
	Message     string `json:"message"`
	LatencyMs   int64  `json:"latency_ms,omitempty"`
	IPAddress   string `json:"ip_address,omitempty"`
	City        string `json:"city,omitempty"`
	Region      string `json:"region,omitempty"`
	Country     string `json:"country,omitempty"`
	CountryCode string `json:"country_code,omitempty"`
}

type ProxyQualityCheckResult struct {
	ProxyID        int64                   `json:"proxy_id"`
	Score          int                     `json:"score"`
	Grade          string                  `json:"grade"`
	Summary        string                  `json:"summary"`
	ExitIP         string                  `json:"exit_ip,omitempty"`
	Country        string                  `json:"country,omitempty"`
	CountryCode    string                  `json:"country_code,omitempty"`
	BaseLatencyMs  int64                   `json:"base_latency_ms,omitempty"`
	PassedCount    int                     `json:"passed_count"`
	WarnCount      int                     `json:"warn_count"`
	FailedCount    int                     `json:"failed_count"`
	ChallengeCount int                     `json:"challenge_count"`
	CheckedAt      int64                   `json:"checked_at"`
	Items          []ProxyQualityCheckItem `json:"items"`
}

type ProxyQualityCheckItem struct {
	Target     string `json:"target"`
	Status     string `json:"status"` // pass/warn/fail/challenge
	HTTPStatus int    `json:"http_status,omitempty"`
	LatencyMs  int64  `json:"latency_ms,omitempty"`
	Message    string `json:"message,omitempty"`
	CFRay      string `json:"cf_ray,omitempty"`
}

type groupExistenceBatchReader interface {
	ExistsByIDs(ctx context.Context, ids []int64) (map[int64]bool, error)
}

// ChannelCacheInvalidator is the narrow dependency needed when a group's
// platform changes. Channel pricing, mappings, and restrictions are all keyed
// by the cached platform value.
type ChannelCacheInvalidator interface {
	InvalidateCache()
}

func (s *adminServiceImpl) invalidatePlazaCache() {
	if s == nil || s.channelCacheInvalidator == nil {
		return
	}
	if invalidator, ok := s.channelCacheInvalidator.(interface{ InvalidatePlazaCache() }); ok {
		invalidator.InvalidatePlazaCache()
	}
}

type proxyQualityTarget struct {
	Target          string
	URL             string
	Method          string
	AllowedStatuses map[int]struct{}
}

var proxyQualityTargets = []proxyQualityTarget{
	{
		Target: "openai",
		URL:    "https://api.openai.com/v1/models",
		Method: http.MethodGet,
		AllowedStatuses: map[int]struct{}{
			http.StatusUnauthorized: {},
		},
	},
	{
		Target: "anthropic",
		URL:    "https://api.anthropic.com/v1/messages",
		Method: http.MethodGet,
		AllowedStatuses: map[int]struct{}{
			http.StatusUnauthorized:     {},
			http.StatusMethodNotAllowed: {},
			http.StatusNotFound:         {},
			http.StatusBadRequest:       {},
		},
	},
	{
		Target: "gemini",
		URL:    "https://generativelanguage.googleapis.com/$discovery/rest?version=v1beta",
		Method: http.MethodGet,
		AllowedStatuses: map[int]struct{}{
			http.StatusOK: {},
		},
	},
	{
		Target: "grok",
		URL:    "https://api.x.ai/v1/models",
		Method: http.MethodGet,
		AllowedStatuses: map[int]struct{}{
			http.StatusUnauthorized: {},
		},
	},
}

const (
	proxyQualityRequestTimeout        = 15 * time.Second
	proxyQualityResponseHeaderTimeout = 10 * time.Second
	proxyQualityMaxBodyBytes          = int64(8 * 1024)
	proxyQualityClientUserAgent       = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/136.0.0.0 Safari/537.36"
)

var ErrRPMStatusUnavailable = infraerrors.New(http.StatusNotImplemented, "RPM_STATUS_UNAVAILABLE", "RPM cache not available")

// adminServiceImpl implements AdminService
type adminServiceImpl struct {
	ollamaModelPricing      AdminAccountModelPricing
	userRepo                ports.UserRepository
	groupRepo               ports.GroupRepository
	groupDuplicateRepo      ports.GroupDuplicateRepository
	accountRepo             ports.AccountRepository
	accountDuplicateRepo    ports.AccountDuplicateRepository
	accountBillingRepo      ports.AccountBillingSettingsRepository
	proxyRepo               ports.ProxyRepository
	apiKeyRepo              ports.APIKeyRepository
	redeemCodeRepo          ports.RedeemCodeRepository
	userGroupRateRepo       ports.UserGroupRateRepository
	userRPMCache            ports.UserRPMCache
	billingCacheService     AdminBillingCache
	proxyProber             ports.ProxyExitInfoProber
	proxyLatencyCache       ports.ProxyLatencyCache
	authCacheInvalidator    ports.APIKeyAuthCacheInvalidator
	channelCacheInvalidator ChannelCacheInvalidator
	entClient               *dbent.Client // 用于开启数据库事务
	settingService          AdminSettings
	defaultSubAssigner      identity.DefaultSubscriptionAssigner
	userSubRepo             ports.UserSubscriptionRepository
	privacyClientFactory    ports.PrivacyClientFactory
	runtimeBlocker          scheduler.AccountRuntimeBlocker
	affiliateService        AdminRechargeAffiliateAccruer
	runtimeStateCleaner     ports.AccountRuntimeStateCleaner
	compositeRouteRepo      ports.CompositeModelRouteRepository
	compositeResolver       AdminCompositeRouteResolver
	userPlatformQuotaRepo   ports.UserPlatformQuotaRepository
	cfg                     *config.Config
}

type AdminRechargeAffiliateAccruer interface {
	AccrueInviteRebate(ctx context.Context, inviteeUserID int64, baseRechargeAmount float64) (float64, error)
}

type userGroupRateBatchReader interface {
	GetByUserIDs(ctx context.Context, userIDs []int64) (map[int64]map[int64]float64, error)
}

// NewAdminService creates a new AdminService
func NewAdminService(
	userRepo ports.UserRepository,
	groupRepo ports.AdminGroupRepository,
	accountRepo ports.AdminAccountRepository,
	proxyRepo ports.ProxyRepository,
	apiKeyRepo ports.APIKeyRepository,
	redeemCodeRepo ports.RedeemCodeRepository,
	userGroupRateRepo ports.UserGroupRateRepository,
	userRPMCache ports.UserRPMCache,
	billingCacheService AdminBillingCache,
	proxyProber ports.ProxyExitInfoProber,
	proxyLatencyCache ports.ProxyLatencyCache,
	authCacheInvalidator ports.APIKeyAuthCacheInvalidator,
	channelCacheInvalidator ChannelCacheInvalidator,
	entClient *dbent.Client,
	settingService AdminSettings,
	defaultSubAssigner identity.DefaultSubscriptionAssigner,
	userSubRepo ports.UserSubscriptionRepository,
	privacyClientFactory ports.PrivacyClientFactory,
	runtimeBlocker scheduler.AccountRuntimeBlocker,
	affiliateService AdminRechargeAffiliateAccruer,
	runtimeStateCleaner ports.AccountRuntimeStateCleaner,
	compositeRouteRepo ports.CompositeModelRouteRepository,
	compositeResolver AdminCompositeRouteResolver,
	userPlatformQuotaRepo ports.UserPlatformQuotaRepository,
	cfg *config.Config,
) AdminService {
	return &adminServiceImpl{
		userRepo:                userRepo,
		groupRepo:               groupRepo,
		groupDuplicateRepo:      groupRepo,
		accountRepo:             accountRepo,
		accountDuplicateRepo:    accountRepo,
		accountBillingRepo:      accountRepo,
		proxyRepo:               proxyRepo,
		apiKeyRepo:              apiKeyRepo,
		redeemCodeRepo:          redeemCodeRepo,
		userGroupRateRepo:       userGroupRateRepo,
		userRPMCache:            userRPMCache,
		billingCacheService:     nilcontract.Normalize[AdminBillingCache](billingCacheService),
		proxyProber:             proxyProber,
		proxyLatencyCache:       proxyLatencyCache,
		authCacheInvalidator:    authCacheInvalidator,
		channelCacheInvalidator: channelCacheInvalidator,
		entClient:               entClient,
		settingService:          nilcontract.Normalize[AdminSettings](settingService),
		defaultSubAssigner:      defaultSubAssigner,
		userSubRepo:             userSubRepo,
		privacyClientFactory:    privacyClientFactory,
		runtimeBlocker:          runtimeBlocker,
		affiliateService:        affiliateService,
		runtimeStateCleaner:     runtimeStateCleaner,
		userPlatformQuotaRepo:   userPlatformQuotaRepo,
		compositeRouteRepo:      compositeRouteRepo,
		compositeResolver:       nilcontract.Normalize[AdminCompositeRouteResolver](compositeResolver),
		cfg:                     cfg,
	}
}

// AdminBillingCache is the capability consumed by adminServiceImpl.
type AdminBillingCache interface {
	InvalidateAPIKeyRateLimit(ctx context.Context, keyID int64) error
	InvalidateSubscription(ctx context.Context, userID int64, groupID int64) error
	InvalidateUserBalance(ctx context.Context, userID int64) error
}

// AdminCompositeRouteResolver is the capability consumed by adminServiceImpl.
type AdminCompositeRouteResolver interface {
	Invalidate(groupID int64)
	Resolve(ctx context.Context, groupID int64, model string, endpoint string) (routing.CompositeRouteDecision, error)
}

// AdminSettings is the capability consumed by adminServiceImpl.
type AdminSettings interface {
	CodexSimulationSettingsSnapshot(_ context.Context) appsettings.CodexSimulationSettings
	DefaultPlatformQuotasApplyToAdminCreated(ctx context.Context) bool
	GetDefaultBalance(ctx context.Context) float64
	GetDefaultPlatformQuotas(ctx context.Context) (map[string]*appsettings.DefaultPlatformQuotaSetting, error)
	GetDefaultSubscriptions(ctx context.Context) []appsettings.DefaultSubscriptionSetting
	GetPermissionGroups(ctx context.Context) ([]appsettings.PermissionGroup, error)
	GetProxyAutoAssignmentSettings(ctx context.Context) (*appsettings.ProxyAutoAssignmentSettings, error)
	IsAffiliateAdminRechargeEnabled(ctx context.Context) bool
	SetProxyAutoAssignmentSettings(ctx context.Context, settings *appsettings.ProxyAutoAssignmentSettings) error
}

func (s *adminServiceImpl) invalidateVideoOptIn() {
	if cache, ok := s.runtimeBlocker.(interface{ InvalidateVideoOptInCache() }); ok {
		cache.InvalidateVideoOptInCache()
	}
}
