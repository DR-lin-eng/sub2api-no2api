package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/pagination"
)

const (
	ContentModerationModeOff      = "off"
	ContentModerationModeObserve  = "observe"
	ContentModerationModePreBlock = "pre_block"

	// ContentModerationEngineOpenAI is the default OpenAI-compatible /v1/moderations engine.
	ContentModerationEngineOpenAI   = "openai"
	ContentModerationEngineTypeSafe = "typesafe"

	contentModerationAPIKeysModeAppend  = "append"
	contentModerationAPIKeysModeReplace = "replace"

	ContentModerationActionAllow        = "allow"
	ContentModerationActionBlock        = "block"
	ContentModerationActionHashBlock    = "hash_block"
	ContentModerationActionKeywordBlock = "keyword_block"
	ContentModerationActionError        = "error"
	ContentModerationActionImageSafety  = "image_safety"
	ContentModerationActionCyberPolicy  = "cyber_policy" // cyber_policy 硬阻断的风控日志 action（封号计数排除按此值过滤）

	contentModerationKeywordCategory = "keyword"

	ContentModerationKeywordModeKeywordOnly   = "keyword_only"
	ContentModerationKeywordModeKeywordAndAPI = "keyword_and_api"
	ContentModerationKeywordModeAPIOnly       = "api_only"

	ContentModerationModelFilterAll     = "all"
	ContentModerationModelFilterInclude = "include"
	ContentModerationModelFilterExclude = "exclude"

	ContentModerationProtocolAnthropicMessages = "anthropic_messages"
	ContentModerationProtocolOpenAIResponses   = "openai_responses"
	ContentModerationProtocolOpenAIChat        = "openai_chat_completions"
	ContentModerationProtocolGemini            = "gemini"
	ContentModerationProtocolOpenAIImages      = "openai_images"
	ContentModerationProtocolTypeSafeSystemOne = "typesafe_systemone"

	defaultContentModerationBaseURL   = "https://api.openai.com"
	defaultContentModerationModel     = "omni-moderation-latest"
	defaultContentModerationTimeoutMS = 3000
	maxContentModerationTimeoutMS     = 30000
	maxModerationInputRunes           = 12000
	maxModerationExcerptRunes         = 240

	defaultContentModerationWorkerCount          = 4
	maxContentModerationWorkerCount              = 32
	defaultContentModerationQueueSize            = 32768
	maxContentModerationQueueSize                = 100000
	defaultContentModerationBanThreshold         = 10
	defaultContentModerationViolationWindowHours = 720
	defaultContentModerationBlockHTTPStatus      = http.StatusForbidden
	defaultContentModerationBlockMessage         = "内容审计命中风险规则，请调整输入后重试"
	defaultContentModerationRetryCount           = 2
	maxContentModerationRetryCount               = 5
	defaultContentModerationHitRetentionDays     = 180
	defaultContentModerationNonHitRetentionDays  = 3
	maxContentModerationRetentionDays            = 3650
	maxContentModerationNonHitRetentionDays      = 3
	contentModerationKeyRateLimitFreezeDuration  = time.Minute
	contentModerationKeyAuthFreezeDuration       = 10 * time.Minute
	contentModerationKeyHTTPErrorFreezeDuration  = 10 * time.Second
	maxContentModerationInputImages              = 1
	maxContentModerationTestImages               = maxContentModerationInputImages
	maxContentModerationTestImageBytes           = 8 * 1024 * 1024
	maxContentModerationTestImageDataURLBytes    = 12 * 1024 * 1024
	maxContentModerationBlockedKeywords          = 10000
	maxContentModerationBlockedKeywordRunes      = 200
	maxContentModerationModelFilterModels        = 1000
	maxContentModerationModelFilterRunes         = 200

	contentModerationCleanupInterval = 24 * time.Hour
	contentModerationCleanupTimeout  = 30 * time.Minute
	contentModerationCleanupDelay    = 5 * time.Minute

	contentModerationRuntimeCacheTTL       = time.Second
	contentModerationRuntimeRefreshTimeout = 5 * time.Second
)

