package config

import (
	"strings"
	"sync/atomic"

	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/rasp"
)

// IPv6EgressConfig holds deployment prerequisites for account-scoped source
// IPv6 routing. The live enable/disable decision is persisted by the
// administrator settings service; Enabled is retained as a bootstrap default.
type IPv6EgressConfig struct {
	Enabled                  bool   `mapstructure:"enabled"`
	AllocationSecret         string `mapstructure:"allocation_secret"`
	FreeBind                 bool   `mapstructure:"freebind"`
	ReconcileIntervalSeconds int    `mapstructure:"reconcile_interval_seconds"`
	ProbeURL                 string `mapstructure:"probe_url"`
	ProbeTimeoutSeconds      int    `mapstructure:"probe_timeout_seconds"`
	ControlEnabled           bool   `mapstructure:"control_enabled"`
	ControlDir               string `mapstructure:"control_dir"`
	ControlAgentStaleSeconds int    `mapstructure:"control_agent_stale_seconds"`

	// runtimeEnabled/runtimeEnabledSet are deliberately separate from Enabled.
	// Enabled is retained as a deployment-era bootstrap default for rolling
	// upgrades; the administrator setting is the authoritative live switch.
	runtimeEnabled    atomic.Bool
	runtimeEnabledSet atomic.Bool
}

// IsEnabled reports the effective administrator-controlled switch. Before the
// persisted setting has been read it falls back to the legacy config value so
// existing deployments keep their previous behavior during startup.
func (c *IPv6EgressConfig) IsEnabled() bool {
	if c == nil {
		return false
	}
	if c.runtimeEnabledSet.Load() {
		return c.runtimeEnabled.Load()
	}
	return c.Enabled
}

// SetRuntimeEnabled updates the live switch without rewriting deployment
// configuration. It is called by the persisted administrator-settings path.
func (c *IPv6EgressConfig) SetRuntimeEnabled(enabled bool) {
	if c == nil {
		return
	}
	c.runtimeEnabled.Store(enabled)
	c.runtimeEnabledSet.Store(true)
}

type TokenRefreshConfig struct {
	// 是否启用自动刷新
	Enabled bool `mapstructure:"enabled"`
	// 检查间隔（分钟）
	CheckIntervalMinutes int `mapstructure:"check_interval_minutes"`
	// 提前刷新时间（小时），在token过期前多久开始刷新
	RefreshBeforeExpiryHours float64 `mapstructure:"refresh_before_expiry_hours"`
	// 最大重试次数
	MaxRetries int `mapstructure:"max_retries"`
	// 重试退避基础时间（秒）
	RetryBackoffSeconds int `mapstructure:"retry_backoff_seconds"`
	// 每次从数据库读取的候选账号上限
	CandidatePageSize int `mapstructure:"candidate_page_size"`
	// 每个平台允许的并发刷新数
	ProviderConcurrency int `mapstructure:"provider_concurrency"`
	// 每个平台、每个进程允许的刷新请求速率
	ProviderQPS int `mapstructure:"provider_qps"`
	// 一个周期内连续临时失败达到此值后停止该平台
	ProviderFailureThreshold int `mapstructure:"provider_failure_threshold"`
	// 单次上游刷新尝试的超时（秒）
	AttemptTimeoutSeconds int `mapstructure:"attempt_timeout_seconds"`
	// 单个后台刷新周期的总超时（秒）
	CycleTimeoutSeconds int `mapstructure:"cycle_timeout_seconds"`
}

// OAuthModelSyncConfig controls the background refresh of live model
// capabilities for OAuth accounts that do not have an explicit model mapping.
// The snapshot is used for routing only; it never overwrites the
// administrator's credentials.model_mapping.
type OAuthModelSyncConfig struct {
	Enabled               bool `mapstructure:"enabled"`
	IntervalMinutes       int  `mapstructure:"interval_minutes"`
	AccountTimeoutSeconds int  `mapstructure:"account_timeout_seconds"`
	MaxConcurrent         int  `mapstructure:"max_concurrent"`
}

