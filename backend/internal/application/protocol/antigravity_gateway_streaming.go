package protocol

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/antigravity"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/logger"

	"github.com/gin-gonic/gin"
)

type AntigravityStreamResult struct {
	Usage            *domain.ClaudeUsage `json:"-" yaml:"-"`
	FirstTokenMs     *int                `json:"-" yaml:"-"`
	ClientDisconnect bool                `json:"-" yaml:"-"` // 客户端是否在流式传输过程中断开
}

// antigravityClientWriter 封装流式响应的客户端写入，自动检测断开并标记。
// 断开后所有写入操作变为 no-op，调用方通过 Disconnected() 判断是否继续 drain 上游。
type AntigravityClientWriter struct {
	w                gin.ResponseWriter
	flusher          http.Flusher
	disconnected     bool
	prefix           string // 日志前缀，标识来源方法
	BeforeFirstWrite func() `json:"-" yaml:"-"`
}

func NewAntigravityClientWriter(w gin.ResponseWriter, flusher http.Flusher, prefix string) *AntigravityClientWriter {
	return &AntigravityClientWriter{w: w, flusher: flusher, prefix: prefix}
}

// Write 写入数据到客户端，写入失败时标记断开并返回 false
func (cw *AntigravityClientWriter) Write(p []byte) bool {
	if cw.disconnected {
		return false
	}
	cw.prepareFirstWrite()
	if _, err := cw.w.Write(p); err != nil {
		cw.markDisconnected()
		return false
	}
	cw.flusher.Flush()
	return true
}

// Fprintf 格式化写入数据到客户端，写入失败时标记断开并返回 false
func (cw *AntigravityClientWriter) Fprintf(format string, args ...any) bool {
	if cw.disconnected {
		return false
	}
	cw.prepareFirstWrite()
	if _, err := fmt.Fprintf(cw.w, format, args...); err != nil {
		cw.markDisconnected()
		return false
	}
	cw.flusher.Flush()
	return true
}

func (cw *AntigravityClientWriter) Disconnected() bool { return cw.disconnected }

func (cw *AntigravityClientWriter) prepareFirstWrite() {
	if cw.BeforeFirstWrite == nil {
		return
	}
	prepare := cw.BeforeFirstWrite
	cw.BeforeFirstWrite = nil
	prepare()
}

func (cw *AntigravityClientWriter) markDisconnected() {
	cw.disconnected = true
	logger.LegacyPrintf("service.antigravity_gateway", "Client disconnected during streaming (%s), continuing to drain upstream for billing", cw.prefix)
}

// handleStreamReadError 处理上游读取错误的通用逻辑。
// 返回 (clientDisconnect, handled)：handled=true 表示错误已处理，调用方应返回已收集的 usage。
func HandleStreamReadError(err error, clientDisconnected bool, prefix string) (disconnect bool, handled bool) {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		logger.LegacyPrintf("service.antigravity_gateway", "Context canceled during streaming (%s), returning collected usage", prefix)
		return true, true
	}
	if clientDisconnected {
		logger.LegacyPrintf("service.antigravity_gateway", "Upstream read error after client disconnect (%s): %v, returning collected usage", prefix, err)
		return true, true
	}
	return false, false
}