var contentModerationCategoryOrder = []string{
	"harassment",
	"harassment/threatening",
	"hate",
	"hate/threatening",
	"illicit",
	"illicit/violent",
	"self-harm",
	"self-harm/intent",
	"self-harm/instructions",
	"sexual",
	"sexual/minors",
	"violence",
	"violence/graphic",
}

func ContentModerationDefaultThresholds() map[string]float64 {
	return map[string]float64{
		"harassment":             0.98,
		"harassment/threatening": 0.90,
		"hate":                   0.65,
		"hate/threatening":       0.65,
		"illicit":                0.95,
		"illicit/violent":        0.95,
		"self-harm":              0.65,
		"self-harm/intent":       0.85,
		"self-harm/instructions": 0.65,
		"sexual":                 0.65,
		"sexual/minors":          0.65,
		"violence":               0.95,
		"violence/graphic":       0.95,
	}
}

func ContentModerationCategories() []string {
	out := make([]string, len(contentModerationCategoryOrder))
	copy(out, contentModerationCategoryOrder)
	return out
}

type ContentModerationConfig struct {
	Enabled bool   `json:"enabled"`
	Mode    string `json:"mode"`
	Engine  string `json:"engine,omitempty"`
	// EngineProfiles keeps each engine's saved draft; the flat fields below
	// mirror the active engine so older binaries read the same settings.
	EngineProfiles       map[string]*ContentModerationEngineProfile `json:"engine_profiles,omitempty"`
	BaseURL              string                                     `json:"base_url"`
	Model                string                                     `json:"model"`
	ProxyID              *int64                                     `json:"proxy_id,omitempty"`
	APIKey               string                                     `json:"api_key,omitempty"`
	APIKeys              []string                                   `json:"api_keys,omitempty"`
	TimeoutMS            int                                        `json:"timeout_ms"`
	SampleRate           int                                        `json:"sample_rate"`
	AllGroups            bool                                       `json:"all_groups"`
	GroupIDs             []int64                                    `json:"group_ids"`
	RecordNonHits        bool                                       `json:"record_non_hits"`
	Thresholds           map[string]float64                         `json:"thresholds"`
	WorkerCount          int                                        `json:"worker_count"`
	QueueSize            int                                        `json:"queue_size"`
	BlockStatus          int                                        `json:"block_status"`
	BlockMessage         string                                     `json:"block_message"`
	EmailOnHit           bool                                       `json:"email_on_hit"`
	AutoBanEnabled       bool                                       `json:"auto_ban_enabled"`
	BanThreshold         int                                        `json:"ban_threshold"`
	ViolationWindowHours int                                        `json:"violation_window_hours"`
	RetryCount           int                                        `json:"retry_count"`
	HitRetentionDays     int                                        `json:"hit_retention_days"`
	NonHitRetentionDays  int                                        `json:"non_hit_retention_days"`
	PreHashCheckEnabled  bool                                       `json:"pre_hash_check_enabled"`
	BlockedKeywords      []string                                   `json:"blocked_keywords"`
	KeywordBlockingMode  string                                     `json:"keyword_blocking_mode"`
	ModelFilter          ContentModerationModelFilter               `json:"model_filter"`
	// CyberPolicyExcludeFromBanCount 为 true 时，cyber_policy 命中不参与自动封号计数：
	// 当次不判定封号，且历史 cyber 行在 CountFlaggedByUserSince 中被排除。
	// 默认 false（计入，与历史行为一致；旧配置 JSON 无此字段时反序列化为 false）。
	CyberPolicyExcludeFromBanCount bool `json:"cyber_policy_exclude_from_ban_count"`
}

