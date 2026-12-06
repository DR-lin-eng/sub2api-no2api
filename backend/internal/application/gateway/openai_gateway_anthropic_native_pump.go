package gateway

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net/http"
	"time"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/logger"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
)

// errAnthropicNativeStreamIdle 表示上游流读间隔超时（见上方文件注释）。
var errAnthropicNativeStreamIdle = errors.New("stream data interval timeout")

// anthropicNativeLinePump 在统一的 sseStreamPump 之上对逐行到达间隔施加
// interval 上限（<=0 表示禁用，保持无界读的旧行为）。
type anthropicNativeLinePump struct {
	pump     *gatewayprotocol.SseStreamPump[gatewayprotocol.SseLineEvent]
	timer    *time.Timer
	interval time.Duration
}

// newAnthropicNativeLinePump 启动泵 goroutine；调用方 defer pump.stop()。
// scanBuf 是 scanner 使用的池化缓冲，由泵 goroutine 退出时归还。
func newAnthropicNativeLinePump(scanner *bufio.Scanner, scanBuf *gatewayprotocol.SseScannerBuf64K, interval time.Duration) *anthropicNativeLinePump {
	p := &anthropicNativeLinePump{
		pump:     gatewayprotocol.StartSSELinePump(scanner, scanBuf, false),
		interval: interval,
	}
	if interval > 0 {
		p.timer = time.NewTimer(interval)
	}
	return p
}

// next 阻塞返回下一行。返回 io.EOF 表示上游正常收流；errAnthropicNativeStreamIdle
// 表示 interval 内无任何数据到达（计时从收到上一行时起算，事件处理耗时不算入，
// 与 readOpenAICompatBufferedTerminal 的 resetTimeout 语义一致）。
func (p *anthropicNativeLinePump) next() (string, error) {
	var timeoutCh <-chan time.Time
	if p.timer != nil {
		timeoutCh = p.timer.C
	}
	select {
	case ev, ok := <-p.pump.Events():
		if !ok {
			return "", io.EOF
		}
		p.resetTimer()
		return ev.Line, ev.Err
	case <-timeoutCh:
		return "", errAnthropicNativeStreamIdle
	}
}

// resetTimer 在收到一行后重启间隔计时器。
func (p *anthropicNativeLinePump) resetTimer() {
	if p.timer == nil {
		return
	}
	if !p.timer.Stop() {
		select {
		case <-p.timer.C:
		default:
		}
	}
	p.timer.Reset(p.interval)
}

// stop 终止泵 goroutine。注意：goroutine 若正阻塞在 scanner.Read 上，需由
// 调用方关闭 resp.Body（间隔超时分支已做）才能真正退出。
func (p *anthropicNativeLinePump) stop() {
	p.pump.Stop()
	if p.timer != nil {
		if !p.timer.Stop() {
			select {
			case <-p.timer.C:
			default:
			}
		}
	}
}

// anthropicNativeStreamInterval 返回本组转换路径适用的读间隔上限；
// gateway.stream_data_interval_timeout <= 0 时视为禁用。
func (s *OpenAIGatewayService) anthropicNativeStreamInterval() time.Duration {
	if s.cfg != nil && s.cfg.Gateway.StreamDataIntervalTimeout > 0 {
		return time.Duration(s.cfg.Gateway.StreamDataIntervalTimeout) * time.Second
	}
	return 0
}

func invalidOpenAINativeAnthropicJSONFailoverError(
	ctx context.Context,
	rateLimitService interface {
		HandleUpstreamError(context.Context, *domain.Account, int, http.Header, []byte, ...string) bool
	},
	resp *http.Response,
	account *domain.Account,
	body []byte,
	parseErr error,
	requestedModel string,
) error {
	rateLimitService = nilcontract.Normalize(rateLimitService)
	const statusCode = http.StatusBadGateway
	accountID := int64(0)
	accountName := ""
	retryableOnSameAccount := false
	if account != nil {
		accountID = account.ID
		accountName = account.Name
		retryableOnSameAccount = account.IsPoolMode() && account.IsPoolModeRetryableStatus(statusCode)
	}
	logger.LegacyPrintf(
		"service.openai_gateway",
		"Account %d(%s): native Anthropic upstream returned non-JSON 2xx: status=%d request_id=%s error=%v",
		accountID,
		accountName,
		resp.StatusCode,
		resp.Header.Get("x-request-id"),
		parseErr,
	)
	if rateLimitService != nil && account != nil {
		rateLimitService.HandleUpstreamError(ctx, account, statusCode, resp.Header, body, requestedModel)
	}
	return &domain.UpstreamFailoverError{
		StatusCode:             statusCode,
		ResponseBody:           body,
		ResponseHeaders:        resp.Header,
		RetryableOnSameAccount: retryableOnSameAccount,
	}
}