// streamGeminiSSEAsClaude 把上游 Gemini SSE 转换为 Claude SSE 写给客户端。
// 每读到一行上游 SSE 先交给 observeLine，由调用方记录它需要的上游信息。
// opts 与非流式 antigravity.TransformGeminiToClaudeWithOptions 的选项含义相同；零值不改变输出。
func StreamGeminiSSEAsClaude(c *gin.Context, resp *http.Response, startTime time.Time, originalModel string, cfg *config.Config, observeLine func(line string), opts antigravity.ResponseTransformOptions) (*AntigravityStreamResult, error) {
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")
	c.Status(http.StatusOK)

	flusher, ok := c.Writer.(http.Flusher)
	if !ok {
		return nil, errors.New("streaming not supported")
	}

	processor := antigravity.NewStreamingProcessor(originalModel)
	processor.SetThinkingSignaturePrefix(opts.ThinkingSignaturePrefix)
	processor.SetDropTextSignatures(opts.DropTextSignatures)
	var usageCounters GeminiUsageCounters
	var cumulativeUsage *domain.ClaudeUsage
	var firstTokenMs *int
	// 使用 Scanner 并限制单行大小，避免 ReadString 无上限导致 OOM
	maxLineSize := appbilling.DefaultMaxLineSize
	if cfg != nil && cfg.Gateway.MaxLineSize > 0 {
		maxLineSize = cfg.Gateway.MaxLineSize
	}
	scanner, scanBuf := NewPooledSSEScanner(resp.Body, maxLineSize)

	// 辅助函数：转换 antigravity.ClaudeUsage 到 service.ClaudeUsage
	convertUsage := func(agUsage *antigravity.ClaudeUsage) *domain.ClaudeUsage {
		if agUsage == nil {
			return &domain.ClaudeUsage{}
		}
		return &domain.ClaudeUsage{
			InputTokens:              agUsage.InputTokens,
			OutputTokens:             agUsage.OutputTokens,
			ReasoningTokens:          agUsage.ReasoningTokens,
			CacheCreationInputTokens: agUsage.CacheCreationInputTokens,
			CacheReadInputTokens:     agUsage.CacheReadInputTokens,
		}
	}

	streamInterval := time.Duration(0)
	if cfg != nil && cfg.Gateway.StreamDataIntervalTimeout > 0 {
		streamInterval = time.Duration(cfg.Gateway.StreamDataIntervalTimeout) * time.Second
	}
	pump := StartSSELinePump(scanner, scanBuf, streamInterval > 0)
	defer pump.Stop()
	events := pump.Events()

	var intervalTicker *time.Ticker
	if streamInterval > 0 {
		intervalTicker = time.NewTicker(streamInterval)
		defer intervalTicker.Stop()
	}
	var intervalCh <-chan time.Time
	if intervalTicker != nil {
		intervalCh = intervalTicker.C
	}

	// 下游 keepalive：防止代理/Cloudflare Tunnel 因连接空闲而断开
	keepaliveInterval := time.Duration(0)
	if cfg != nil && cfg.Gateway.StreamKeepaliveInterval > 0 {
		keepaliveInterval = time.Duration(cfg.Gateway.StreamKeepaliveInterval) * time.Second
	}
	var keepaliveTicker *time.Ticker
	if keepaliveInterval > 0 {
		keepaliveTicker = time.NewTicker(keepaliveInterval)
		defer keepaliveTicker.Stop()
	}
	var keepaliveCh <-chan time.Time
	if keepaliveTicker != nil {
		keepaliveCh = keepaliveTicker.C
	}
	lastDataAt := time.Now()

	cw := NewAntigravityClientWriter(c.Writer, flusher, "antigravity claude")

	// 仅发送一次错误事件，避免多次写入导致协议混乱
	errorEventSent := false
	sendErrorEvent := func(reason string) {
		if errorEventSent || cw.Disconnected() {
			return
		}
		errorEventSent = true
		_, _ = fmt.Fprintf(c.Writer, "event: error\ndata: {\"error\":\"%s\"}\n\n", reason)
		flusher.Flush()
	}

	// finishUsage 是获取 processor 最终 usage 的辅助函数
	finishUsage := func() *domain.ClaudeUsage {
		_, agUsage := processor.Finish()
		if cumulativeUsage != nil {
			return cumulativeUsage
		}
		return convertUsage(agUsage)
	}
	overrideUsage := func() {
		if cumulativeUsage != nil {
			processor.OverrideUsage(antigravity.ClaudeUsage{
				InputTokens: cumulativeUsage.InputTokens, OutputTokens: cumulativeUsage.OutputTokens,
				CacheReadInputTokens: cumulativeUsage.CacheReadInputTokens, ImageOutputTokens: cumulativeUsage.ImageOutputTokens,
			})
		}
	}

	for {
		select {
		case ev, ok := <-events:
			if !ok {
				// 上游完成，发送结束事件
				overrideUsage()
				finalEvents, agUsage := processor.Finish()
				if IsClaudeModelName(originalModel) && bytes.Contains(finalEvents, []byte("refusal")) {
					ForEachOpenAISSEDataPayload(string(finalEvents), func(payload []byte) {
						MarkClaudeRefusalPayload(c, domain.PlatformAntigravity, payload, convertUsage(agUsage))
					})
				}
				if len(finalEvents) > 0 {
					cw.Write(finalEvents)
				} else if !processor.MessageStartSent() && !cw.Disconnected() {
					// 整个流未收到任何可解析的上游数据（全部 SSE 行均无法被 JSON 解析），
					// 触发 failover 在同账号重试，避免向客户端发出缺少 message_start 的残缺流
					logger.LegacyPrintf("service.antigravity_gateway", "[antigravity-Claude-Stream] empty stream response (no valid events parsed), triggering failover")
					return nil, &domain.UpstreamFailoverError{
						StatusCode:             http.StatusBadGateway,
						ResponseBody:           []byte(`{"error":"empty stream response from upstream"}`),
						RetryableOnSameAccount: true,
					}
				}
				return &AntigravityStreamResult{Usage: convertUsage(agUsage), FirstTokenMs: firstTokenMs, ClientDisconnect: cw.Disconnected()}, nil
			}
			if ev.Err != nil {
				if disconnect, handled := HandleStreamReadError(ev.Err, cw.Disconnected(), "antigravity claude"); handled {
					return &AntigravityStreamResult{Usage: finishUsage(), FirstTokenMs: firstTokenMs, ClientDisconnect: disconnect}, nil
				}
				if errors.Is(ev.Err, bufio.ErrTooLong) {
					logger.LegacyPrintf("service.antigravity_gateway", "SSE line too long (antigravity): max_size=%d error=%v", maxLineSize, ev.Err)
					sendErrorEvent("response_too_large")
					return &AntigravityStreamResult{Usage: convertUsage(nil), FirstTokenMs: firstTokenMs}, ev.Err
				}
				sendErrorEvent("stream_read_error")
				return nil, fmt.Errorf("stream read error: %w", ev.Err)
			}

			lastDataAt = time.Now()
			observeLine(ev.Line)
			if payload, ok := ExtractOpenAISSEDataLine(ev.Line); ok {
				if observed := usageCounters.ObserveEnvelope([]byte(payload)); observed != nil {
					cumulativeUsage = observed
				}
			}

			// 处理 SSE 行，转换为 Claude 格式
			overrideUsage()
			claudeEvents := processor.ProcessLine(strings.TrimRight(ev.Line, "\r\n"))
			if len(claudeEvents) > 0 {
				if firstTokenMs == nil {
					ms := int(time.Since(startTime).Milliseconds())
					firstTokenMs = &ms
				}
				cw.Write(claudeEvents)
			}

		case <-intervalCh:
			lastRead := time.Unix(0, pump.LastReadAt())
			if time.Since(lastRead) < streamInterval {
				continue
			}
			if cw.Disconnected() {
				logger.LegacyPrintf("service.antigravity_gateway", "Upstream timeout after client disconnect (antigravity claude), returning collected usage")
				return &AntigravityStreamResult{Usage: finishUsage(), FirstTokenMs: firstTokenMs, ClientDisconnect: true}, nil
			}
			logger.LegacyPrintf("service.antigravity_gateway", "Stream data interval timeout (antigravity)")
			sendErrorEvent("stream_timeout")
			return &AntigravityStreamResult{Usage: convertUsage(nil), FirstTokenMs: firstTokenMs}, fmt.Errorf("stream data interval timeout")

		case <-keepaliveCh:
			if cw.Disconnected() {
				continue
			}
			if time.Since(lastDataAt) < keepaliveInterval {
				continue
			}
			// SSE ping 事件：Anthropic 原生格式，客户端会正确处理，
			// 同时保持连接活跃防止 Cloudflare Tunnel 等代理断开
			if !cw.Fprintf("event: ping\ndata: {\"type\": \"ping\"}\n\n") {
				logger.LegacyPrintf("service.antigravity_gateway", "Client disconnected during keepalive ping (antigravity claude), continuing to drain upstream for billing")
				continue
			}
		}
	}
}

