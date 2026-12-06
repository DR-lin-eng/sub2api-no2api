//go:build unit

package gateway

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/tlsfingerprint"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// openaiTransportAccountRepoStub records SetTempUnschedulable calls. It embeds the
// (nil) AccountRepository interface so any other method call would panic — the
// helper under test must only touch SetTempUnschedulable. tempUnschedCall is shared
// with antigravity_internal500_penalty_test.go (same package).
type openaiTransportAccountRepoStub struct {
	ports.AccountRepository
	tempUnschedCalls []testutil.TempUnschedCall
}

func (r *openaiTransportAccountRepoStub) SetTempUnschedulable(_ context.Context, id int64, until time.Time, reason string) error {
	r.tempUnschedCalls = append(r.tempUnschedCalls, testutil.TempUnschedCall{AccountID: id, Until: until, Reason: reason})
	return nil
}

func newOpenAITransportErrTestContext() (*gin.Context, *httptest.ResponseRecorder) {

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	return c, rec
}

type failingOpenAIHTTPUpstream struct {
	err   error
	calls int
}

func (u *failingOpenAIHTTPUpstream) Do(_ *http.Request, _ string, _ int64, _ int) (*http.Response, error) {
	u.calls++
	return nil, u.err
}

func (u *failingOpenAIHTTPUpstream) DoWithTLS(_ *http.Request, _ string, _ int64, _ int, _ *tlsfingerprint.Profile) (*http.Response, error) {
	u.calls++
	return nil, u.err
}

// A durable proxy/credential failure must (a) temporarily unschedule the account
// so it stops being hammered, and (b) return a failover error so the handler
// switches to a healthy account instead of writing a hard 502 itself.
func TestHandleOpenAIUpstreamTransportError_PersistentEvictsAndFailsOver(t *testing.T) {
	repo := &openaiTransportAccountRepoStub{}
	svc := &OpenAIGatewayService{accountRepo: repo}
	account := &domain.Account{ID: 4627, Name: "proxy-expired", Platform: domain.PlatformOpenAI}
	c, rec := newOpenAITransportErrTestContext()

	before := time.Now()
	retErr := svc.handleOpenAIUpstreamTransportError(context.Background(), c, account,
		errors.New(`Post "https://chatgpt.com/backend-api/codex/responses": socks connect tcp 85.255.176.68:12324->chatgpt.com:443: username/password authentication failed`), false)
	after := time.Now()

	// Failover error (handler will switch accounts), not a direct response.
	var fo *domain.UpstreamFailoverError
	require.True(t, errors.As(retErr, &fo), "persistent error must return *UpstreamFailoverError")
	require.Equal(t, http.StatusBadGateway, fo.StatusCode)
	require.False(t, fo.RetryableOnSameAccount, "persistent proxy failures must switch immediately")

	// Persistent → account temporarily unscheduled for ~10min, reason carries cause.
	require.Len(t, repo.tempUnschedCalls, 1)
	require.Equal(t, int64(4627), repo.tempUnschedCalls[0].AccountID)
	require.Contains(t, repo.tempUnschedCalls[0].Reason, "authentication failed")
	require.True(t, repo.tempUnschedCalls[0].Until.After(before.Add(gatewayprotocol.OpenAITransportErrorTempUnschedDuration-time.Second)))
	require.True(t, repo.tempUnschedCalls[0].Until.Before(after.Add(gatewayprotocol.OpenAITransportErrorTempUnschedDuration+time.Second)))

	// Immediate in-memory effect so subsequent requests skip it before DB/cache catches up.
	require.True(t, svc.IsOpenAIAccountRuntimeBlocked(account))

	// Must NOT write a response body — the handler owns the (failover) response.
	require.Equal(t, 0, rec.Body.Len())
}

