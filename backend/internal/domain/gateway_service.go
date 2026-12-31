package domain

import (
	"errors"
	"fmt"
	"net/http"
	"time"
)

// ClaudeUsage 表示Claude API返回的usage信息
type ClaudeUsage struct {
	ReasoningTokens                     *int `json:"reasoning_tokens,omitempty"`
	InputTokens                         int  `json:"input_tokens"`
	OutputTokens                        int  `json:"output_tokens"`
	CacheCreationInputTokens            int  `json:"cache_creation_input_tokens"`
	CacheReadInputTokens                int  `json:"cache_read_input_tokens"`
	CacheCreation5mTokens               int  // 5分钟缓存创建token（来自嵌套 cache_creation 对象）
	CacheCreation1hTokens               int  // 1小时缓存创建token（来自嵌套 cache_creation 对象）
	ImageOutputTokens                   int  `json:"image_output_tokens,omitempty"`
	CacheCreationInputTokensPresent     bool `json:"-" yaml:"-"`
	CacheCreationInputTokensFromDetails bool `json:"-" yaml:"-"`
	PromptTotalTokens                   int  `json:"-" yaml:"-"`
	PromptTotalPresent                  bool `json:"-" yaml:"-"`
}

// upstreamPriceFactor returns UpstreamPriceMultiplier, or 1 when unset.
func (r *ForwardResult) UpstreamPriceFactor() float64 {
	if r == nil || r.UpstreamPriceMultiplier <= 0 {
		return 1
	}
	return r.UpstreamPriceMultiplier
}

// ForwardResult 转发结果
type ForwardResult struct {
	GeminiGroundingQueryCount int `json:"-" yaml:"-"`
	// CacheStorageTokenHours is prepaid Gemini explicit cache storage.
	CacheStorageTokenHours float64
	// UpstreamPriceMultiplier is the upstream price of the endpoint actually
	// used relative to the billing model price (see VertexUpstreamPriceMultiplier).
	// It only scales default-priced token cost; 0 means 1.
	UpstreamPriceMultiplier float64
	// ResponseHeaders are the direct upstream response headers, used only to
	// read the account-configured upstream request ID for usage logs.
	ResponseHeaders http.Header
	RequestID       string
	Usage           ClaudeUsage
	Model           string
	// HTTP passthrough records the actual outgoing ID even on identity mappings.
	HTTPPassthrough bool `json:"-"`
	// UpstreamModel is the actual upstream model after mapping.
	// Ordinary unmapped paths may leave this empty.
	UpstreamModel                 string
	UpstreamResponseModel         string
	UpstreamResponseModelConflict bool
	Stream                        bool
	Duration                      time.Duration
	FirstTokenMs                  *int // 首字时间（流式请求）
	ClientDisconnect              bool // 客户端是否在流式传输过程中断开
	ReasoningEffort               *string
	// ServiceTier is the billable tier requested by the client (Anthropic
	// speed=fast -> "fast"); usage recording may only lower it to
	// UpstreamResponseServiceTier (Anthropic usage.speed).
	ServiceTier                 *string
	UpstreamResponseServiceTier string

	// 图片生成计费字段（图片生成模型使用）
	GeminiImageOutputObserved bool
	ImageCount                int // 生成的图片数量
	// ImageEndpoint is set only by dedicated image endpoints, never by mixed text/image output.
	ImageEndpoint      bool
	ImageSize          string // 最终计费尺寸 "1K", "2K", "4K"
	ImageInputSize     string // 请求中的原始图片尺寸
	ImageOutputSize    string // 上游响应中的图片尺寸
	ImageOutputSizes   []string
	ImageSizeSource    string
	ImageSizeBreakdown map[string]int
}

// GatewayFailureStage identifies which request stage failed. The zero value is
// intentionally treated as inference so existing UpstreamFailoverError callers
// retain their current behavior.
type GatewayFailureStage string

const (
	GatewayFailureStageInference   GatewayFailureStage = "inference"
	GatewayFailureStageAccountAuth GatewayFailureStage = "account_auth"
)

