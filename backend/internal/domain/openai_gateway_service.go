package domain

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/openaitiming"
)

// OpenAIUsage represents OpenAI API response usage
type OpenAIUsage struct {
	SVGUsage *OpenAIImagesSVGUsage `json:"svg_usage,omitempty"`

	ImageCacheReadTokens            int     `json:"image_cache_read_tokens,omitempty"`
	ServiceTier                     *string `json:"-"` // Actual upstream tier, when supplied alongside usage.
	ReasoningTokens                 *int    `json:"reasoning_tokens,omitempty"`
	InputTokens                     int     `json:"input_tokens"`
	ImageInputTokens                int     `json:"image_input_tokens,omitempty"`
	OutputTokens                    int     `json:"output_tokens"`
	CacheCreationInputTokens        int     `json:"cache_creation_input_tokens,omitempty"`
	CacheCreation5mTokens           int     `json:"cache_creation_5m_tokens,omitempty"`
	CacheCreation1hTokens           int     `json:"cache_creation_1h_tokens,omitempty"`
	CacheCreation30mInputTokens     int     `json:"cache_creation_30m_input_tokens,omitempty"`
	CacheCreation12hInputTokens     int     `json:"cache_creation_12h_input_tokens,omitempty"`
	CacheReadInputTokens            int     `json:"cache_read_input_tokens,omitempty"`
	ImageOutputTokens               int     `json:"image_output_tokens,omitempty"`
	CacheCreationInputTokensPresent bool    `json:"-" yaml:"-"`
}

// OpenAITurnUsage retains the requested and observed tiers independently.
// Keep the extra metadata off ordinary streaming usage values.
type OpenAITurnUsage struct {
	OpenAIUsage
	RequestedTier *string
}

// OpenAIForwardResult represents the result of forwarding
type OpenAIForwardResult struct {
	GeminiGroundingQueryCount int               `json:"-" yaml:"-"`
	TurnUsages                []OpenAITurnUsage `json:"turn_usages,omitempty"`
	RequestID                 string
	ResponseID                string
	Usage                     OpenAIUsage
	Model                     string // 原始模型（用于响应和日志显示）
	// BillingModel is the model used for cost calculation.
	// When non-empty, CalculateCost uses this instead of Model.
	// This is set by the Anthropic Messages conversion path where
	// the mapped upstream model differs from the client-facing model.
	BillingModel string
	// HTTP passthrough records the actual outgoing ID even on identity mappings.
	HTTPPassthrough bool `json:"-"`
	// UpstreamModel is the actual model sent to the upstream provider after mapping.
	// Ordinary unmapped paths may leave this empty.
	UpstreamModel string
	// UpstreamResponseModel is the raw model declared by the upstream response.
	UpstreamResponseModel string
	// UpstreamResponseModelConflict records conflicting declarations in one turn.
	UpstreamResponseModelConflict bool
	// UpstreamEndpoint is the actual upstream API path used for this request.
	// It avoids guessing when one downstream protocol can use multiple upstream endpoints.
	UpstreamEndpoint string
	// ServiceTier records the OpenAI Responses API service tier, e.g. "priority" / "flex".
	// Nil means the request did not specify a recognized tier.
	ServiceTier *string
	// ReasoningEffort is extracted from request body (reasoning.effort) or derived from model suffix.
	// Stored for usage records display; nil means not provided / not applicable.
	ReasoningEffort *string
	// RequestedReasoningEffort is the client effort before group policy
	// rewriting; nil when the policy left it unchanged.
	RequestedReasoningEffort *string
	Stream                   bool
	OpenAIWSMode             bool
	// UpstreamTerminalEvent is the normalized terminal event observed on an
	// upstream Responses WebSocket turn. Empty preserves legacy/non-WS success.
	UpstreamTerminalEvent string
	ResponseHeaders       http.Header
	Duration              time.Duration
	FirstTokenMs          *int
	OpenAITiming          *openaitiming.Metrics
	ClientDisconnect      bool
	ImageCount            int
	ImageCountUnmeasured  bool // Native Chat does not report structured image outputs.
	// ImageEndpoint is set only by dedicated image endpoints, never by mixed text/image output.
	ImageEndpoint      bool
	ImageSize          string
	ImageInputSize     string
	ImageOutputSize    string
	ImageOutputSizes   []string
	ImageSizeSource    string
	ImageSizeBreakdown map[string]int
	// ImageBillingSizeLocked 表示该结果来自多模态直通路径，图片档位已在提交上游前
	// 用请求档位完成计价校验，落账时必须沿用该档位。上游返回的尺寸只用于展示，
	// 不能反向覆盖计费档位（否则可能改档到未配置价格的档位，最终 0 计费）。
	ImageBillingSizeLocked bool
	ResponsesImageItems    []OpenAIResponsesImageOutputItem
	ResponsesImageUsage    json.RawMessage
	VideoCount             int
	VideoResolution        string
	// VideoDurationSeconds is the priced output duration or the upper bound for automatic duration.
	VideoDurationSeconds int
	// VideoCompletionTokens is provider-reported output usage for token-priced video.
	VideoCompletionTokens int
	// SeedanceModel identifies a recognized price table shared by native Ark
	// and same-named third-party video models. It does not imply Ark transport.
	SeedanceModel   string
	VideoHasInput   bool
	ThirdPartyVideo bool
	// WebSearchCalls 是 Codex alpha/search 网页搜索调用次数（每次成功请求为 1）。
	// 上游不返回 usage 字段，>0 时走按次计费（分组单价 × 次数 × 倍率）。
	WebSearchCalls int
	// Billed only for successful HTTP TTS (million characters) or STT (hours).
	GrokVoiceUnits float64
	// SearchCount 是 xAI 服务端搜索工具调用次数，按分组 search_price_per_1k 叠加计费。
	SearchCount         int
	ClientOutputStarted bool

	WsReplayInput       []json.RawMessage `json:"-" yaml:"-"`
	WsReplayInputExists bool              `json:"-" yaml:"-"`
	// wsReplayOutputsComplete reports that wsReplayInput holds every output
	// item of the turn, so a later turn may safely replay it without the
	// previous_response_id anchor.
	WsReplayOutputsComplete bool `json:"-" yaml:"-"`
	// wsAccountFailoverReplayInput contains the full bridge history needed to
	// retry a later turn on a replacement account without replaying the turn
	// that already succeeded on the old account.
	WsAccountFailoverReplayInput []json.RawMessage `json:"-" yaml:"-"`
}

// SucceededForScheduling reports whether this result is an upstream success
// that may clear model-scoped transient state. The zero value remains a success
// for existing non-WS callers.
func (r *OpenAIForwardResult) SucceededForScheduling() bool {
	if r == nil || !r.OpenAIWSMode || r.UpstreamTerminalEvent == "" {
		return true
	}
	switch r.UpstreamTerminalEvent {
	case "response.completed", "response.done":
		return true
	default:
		return false
	}
}

type OpenAIWSRetryMetricsSnapshot struct {
	RetryAttemptsTotal            int64 `json:"retry_attempts_total"`
	RetryBackoffMsTotal           int64 `json:"retry_backoff_ms_total"`
	RetryExhaustedTotal           int64 `json:"retry_exhausted_total"`
	NonRetryableFastFallbackTotal int64 `json:"non_retryable_fast_fallback_total"`
}