// A transient blip should fail over but must NOT evict the account.
func TestHandleOpenAIUpstreamTransportError_TransientFailsOverWithoutEviction(t *testing.T) {
	repo := &openaiTransportAccountRepoStub{}
	svc := &OpenAIGatewayService{accountRepo: repo}
	account := &domain.Account{ID: 99, Name: "flaky", Platform: domain.PlatformOpenAI}
	c, rec := newOpenAITransportErrTestContext()

	err := svc.handleOpenAIUpstreamTransportError(context.Background(), c, account,
		errors.New(`Post "https://chatgpt.com/...": unexpected EOF`), false)

	var fo *domain.UpstreamFailoverError
	require.True(t, errors.As(err, &fo), "transient error must return *UpstreamFailoverError")
	require.Equal(t, http.StatusBadGateway, fo.StatusCode)
	require.False(t, fo.RetryableOnSameAccount, "non-passthrough transport failures must retain their prior failover behavior")

	// Transient → do NOT evict.
	require.Empty(t, repo.tempUnschedCalls)
	require.False(t, svc.IsOpenAIAccountRuntimeBlocked(account))
	require.Equal(t, 0, rec.Body.Len())
}

// context.Canceled means the client disconnected — do NOT fail over to another
// account and do NOT temporarily evict this one.
func TestHandleOpenAIUpstreamTransportError_ContextCanceled_NoFailoverNoEviction(t *testing.T) {
	repo := &openaiTransportAccountRepoStub{}
	svc := &OpenAIGatewayService{accountRepo: repo}
	account := &domain.Account{ID: 77, Name: "healthy", Platform: domain.PlatformOpenAI}
	c, rec := newOpenAITransportErrTestContext()

	err := svc.handleOpenAIUpstreamTransportError(context.Background(), c, account,
		context.Canceled, false)

	// Must NOT be a failover error.
	var fo *domain.UpstreamFailoverError
	require.False(t, errors.As(err, &fo), "context.Canceled must NOT return *UpstreamFailoverError")
	require.NotNil(t, err, "must return a non-nil error")

	// Must NOT evict the account.
	require.Empty(t, repo.tempUnschedCalls, "context.Canceled must not trigger temp-unsched DB write")
	require.False(t, svc.IsOpenAIAccountRuntimeBlocked(account), "context.Canceled must not block account in-memory")

	// Must NOT write a response body.
	require.Equal(t, 0, rec.Body.Len())
}

// context.Canceled wrapped inside another error must also avoid failover.
func TestHandleOpenAIUpstreamTransportError_WrappedContextCanceled_NoFailover(t *testing.T) {
	repo := &openaiTransportAccountRepoStub{}
	svc := &OpenAIGatewayService{accountRepo: repo}
	account := &domain.Account{ID: 78, Name: "healthy2", Platform: domain.PlatformOpenAI}
	c, _ := newOpenAITransportErrTestContext()

	wrapped := fmt.Errorf("http request failed: %w", context.Canceled)
	err := svc.handleOpenAIUpstreamTransportError(context.Background(), c, account, wrapped, false)

	var fo *domain.UpstreamFailoverError
	require.False(t, errors.As(err, &fo), "wrapped context.Canceled must NOT return *UpstreamFailoverError")
	require.Empty(t, repo.tempUnschedCalls)
	require.False(t, svc.IsOpenAIAccountRuntimeBlocked(account))
}

// When accountRepo is nil (no DB), in-memory block must still happen but the
// success log "openai.account_temp_unscheduled_transport" must NOT fire (it
// would be misleading: the account is only blocked in memory, not persisted).
// We verify the in-memory block occurs and no DB call is made.
func TestTempUnscheduleOpenAITransportError_NilAccountRepo_InMemoryBlockOnly(t *testing.T) {
	// nil accountRepo → no DB write.
	svc := &OpenAIGatewayService{accountRepo: nil}
	account := &domain.Account{ID: 55, Name: "no-db", Platform: domain.PlatformOpenAI}

	svc.tempUnscheduleOpenAITransportError(context.Background(), account, "proxy refused", gatewayprotocol.OpenAITransportErrorTempUnschedDuration)

	// In-memory block must still happen.
	require.True(t, svc.IsOpenAIAccountRuntimeBlocked(account),
		"in-memory block must apply even when accountRepo is nil")
}