type ContentModerationConfigView struct {
	Enabled                        bool                                    `json:"enabled"`
	Mode                           string                                  `json:"mode"`
	Engine                         string                                  `json:"engine"`
	EngineConfigs                  map[string]*ContentModerationConfigView `json:"engine_configs,omitempty"`
	BaseURL                        string                                  `json:"base_url"`
	Model                          string                                  `json:"model"`
	ProxyID                        *int64                                  `json:"proxy_id"`
	APIKeyConfigured               bool                                    `json:"api_key_configured"`
	APIKeyMasked                   string                                  `json:"api_key_masked"`
	APIKeyCount                    int                                     `json:"api_key_count"`
	APIKeyMasks                    []string                                `json:"api_key_masks"`
	APIKeyStatuses                 []ContentModerationAPIKeyStatus         `json:"api_key_statuses"`
	TimeoutMS                      int                                     `json:"timeout_ms"`
	SampleRate                     int                                     `json:"sample_rate"`
	AllGroups                      bool                                    `json:"all_groups"`
	GroupIDs                       []int64                                 `json:"group_ids"`
	RecordNonHits                  bool                                    `json:"record_non_hits"`
	Thresholds                     map[string]float64                      `json:"thresholds"`
	WorkerCount                    int                                     `json:"worker_count"`
	QueueSize                      int                                     `json:"queue_size"`
	BlockStatus                    int                                     `json:"block_status"`
	BlockMessage                   string                                  `json:"block_message"`
	EmailOnHit                     bool                                    `json:"email_on_hit"`
	AutoBanEnabled                 bool                                    `json:"auto_ban_enabled"`
	BanThreshold                   int                                     `json:"ban_threshold"`
	ViolationWindowHours           int                                     `json:"violation_window_hours"`
	RetryCount                     int                                     `json:"retry_count"`
	HitRetentionDays               int                                     `json:"hit_retention_days"`
	NonHitRetentionDays            int                                     `json:"non_hit_retention_days"`
	PreHashCheckEnabled            bool                                    `json:"pre_hash_check_enabled"`
	BlockedKeywords                []string                                `json:"blocked_keywords"`
	KeywordBlockingMode            string                                  `json:"keyword_blocking_mode"`
	ModelFilter                    ContentModerationModelFilter            `json:"model_filter"`
	CyberPolicyExcludeFromBanCount bool                                    `json:"cyber_policy_exclude_from_ban_count"`
}

type ContentModerationAPIKeyStatus struct {
	Index          int        `json:"index"`
	KeyHash        string     `json:"key_hash"`
	Masked         string     `json:"masked"`
	Status         string     `json:"status"`
	FailureCount   int        `json:"failure_count"`
	SuccessCount   int64      `json:"success_count"`
	LastError      string     `json:"last_error"`
	LastCheckedAt  *time.Time `json:"last_checked_at,omitempty"`
	FrozenUntil    *time.Time `json:"frozen_until,omitempty"`
	LastLatencyMS  int        `json:"last_latency_ms"`
	LastHTTPStatus int        `json:"last_http_status"`
	LastTested     bool       `json:"last_tested"`
	Configured     bool       `json:"configured"`
}

type ContentModerationAPIKeyLoad struct {
	Index          int    `json:"index"`
	KeyHash        string `json:"key_hash"`
	Masked         string `json:"masked"`
	Status         string `json:"status"`
	Active         int64  `json:"active"`
	Total          int64  `json:"total"`
	Success        int64  `json:"success"`
	Errors         int64  `json:"errors"`
	AvgLatencyMS   int64  `json:"avg_latency_ms"`
	LastLatencyMS  int    `json:"last_latency_ms"`
	LastHTTPStatus int    `json:"last_http_status"`
}