// GatewayFailureScope identifies whether selecting another account can help.
type GatewayFailureScope string

const (
	GatewayFailureScopeAccount  GatewayFailureScope = "account"
	GatewayFailureScopeProvider GatewayFailureScope = "provider"
	GatewayFailureScopeRequest  GatewayFailureScope = "request"
)

// NextAccountAction is tri-state for backwards compatibility. The zero value
// means legacy retry behavior; only NextAccountStop explicitly short-circuits.
type NextAccountAction uint8

const (
	NextAccountLegacyRetry NextAccountAction = iota
	NextAccountRetry
	NextAccountStop
)

type GatewayFailureReason string

// UpstreamFailoverError indicates an upstream or credential error that may
// trigger account failover. Additive metadata keeps existing composite literals
// source-compatible and preserves their legacy retry-next-account behavior.
type UpstreamFailoverError struct {
	StreamReadErrorCode      string
	StatusCode               int
	ResponseBody             []byte        // 上游响应体，用于错误透传规则匹配
	ResponseHeaders          http.Header   // 上游响应头，用于透传 cf-ray/cf-mitigated/content-type 等诊断信息
	UpstreamRetryAfter       time.Duration // Original hint, retained for diagnostics and retry decisions.
	SameAccountRetryDelay    time.Duration // 请求级容量错误的上游等待提示，不改变重试次数
	ForceCacheBilling        bool          // Antigravity 粘性会话切换时设为 true
	RetryableOnSameAccount   bool          // 临时性错误（如 Google 间歇性 400、空响应），应在同一账号上重试 N 次再切换
	PreserveUpstreamResponse bool          // 切号耗尽后返回最终状态码、已净化正文及安全响应头；仅由明确的 passthrough 路径设置
	SafeToFailoverAfterWrite bool          // 仅写出 SSE 注释等非语义字节时，仍可在同一客户端流中切换账号
	StreamUsageLimitReached  bool          // 流内额度耗尽使用常规换号预算，不消耗 OAuth 瞬时 429 风暴预算
	Stage                    GatewayFailureStage
	Scope                    GatewayFailureScope
	Reason                   GatewayFailureReason
	NextAccountAction        NextAccountAction
	ClientStatusCode         int
	ClientMessage            string
}

func (e *UpstreamFailoverError) Error() string {
	if e != nil && e.Stage == GatewayFailureStageAccountAuth {
		return fmt.Sprintf("credential failure: %s (failover)", e.Reason)
	}
	return fmt.Sprintf("upstream error: %d (failover)", e.StatusCode)
}

func (e *UpstreamFailoverError) ShouldRetryNextAccount() bool {
	return e != nil && e.NextAccountAction != NextAccountStop
}

func (e *UpstreamFailoverError) IsCredentialFailure() bool {
	return e != nil && e.Stage == GatewayFailureStageAccountAuth
}

// ShouldReportAccountScheduleFailure prevents provider- and request-scoped
// credential failures from being misattributed to the selected account. Legacy
// and inference failures retain their existing scheduler-health behavior.
func (e *UpstreamFailoverError) ShouldReportAccountScheduleFailure() bool {
	if e == nil {
		return false
	}
	if e.IsOpenAIOAuthGatewayRateLimit() {
		return false
	}
	if e.Scope == GatewayFailureScopeRequest {
		return false
	}
	return !e.IsCredentialFailure() || e.Scope == GatewayFailureScopeAccount
}

// ErrNoAvailableAccounts 表示没有可用的账号
var ErrNoAvailableAccounts = errors.New("no available accounts")

// ErrChannelModelRestricted is only returned for a confirmed configuration
// denial. Callers that try another group can still match ErrNoAvailableAccounts.
var ErrChannelModelRestricted = errors.New("channel pricing restriction")

func ChannelModelRestrictedError(model string) error {
	return fmt.Errorf("%w supporting model: %s (%w)", ErrNoAvailableAccounts, model, ErrChannelModelRestricted)
}