// context.DeadlineExceeded is NOT special-cased — a slow upstream is worth failing over.
func TestHandleOpenAIUpstreamTransportError_DeadlineExceeded_StillFailsOver(t *testing.T) {
	repo := &openaiTransportAccountRepoStub{}
	svc := &OpenAIGatewayService{accountRepo: repo}
	account := &domain.Account{ID: 79, Name: "slow", Platform: domain.PlatformOpenAI}
	c, _ := newOpenAITransportErrTestContext()

	err := svc.handleOpenAIUpstreamTransportError(context.Background(), c, account,
		context.DeadlineExceeded, false)

	var fo *domain.UpstreamFailoverError
	require.True(t, errors.As(err, &fo), "context.DeadlineExceeded must still return *UpstreamFailoverError")
	require.True(t, svc.IsOpenAIAccountRuntimeBlocked(account), "timeout must short-circuit queued stale requests")
	require.Empty(t, repo.tempUnschedCalls, "timeout runtime block must not be persisted as a durable fault")
}

func TestForwardAsRawChatCompletions_TransportErrorFailsOver(t *testing.T) {
	repo := &openaiTransportAccountRepoStub{}
	upstream := &failingOpenAIHTTPUpstream{
		err: errors.New(`Post "https://opencode.ai/zen/v1/chat/completions": EOF`),
	}
	svc := &OpenAIGatewayService{
		accountRepo:  repo,
		httpUpstream: upstream,
		cfg: &config.Config{
			Security: config.SecurityConfig{
				URLAllowlist: config.URLAllowlistConfig{Enabled: false},
			},
		},
	}
	account := &domain.Account{
		ID:          81,
		Name:        "oc-20053",
		Platform:    domain.PlatformOpenAI,
		Type:        domain.AccountTypeAPIKey,
		Credentials: map[string]any{"api_key": "sk-test", "base_url": "https://opencode.ai/zen/v1"},
	}
	c, rec := newOpenAITransportErrTestContext()
	body := []byte(`{"model":"deepseek-v4-flash-free","messages":[{"role":"user","content":"hello"}]}`)

	_, err := svc.forwardAsRawChatCompletions(context.Background(), c, account, body, "")

	require.Equal(t, 1, upstream.calls)
	var fo *domain.UpstreamFailoverError
	require.True(t, errors.As(err, &fo), "transport error must trigger account failover")
	require.Equal(t, http.StatusBadGateway, fo.StatusCode)
	require.Empty(t, repo.tempUnschedCalls, "plain EOF is transient: fail over but do not evict")
	require.Equal(t, 0, rec.Body.Len(), "service must not write a hard 502 before handler can fail over")
}

func TestHandleOpenAIUpstreamTransportError_RecordsOllamaActivityOnly(t *testing.T) {
	deferred := &gatewayActivityScheduleRecorder{}
	svc := &OpenAIGatewayService{
		accountRepo:     &openaiTransportAccountRepoStub{},
		deferredService: nilcontract.Normalize[GatewayLastUsedScheduler](deferred),
	}
	ollama := &domain.Account{
		ID: 501, Name: "ollama-cloud", Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey,
		Credentials: map[string]any{"api_key": "k-ollama", "base_url": "https://ollama.com"},
	}
	other := &domain.Account{
		ID: 502, Name: "openai-official", Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey,
		Credentials: map[string]any{"api_key": "k-openai", "base_url": "https://api.openai.com"},
	}
	c, _ := newOpenAITransportErrTestContext()

	_ = svc.handleOpenAIUpstreamTransportError(context.Background(), c, ollama, errors.New("connection reset"), false)
	_ = svc.handleOpenAIUpstreamTransportError(context.Background(), c, other, errors.New("connection reset"), false)

	_, ok := deferred.scheduled.Load(int64(501))
	require.True(t, ok, "Ollama Cloud transport error must schedule last_used activity")
	_, ok = deferred.scheduled.Load(int64(502))
	require.False(t, ok, "non-Ollama transport error must not schedule Ollama activity")
}

func TestHandleOpenAIUpstreamTransportError_ContextCanceledSkipsOllamaActivity(t *testing.T) {
	deferred := &gatewayActivityScheduleRecorder{}
	svc := &OpenAIGatewayService{
		accountRepo:     &openaiTransportAccountRepoStub{},
		deferredService: nilcontract.Normalize[GatewayLastUsedScheduler](deferred),
	}
	ollama := &domain.Account{
		ID: 503, Name: "ollama-canceled", Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey,
		Credentials: map[string]any{"api_key": "k-ollama", "base_url": "https://ollama.com"},
	}
	c, _ := newOpenAITransportErrTestContext()

	err := svc.handleOpenAIUpstreamTransportError(context.Background(), c, ollama, context.Canceled, false)

	require.ErrorIs(t, err, context.Canceled)
	_, ok := deferred.scheduled.Load(int64(503))
	require.False(t, ok, "context.Canceled is client disconnect before a fault; do not count as Ollama activity")
}

