package accounts

import (
	context "context"
	errors "errors"
	fmt "fmt"
	strings "strings"
	time "time"

	accounttransport "github.com/DR-lin-eng/sub2api-no2api/internal/application/accounttransport"
	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	idempotency "github.com/DR-lin-eng/sub2api-no2api/internal/application/idempotency"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	approuting "github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	grokupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/grok"
	openaiupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/openai"
	domain "github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	ports "github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	pagination "github.com/DR-lin-eng/sub2api-no2api/internal/shared/pagination"
	tlsfingerprint "github.com/DR-lin-eng/sub2api-no2api/internal/shared/tlsfingerprint"
)

const AccountPrivacyModeUnsetFilter = "__unset__"

// AccountOAuthQuotaFilter* values select persisted quota snapshots in the
// admin account list. These filters never trigger an upstream request.
const (
	// AccountOAuthQuotaFilterExhausted preserves the original broad OAuth
	// filter: any supported active window is fully used.
	AccountOAuthQuotaFilterExhausted = "exhausted"
	// AccountOAuthQuotaFilterHasQuota selects OAuth accounts with a known quota
	// snapshot and at least one usable window.
	AccountOAuthQuotaFilterHasQuota = "has_quota"
	// AccountOAuthQuotaFilterWithReset selects OpenAI OAuth accounts with a
	// persisted reset-credit snapshot that reports available credits.
	AccountOAuthQuotaFilterWithReset = "with_reset"
	// AccountOAuthQuotaFilter5hExhausted and AccountOAuthQuotaFilter7dExhausted
	// select the corresponding OpenAI Codex quota window at 100%.
	AccountOAuthQuotaFilter5hExhausted = "5h_exhausted"
	AccountOAuthQuotaFilter7dExhausted = "7d_exhausted"
)

// AccountExcelBPSFilter values select accounts whose persisted extra JSON
// enables the account-scoped Excel/Basispoints bridge.
const (
	AccountExcelBPSFilterEnabled  = "enabled"
	AccountExcelBPSFilterDisabled = "disabled"
)

// AccountOAuthPlanFilter* values select the persisted ChatGPT plan type for
// OpenAI OAuth accounts. The value is stored in credentials.plan_type and is
// intentionally normalized at the HTTP/application boundary before it reaches
// the repository.
const (
	AccountOAuthPlanFilterFree       = "free"
	AccountOAuthPlanFilterPro        = "pro"
	AccountOAuthPlanFilterPro5x      = "pro5x"
	AccountOAuthPlanFilterPro20x     = "pro20x"
	AccountOAuthPlanFilterPro50x     = "pro50x"
	AccountOAuthPlanFilterTeam       = "team"
	AccountOAuthPlanFilterPlus       = "plus"
	AccountOAuthPlanFilterEnterprise = "enterprise"
	AccountOAuthPlanFilterEdu        = "edu"
)

func NormalizeAccountExcelBPSFilter(value string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "":
		return "", nil
	case AccountExcelBPSFilterEnabled:
		return AccountExcelBPSFilterEnabled, nil
	case AccountExcelBPSFilterDisabled:
		return AccountExcelBPSFilterDisabled, nil
	default:
		return "", fmt.Errorf("invalid Excel BPS filter")
	}
}

// NormalizeAccountOAuthPlanFilter accepts the stable plan filter values used
// by the admin account list. Spaces, underscores and hyphens are ignored so
// values copied from upstream responses (for example "pro-5x") remain usable.
func NormalizeAccountOAuthPlanFilter(value string) (string, error) {
	normalized := strings.ToLower(strings.TrimSpace(value))
	normalized = strings.NewReplacer(" ", "", "_", "", "-", "").Replace(normalized)
	switch normalized {
	case "":
		return "", nil
	case AccountOAuthPlanFilterFree:
		return AccountOAuthPlanFilterFree, nil
	case AccountOAuthPlanFilterPro, "chatgptpro":
		return AccountOAuthPlanFilterPro, nil
	case AccountOAuthPlanFilterPro5x:
		return AccountOAuthPlanFilterPro5x, nil
	case AccountOAuthPlanFilterPro20x:
		return AccountOAuthPlanFilterPro20x, nil
	case AccountOAuthPlanFilterPro50x:
		return AccountOAuthPlanFilterPro50x, nil
	case AccountOAuthPlanFilterTeam:
		return AccountOAuthPlanFilterTeam, nil
	case AccountOAuthPlanFilterPlus:
		return AccountOAuthPlanFilterPlus, nil
	case AccountOAuthPlanFilterEnterprise:
		return AccountOAuthPlanFilterEnterprise, nil
	case AccountOAuthPlanFilterEdu:
		return AccountOAuthPlanFilterEdu, nil
	default:
		return "", fmt.Errorf("invalid OAuth plan filter")
	}
}

