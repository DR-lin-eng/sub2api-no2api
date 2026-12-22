package ops

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/errorpolicy"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/upstreamerror"

	"github.com/gin-gonic/gin"
)

// Gin context keys used by Ops error logger for capturing upstream error details.
// These keys are set by gateway services and consumed by handler/ops_error_logger.go.
const OpsUpstreamModelKey = "ops_upstream_model"
const OpsUpstreamStatusCodeKey = domain.OpsUpstreamStatusCodeKey
const OpsUpstreamErrorMessageKey = domain.OpsUpstreamErrorMessageKey
const OpsUpstreamErrorDetailKey = domain.OpsUpstreamErrorDetailKey
const OpsUpstreamErrorsKey = domain.OpsUpstreamErrorsKey
const OpsAuthLatencyMsKey = domain.OpsAuthLatencyMsKey
const OpsRoutingLatencyMsKey = domain.OpsRoutingLatencyMsKey
const OpsUpstreamLatencyMsKey = domain.OpsUpstreamLatencyMsKey
const OpsResponseLatencyMsKey = domain.OpsResponseLatencyMsKey
const OpsTimeToFirstTokenMsKey = domain.OpsTimeToFirstTokenMsKey
const OpsOpenAIWSQueueWaitMsKey = domain.OpsOpenAIWSQueueWaitMsKey
const OpsOpenAIWSConnPickMsKey = domain.OpsOpenAIWSConnPickMsKey
const OpsOpenAIWSConnReusedKey = domain.OpsOpenAIWSConnReusedKey
const OpsOpenAIWSConnIDKey = domain.OpsOpenAIWSConnIDKey
const OpsSkipPassthroughKey = domain.OpsSkipPassthroughKey
const OpsStreamErrorKey = domain.OpsStreamErrorKey
const ResponseCommittedKey = domain.ResponseCommittedKey
const OpsClientBusinessLimitedKey = domain.OpsClientBusinessLimitedKey
const OpsClientBusinessLimitedReasonKey = domain.OpsClientBusinessLimitedReasonKey
const OpsClientBusinessLimitedReasonIPRestriction = domain.OpsClientBusinessLimitedReasonIPRestriction
const OpsClientBusinessLimitedReasonAPIKeyGroupUnavailable = domain.OpsClientBusinessLimitedReasonAPIKeyGroupUnavailable
const OpsClientBusinessLimitedReasonAPIKeyGroupUnassigned = domain.OpsClientBusinessLimitedReasonAPIKeyGroupUnassigned
const OpsClientBusinessLimitedReasonLocalFeatureGate = domain.OpsClientBusinessLimitedReasonLocalFeatureGate
const OpsClientBusinessLimitedReasonLocalPolicyDenied = domain.OpsClientBusinessLimitedReasonLocalPolicyDenied
const OpsClientBusinessLimitedReasonLocalRateLimit = domain.OpsClientBusinessLimitedReasonLocalRateLimit
const OpsClientBusinessLimitedReasonLocalModelConfiguration = domain.OpsClientBusinessLimitedReasonLocalModelConfiguration

func MarkResponseCommitted(c *gin.Context) { c.Set(ResponseCommittedKey, true) }

func IsResponseCommitted(c *gin.Context) bool {
	v, ok := c.Get(ResponseCommittedKey)
	if !ok {
		return false
	}
	b, _ := v.(bool)
	return b
}

func SetOpsLatencyMs(c *gin.Context, key string, value int64) {
	if c == nil || strings.TrimSpace(key) == "" || value < 0 {
		return
	}
	c.Set(key, value)
}

func MarkOpsClientBusinessLimited(c *gin.Context, reason string) {
	if c == nil {
		return
	}
	c.Set(OpsClientBusinessLimitedKey, true)
	if reason = strings.TrimSpace(reason); reason != "" {
		c.Set(OpsClientBusinessLimitedReasonKey, reason)
	}
}

func HasOpsClientBusinessLimited(c *gin.Context) bool {
	if c == nil {
		return false
	}
	v, ok := c.Get(OpsClientBusinessLimitedKey)
	if !ok {
		return false
	}
	marked, _ := v.(bool)
	return marked
}

func OpsClientBusinessLimitedReason(c *gin.Context) string {
	if c == nil {
		return ""
	}
	v, ok := c.Get(OpsClientBusinessLimitedReasonKey)
	if !ok {
		return ""
	}
	reason, _ := v.(string)
	return strings.TrimSpace(reason)
}