type PricingConfig struct {
	// 价格数据远程URL（默认使用LiteLLM镜像）
	RemoteURL string `mapstructure:"remote_url"`
	// 哈希校验文件URL
	HashURL string `mapstructure:"hash_url"`
	// 本地数据目录
	DataDir string `mapstructure:"data_dir"`
	// 回退文件路径
	FallbackFile string `mapstructure:"fallback_file"`
	// 覆盖补丁文件路径（可选）：条目按字段浅合并覆盖目录/回退数据，优先级最高
	OverrideFile string `mapstructure:"override_file"`
	// 从目录 *_above_XXXk_tokens 绝对价折算长上下文阶梯（默认开启；false 恢复只认显式 long_context_* 字段）
	DeriveLongContextFromCatalog bool `mapstructure:"derive_long_context_from_catalog"`
	// Gemini 原生 /v1beta 入口沿用旧的 200K 边际 2 倍规则（默认关闭，改由目录阶梯整单计价）
	GeminiLegacyMarginalLongContext bool `mapstructure:"gemini_legacy_marginal_long_context"`
	// Vertex Gemini 多区域（us/eu）端点相对 global 默认价的倍数（默认 1.1；1 关闭加价）
	VertexMultiRegionPriceMultiplier float64 `mapstructure:"vertex_multi_region_price_multiplier"`
	// DeepSeek 官方峰谷价不含中国法定节假日；列出的北京时间日期（YYYY-MM-DD）全天按谷时价
	DeepSeekOffPeakDates []string `mapstructure:"deepseek_off_peak_dates"`
	// 更新间隔（小时）
	UpdateIntervalHours int `mapstructure:"update_interval_hours"`
	// 哈希校验间隔（分钟）
	HashCheckIntervalMinutes int `mapstructure:"hash_check_interval_minutes"`
}

type ServerConfig struct {
	GracefulReloadEnabled        bool      `mapstructure:"graceful_reload_enabled"`
	ShutdownDrainSeconds         int       `mapstructure:"shutdown_drain_seconds"`
	ShutdownTimeoutSeconds       int       `mapstructure:"shutdown_timeout_seconds"`
	GracefulReloadTimeoutSeconds int       `mapstructure:"graceful_reload_timeout_seconds"`
	Host                         string    `mapstructure:"host"`
	Port                         int       `mapstructure:"port"`
	Mode                         string    `mapstructure:"mode"`                 // debug/release
	EnableServerTiming           bool      `mapstructure:"enable_server_timing"` // Admin UI Server-Timing response header
	LocalAssetKiBPerSecond       int       `mapstructure:"local_asset_kib_per_second"`
	LocalAssetMaxInflight        int       `mapstructure:"local_asset_max_inflight"`
	FrontendAssetOrigins         []string  `mapstructure:"frontend_asset_origins"` // Additional deployment-approved static sites
	FrontendURL                  string    `mapstructure:"frontend_url"`           // 前端基础 URL，用于生成邮件中的外部链接
	FrontendURLAllowlist         []string  `mapstructure:"frontend_url_allowlist"` // 允许生成密码重置链接的前端基础 URL 白名单
	ReadHeaderTimeout            int       `mapstructure:"read_header_timeout"`    // 读取请求头超时（秒）
	MaxHeaderBytes               int       `mapstructure:"max_header_bytes"`       // 请求头最大字节数（HTTP/2 映射为 header-list 上限）
	IdleTimeout                  int       `mapstructure:"idle_timeout"`           // 空闲连接超时（秒）
	TrustedProxies               []string  `mapstructure:"trusted_proxies"`        // 可信代理列表（CIDR/IP）
	MaxRequestBodySize           int64     `mapstructure:"max_request_body_size"`  // 全局最大请求体限制
	H2C                          H2CConfig `mapstructure:"h2c"`                    // HTTP/2 Cleartext 配置
}

// H2CConfig HTTP/2 Cleartext 配置
type H2CConfig struct {
	Enabled                      bool   `mapstructure:"enabled"`                          // 是否启用 H2C
	MaxConcurrentStreams         uint32 `mapstructure:"max_concurrent_streams"`           // 最大并发流数量
	IdleTimeout                  int    `mapstructure:"idle_timeout"`                     // 空闲超时（秒）
	MaxReadFrameSize             int    `mapstructure:"max_read_frame_size"`              // 最大帧大小（字节）
	MaxUploadBufferPerConnection int    `mapstructure:"max_upload_buffer_per_connection"` // 每个连接的上传缓冲区（字节）
	MaxUploadBufferPerStream     int    `mapstructure:"max_upload_buffer_per_stream"`     // 每个流的上传缓冲区（字节）
}