// NormalizeAccountOAuthQuotaFilter constrains callers to the documented wire
// values and returns one canonical value for ETags and repository calls.
func NormalizeAccountOAuthQuotaFilter(value string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "":
		return "", nil
	case AccountOAuthQuotaFilterExhausted:
		return AccountOAuthQuotaFilterExhausted, nil
	case AccountOAuthQuotaFilterHasQuota:
		return AccountOAuthQuotaFilterHasQuota, nil
	case AccountOAuthQuotaFilterWithReset:
		return AccountOAuthQuotaFilterWithReset, nil
	case AccountOAuthQuotaFilter5hExhausted:
		return AccountOAuthQuotaFilter5hExhausted, nil
	case AccountOAuthQuotaFilter7dExhausted:
		return AccountOAuthQuotaFilter7dExhausted, nil
	default:
		return "", fmt.Errorf("invalid OAuth quota filter")
	}
}

// CreateAccountRequest 创建账号请求
type CreateAccountRequest struct {
	Name               string         `json:"name"`
	Notes              *string        `json:"notes"`
	Platform           string         `json:"platform"`
	Type               string         `json:"type"`
	Credentials        map[string]any `json:"credentials"`
	Extra              map[string]any `json:"extra"`
	ProxyID            *int64         `json:"proxy_id"`
	Concurrency        int            `json:"concurrency"`
	Priority           int            `json:"priority"`
	GroupIDs           []int64        `json:"group_ids"`
	ExpiresAt          *time.Time     `json:"expires_at"`
	AutoPauseOnExpired *bool          `json:"auto_pause_on_expired"`
}

// UpdateAccountRequest 更新账号请求
type UpdateAccountRequest struct {
	Name               *string         `json:"name"`
	Notes              *string         `json:"notes"`
	Credentials        *map[string]any `json:"credentials"`
	Extra              *map[string]any `json:"extra"`
	ProxyID            *int64          `json:"proxy_id"`
	Concurrency        *int            `json:"concurrency"`
	Priority           *int            `json:"priority"`
	Status             *string         `json:"status"`
	GroupIDs           *[]int64        `json:"group_ids"`
	ExpiresAt          *time.Time      `json:"expires_at"`
	AutoPauseOnExpired *bool           `json:"auto_pause_on_expired"`
}

// AccountService 账号管理服务
type AccountService struct {
	accountRepo         ports.AccountRepository
	groupRepo           ports.GroupRepository
	runtimeStateCleaner ports.AccountRuntimeStateCleaner
}

type groupExistenceBatchChecker interface {
	ExistsByIDs(ctx context.Context, ids []int64) (map[int64]bool, error)
}

// NewAccountService 创建账号服务实例
func NewAccountService(accountRepo ports.AccountRepository, groupRepo ports.GroupRepository, cleaners ...ports.AccountRuntimeStateCleaner) *AccountService {
	service := &AccountService{
		accountRepo: accountRepo,
		groupRepo:   groupRepo,
	}
	if len(cleaners) > 0 {
		service.runtimeStateCleaner = cleaners[0]
	}
	return service
}

// Create 创建账号
func (s *AccountService) Create(ctx context.Context, req CreateAccountRequest) (*domain.Account, error) {
	if req.Platform == domain.PlatformTypeSafe && req.Type != domain.AccountTypeAPIKey {
		return nil, errors.New("typesafe accounts only support apikey credentials")
	}
	// 验证分组是否存在（如果指定了分组）
	if len(req.GroupIDs) > 0 {
		if err := s.validateGroupIDsExist(ctx, req.GroupIDs); err != nil {
			return nil, err
		}
	}

	// 创建账号
	account := &domain.Account{
		Name:        req.Name,
		Notes:       NormalizeAccountNotes(req.Notes),
		Platform:    req.Platform,
		Type:        req.Type,
		Credentials: req.Credentials,
		Extra:       req.Extra,
		ProxyID:     req.ProxyID,
		Concurrency: req.Concurrency,
		Priority:    req.Priority,
		Status:      domain.StatusActive,
		ExpiresAt:   req.ExpiresAt,
	}
	if req.AutoPauseOnExpired != nil {
		account.AutoPauseOnExpired = *req.AutoPauseOnExpired
	} else {
		account.AutoPauseOnExpired = true
	}

	if err := s.accountRepo.Create(ctx, account); err != nil {
		return nil, fmt.Errorf("create account: %w", err)
	}

	// require_oauth_only 检查：apikey 类型账号不可加入限制分组
	if account.Type == domain.AccountTypeAPIKey && len(req.GroupIDs) > 0 {
		for _, gid := range req.GroupIDs {
			g, err := s.groupRepo.GetByID(ctx, gid)
			if err != nil {
				return nil, err
			}
			if g.RequireOAuthOnly && approuting.IsConcreteRequestPlatform(g.Platform) {
				return nil, fmt.Errorf("分组 [%s] 仅允许 OAuth 账号，apikey 类型账号无法加入", g.Name)
			}
		}
	}

	// 绑定分组
	if len(req.GroupIDs) > 0 {
		if err := s.accountRepo.BindGroups(ctx, account.ID, req.GroupIDs); err != nil {
			return nil, fmt.Errorf("bind groups: %w", err)
		}
	}

	return account, nil
}