// OpsStreamError 描述响应状态已固化为 2xx 后的带内错误。由于 wire 状态仍是成功，
// ops_error_logger 需要在 status<400 分支消费该标记并补记错误日志。RequestScoped
// 用于不应继承上游账号归因的请求级结果；NonStream 用于标记非 SSE 正文信号。
type OpsStreamError struct {
	// ErrType 是写入 SSE 帧的对客错误类型（如 rate_limit_error / upstream_error / api_error）。
	ErrType string
	// Code 是可选的稳定错误分类；用于既保留通用 OpenAI error.type，又向客户端和 Ops
	// 暴露可编程判断的细分类（如 upstream_http2_stream_error）。
	Code string
	// Message 是写入 SSE 帧的对客错误消息。
	Message string
	// IntendedStatus 是流若未固化本应返回的 HTTP 状态码（如并发限流的 429）。
	// 默认仅用于错误分级；CountTowardsSLA=true 时也作为 Ops 的逻辑状态码。
	IntendedStatus int
	// CountTowardsSLA 表示虽然 wire 状态已固化为 200，请求在应用语义上仍然失败，
	// Ops 应使用 IntendedStatus 计入错误率/SLA。
	CountTowardsSLA bool
	// RequestScoped marks an in-band result that belongs to the request rather
	// than to a provider attempt (for example Gemini content filtering). Such a
	// result must not inherit stale upstream attribution or skip-monitoring rules.
	RequestScoped bool
	// NonStream marks a signal observed in a non-streaming 2xx response body.
	// It lets Ops retain the actual request shape instead of labeling every
	// in-band signal as an SSE stream.
	NonStream bool
}

// MarkOpsStreamError 记录一次就地 SSE 错误，供 ops 日志采集。
// 采用「首个标记生效」策略：同一请求若先后补发多帧（如上游透传错误后又追加通用兜底帧），
// 保留最先记录的根因错误，而不是被后续的 "Upstream request failed" 覆盖。
func MarkOpsStreamError(c *gin.Context, errType, message string, intendedStatus int) {
	markOpsStreamError(c, OpsStreamError{
		ErrType:        errType,
		Message:        message,
		IntendedStatus: intendedStatus,
	})
}

// MarkOpsStreamFailure records an in-band stream error that represents a failed
// request and therefore must count towards Ops error rate/SLA despite HTTP 200
// already being committed on the wire.
func MarkOpsStreamFailure(c *gin.Context, errType, code, message string, intendedStatus int) {
	markOpsStreamError(c, OpsStreamError{
		ErrType:         errType,
		Code:            code,
		Message:         message,
		IntendedStatus:  intendedStatus,
		CountTowardsSLA: true,
	})
}

// MarkOpsStreamErrorValue records an in-band error with additional scope
// metadata. The first mark still wins, matching MarkOpsStreamError semantics.
func MarkOpsStreamErrorValue(c *gin.Context, streamErr OpsStreamError) {
	markOpsStreamError(c, streamErr)
}

func markOpsStreamError(c *gin.Context, streamErr OpsStreamError) {
	if c == nil {
		return
	}
	if _, exists := c.Get(OpsStreamErrorKey); exists {
		return
	}
	streamErr.ErrType = strings.TrimSpace(streamErr.ErrType)
	streamErr.Code = strings.TrimSpace(streamErr.Code)
	streamErr.Message = strings.TrimSpace(streamErr.Message)
	c.Set(OpsStreamErrorKey, streamErr)
}

// GetOpsStreamError 返回本请求记录的就地 SSE 错误（若有）。
func GetOpsStreamError(c *gin.Context) (OpsStreamError, bool) {
	if c == nil {
		return OpsStreamError{}, false
	}
	v, ok := c.Get(OpsStreamErrorKey)
	if !ok {
		return OpsStreamError{}, false
	}
	se, ok := v.(OpsStreamError)
	return se, ok
}

// SetOpsUpstreamError is the exported wrapper for setOpsUpstreamError, used by
// handler-layer code (e.g. failover-exhausted paths) that needs to record the
// original upstream status code before mapping it to a client-facing code.
func SetOpsUpstreamError(c *gin.Context, upstreamStatusCode int, upstreamMessage, upstreamDetail string) {
	InternalSetOpsUpstreamError(c, upstreamStatusCode, upstreamMessage, upstreamDetail)
}

func InternalSetOpsUpstreamError(c *gin.Context, upstreamStatusCode int, upstreamMessage, upstreamDetail string) {
	if c == nil {
		return
	}
	if upstreamStatusCode > 0 {
		c.Set(OpsUpstreamStatusCodeKey, upstreamStatusCode)
	}
	if msg := strings.TrimSpace(upstreamMessage); msg != "" {
		c.Set(OpsUpstreamErrorMessageKey, msg)
	}
	if detail := strings.TrimSpace(upstreamDetail); detail != "" {
		c.Set(OpsUpstreamErrorDetailKey, detail)
	}
}