type CORSConfig struct {
	AllowedOrigins   []string `mapstructure:"allowed_origins"`
	AllowCredentials bool     `mapstructure:"allow_credentials"`
}

type SecurityConfig struct {
	RASP                             RASPConfig           `mapstructure:"rasp"`
	URLAllowlist                     URLAllowlistConfig   `mapstructure:"url_allowlist"`
	ResponseHeaders                  ResponseHeaderConfig `mapstructure:"response_headers"`
	CSP                              CSPConfig            `mapstructure:"csp"`
	ProxyFallback                    ProxyFallbackConfig  `mapstructure:"proxy_fallback"`
	ProxyProbe                       ProxyProbeConfig     `mapstructure:"proxy_probe"`
	TrustForwardedIPForAPIKeyACL     bool                 `mapstructure:"trust_forwarded_ip_for_api_key_acl"`
	trustForwardedIPForAPIKeyACLLive *atomic.Bool         `mapstructure:"-"`
}

type RASPConfig struct {
	Mode rasp.Mode `mapstructure:"mode"`
}

func (c *Config) TrustForwardedIPForAPIKeyACL() bool {
	if c == nil {
		return false
	}
	live := c.Security.trustForwardedIPForAPIKeyACLLive
	if live == nil {
		return c.Security.TrustForwardedIPForAPIKeyACL
	}
	return live.Load()
}

func (c *Config) SetTrustForwardedIPForAPIKeyACL(enabled bool) {
	if c == nil {
		return
	}
	c.Security.TrustForwardedIPForAPIKeyACL = enabled
	if c.Security.trustForwardedIPForAPIKeyACLLive == nil {
		c.Security.trustForwardedIPForAPIKeyACLLive = &atomic.Bool{}
	}
	c.Security.trustForwardedIPForAPIKeyACLLive.Store(enabled)
}

type URLAllowlistConfig struct {
	Enabled           bool     `mapstructure:"enabled"`
	UpstreamHosts     []string `mapstructure:"upstream_hosts"`
	PricingHosts      []string `mapstructure:"pricing_hosts"`
	CRSHosts          []string `mapstructure:"crs_hosts"`
	AllowPrivateHosts bool     `mapstructure:"allow_private_hosts"`
	// 是否允许用户提交的公开图片 HTTP URL 和 HTTPS 到 HTTP 重定向。
	// 管理员配置的 HTTP 上游 base URL 不受此开关限制。
	AllowInsecureHTTP bool `mapstructure:"allow_insecure_http"`
}

type ResponseHeaderConfig struct {
	Enabled           bool     `mapstructure:"enabled"`
	AdditionalAllowed []string `mapstructure:"additional_allowed"`
	ForceRemove       []string `mapstructure:"force_remove"`
}

type CSPConfig struct {
	Enabled bool   `mapstructure:"enabled"`
	Policy  string `mapstructure:"policy"`
}

type ProxyFallbackConfig struct {
	// AllowDirectOnError 当辅助服务的代理初始化失败时是否允许回退直连。
	// 仅影响以下非 AI 账号连接的辅助服务：
	//   - GitHub Release 更新检查
	//   - 定价数据拉取
	// 不影响 AI 账号网关连接（Claude/OpenAI/Gemini/Antigravity），
	// 这些关键路径的代理失败始终返回错误，不会回退直连。
	// 默认 false：避免因代理配置错误导致服务器真实 IP 泄露。
	AllowDirectOnError bool `mapstructure:"allow_direct_on_error"`
}

type ProxyProbeConfig struct {
	InsecureSkipVerify bool `mapstructure:"insecure_skip_verify"` // 已禁用：禁止跳过 TLS 证书验证
	// URLs is an ordered, bounded list of custom probe endpoints. An empty list
	// keeps the built-in ip-api/ipify fallback.
	URLs []ProbeURLConfig `mapstructure:"urls"`
}

type ProbeURLConfig struct {
	URL    string `mapstructure:"url"`
	Parser string `mapstructure:"parser"` // ip-api, ipify, or chatgpt-trace
}