// GetByID 根据ID获取账号
func (s *AccountService) GetByID(ctx context.Context, id int64) (*domain.Account, error) {
	account, err := s.accountRepo.GetByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("get account: %w", err)
	}
	return account, nil
}

// List 获取账号列表
func (s *AccountService) List(ctx context.Context, params pagination.PaginationParams) ([]domain.Account, *pagination.PaginationResult, error) {
	accounts, pagination, err := s.accountRepo.List(ctx, params)
	if err != nil {
		return nil, nil, fmt.Errorf("list accounts: %w", err)
	}
	return accounts, pagination, nil
}

// ListByPlatform 根据平台获取账号列表
func (s *AccountService) ListByPlatform(ctx context.Context, platform string) ([]domain.Account, error) {
	accounts, err := s.accountRepo.ListByPlatform(ctx, platform)
	if err != nil {
		return nil, fmt.Errorf("list accounts by platform: %w", err)
	}
	return accounts, nil
}

// ListByGroup 根据分组获取账号列表
func (s *AccountService) ListByGroup(ctx context.Context, groupID int64) ([]domain.Account, error) {
	accounts, err := s.accountRepo.ListByGroup(ctx, groupID)
	if err != nil {
		return nil, fmt.Errorf("list accounts by group: %w", err)
	}
	return accounts, nil
}

// Update 更新账号
func (s *AccountService) Update(ctx context.Context, id int64, req UpdateAccountRequest) (*domain.Account, error) {
	account, err := s.accountRepo.GetByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("get account: %w", err)
	}

	// 更新字段
	if req.Name != nil {
		account.Name = *req.Name
	}
	if req.Notes != nil {
		account.Notes = NormalizeAccountNotes(req.Notes)
	}

	if req.Credentials != nil {
		account.Credentials = *req.Credentials
	}

	if req.Extra != nil {
		extra := make(map[string]any, len(*req.Extra))
		for key, value := range *req.Extra {
			extra[key] = value
		}
		delete(extra, appsettings.OllamaCloudUsageSessionExtraKey)
		delete(extra, appsettings.OllamaCloudUsageAutoRefreshExtraKey)
		delete(extra, appsettings.OllamaCloudUsageSnapshotExtraKey)
		// OAuth model capability snapshots are maintained by the background
		// synchronizer, not by the account form. Preserve the latest known-good
		// values when an older frontend submits a full Extra replacement that
		// does not include these server-managed keys.
		for _, key := range []string{
			domain.OAuthSupportedModelsExtraKey,
			openaiupstream.OAuthSupportedModelsSyncedAtExtraKey,
			domain.OpenAIOAuthSupportedModelsExtraKey,
			OpenAIOAuthSupportedModelsSyncedAtExtraKey,
			gatewaycore.OpenAILocationPersistentOffsetExtraKey,
		} {
			if _, submitted := extra[key]; submitted {
				continue
			}
			if value, exists := account.Extra[key]; exists && value != nil {
				extra[key] = value
			}
		}
		account.Extra = extra
	}

	if req.ProxyID != nil {
		account.ProxyID = req.ProxyID
	}

	if req.Concurrency != nil {
		account.Concurrency = *req.Concurrency
	}

	if req.Priority != nil {
		account.Priority = *req.Priority
	}

	if req.Status != nil {
		account.Status = *req.Status
	}
	if req.ExpiresAt != nil {
		account.ExpiresAt = req.ExpiresAt
	}
	if req.AutoPauseOnExpired != nil {
		account.AutoPauseOnExpired = *req.AutoPauseOnExpired
	}

	// 先验证分组是否存在（在任何写操作之前）
	if req.GroupIDs != nil {
		if err := s.validateGroupIDsExist(ctx, *req.GroupIDs); err != nil {
			return nil, err
		}
	}

	// 执行更新
	if err := s.accountRepo.Update(ctx, account); err != nil {
		return nil, fmt.Errorf("update account: %w", err)
	}

	// require_oauth_only 检查
	if account.Type == domain.AccountTypeAPIKey && req.GroupIDs != nil {
		for _, gid := range *req.GroupIDs {
			g, err := s.groupRepo.GetByID(ctx, gid)
			if err != nil {
				return nil, err
			}
			if g.RequireOAuthOnly && approuting.IsConcreteRequestPlatform(g.Platform) {
				return nil, fmt.Errorf("分组 [%s] 仅允许 OAuth 账号，apikey 类型账号无法加入", g.Name)
			}
		}
	}

	// 绑定分组
	if req.GroupIDs != nil {
		if err := s.accountRepo.BindGroups(ctx, account.ID, *req.GroupIDs); err != nil {
			return nil, fmt.Errorf("bind groups: %w", err)
		}
	}

	return account, nil
}

