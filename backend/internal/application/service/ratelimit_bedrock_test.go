//go:build unit

package service

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/tlsfingerprint"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

type bedrockErrorUpstreamStub struct {
	status  int
	header  http.Header
	body    []byte
	calls   int
	lastURL string
}

func (u *bedrockErrorUpstreamStub) Do(req *http.Request, proxyURL string, accountID int64, accountConcurrency int) (*http.Response, error) {
	return u.DoWithTLS(req, proxyURL, accountID, accountConcurrency, nil)
}

func (u *bedrockErrorUpstreamStub) DoWithTLS(req *http.Request, _ string, _ int64, _ int, _ *tlsfingerprint.Profile) (*http.Response, error) {
	u.calls++
	u.lastURL = req.URL.String()
	header := http.Header{"Content-Type": []string{"application/json"}, "X-Amzn-Requestid": []string{"aws-req-1"}}
	for k, v := range u.header {
		header[k] = v
	}
	return &http.Response{StatusCode: u.status, Header: header, Body: io.NopCloser(bytes.NewReader(u.body))}, nil
}

type bedrockForwardOutcome struct {
	result   *ForwardResult
	err      error
	failover *UpstreamFailoverError
	recorder *httptest.ResponseRecorder
	upstream *bedrockErrorUpstreamStub
}

type bedrockForwardOptions struct {
	ctx         context.Context
	model       string
	stream      bool
	rateLimiter *RateLimitService
}

func runBedrockForward(t *testing.T, repo *testutil.BedrockErrorRepoStub, account *Account, upstream *bedrockErrorUpstreamStub, stream bool) bedrockForwardOutcome {
	t.Helper()
	return runBedrockForwardWith(t, repo, account, upstream, bedrockForwardOptions{stream: stream})
}

func runBedrockForwardWith(t *testing.T, repo *testutil.BedrockErrorRepoStub, account *Account, upstream *bedrockErrorUpstreamStub, opts bedrockForwardOptions) bedrockForwardOutcome {
	t.Helper()
	gin.SetMode(gin.TestMode)
	cfg := &config.Config{Gateway: config.GatewayConfig{MaxLineSize: appbilling.DefaultMaxLineSize}}
	rateLimiter := opts.rateLimiter
	if rateLimiter == nil {
		rateLimiter = appscheduler.NewRateLimitService(repo, nil, cfg, nil, nil)
	}
	ctx := opts.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	model := opts.model
	if model == "" {
		model = "claude-sonnet-4-5"
	}
	svc := newGatewayForComposition(GatewayCompositionFixture{cfg: cfg, httpUpstream: upstream, rateLimitService: nilcontract.Normalize[GatewayRateLimitPolicy](rateLimiter)})
	body := []byte(`{"model":"` + model + `","messages":[{"role":"user","content":"hi"}]}`)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", bytes.NewReader(body))
	parsed := &ParsedRequest{Body: gatewayprotocol.NewRequestBodyRef(body), Model: model, Stream: opts.stream}

	result, err := svc.ForwardBedrock(ctx, c, account, parsed, time.Now())
	out := bedrockForwardOutcome{result: result, err: err, recorder: rec, upstream: upstream}
	var failover *UpstreamFailoverError
	if errors.As(err, &failover) {
		out.failover = failover
	}
	return out
}

func bedrockErrorRule(statusCode int, keyword string, minutes int, scope string) map[string]any {
	return map[string]any{
		"error_code":       float64(statusCode),
		"keywords":         []any{keyword},
		"duration_minutes": float64(minutes),
		"scope":            scope,
	}
}

func TestBedrockUpstreamErrors_AccountBlockedDisablesAndFailsOver(t *testing.T) {
	repo := &testutil.BedrockErrorRepoStub{}
	upstream := &bedrockErrorUpstreamStub{status: http.StatusBadRequest, body: []byte(`{"message":"Operation not allowed"}`)}

	out := runBedrockForward(t, repo, testutil.NewBedrockErrorTestAccount(), upstream, false)

	require.NotNil(t, out.failover, "封号必须换号，不能把 400 回给客户端")
	require.Equal(t, http.StatusBadRequest, out.failover.StatusCode)
	require.Equal(t, 1, repo.ErrorCalls)
	require.Contains(t, repo.ErrorMessages[0], "Operation not allowed")
	require.Zero(t, out.recorder.Body.Len())
}