func AppendOpsUpstreamError(c *gin.Context, ev domain.OpsUpstreamErrorEvent) {
	if c == nil {
		return
	}
	if ev.AtUnixMs <= 0 {
		ev.AtUnixMs = time.Now().UnixMilli()
	}
	ev.Platform = strings.TrimSpace(ev.Platform)
	ev.UpstreamRequestID = strings.TrimSpace(ev.UpstreamRequestID)
	ev.UpstreamResponseBody = strings.TrimSpace(ev.UpstreamResponseBody)
	ev.Kind = strings.TrimSpace(ev.Kind)
	ev.Stage = strings.TrimSpace(ev.Stage)
	ev.Scope = strings.TrimSpace(ev.Scope)
	ev.Reason = strings.TrimSpace(ev.Reason)
	ev.UpstreamURL = strings.TrimSpace(ev.UpstreamURL)
	ev.Message = strings.TrimSpace(ev.Message)
	ev.Detail = strings.TrimSpace(ev.Detail)
	if ev.Message != "" {
		ev.Message = upstreamerror.SanitizeUpstreamErrorMessage(ev.Message)
	}

	var existing []*domain.OpsUpstreamErrorEvent
	if v, ok := c.Get(OpsUpstreamErrorsKey); ok {
		if arr, ok := v.([]*domain.OpsUpstreamErrorEvent); ok {
			existing = arr
		}
	}

	evCopy := ev
	existing = append(existing, &evCopy)
	c.Set(OpsUpstreamErrorsKey, existing)

	checkSkipMonitoringForUpstreamEvent(c, &evCopy)
}

// checkSkipMonitoringForUpstreamEvent checks whether the upstream error event
// matches a passthrough rule with skip_monitoring=true and, if so, sets the
// OpsSkipPassthroughKey on the context.  This ensures intermediate retry /
// failover errors (which never go through the final applyErrorPassthroughRule
// path) can still suppress ops_error_logs recording.
func checkSkipMonitoringForUpstreamEvent(c *gin.Context, ev *domain.OpsUpstreamErrorEvent) {
	if ev.UpstreamStatusCode == 0 {
		return
	}

	svc := errorpolicy.GetBoundErrorPassthroughService(c)
	if svc == nil {
		return
	}

	// Use the best available body representation for keyword matching.
	// Even when body is empty, MatchRule can still match rules that only
	// specify ErrorCodes (no Keywords), so we always call it.
	body := ev.Detail
	if body == "" {
		body = ev.Message
	}

	rule := svc.MatchRule(ev.Platform, ev.UpstreamStatusCode, []byte(body))
	if rule != nil && rule.SkipMonitoring {
		c.Set(OpsSkipPassthroughKey, true)
	}
}

func marshalOpsUpstreamErrors(events []*domain.OpsUpstreamErrorEvent) *string {
	if len(events) == 0 {
		return nil
	}
	// Ensure we always store a valid JSON value.
	raw, err := json.Marshal(events)
	if err != nil || len(raw) == 0 {
		return nil
	}
	s := string(raw)
	return &s
}

func ParseOpsUpstreamErrors(raw string) ([]*domain.OpsUpstreamErrorEvent, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return []*domain.OpsUpstreamErrorEvent{}, nil
	}
	var out []*domain.OpsUpstreamErrorEvent
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return nil, err
	}
	return out, nil
}

// safeUpstreamURL returns scheme + host + path from a URL, stripping query/fragment
// to avoid leaking sensitive query parameters (e.g. OAuth tokens).
func SafeUpstreamURL(rawURL string) string {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return ""
	}
	if idx := strings.IndexByte(rawURL, '?'); idx >= 0 {
		rawURL = rawURL[:idx]
	}
	if idx := strings.IndexByte(rawURL, '#'); idx >= 0 {
		rawURL = rawURL[:idx]
	}
	return rawURL
}

// A rejected input is scoped to the current attempt. Earlier upstream failures
// retain their own events but cannot turn the final request into a provider SLA failure.
const clientRequestErrorKey = "ops.client_request_error"

func MarkClientRequestError(c *gin.Context) {
	if c != nil {
		c.Set(clientRequestErrorKey, true)
	}
}
func IsClientRequestError(c *gin.Context) bool { return c != nil && c.GetBool(clientRequestErrorKey) }
func ClearClientRequestError(c *gin.Context) {
	if IsClientRequestError(c) {
		c.Set(clientRequestErrorKey, false)
	}
}