// Delete 删除账号
// 优化：使用 ExistsByID 替代 GetByID 进行存在性检查，
// 避免加载完整账号对象及其关联数据，提升删除操作的性能
func (s *AccountService) Delete(ctx context.Context, id int64) error {
	// 使用轻量级的存在性检查，而非加载完整账号对象
	exists, err := s.accountRepo.ExistsByID(ctx, id)
	if err != nil {
		return fmt.Errorf("check account: %w", err)
	}
	// 明确返回账号不存在错误，便于调用方区分错误类型
	if !exists {
		return domain.ErrAccountNotFound
	}

	// 注意:此处不级联删除 spark 影子账号。当前唯一的后台删除入口走 AdminService.DeleteAccount
	// (已 ListShadowsByParent 先删影子再删母)。本方法目前无删除调用方;若未来有调用方经此
	// 删除母账号,需在此补级联,否则会留下孤儿影子(外审第6轮 P3:当前不可达,记为残留)。
	if err := s.accountRepo.Delete(ctx, id); err != nil {
		return fmt.Errorf("delete account: %w", err)
	}
	if s.runtimeStateCleaner != nil {
		s.runtimeStateCleaner.DeleteAccountRuntimeState(id)
	}

	return nil
}

func (s *AccountService) validateGroupIDsExist(ctx context.Context, groupIDs []int64) error {
	if len(groupIDs) == 0 {
		return nil
	}
	if s.groupRepo == nil {
		return fmt.Errorf("group repository not configured")
	}

	if batchChecker, ok := s.groupRepo.(groupExistenceBatchChecker); ok {
		existsByID, err := batchChecker.ExistsByIDs(ctx, groupIDs)
		if err != nil {
			return fmt.Errorf("check groups exists: %w", err)
		}
		for _, groupID := range groupIDs {
			if groupID <= 0 {
				return fmt.Errorf("get group: %w", domain.ErrGroupNotFound)
			}
			if !existsByID[groupID] {
				return fmt.Errorf("get group: %w", domain.ErrGroupNotFound)
			}
		}
		return nil
	}

	for _, groupID := range groupIDs {
		_, err := s.groupRepo.GetByID(ctx, groupID)
		if err != nil {
			return fmt.Errorf("get group: %w", err)
		}
	}
	return nil
}

// UpdateStatus 更新账号状态
func (s *AccountService) UpdateStatus(ctx context.Context, id int64, status string, errorMessage string) error {
	account, err := s.accountRepo.GetByID(ctx, id)
	if err != nil {
		return fmt.Errorf("get account: %w", err)
	}

	account.Status = status
	account.ErrorMessage = errorMessage

	if err := s.accountRepo.Update(ctx, account); err != nil {
		return fmt.Errorf("update account: %w", err)
	}

	return nil
}

// UpdateLastUsed 更新最后使用时间
func (s *AccountService) UpdateLastUsed(ctx context.Context, id int64) error {
	if err := s.accountRepo.UpdateLastUsed(ctx, id); err != nil {
		return fmt.Errorf("update last used: %w", err)
	}
	return nil
}

// GetCredential 获取账号凭证（安全访问）
func (s *AccountService) GetCredential(ctx context.Context, id int64, key string) (string, error) {
	account, err := s.accountRepo.GetByID(ctx, id)
	if err != nil {
		return "", fmt.Errorf("get account: %w", err)
	}

	return account.GetCredential(key), nil
}