func TestBedrockUpstreamErrors_UseCaseMissingDisablesAndFailsOver(t *testing.T) {
	repo := &testutil.BedrockErrorRepoStub{}
	upstream := &bedrockErrorUpstreamStub{status: http.StatusNotFound, body: []byte(`{"message":"Model use case details have not been submitted for this account. Fill out the Anthropic use case details form before using the model. If you have already filled out the form, try again in 15 minutes."}`)}

	out := runBedrockForward(t, repo, testutil.NewBedrockErrorTestAccount(), upstream, false)

	require.NotNil(t, out.failover)
	require.Equal(t, http.StatusNotFound, out.failover.StatusCode)
	require.Equal(t, 1, repo.ErrorCalls)
	require.Empty(t, repo.ModelRateLimitCalls, "用例未提交是账号级问题，不按模型不存在冷却")
	require.Zero(t, out.recorder.Body.Len())
}

func TestBedrockUpstreamErrors_TempUnschedRuleOverridesAccountLevelDefaults(t *testing.T) {
	repo := &testutil.BedrockErrorRepoStub{}
	upstream := &bedrockErrorUpstreamStub{status: http.StatusNotFound, body: []byte(`{"message":"Model use case details have not been submitted for this account."}`)}
	account := testutil.NewBedrockErrorTestAccount(bedrockErrorRule(http.StatusNotFound, "use case details", 30, TempUnschedScopeAccount))

	out := runBedrockForward(t, repo, account, upstream, false)

	require.NotNil(t, out.failover)
	require.Zero(t, repo.ErrorCalls)
	require.Equal(t, 1, repo.TempCalls)
}

func TestBedrockUpstreamErrors_ThrottlingCoolsOnlyRequestedModel(t *testing.T) {
	for _, msg := range []string{
		"Too many requests, please wait before trying again.",
		"Too many tokens per day, please wait before trying again.",
	} {
		t.Run(msg, func(t *testing.T) {
			repo := &testutil.BedrockErrorRepoStub{}
			upstream := &bedrockErrorUpstreamStub{status: http.StatusTooManyRequests, body: []byte(`{"message":"` + msg + `"}`)}

			out := runBedrockForward(t, repo, testutil.NewBedrockErrorTestAccount(), upstream, false)

			require.NotNil(t, out.failover)
			require.Equal(t, http.StatusTooManyRequests, out.failover.StatusCode)
			require.Equal(t, 1, upstream.calls, "Bedrock 429 不在同一个桶上重试")
			require.Empty(t, repo.RateLimitedAt, "429 不冷却整个账号")
			require.Len(t, repo.ModelRateLimitCalls, 1)
			call := repo.ModelRateLimitCalls[0]
			require.Equal(t, "claude-sonnet-4-5", call.Scope, "冷却键与调度器读取的模型键一致")
			require.Equal(t, domain.BedrockThrottlingReason, call.Reason)
			require.WithinDuration(t, time.Now().Add(appscheduler.DefaultRateLimit429CooldownSeconds*time.Second), call.ResetAt, 2*time.Second)
		})
	}
}

func TestBedrockUpstreamErrors_DailyTokenRuleTakesPrecedenceOverThrottlingCooldown(t *testing.T) {
	repo := &testutil.BedrockErrorRepoStub{}
	upstream := &bedrockErrorUpstreamStub{status: http.StatusTooManyRequests, body: []byte(`{"message":"Too many tokens per day, please wait before trying again."}`)}
	account := testutil.NewBedrockErrorTestAccount(bedrockErrorRule(http.StatusTooManyRequests, "tokens per day", 240, TempUnschedScopeModel))

	out := runBedrockForward(t, repo, account, upstream, false)

	require.NotNil(t, out.failover)
	require.Empty(t, repo.RateLimitedAt)
	require.Zero(t, repo.TempCalls)
	require.Len(t, repo.ModelRateLimitCalls, 1)
	require.Equal(t, "claude-sonnet-4-5", repo.ModelRateLimitCalls[0].Scope)
	require.WithinDuration(t, time.Now().Add(240*time.Minute), repo.ModelRateLimitCalls[0].ResetAt, 2*time.Second)
}