func TestHandleOpenAIAccountUpstreamError_RecordsOllamaActivityOnly(t *testing.T) {
	deferred := &gatewayActivityScheduleRecorder{}
	svc := &OpenAIGatewayService{deferredService: nilcontract.Normalize[GatewayLastUsedScheduler](deferred)}
	ollama := &domain.Account{
		ID: 504, Name: "ollama-429", Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey,
		Credentials: map[string]any{"api_key": "k-ollama", "base_url": "https://ollama.com"},
	}
	other := &domain.Account{
		ID: 505, Name: "openai-429", Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey,
		Credentials: map[string]any{"api_key": "k-openai", "base_url": "https://api.openai.com"},
	}

	_ = svc.handleOpenAIAccountUpstreamError(context.Background(), ollama, http.StatusTooManyRequests, http.Header{}, []byte(`{"error":{"message":"rate"}}`), "gpt-test")
	_ = svc.handleOpenAIAccountUpstreamError(context.Background(), other, http.StatusTooManyRequests, http.Header{}, []byte(`{"error":{"message":"rate"}}`), "gpt-test")

	_, ok := deferred.scheduled.Load(int64(504))
	require.True(t, ok, "Ollama Cloud non-2xx must schedule last_used activity")
	_, ok = deferred.scheduled.Load(int64(505))
	require.False(t, ok, "non-Ollama non-2xx must not schedule Ollama activity")
}

func TestHandleOpenAIUpstreamTransportError_DNSCooldownConfig(t *testing.T) {
	transportErr := &url.Error{
		Op:  "Post",
		URL: "https://chatgpt.com/backend-api/codex/responses",
		Err: &net.OpError{Op: "dial", Net: "tcp", Err: &net.DNSError{
			Err: "no such host", Name: "chatgpt.com", Server: "127.0.0.11:53", IsNotFound: true,
		}},
	}
	require.True(t, gatewayprotocol.ClassifyOpenAITransportError(transportErr).Persistent())
	for _, testCase := range []struct {
		name     string
		cfg      *config.Config
		disabled bool
	}{
		{name: "nil"},
		{name: "zero", cfg: &config.Config{}},
		{name: "enabled", cfg: &config.Config{Gateway: config.GatewayConfig{DisableOpenAITransportErrorCooldown: false}}},
		{name: "disabled", cfg: &config.Config{Gateway: config.GatewayConfig{DisableOpenAITransportErrorCooldown: true}}, disabled: true},
	} {
		for _, withRepo := range []bool{false, true} {
			for _, passthrough := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/repo=%t/passthrough=%t", testCase.name, withRepo, passthrough), func(t *testing.T) {
					repo := &openaiTransportAccountRepoStub{}
					svc := &OpenAIGatewayService{cfg: testCase.cfg}
					if withRepo {
						svc.accountRepo = repo
					}
					account := &domain.Account{ID: 8541, Name: "shared-egress", Platform: domain.PlatformOpenAI}
					c, rec := newOpenAITransportErrTestContext()
					before := time.Now()
					retErr := svc.handleOpenAIUpstreamTransportError(context.Background(), c, account, transportErr, passthrough)
					after := time.Now()

					var failover *domain.UpstreamFailoverError
					require.ErrorAs(t, retErr, &failover)
					require.Equal(t, http.StatusBadGateway, failover.StatusCode)
					require.JSONEq(t, `{"error":{"type":"upstream_error","message":"Upstream request failed"}}`, string(failover.ResponseBody))
					require.False(t, rec.Flushed)
					require.False(t, c.Writer.Written())
					require.Empty(t, rec.Body.String())
					rawEvents, exists := c.Get(domain.OpsUpstreamErrorsKey)
					require.True(t, exists)
					var events []*domain.OpsUpstreamErrorEvent
					require.IsType(t, events, rawEvents)
					events = rawEvents.([]*domain.OpsUpstreamErrorEvent)
					require.Len(t, events, 1)
					require.Equal(t, account.ID, events[0].AccountID)
					require.Equal(t, account.Name, events[0].AccountName)
					require.Equal(t, domain.PlatformOpenAI, events[0].Platform)
					require.Equal(t, "request_error", events[0].Kind)
					require.Zero(t, events[0].UpstreamStatusCode)
					require.Equal(t, passthrough, events[0].Passthrough)
					require.Contains(t, events[0].Message, "no such host")
					require.Equal(t, 0, c.GetInt(domain.OpsUpstreamStatusCodeKey))
					require.Equal(t, events[0].Message, c.GetString(domain.OpsUpstreamErrorMessageKey))

					require.Equal(t, !testCase.disabled, svc.IsOpenAIAccountRuntimeBlocked(account))
					if testCase.disabled {
						_, blocked := svc.openaiAccountRuntimeBlockUntil.Load(account.ID)
						require.False(t, blocked)
					} else {
						blockUntil, exists := svc.openaiAccountRuntimeBlockUntil.Load(account.ID)
						require.True(t, exists)
						require.WithinRange(t, blockUntil.(time.Time), before.Add(gatewayprotocol.OpenAITransportReachabilityTempUnschedDuration), after.Add(gatewayprotocol.OpenAITransportReachabilityTempUnschedDuration))
					}
					if withRepo && !testCase.disabled {
						require.Len(t, repo.tempUnschedCalls, 1)
						call := repo.tempUnschedCalls[0]
						require.Equal(t, account.ID, call.AccountID)
						require.WithinRange(t, call.Until, before.Add(gatewayprotocol.OpenAITransportReachabilityTempUnschedDuration), after.Add(gatewayprotocol.OpenAITransportReachabilityTempUnschedDuration))
						require.Contains(t, call.Reason, "no such host")
					} else {
						require.Empty(t, repo.tempUnschedCalls)
					}
				})
			}
		}
	}
}