type TestContentModerationAPIKeysInput struct {
	// Engine selects a saved engine profile for this test; empty uses the active engine.
	Engine     string              `json:"engine"`
	Thresholds *map[string]float64 `json:"thresholds"`
	APIKeys    []string            `json:"api_keys"`
	BaseURL    string              `json:"base_url"`
	Model      string              `json:"model"`
	TimeoutMS  int                 `json:"timeout_ms"`
	// ProxyID nil keeps the saved proxy, non-positive forces a direct test, and positive selects a proxy.
	ProxyID *int64   `json:"proxy_id"`
	Prompt  string   `json:"prompt"`
	Images  []string `json:"images"`
}

type TestContentModerationAPIKeysResult struct {
	Items       []ContentModerationAPIKeyStatus   `json:"items"`
	AuditResult *ContentModerationTestAuditResult `json:"audit_result,omitempty"`
	ImageCount  int                               `json:"image_count"`
}

type ContentModerationTestAuditResult struct {
	EngineMeta      *ContentModerationEngineMeta `json:"engine_meta,omitempty"`
	Flagged         bool                         `json:"flagged"`
	HighestCategory string                       `json:"highest_category"`
	HighestScore    float64                      `json:"highest_score"`
	CompositeScore  float64                      `json:"composite_score"`
	CategoryScores  map[string]float64           `json:"category_scores"`
	Thresholds      map[string]float64           `json:"thresholds"`
}

type UpdateContentModerationConfigInput struct {
	Enabled *bool   `json:"enabled"`
	Mode    *string `json:"mode"`
	Engine  *string `json:"engine"`
	// EngineConfigs patches per-engine drafts; flat fields patch the active engine.
	EngineConfigs map[string]UpdateContentModerationEngineInput `json:"engine_configs"`
	BaseURL       *string                                       `json:"base_url"`
	Model         *string                                       `json:"model"`
	// ProxyID nil leaves the setting unchanged, non-positive clears it, and positive selects a proxy.
	ProxyID                        *int64                        `json:"proxy_id"`
	APIKey                         *string                       `json:"api_key"`
	APIKeys                        *[]string                     `json:"api_keys"`
	APIKeysMode                    string                        `json:"api_keys_mode"`
	DeleteAPIKeyHashes             *[]string                     `json:"delete_api_key_hashes"`
	ClearAPIKey                    bool                          `json:"clear_api_key"`
	TimeoutMS                      *int                          `json:"timeout_ms"`
	SampleRate                     *int                          `json:"sample_rate"`
	AllGroups                      *bool                         `json:"all_groups"`
	GroupIDs                       *[]int64                      `json:"group_ids"`
	RecordNonHits                  *bool                         `json:"record_non_hits"`
	Thresholds                     *map[string]float64           `json:"thresholds"`
	WorkerCount                    *int                          `json:"worker_count"`
	QueueSize                      *int                          `json:"queue_size"`
	BlockStatus                    *int                          `json:"block_status"`
	BlockMessage                   *string                       `json:"block_message"`
	EmailOnHit                     *bool                         `json:"email_on_hit"`
	AutoBanEnabled                 *bool                         `json:"auto_ban_enabled"`
	BanThreshold                   *int                          `json:"ban_threshold"`
	ViolationWindowHours           *int                          `json:"violation_window_hours"`
	RetryCount                     *int                          `json:"retry_count"`
	HitRetentionDays               *int                          `json:"hit_retention_days"`
	NonHitRetentionDays            *int                          `json:"non_hit_retention_days"`
	PreHashCheckEnabled            *bool                         `json:"pre_hash_check_enabled"`
	BlockedKeywords                *[]string                     `json:"blocked_keywords"`
	KeywordBlockingMode            *string                       `json:"keyword_blocking_mode"`
	ModelFilter                    *ContentModerationModelFilter `json:"model_filter"`
	CyberPolicyExcludeFromBanCount *bool                         `json:"cyber_policy_exclude_from_ban_count"`
}

type ContentModerationModelFilter struct {
	Type   string   `json:"type"`
	Models []string `json:"models"`
}