func TestBedrockUpstreamErrors_ContentFilterReturnsRequestErrorWithoutFailover(t *testing.T) {
	repo := &testutil.BedrockErrorRepoStub{}
	upstream := &bedrockErrorUpstreamStub{status: http.StatusInternalServerError, body: []byte(`{"message":"Output blocked by content filtering policy"}`)}

	out := runBedrockForward(t, repo, testutil.NewBedrockErrorTestAccount(), upstream, false)

	require.Error(t, out.err)
	require.Nil(t, out.failover, "内容过滤换号结果相同，不换号")
	require.Equal(t, http.StatusBadRequest, out.recorder.Code)
	require.Equal(t, "invalid_request_error", gjson.Get(out.recorder.Body.String(), "error.type").String())
	require.Equal(t, "Output blocked by content filtering policy", gjson.Get(out.recorder.Body.String(), "error.message").String())
	require.Zero(t, repo.ErrorCalls)
	require.Zero(t, repo.TempCalls)
	require.Empty(t, repo.ModelRateLimitCalls)
	require.Empty(t, repo.RateLimitedAt)
}

func TestBedrockUpstreamErrors_ServerErrorsStillFailOverWithoutPenalty(t *testing.T) {
	for _, tc := range []struct {
		status int
		body   string
	}{
		{http.StatusInternalServerError, `{"message":"Internal server error"}`},
		{http.StatusServiceUnavailable, `{"message":"Bedrock is unable to process your request."}`},
	} {
		repo := &testutil.BedrockErrorRepoStub{}
		upstream := &bedrockErrorUpstreamStub{status: tc.status, body: []byte(tc.body)}

		out := runBedrockForward(t, repo, testutil.NewBedrockErrorTestAccount(), upstream, false)

		require.NotNil(t, out.failover, "status %d", tc.status)
		require.Equal(t, tc.status, out.failover.StatusCode)
		require.Zero(t, repo.ErrorCalls)
		require.Zero(t, repo.TempCalls)
		require.Empty(t, repo.ModelRateLimitCalls)
		require.Empty(t, repo.RateLimitedAt)
	}
}

func TestBedrockUpstreamErrors_OtherValidationErrorsReturnToClient(t *testing.T) {
	repo := &testutil.BedrockErrorRepoStub{}
	upstream := &bedrockErrorUpstreamStub{status: http.StatusBadRequest, body: []byte(`{"message":"messages.0.content.0.image.source.base64: image exceeds 5 MB maximum"}`)}

	out := runBedrockForward(t, repo, testutil.NewBedrockErrorTestAccount(), upstream, false)

	require.Error(t, out.err)
	require.Nil(t, out.failover)
	require.Equal(t, http.StatusBadRequest, out.recorder.Code)
	require.Zero(t, repo.ErrorCalls)
}

func buildBedrockEventStreamFrame(headers map[string]string, payload []byte) []byte {
	var headersBuf bytes.Buffer
	for _, name := range []string{":event-type", ":exception-type", ":message-type"} {
		value, ok := headers[name]
		if !ok {
			continue
		}
		_ = headersBuf.WriteByte(byte(len(name)))
		_, _ = headersBuf.WriteString(name)
		_ = headersBuf.WriteByte(7)
		_ = binary.Write(&headersBuf, binary.BigEndian, uint16(len(value)))
		_, _ = headersBuf.WriteString(value)
	}
	headerBytes := headersBuf.Bytes()
	total := uint32(12 + len(headerBytes) + len(payload) + 4)

	var prelude bytes.Buffer
	_ = binary.Write(&prelude, binary.BigEndian, total)
	_ = binary.Write(&prelude, binary.BigEndian, uint32(len(headerBytes)))

	var frame bytes.Buffer
	_, _ = frame.Write(prelude.Bytes())
	_ = binary.Write(&frame, binary.BigEndian, crc32.ChecksumIEEE(prelude.Bytes()))
	_, _ = frame.Write(headerBytes)
	_, _ = frame.Write(payload)
	_ = binary.Write(&frame, binary.BigEndian, crc32.ChecksumIEEE(frame.Bytes()))
	return frame.Bytes()
}