func TestTempUnscheduleOpenAITransportError_DisabledPreservesExistingState(t *testing.T) {
	for _, paused := range []bool{false, true} {
		t.Run(fmt.Sprintf("paused=%t", paused), func(t *testing.T) {
			repo := &openaiTransportAccountRepoStub{}
			svc := &OpenAIGatewayService{accountRepo: repo, cfg: &config.Config{}}
			account := &domain.Account{ID: 8541, Platform: domain.PlatformOpenAI, Status: domain.StatusActive, Schedulable: !paused}
			svc.tempUnscheduleOpenAITransportError(context.Background(), account, "previous failure", gatewayprotocol.OpenAITransportErrorTempUnschedDuration)
			require.Len(t, repo.tempUnschedCalls, 1)
			previousCall := repo.tempUnschedCalls[0]
			persistedUntil := previousCall.Until
			account.TempUnschedulableUntil = &persistedUntil
			account.TempUnschedulableReason = previousCall.Reason
			previousAccount := *account
			previousBlock, exists := svc.openaiAccountRuntimeBlockUntil.Load(account.ID)
			require.True(t, exists)
			previousGeneration, _ := svc.openaiAccountRuntimeBlockGeneration.Load(account.ID)

			svc.cfg.Gateway.DisableOpenAITransportErrorCooldown = true
			svc.tempUnscheduleOpenAITransportError(context.Background(), account, "new failure", gatewayprotocol.OpenAITransportErrorTempUnschedDuration)

			require.Equal(t, []testutil.TempUnschedCall{previousCall}, repo.tempUnschedCalls)
			require.Equal(t, previousAccount, *account)
			require.Equal(t, previousCall.Until, *account.TempUnschedulableUntil)
			currentBlock, exists := svc.openaiAccountRuntimeBlockUntil.Load(account.ID)
			require.True(t, exists)
			require.Equal(t, previousBlock, currentBlock)
			currentGeneration, _ := svc.openaiAccountRuntimeBlockGeneration.Load(account.ID)
			require.Equal(t, previousGeneration, currentGeneration)
			require.True(t, svc.IsOpenAIAccountRuntimeBlocked(account))
		})
	}
}