// TestCredentials 测试账号凭证是否有效（需要实现具体平台的测试逻辑）
func (s *AccountService) TestCredentials(ctx context.Context, id int64) error {
	account, err := s.accountRepo.GetByID(ctx, id)
	if err != nil {
		return fmt.Errorf("get account: %w", err)
	}

	// 根据平台执行不同的测试逻辑
	switch account.Platform {
	case domain.PlatformAnthropic:
		// TODO: 测试Anthropic API凭证
		return nil
	case domain.PlatformOpenAI:
		// TODO: 测试OpenAI API凭证
		return nil
	case domain.PlatformGemini:
		// TODO: 测试Gemini API凭证
		return nil
	case domain.PlatformGrok, domain.PlatformKimi, domain.PlatformZhipu, domain.PlatformDeepseek, domain.PlatformMiniMax, domain.PlatformOpenCodeGo, domain.PlatformCommandCode, domain.PlatformCline, domain.PlatformMultimodal:
		// Grok OAuth credentials are validated via token exchange/refresh and request-path probes.
		return nil
	default:
		return fmt.Errorf("unsupported platform: %s", account.Platform)
	}
}

// External capabilities consumed by account use cases.
type AccountAntigravityGateway interface {
	GetAccessTokenForAccount(ctx context.Context, account *domain.Account) (string, error)
	HasTokenProvider() bool
	TestConnectionWithPrompt(ctx context.Context, account *domain.Account, modelID string, prompt string) (*domain.TestConnectionResult, error)
}

type AccountAntigravityQuotaFetcher interface {
	CanFetch(account *domain.Account) bool
	FetchQuota(ctx context.Context, account *domain.Account, proxyURL string) (*domain.QuotaResult, error)
	GetProxyURL(ctx context.Context, account *domain.Account) string
}

type AccountClaudeTokenProvider interface {
	GetAccessToken(ctx context.Context, account *domain.Account) (string, error)
}

type AccountGeminiQuotaReader interface {
	QuotaForAccount(ctx context.Context, account *domain.Account) (domain.GeminiQuota, bool)
}

type AccountGeminiTokenProvider interface {
	GetAccessToken(ctx context.Context, account *domain.Account) (string, error)
}

type AccountGrokBillingReader interface {
	ProbeBilling(ctx context.Context, accountID int64) (*grokupstream.GrokQuotaProbeResult, error)
}

type AccountGrokQuotaReader interface {
	BuildUsageInfo(account *domain.Account) *domain.UsageInfo
}

type AccountGrokTokenProvider interface {
	GetAccessTokenForManualTest(ctx context.Context, account *domain.Account) (string, error)
}

type AccountOAuthGatewayLimiter interface {
	AdmitOpenAIOAuthGatewayModelRequest(ctx context.Context, account *domain.Account) error
}

type AccountOpenAIQuotaReader interface {
	QueryUsage(ctx context.Context, accountID int64) (*gatewayprotocol.OpenAIQuotaUsage, error)
}

type AccountQuotaResetAutoEnabler interface {
	AutoEnableOpenAIAccountsAfterQuotaReset(ctx context.Context, now time.Time) (int, error)
}

type AccountRedemptionCoordinator interface {
	Execute(ctx context.Context, opts idempotency.IdempotencyExecuteOptions, execute func(context.Context) (any, error)) (*idempotency.IdempotencyExecuteResult, error)
	Repository() ports.IdempotencyRepository
}

type AccountTLSProfileResolver interface {
	ResolveTLSProfile(account *domain.Account) *tlsfingerprint.Profile
	SetCodexSimulationSettingService(settingService accounttransport.TLSRuntimeSettingsReader)
}

type AccountTestRecoveryUpdater interface {
	RecoverAccountAfterSuccessfulTest(ctx context.Context, accountID int64) (*appscheduler.SuccessfulTestRecoveryResult, error)
}

type AccountTestSettingsReader interface {
	gatewaycore.GatewaySettingsReader
}

type AccountTestTLSProfileService interface {
	ResolveTLSProfile(account *domain.Account) *tlsfingerprint.Profile
	SetCodexSimulationSettingService(settingService accounttransport.TLSRuntimeSettingsReader)
}

type AccountUsageSettingsReader interface {
	GetOpenAIOAuthForceRelaySettings(context.Context) (bool, string, error)
}

type UpstreamBillingSettings interface {
	GetUpstreamBillingProbeSettings(ctx context.Context) (*appsettings.UpstreamBillingProbeSettings, error)
	SetUpstreamBillingProbeSettings(ctx context.Context, settings *appsettings.UpstreamBillingProbeSettings) error
}