func bedrockChunkFrame(event string) []byte {
	payload := []byte(`{"bytes":"` + base64.StdEncoding.EncodeToString([]byte(event)) + `"}`)
	return buildBedrockEventStreamFrame(map[string]string{":event-type": "chunk", ":message-type": "event"}, payload)
}

func TestForwardBedrockStreamInterruptionKeepsObservedUsage(t *testing.T) {
	var stream bytes.Buffer
	_, _ = stream.Write(bedrockChunkFrame(`{"type":"message_start","message":{"id":"msg_1","type":"message","role":"assistant","usage":{"input_tokens":120,"cache_read_input_tokens":30,"output_tokens":1}}}`))
	_, _ = stream.Write(bedrockChunkFrame(`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"hel"}}`))
	_, _ = stream.Write(buildBedrockEventStreamFrame(map[string]string{
		":exception-type": "internalServerException",
		":message-type":   "exception",
	}, []byte(`{"message":"Overloaded"}`)))

	repo := &testutil.BedrockErrorRepoStub{}
	upstream := &bedrockErrorUpstreamStub{
		status: http.StatusOK,
		header: http.Header{"Content-Type": []string{"application/vnd.amazon.eventstream"}},
		body:   stream.Bytes(),
	}

	out := runBedrockForward(t, repo, testutil.NewBedrockErrorTestAccount(), upstream, true)

	require.Error(t, out.err)
	require.Nil(t, out.failover, "已向客户端输出内容后不换号")
	require.Contains(t, out.err.Error(), "internalServerException")
	require.NotNil(t, out.result, "流中断时返回已观测到的 usage 供计费")
	require.Equal(t, 120, out.result.Usage.InputTokens)
	require.Equal(t, 30, out.result.Usage.CacheReadInputTokens)
	require.Equal(t, "claude-sonnet-4-5", out.result.Model)
	require.True(t, strings.HasPrefix(out.result.UpstreamModel, "us.anthropic.claude-sonnet-4-5"), out.result.UpstreamModel)
	require.Equal(t, "aws-req-1", out.result.RequestID)
	require.True(t, out.result.Stream)
	require.Contains(t, out.recorder.Body.String(), "message_start")
}

func TestBedrockUpstreamErrors_AccountBlockedMatchesWholeMessageOnly(t *testing.T) {
	for _, msg := range []string{"Operation not allowed", "operation not allowed.", "  OPERATION NOT ALLOWED  "} {
		repo := &testutil.BedrockErrorRepoStub{}
		upstream := &bedrockErrorUpstreamStub{status: http.StatusBadRequest, body: []byte(`{"message":"` + msg + `"}`)}

		out := runBedrockForward(t, repo, testutil.NewBedrockErrorTestAccount(), upstream, false)

		require.NotNil(t, out.failover, msg)
		require.Equal(t, 1, repo.ErrorCalls, msg)
	}
}

func TestBedrockUpstreamErrors_EchoedRequestContentDoesNotDisableAccount(t *testing.T) {
	for _, echoed := range []string{"Operation not allowed", "credit balance", "organization has been disabled", "identity verification is required"} {
		t.Run(echoed, func(t *testing.T) {
			repo := &testutil.BedrockErrorRepoStub{}
			body := `{"message":"Malformed input request: #: extraneous key [` + echoed + `] is not permitted, please reformat your input and try again."}`
			upstream := &bedrockErrorUpstreamStub{status: http.StatusBadRequest, body: []byte(body)}

			out := runBedrockForward(t, repo, testutil.NewBedrockErrorTestAccount(), upstream, false)

			require.Nil(t, out.failover, "请求错误不换号")
			require.Equal(t, http.StatusBadRequest, out.recorder.Code)
			require.Zero(t, repo.ErrorCalls, "回显进错误消息的请求内容不能触发停号")
			require.Zero(t, repo.TempCalls)
			require.Empty(t, repo.ModelRateLimitCalls)
		})
	}
}