type BillingConfig struct {
	CircuitBreaker CircuitBreakerConfig    `mapstructure:"circuit_breaker"`
	Queue          UsageBillingQueueConfig `mapstructure:"queue"`
	// MinimumBalanceReserve is the conservative preflight floor for balance billing.
	// Requests in balance mode are rejected when the cached balance is below this
	// amount, even if it is still positive. Set to 0 to keep the legacy balance > 0 gate.
	MinimumBalanceReserve float64 `mapstructure:"minimum_balance_reserve"`
	// UserPlatformQuotaCacheTTLSeconds 用户 × 平台 quota 缓存 TTL（秒），默认 86400=1天，覆盖典型 daily 窗口。
	// 消费点：
	//   - billing_cache_service.cacheWriteWorker 异步累加
	//   - billing_cache_service.checkUserPlatformQuotaEligibility 首次缓存装载
	// 读写两端必须共用同一 TTL，避免缓存生命周期不一致导致 quota 计数漂移。
	UserPlatformQuotaCacheTTLSeconds int `mapstructure:"user_platform_quota_cache_ttl_seconds"`
	// UserPlatformQuotaSentinelTTLSeconds sentinel(无 limit 占位)entry 的 TTL,
	// 显著短于 quota cache 默认 86400s 以控 Redis 内存;默认 3600=1h。
	UserPlatformQuotaSentinelTTLSeconds int `mapstructure:"user_platform_quota_sentinel_ttl_seconds"`
	// InflightReservation 是余额模式的可选在途预留准入；默认关闭，保持现有准入行为。
	InflightReservation InflightReservationConfig `mapstructure:"inflight_reservation"`
}

// InflightReservationConfig 控制 Redis 中按用户有界的在途预留。
// 预留只参与准入判断，不扣费；真实扣费仍由持久结算完成。
type InflightReservationConfig struct {
	Enabled bool `mapstructure:"enabled"`
	// Mode 决定预留金额：fixed（默认）每请求固定 amount_usd；model 按计费模型价格、
	// 请求体大小和输出上限估算，无法定价时回退到 amount_usd。
	Mode string `mapstructure:"mode"`
	// AmountUSD 是 fixed 模式每个在途请求预留的固定金额（<=0 视为关闭），
	// 也是 model 模式无法定价时的回退金额（<=0 表示不预留）。
	AmountUSD float64 `mapstructure:"amount_usd"`
	// DefaultMaxTokens 是请求未携带输出上限时用于估价的输出 token 数。
	DefaultMaxTokens int `mapstructure:"default_max_tokens"`
	// MaxOutputTokens / MaxInputTokens 是估价使用的输出、输入 token 上限。
	MaxOutputTokens int `mapstructure:"max_output_tokens"`
	MaxInputTokens  int `mapstructure:"max_input_tokens"`
	// MaxReservationUSD 是单请求预留金额上限；0 表示不设上限。
	MaxReservationUSD float64 `mapstructure:"max_reservation_usd"`
	// FailClosedOnUnpriced 为 true 时，model 模式下无法定价且没有回退金额的请求被拒绝。
	FailClosedOnUnpriced bool `mapstructure:"fail_closed_on_unpriced"`
	// TTLSeconds 是进程崩溃时预留的最长残留时间。
	TTLSeconds int `mapstructure:"ttl_seconds"`
	// MaxPerUser 是单用户在途预留条目上限，超过时以 429 拒绝。
	MaxPerUser int `mapstructure:"max_per_user"`
	// ReleaseGraceSeconds 让预留在请求结束后保留到用量进入待结算视图。
	ReleaseGraceSeconds int `mapstructure:"release_grace_seconds"`
}

const (
	InflightReservationModeFixed = "fixed"
	InflightReservationModeModel = "model"
)

// EstimatesPerModel 报告是否按模型估价；未知取值按 fixed 处理并由 Validate 拒绝。
func (c InflightReservationConfig) EstimatesPerModel() bool {
	return c.Enabled && strings.EqualFold(strings.TrimSpace(c.Mode), InflightReservationModeModel)
}

// UsageBillingQueueConfig controls the PostgreSQL WAL-backed billing queue.
type UsageBillingQueueConfig struct {
	Enabled               bool                          `mapstructure:"enabled"`
	ConsumerMode          string                        `mapstructure:"consumer_mode"`
	ConsumerCount         int                           `mapstructure:"consumer_count"`
	MaxConsumerCount      int                           `mapstructure:"max_consumer_count"`
	ClusterMaxConsumers   int                           `mapstructure:"cluster_max_consumers"`
	ReadBatchSize         int                           `mapstructure:"read_batch_size"`
	CleanupBatchSize      int                           `mapstructure:"cleanup_batch_size"`
	ReadBlockMilliseconds int                           `mapstructure:"read_block_milliseconds"`
	CommandTimeoutSeconds int                           `mapstructure:"command_timeout_seconds"`
	MaxRetryDelaySeconds  int                           `mapstructure:"max_retry_delay_seconds"`
	PubSubWakeupEnabled   bool                          `mapstructure:"pubsub_wakeup_enabled"`
	Auto                  UsageBillingQueueAutoConfig   `mapstructure:"auto"`
	Rescue                UsageBillingQueueRescueConfig `mapstructure:"rescue"`
}