type ContentModerationCheckInput struct {
	riskControlLogOnly bool // captured at admission so async tasks keep the decision
	RequestID          string
	UserID             int64
	UserEmail          string
	APIKeyID           int64
	APIKeyName         string
	GroupID            *int64
	GroupName          string
	Endpoint           string
	Provider           string
	Model              string
	Protocol           string
	Body               []byte
}

type ContentModerationInput struct {
	Text   string
	Images []string
}

func (in *ContentModerationInput) Normalize() {
	if in == nil {
		return
	}
	in.Text = trimRunes(normalizeContentModerationText(in.Text), maxModerationInputRunes)
	in.Images = normalizeModerationImages(in.Images)
}

func (in ContentModerationInput) IsEmpty() bool {
	return strings.TrimSpace(in.Text) == "" && len(in.Images) == 0
}

func (in ContentModerationInput) ModerationInput() any {
	images := limitContentModerationImages(in.Images)
	if len(images) == 0 {
		return in.Text
	}
	parts := make([]moderationAPIInputPart, 0, len(images)+1)
	if strings.TrimSpace(in.Text) != "" {
		parts = append(parts, moderationAPIInputPart{Type: "text", Text: in.Text})
	}
	for _, image := range images {
		parts = append(parts, moderationAPIInputPart{
			Type:     "image_url",
			ImageURL: &moderationAPIImageURLRef{URL: image},
		})
	}
	return parts
}

func (in ContentModerationInput) ExcerptText() string {
	return in.Text
}

func (in ContentModerationInput) Hash() string {
	h := sha256.New()
	_, _ = h.Write([]byte("text:"))
	_, _ = h.Write([]byte(in.Text))
	for _, image := range in.Images {
		imageHash := sha256.Sum256([]byte(image))
		_, _ = h.Write([]byte("\nimage:"))
		_, _ = h.Write([]byte(hex.EncodeToString(imageHash[:])))
	}
	return hex.EncodeToString(h.Sum(nil))
}

type ContentModerationDecision struct {
	Allowed         bool               `json:"allowed"`
	Blocked         bool               `json:"blocked"`
	Flagged         bool               `json:"flagged"`
	Message         string             `json:"message"`
	StatusCode      int                `json:"status_code"`
	InputHash       string             `json:"input_hash,omitempty"`
	HighestCategory string             `json:"highest_category"`
	HighestScore    float64            `json:"highest_score"`
	CategoryScores  map[string]float64 `json:"category_scores"`
	Action          string             `json:"action"`
}

type ContentModerationLog struct {
	ID                int64                        `json:"id"`
	RequestID         string                       `json:"request_id"`
	UserID            *int64                       `json:"user_id,omitempty"`
	UserEmail         string                       `json:"user_email"`
	APIKeyID          *int64                       `json:"api_key_id,omitempty"`
	APIKeyName        string                       `json:"api_key_name"`
	GroupID           *int64                       `json:"group_id,omitempty"`
	GroupName         string                       `json:"group_name"`
	Endpoint          string                       `json:"endpoint"`
	Provider          string                       `json:"provider"`
	Model             string                       `json:"model"`
	Mode              string                       `json:"mode"`
	Action            string                       `json:"action"`
	Flagged           bool                         `json:"flagged"`
	HighestCategory   string                       `json:"highest_category"`
	HighestScore      float64                      `json:"highest_score"`
	MatchedKeyword    string                       `json:"matched_keyword"`
	CategoryScores    map[string]float64           `json:"category_scores"`
	ThresholdSnapshot map[string]float64           `json:"threshold_snapshot"`
	InputExcerpt      string                       `json:"input_excerpt"`
	UpstreamLatencyMS *int                         `json:"upstream_latency_ms,omitempty"`
	Error             string                       `json:"error"`
	ViolationCount    int                          `json:"violation_count"`
	AutoBanned        bool                         `json:"auto_banned"`
	EmailSent         bool                         `json:"email_sent"`
	UserStatus        string                       `json:"user_status"`
	QueueDelayMS      *int                         `json:"queue_delay_ms,omitempty"`
	EngineMeta        *ContentModerationEngineMeta `json:"engine_meta,omitempty"`
	CreatedAt         time.Time                    `json:"created_at"`
}