func TestBedrockUpstreamErrors_ChannelMappedModelCoolsSchedulingKey(t *testing.T) {
	ctx := appscheduler.WithGatewaySchedulingModel(context.Background(), "claude-sonnet-4-5")

	t.Run("throttling", func(t *testing.T) {
		repo := &testutil.BedrockErrorRepoStub{}
		upstream := &bedrockErrorUpstreamStub{status: http.StatusTooManyRequests, body: []byte(`{"message":"Too many requests, please wait before trying again."}`)}
		account := testutil.NewBedrockErrorTestAccount()

		out := runBedrockForwardWith(t, repo, account, upstream, bedrockForwardOptions{ctx: ctx, model: "claude-sonnet-4-6"})

		require.NotNil(t, out.failover)
		require.Contains(t, upstream.lastURL, "claude-sonnet-4-6", "上游按渠道映射后的模型请求")
		require.Len(t, repo.ModelRateLimitCalls, 1)
		scope := repo.ModelRateLimitCalls[0].Scope
		require.Equal(t, "claude-sonnet-4-5", scope, "冷却写在调度器按客户端模型读取的键上")
		account.Extra = map[string]any{domain.ModelRateLimitsKey: map[string]any{scope: map[string]any{"rate_limit_reset_at": time.Now().Add(time.Minute).Format(time.RFC3339), "reason": domain.BedrockThrottlingReason}}}
		require.False(t, account.IsSchedulableForModelWithContext(context.Background(), "claude-sonnet-4-5"))
	})

	t.Run("model scoped rule", func(t *testing.T) {
		repo := &testutil.BedrockErrorRepoStub{}
		upstream := &bedrockErrorUpstreamStub{status: http.StatusTooManyRequests, body: []byte(`{"message":"Too many tokens per day, please wait before trying again."}`)}
		account := testutil.NewBedrockErrorTestAccount(bedrockErrorRule(http.StatusTooManyRequests, "tokens per day", 240, TempUnschedScopeModel))

		out := runBedrockForwardWith(t, repo, account, upstream, bedrockForwardOptions{ctx: ctx, model: "claude-sonnet-4-6"})

		require.NotNil(t, out.failover)
		require.Len(t, repo.ModelRateLimitCalls, 1)
		require.Equal(t, "claude-sonnet-4-5", repo.ModelRateLimitCalls[0].Scope)
	})
}

func TestBedrockUpstreamErrors_ThrottlingCooldownDisabledWritesNothing(t *testing.T) {
	repo := &testutil.BedrockErrorRepoStub{}
	settingRepo := testutil.NewSettingRepositoryStub()
	settingRepo.Data[SettingKeyRateLimit429CooldownSettings] = `{"enabled":false,"cooldown_seconds":12}`
	rateLimiter := appscheduler.NewRateLimitService(repo, nil, &config.Config{}, nil, nil)
	rateLimiter.SetSettingService(appsettings.NewSettingService(settingRepo, &config.Config{}))
	upstream := &bedrockErrorUpstreamStub{status: http.StatusTooManyRequests, body: []byte(`{"message":"Too many requests, please wait before trying again."}`)}

	out := runBedrockForwardWith(t, repo, testutil.NewBedrockErrorTestAccount(), upstream, bedrockForwardOptions{rateLimiter: rateLimiter})

	require.NotNil(t, out.failover)
	require.Empty(t, repo.ModelRateLimitCalls)
	require.Empty(t, repo.RateLimitedAt)
}

func TestBedrockUpstreamErrors_ContentFilterOnlyForRewrittenServerErrors(t *testing.T) {
	for _, status := range []int{501, 529} {
		repo := &testutil.BedrockErrorRepoStub{}
		upstream := &bedrockErrorUpstreamStub{status: status, body: []byte(`{"message":"Output blocked by content filtering policy"}`)}

		out := runBedrockForward(t, repo, testutil.NewBedrockErrorTestAccount(), upstream, false)

		require.NotNil(t, out.failover, "status %d 按原有 5xx 语义换号", status)
		require.Equal(t, status, out.failover.StatusCode)
	}
	for _, status := range []int{500, 502, 503, 504} {
		repo := &testutil.BedrockErrorRepoStub{}
		upstream := &bedrockErrorUpstreamStub{status: status, body: []byte(`{"message":"Input blocked by content filtering policy"}`)}

		out := runBedrockForward(t, repo, testutil.NewBedrockErrorTestAccount(), upstream, false)

		require.Nil(t, out.failover, "status %d", status)
		require.Equal(t, http.StatusBadRequest, out.recorder.Code, "status %d", status)
	}
}