const (
	UsageBillingConsumerModeActive       = "active"
	UsageBillingConsumerModeAuto         = "auto"
	UsageBillingConsumerModeStandby      = "standby"
	UsageBillingConsumerModeProducerOnly = "producer_only"
)

func (c UsageBillingQueueConfig) ConsumerModeResolved() string {
	mode := strings.ToLower(strings.TrimSpace(c.ConsumerMode))
	if mode == "" {
		return UsageBillingConsumerModeActive
	}
	return mode
}

type UsageBillingQueueAutoConfig struct {
	MinConsumers               int     `mapstructure:"min_consumers"`
	ScaleIntervalSeconds       int     `mapstructure:"scale_interval_seconds"`
	ScaleCooldownSeconds       int     `mapstructure:"scale_cooldown_seconds"`
	CPUHighPercent             float64 `mapstructure:"cpu_high_percent"`
	CPULowPercent              float64 `mapstructure:"cpu_low_percent"`
	InFlightHigh               int64   `mapstructure:"in_flight_high"`
	UsageWorkerBacklogHigh     int64   `mapstructure:"usage_worker_backlog_high"`
	DBPoolWaitHighMilliseconds int     `mapstructure:"db_pool_wait_high_milliseconds"`
}

type UsageBillingQueueRescueConfig struct {
	Enabled               bool `mapstructure:"enabled"`
	StaleAfterSeconds     int  `mapstructure:"stale_after_seconds"`
	ScanIntervalSeconds   int  `mapstructure:"scan_interval_seconds"`
	BatchSize             int  `mapstructure:"batch_size"`
	CleanupBatchSize      int  `mapstructure:"cleanup_batch_size"`
	ClusterMaxConcurrency int  `mapstructure:"cluster_max_concurrency"`
	RetryAlertAttempts    int  `mapstructure:"retry_alert_attempts"`
	OldestAgeAlertSeconds int  `mapstructure:"oldest_age_alert_seconds"`
	ReconcileRetrySeconds int  `mapstructure:"reconcile_retry_seconds"`
}

type CircuitBreakerConfig struct {
	Enabled             bool `mapstructure:"enabled"`
	FailureThreshold    int  `mapstructure:"failure_threshold"`
	ResetTimeoutSeconds int  `mapstructure:"reset_timeout_seconds"`
	HalfOpenRequests    int  `mapstructure:"half_open_requests"`
}

type ConcurrencyConfig struct {
	// PingInterval: 并发等待期间的 SSE ping 间隔（秒），0 禁用 ping
	PingInterval int `mapstructure:"ping_interval"`
}

type AlphaSearchConfig struct {
	MaxConcurrentPerUser int `mapstructure:"max_concurrent_per_user"`
	WaitTimeoutSeconds   int `mapstructure:"wait_timeout_seconds"`
}

type ImageConcurrencyConfig struct {
	// Enabled: 是否启用图片生成独立并发限制，默认关闭以保持现有行为
	Enabled bool `mapstructure:"enabled"`
	// MaxConcurrentRequests: 当前进程允许同时处理的图片生成请求数，0表示不限制
	MaxConcurrentRequests int `mapstructure:"max_concurrent_requests"`
	// OverflowMode: 图片并发达到上限后的处理方式：reject/wait
	OverflowMode string `mapstructure:"overflow_mode"`
	// WaitTimeoutSeconds: overflow_mode=wait 时等待图片并发槽位的超时时间（秒）
	WaitTimeoutSeconds int `mapstructure:"wait_timeout_seconds"`
	// MaxWaitingRequests: overflow_mode=wait 时当前进程允许排队等待的图片请求数
	MaxWaitingRequests int `mapstructure:"max_waiting_requests"`
}

const (
	ImageConcurrencyOverflowModeReject = "reject"
	ImageConcurrencyOverflowModeWait   = "wait"
)

// GatewayConfig API网关相关配置