// isImageGenerationModel 判断模型是否为图片生成模型
// 支持的模型：gemini-3.1-flash-image, gemini-3-pro-image, gemini-2.5-flash-image 等
func IsImageGenerationModel(model string) bool {
	modelLower := strings.ToLower(model)
	// 移除 models/ 前缀
	modelLower = strings.TrimPrefix(modelLower, "models/")

	// 精确匹配或前缀匹配
	return modelLower == "gemini-nano-banana-3" || strings.HasPrefix(modelLower, "gemini-nano-banana-3-") || modelLower == "gemini-3.1-flash-image" ||
		modelLower == "gemini-3.1-flash-image-preview" ||
		strings.HasPrefix(modelLower, "gemini-3.1-flash-image-") ||
		modelLower == "gemini-3.1-flash-lite-image" ||
		strings.HasPrefix(modelLower, "gemini-3.1-flash-lite-image-") ||
		modelLower == "gemini-3-pro-image" ||
		modelLower == "gemini-3-pro-image-preview" ||
		strings.HasPrefix(modelLower, "gemini-3-pro-image-") ||
		modelLower == "gemini-2.5-flash-image" ||
		modelLower == "gemini-2.5-flash-image-preview" ||
		strings.HasPrefix(modelLower, "gemini-2.5-flash-image-")
}