type ContentModerationLogFilter struct {
	Pagination pagination.PaginationParams
	Result     string
	GroupID    *int64
	Endpoint   string
	Search     string
	From       *time.Time
	To         *time.Time
}

type ContentModerationCleanupResult struct {
	DeletedHit    int64     `json:"deleted_hit"`
	DeletedNonHit int64     `json:"deleted_non_hit"`
	FinishedAt    time.Time `json:"finished_at"`
}

type ContentModerationRuntimeStatus struct {
	Enabled                      bool                            `json:"enabled"`
	RiskControlEnabled           bool                            `json:"risk_control_enabled"`
	Mode                         string                          `json:"mode"`
	WorkerCount                  int                             `json:"worker_count"`
	MaxWorkers                   int                             `json:"max_workers"`
	ActiveWorkers                int                             `json:"active_workers"`
	IdleWorkers                  int                             `json:"idle_workers"`
	QueueSize                    int                             `json:"queue_size"`
	QueueLength                  int                             `json:"queue_length"`
	QueueUsagePercent            float64                         `json:"queue_usage_percent"`
	Enqueued                     int64                           `json:"enqueued"`
	Dropped                      int64                           `json:"dropped"`
	Processed                    int64                           `json:"processed"`
	Errors                       int64                           `json:"errors"`
	PreBlockActive               int                             `json:"pre_block_active"`
	PreBlockChecked              int64                           `json:"pre_block_checked"`
	PreBlockAllowed              int64                           `json:"pre_block_allowed"`
	PreBlockBlocked              int64                           `json:"pre_block_blocked"`
	PreBlockErrors               int64                           `json:"pre_block_errors"`
	PreBlockAvgLatencyMS         int64                           `json:"pre_block_avg_latency_ms"`
	PreBlockAPIKeyActive         int64                           `json:"pre_block_api_key_active"`
	PreBlockAPIKeyAvailableCount int64                           `json:"pre_block_api_key_available_count"`
	PreBlockAPIKeyTotalCalls     int64                           `json:"pre_block_api_key_total_calls"`
	PreBlockAPIKeyLoads          []ContentModerationAPIKeyLoad   `json:"pre_block_api_key_loads"`
	APIKeyStatuses               []ContentModerationAPIKeyStatus `json:"api_key_statuses"`
	FlaggedHashCount             int64                           `json:"flagged_hash_count"`
	LastCleanupAt                *time.Time                      `json:"last_cleanup_at,omitempty"`
	LastCleanupDeletedHit        int64                           `json:"last_cleanup_deleted_hit"`
	LastCleanupDeletedNonHit     int64                           `json:"last_cleanup_deleted_non_hit"`
}

type ContentModerationUnbanUserResult struct {
	UserID int64  `json:"user_id"`
	Status string `json:"status"`
}

type ContentModerationDeleteHashResult struct {
	InputHash string `json:"input_hash"`
	Deleted   bool   `json:"deleted"`
}

type ContentModerationClearHashesResult struct {
	Deleted int64 `json:"deleted"`
}

type ContentModerationRepository interface {
	CreateLog(ctx context.Context, log *ContentModerationLog) error
	ListLogs(ctx context.Context, filter ContentModerationLogFilter) ([]ContentModerationLog, *pagination.PaginationResult, error)
	// CountFlaggedByUserSince 统计窗口内计入封号的违规次数（排除 hash_block；
	// excludeCyberPolicy 为 true 时额外排除 cyber_policy 行）。
	CountFlaggedByUserSince(ctx context.Context, userID int64, since time.Time, excludeCyberPolicy bool) (int, error)
	CleanupExpiredLogs(ctx context.Context, hitBefore time.Time, nonHitBefore time.Time) (*ContentModerationCleanupResult, error)
	// UpdateLogEmailSent 回写邮件发送结果（F7：CreateLog 先行后补 EmailSent）。
	UpdateLogEmailSent(ctx context.Context, id int64, sent bool) error
}

type ContentModerationHashCache interface {
	RecordFlaggedInputHash(ctx context.Context, inputHash string) error
	HasFlaggedInputHash(ctx context.Context, inputHash string) (bool, error)
	DeleteFlaggedInputHash(ctx context.Context, inputHash string) (bool, error)
	ClearFlaggedInputHashes(ctx context.Context) (int64, error)
	CountFlaggedInputHashes(ctx context.Context) (int64, error)
}

type ContentModerationService struct {
	settingRepo              SettingRepository
	repo                     ContentModerationRepository
	hashCache                ContentModerationHashCache
	groupRepo                GroupRepository
	userRepo                 UserRepository
	proxyRepo                ProxyRepository
	authCacheInvalidator     APIKeyAuthCacheInvalidator
	emailService             *EmailService
	httpClient               *http.Client
	moderationProxyCache     atomic.Pointer[moderationProxyURLCacheEntry]
	asyncMu                  sync.Mutex
	asyncBuf                 []*contentModerationTask
	asyncHead                int
	asyncSize                int
	asyncNotify              chan struct{}
	lifecycleCtx             context.Context
	lifecycleCancel          context.CancelFunc
	workerMu                 sync.Mutex
	workerCancels            map[int]context.CancelFunc
	workerWG                 sync.WaitGroup
	stopOnce                 sync.Once
	stopped                  atomic.Bool
	apiKeyCursor             atomic.Uint64
	asyncActive              atomic.Int64
	asyncEnqueued            atomic.Int64
	asyncDropped             atomic.Int64
	asyncProcessed           atomic.Int64
	asyncErrors              atomic.Int64
	preBlockActive           atomic.Int64
	preBlockChecked          atomic.Int64
	preBlockAllowed          atomic.Int64
	preBlockBlocked          atomic.Int64
	preBlockErrors           atomic.Int64
	preBlockLatencyTotalMS   atomic.Int64
	lastCleanupUnix          atomic.Int64
	lastCleanupDeletedHit    atomic.Int64
	lastCleanupDeletedNonHit atomic.Int64
	runtimeSnapshot          atomic.Pointer[contentModerationRuntimeSnapshot]
	runtimeRefreshMu         sync.Mutex
	runtimeCacheTTL          time.Duration
	runtimeRefreshRetryAt    atomic.Int64
	keyHealthMu              sync.Mutex
	keyHealth                map[string]*contentModerationKeyHealth
}

type contentModerationRuntimeSnapshot struct {
	riskControlEnabled bool
	config             *ContentModerationConfig
	keywordMatcher     *contentModerationKeywordMatcher
	allowlistedUsers   map[int64]struct{}
	configDigest       [sha256.Size]byte
	loadedAt           time.Time
}

type contentModerationTask struct {
	input            ContentModerationCheckInput
	content          ContentModerationInput
	inputHash        string
	log              *ContentModerationLog
	config           *ContentModerationConfig
	recordHash       bool
	applySideEffects bool
	enqueuedAt       time.Time
}

type contentModerationKeyHealth struct {
	Hash           string
	Masked         string
	FailureCount   int
	SuccessCount   int64
	LastError      string
	LastCheckedAt  time.Time
	FrozenUntil    time.Time
	LastLatencyMS  int
	LastHTTPStatus int
	LastTested     bool
	SyncActive     int64
	SyncTotal      int64
	SyncSuccess    int64
	SyncErrors     int64
	SyncLatencyMS  int64
}
