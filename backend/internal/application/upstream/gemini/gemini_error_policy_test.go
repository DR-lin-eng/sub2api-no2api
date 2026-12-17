//go:build unit

package gemini

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/synctest"
	"time"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestShouldFailoverGeminiUpstreamError(t *testing.T) {
	svc := &GeminiMessagesCompatService{}

	tests := []struct {
		name       string
		statusCode int
		expected   bool
	}{
		{"401_failover", 401, true},
		{"403_failover", 403, true},
		{"429_failover", 429, true},
		{"529_failover", 529, true},
		{"500_failover", 500, true},
		{"502_failover", 502, true},
		{"503_failover", 503, true},
		{"400_no_failover", 400, false},
		{"404_no_failover", 404, false},
		{"422_no_failover", 422, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := svc.shouldFailoverGeminiUpstreamError(tt.statusCode)
			require.Equal(t, tt.expected, got)
		})
	}
}

func TestCheckErrorPolicy_GeminiAccounts(t *testing.T) {
	tests := []struct {
		name       string
		account    *domain.Account
		statusCode int
		body       []byte
		expected   domain.ErrorPolicyResult
	}{
		{
			name: "gemini_apikey_custom_codes_hit",
			account: &domain.Account{
				ID:       100,
				Type:     domain.AccountTypeAPIKey,
				Platform: domain.PlatformGemini,
				Credentials: map[string]any{
					"custom_error_codes_enabled": true,
					"custom_error_codes":         []any{float64(429), float64(500)},
				},
			},
			statusCode: 429,
			body:       []byte(`{"error":"rate limited"}`),
			expected:   appscheduler.ErrorPolicyMatched,
		},
		{
			name: "gemini_apikey_custom_codes_miss",
			account: &domain.Account{
				ID:       101,
				Type:     domain.AccountTypeAPIKey,
				Platform: domain.PlatformGemini,
				Credentials: map[string]any{
					"custom_error_codes_enabled": true,
					"custom_error_codes":         []any{float64(429)},
				},
			},
			statusCode: 500,
			body:       []byte(`{"error":"internal"}`),
			expected:   appscheduler.ErrorPolicySkipped,
		},
		{
			name: "gemini_apikey_no_custom_codes_returns_none",
			account: &domain.Account{
				ID:       102,
				Type:     domain.AccountTypeAPIKey,
				Platform: domain.PlatformGemini,
			},
			statusCode: 500,
			body:       []byte(`{"error":"internal"}`),
			expected:   appscheduler.ErrorPolicyNone,
		},
		{
			name: "gemini_apikey_temp_unschedulable_hit",
			account: &domain.Account{
				ID:       103,
				Type:     domain.AccountTypeAPIKey,
				Platform: domain.PlatformGemini,
				Credentials: map[string]any{
					"temp_unschedulable_enabled": true,
					"temp_unschedulable_rules": []any{
						map[string]any{
							"error_code":       float64(503),
							"keywords":         []any{"overloaded"},
							"duration_minutes": float64(10),
						},
					},
				},
			},
			statusCode: 503,
			body:       []byte(`overloaded service`),
			expected:   appscheduler.ErrorPolicyTempUnscheduled,
		},
		{
			name: "gemini_apikey_temp_unschedulable_401_second_hit_returns_none",
			account: &domain.Account{
				ID:                      105,
				Type:                    domain.AccountTypeAPIKey,
				Platform:                domain.PlatformGemini,
				TempUnschedulableReason: `{"status_code":401,"until_unix":1735689600}`,
				Credentials: map[string]any{
					"temp_unschedulable_enabled": true,
					"temp_unschedulable_rules": []any{
						map[string]any{
							"error_code":       float64(401),
							"keywords":         []any{"unauthorized"},
							"duration_minutes": float64(10),
						},
					},
				},
			},
			statusCode: 401,
			body:       []byte(`unauthorized`),
			expected:   appscheduler.ErrorPolicyNone,
		},
		{
			name: "gemini_custom_codes_override_temp_unschedulable",
			account: &domain.Account{
				ID:       104,
				Type:     domain.AccountTypeAPIKey,
				Platform: domain.PlatformGemini,
				Credentials: map[string]any{
					"custom_error_codes_enabled": true,
					"custom_error_codes":         []any{float64(503)},
					"temp_unschedulable_enabled": true,
					"temp_unschedulable_rules": []any{
						map[string]any{
							"error_code":       float64(503),
							"keywords":         []any{"overloaded"},
							"duration_minutes": float64(10),
						},
					},
				},
			},
			statusCode: 503,
			body:       []byte(`overloaded`),
			expected:   appscheduler.ErrorPolicyMatched, // custom codes take precedence
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &testutil.ErrorPolicyRepoStub{}
			svc := appscheduler.NewRateLimitService(repo, nil, &config.Config{}, nil, nil)

			result := svc.CheckErrorPolicy(context.Background(), tt.account, tt.statusCode, tt.body)
			require.Equal(t, tt.expected, result)
		})
	}
}

func TestGeminiErrorPolicyIntegration(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tests := []struct {
		name                 string
		account              *domain.Account
		statusCode           int
		respBody             []byte
		expectFailover       bool // expect UpstreamFailoverError
		expectHandleError    bool // expect handleGeminiUpstreamError to be called
		expectShouldFailover bool // for None path, whether shouldFailover triggers
		expectModelScope     string
	}{
		{
			name: "custom_codes_matched_429_failover",
			account: &domain.Account{
				ID:       200,
				Type:     domain.AccountTypeAPIKey,
				Platform: domain.PlatformGemini,
				Credentials: map[string]any{
					"custom_error_codes_enabled": true,
					"custom_error_codes":         []any{float64(429)},
				},
			},
			statusCode:        429,
			respBody:          []byte(`{"error":"rate limited"}`),
			expectFailover:    true,
			expectHandleError: true,
		},
		{
			name: "custom_codes_skipped_500_no_failover",
			account: &domain.Account{
				ID:       201,
				Type:     domain.AccountTypeAPIKey,
				Platform: domain.PlatformGemini,
				Credentials: map[string]any{
					"custom_error_codes_enabled": true,
					"custom_error_codes":         []any{float64(429)},
				},
			},
			statusCode:        500,
			respBody:          []byte(`{"error":"internal"}`),
			expectFailover:    false,
			expectHandleError: false,
		},
		{
			name: "temp_unschedulable_matched_failover",
			account: &domain.Account{
				ID:       202,
				Type:     domain.AccountTypeAPIKey,
				Platform: domain.PlatformGemini,
				Credentials: map[string]any{
					"temp_unschedulable_enabled": true,
					"temp_unschedulable_rules": []any{
						map[string]any{
							"error_code":       float64(503),
							"keywords":         []any{"overloaded"},
							"duration_minutes": float64(10),
						},
					},
				},
			},
			statusCode:        503,
			respBody:          []byte(`overloaded`),
			expectFailover:    true,
			expectHandleError: false,
			expectModelScope:  "gemini-2.5-pro",
		},
		{
			name: "no_policy_429_failover_via_shouldFailover",
			account: &domain.Account{
				ID:       203,
				Type:     domain.AccountTypeAPIKey,
				Platform: domain.PlatformGemini,
			},
			statusCode:           429,
			respBody:             []byte(`{"error":"rate limited"}`),
			expectFailover:       true,
			expectHandleError:    true,
			expectShouldFailover: true,
		},
		{
			name: "no_policy_400_no_failover",
			account: &domain.Account{
				ID:       204,
				Type:     domain.AccountTypeAPIKey,
				Platform: domain.PlatformGemini,
			},
			statusCode:        400,
			respBody:          []byte(`{"error":"bad request"}`),
			expectFailover:    false,
			expectHandleError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &testutil.GeminiErrorPolicyRepo{}
			rlSvc := appscheduler.NewRateLimitService(repo, nil, &config.Config{}, nil, nil)
			svc := &GeminiMessagesCompatService{
				accountRepo:      repo,
				rateLimitService: rlSvc,
			}

			writer := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(writer)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)

			// Simulate the Claude compat error handling path (same logic as native).
			// This mirrors the inline switch in handleClaudeCompat.
			var handleErrorCalled bool
			var gotFailover bool

			ctx := context.Background()
			statusCode := tt.statusCode
			respBody := tt.respBody
			account := tt.account
			headers := http.Header{}

			if svc.rateLimitService != nil {
				policy := svc.rateLimitService.CheckErrorPolicy(ctx, account, statusCode, respBody, "gemini-2.5-pro")
				switch policy {
				case appscheduler.ErrorPolicySkipped:
					// Skipped → return error directly (no handleGeminiUpstreamError, no failover)
					gotFailover = false
					handleErrorCalled = false
					goto verify
				case appscheduler.ErrorPolicyMatched:
					svc.handleGeminiUpstreamError(ctx, account, statusCode, headers, respBody)
					handleErrorCalled = true
					gotFailover = true
					goto verify
				case appscheduler.ErrorPolicyTempUnscheduled:
					handleErrorCalled = false
					gotFailover = true
					goto verify
				}
			}

			// ErrorPolicyNone → original logic
			svc.handleGeminiUpstreamError(ctx, account, statusCode, headers, respBody)
			handleErrorCalled = true
			if svc.shouldFailoverGeminiUpstreamError(statusCode) {
				gotFailover = true
			}

		verify:
			require.Equal(t, tt.expectFailover, gotFailover, "failover mismatch")
			require.Equal(t, tt.expectHandleError, handleErrorCalled, "handleGeminiUpstreamError call mismatch")
			if tt.expectModelScope != "" {
				require.Equal(t, 1, repo.SetModelRateLimitedCalls)
				require.Equal(t, tt.expectModelScope, repo.LastModelScope)
				require.Zero(t, repo.SetTempCalls)
				require.Zero(t, repo.SetRateLimitedCalls, "model temp rule must not be widened into an account rate limit")
			}

			if tt.expectShouldFailover {
				require.True(t, svc.shouldFailoverGeminiUpstreamError(statusCode),
					"shouldFailoverGeminiUpstreamError should return true for status %d", statusCode)
			}
		})
	}
}

func TestPoolModeSkippedFailoverError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &GeminiMessagesCompatService{}

	poolAccount := func(extra map[string]any) *domain.Account {
		creds := map[string]any{"pool_mode": true}
		for k, v := range extra {
			creds[k] = v
		}
		return &domain.Account{ID: 300, Type: domain.AccountTypeAPIKey, Platform: domain.PlatformGemini, Credentials: creds}
	}

	tests := []struct {
		name              string
		account           *domain.Account
		statusCode        int
		expectFailover    bool
		expectSameAccount bool
	}{
		{"nil_account_is_not_applicable", nil, 500, false, false},
		{"pool_500_failover_no_same_account_retry", poolAccount(nil), 500, true, false},
		{"pool_429_failover_with_same_account_retry", poolAccount(nil), 429, true, true},
		{"pool_custom_retry_codes_500", poolAccount(map[string]any{
			"pool_mode_retry_status_codes": []any{float64(500)},
		}), 500, true, true},
		{"pool_400_not_failover_worthy", poolAccount(nil), 400, false, false},
		{"non_pool_account_keeps_passthrough", &domain.Account{
			ID: 301, Type: domain.AccountTypeAPIKey, Platform: domain.PlatformGemini,
			Credentials: map[string]any{
				"custom_error_codes_enabled": true,
				"custom_error_codes":         []any{float64(429)},
			},
		}, 500, false, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			writer := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(writer)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)

			body := []byte(`{"error":{"code":"bad_response_status_code","message":"openai_error"}}`)
			failoverErr := svc.poolModeSkippedFailoverError(c, tt.account, tt.statusCode, body, "req-1")

			if !tt.expectFailover {
				require.Nil(t, failoverErr)
				return
			}
			require.NotNil(t, failoverErr)
			require.Equal(t, tt.statusCode, failoverErr.StatusCode)
			require.Equal(t, body, failoverErr.ResponseBody)
			require.Equal(t, tt.expectSameAccount, failoverErr.RetryableOnSameAccount)
			require.True(t, failoverErr.ShouldRetryNextAccount())
		})
	}
}

func TestGeminiErrorPolicy_NilRateLimitService(t *testing.T) {
	svc := &GeminiMessagesCompatService{
		rateLimitService: nil,
	}

	// When rateLimitService is nil, error policy is skipped → falls through to
	// shouldFailoverGeminiUpstreamError (original logic).
	// Verify this doesn't panic and follows expected behavior.

	ctx := context.Background()
	account := &domain.Account{
		ID:       300,
		Type:     domain.AccountTypeAPIKey,
		Platform: domain.PlatformGemini,
		Credentials: map[string]any{
			"custom_error_codes_enabled": true,
			"custom_error_codes":         []any{float64(429)},
		},
	}

	// The nil check should prevent CheckErrorPolicy from being called
	if svc.rateLimitService != nil {
		t.Fatal("rateLimitService should be nil for this test")
	}

	// shouldFailoverGeminiUpstreamError still works
	require.True(t, svc.shouldFailoverGeminiUpstreamError(429))
	require.False(t, svc.shouldFailoverGeminiUpstreamError(400))

	// handleGeminiUpstreamError should not panic with nil rateLimitService
	require.NotPanics(t, func() {
		svc.handleGeminiUpstreamError(ctx, account, 500, http.Header{}, []byte(`error`))
	})
}

func TestHandleGeminiUpstreamError_GoogleOneCapacityExhaustedUsesTierCooldown(t *testing.T) {
	repo := &testutil.RateLimit429AccountRepoStub{}
	quotaSvc := NewGeminiQuotaService(&config.Config{}, nil)
	rlSvc := appscheduler.NewRateLimitService(repo, nil, &config.Config{}, quotaSvc, nil)
	svc := &GeminiMessagesCompatService{
		accountRepo:      repo,
		rateLimitService: rlSvc,
	}

	account := &domain.Account{
		ID:       511,
		Platform: domain.PlatformGemini,
		Type:     domain.AccountTypeOAuth,
		Credentials: map[string]any{
			"oauth_type": "google_one",
			"tier_id":    "google_ai_pro",
		},
	}
	body := []byte(`{"error":{"code":429,"details":[{"@type":"type.googleapis.com/google.rpc.ErrorInfo","domain":"cloudcode-pa.googleapis.com","metadata":{"model":"gemini-3.1-pro-preview"},"reason":"MODEL_CAPACITY_EXHAUSTED"}],"message":"No capacity available for model gemini-3.1-pro-preview on the server","status":"RESOURCE_EXHAUSTED"}}`)

	before := time.Now()
	svc.handleGeminiUpstreamError(context.Background(), account, http.StatusTooManyRequests, http.Header{}, body)
	after := time.Now()

	require.Equal(t, 1, repo.RateLimitCalls)
	require.Equal(t, int64(511), repo.LastRateLimitID)
	require.WithinDuration(t, before.Add(5*time.Minute), repo.LastRateLimitReset, 2*time.Second)
	require.True(t, repo.LastRateLimitReset.After(before))
	require.True(t, repo.LastRateLimitReset.Before(after.Add(5*time.Minute).Add(2*time.Second)))
}

func TestHandleGeminiUpstreamErrorPoolMode429(t *testing.T) {
	body := []byte(`{"error":{"code":429,"message":"You have exhausted your capacity on this model. Your quota will reset after 6h53m10s."}}`)
	tests := []struct {
		name              string
		account           *domain.Account
		expectRateLimited bool
	}{
		{
			name: "pool API key stays schedulable",
			account: &domain.Account{ID: 600, Platform: domain.PlatformGemini, Type: domain.AccountTypeAPIKey,
				Credentials: map[string]any{"pool_mode": true}},
		},
		{
			name: "matching custom error code overrides pool mode",
			account: &domain.Account{ID: 601, Platform: domain.PlatformGemini, Type: domain.AccountTypeAPIKey,
				Credentials: map[string]any{
					"pool_mode": true, "custom_error_codes_enabled": true,
					"custom_error_codes": []any{float64(429)},
				}},
			expectRateLimited: true,
		},
		{
			name:              "non-pool API key keeps legacy cooldown",
			account:           &domain.Account{ID: 602, Platform: domain.PlatformGemini, Type: domain.AccountTypeAPIKey},
			expectRateLimited: true,
		},
		{
			name: "OAuth ignores pool flag",
			account: &domain.Account{ID: 603, Platform: domain.PlatformGemini, Type: domain.AccountTypeOAuth,
				Credentials: map[string]any{"pool_mode": true}},
			expectRateLimited: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &testutil.RateLimit429AccountRepoStub{}
			svc := &GeminiMessagesCompatService{
				accountRepo:      repo,
				rateLimitService: appscheduler.NewRateLimitService(repo, nil, &config.Config{}, nil, nil),
			}
			svc.handleGeminiUpstreamError(context.Background(), tt.account, http.StatusTooManyRequests, http.Header{}, body)

			if !tt.expectRateLimited {
				require.Zero(t, repo.RateLimitCalls)
				return
			}
			require.Equal(t, 1, repo.RateLimitCalls)
			require.Equal(t, tt.account.ID, repo.LastRateLimitID)
		})
	}
}

func TestHandleGeminiUpstreamError_APIKeySubsecondRetryHint(t *testing.T) {
	tests := []struct {
		name   string
		body   string
		offset time.Duration
		wait   time.Duration
	}{
		{
			name: "fractional_milliseconds",
			body: `{"error":{"message":"Quota exceeded. Please retry in 736.228256ms."}}`,
			wait: time.Second,
		},
		{
			name:   "deadline_crosses_second_boundary",
			body:   `{"error":{"message":"Please retry in 999ms."}}`,
			offset: 999 * time.Millisecond,
			wait:   1001 * time.Millisecond,
		},
		{
			name:   "deadline_on_second_boundary",
			body:   `{"error":{"message":"Please retry in 999ms."}}`,
			offset: time.Millisecond,
			wait:   999 * time.Millisecond,
		},
		{
			name: "zero_retry_info_does_not_mask_hint",
			body: `{"error":{"message":"Please retry in 736.228256ms.","details":[{"@type":"type.googleapis.com/google.rpc.RetryInfo","retryDelay":"0s"}]}}`,
			wait: time.Second,
		},
		{
			name: "positive_retry_info_takes_priority",
			body: `{"error":{"message":"Please retry in 736.228256ms.","details":[{"@type":"type.googleapis.com/google.rpc.RetryInfo","retryDelay":"3.5s"}]}}`,
			wait: 4 * time.Second,
		},
		{
			name: "daily_quota_takes_priority",
			body: `{"error":{"message":"Quota exceeded for requests per day. Please retry in 736.228256ms."}}`,
		},
		{
			name: "zero_delay_is_not_a_positive_hint",
			body: `{"error":{"message":"Please retry in 0ms.","details":[{"@type":"type.googleapis.com/google.rpc.RetryInfo","retryDelay":"0s"}]}}`,
		},
		{
			name: "invalid_unit",
			body: `{"error":{"message":"Please retry in 736.228256msec."}}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				repo := &testutil.RateLimit429AccountRepoStub{}
				svc := &GeminiMessagesCompatService{accountRepo: repo}
				account := &domain.Account{ID: 608, Platform: domain.PlatformGemini, Type: domain.AccountTypeAPIKey}
				time.Sleep(tt.offset)
				want := time.Now().Add(tt.wait)
				if tt.wait == 0 {
					want = time.Unix(*gatewayprotocol.NextGeminiDailyResetUnix(), 0)
				}

				svc.handleGeminiUpstreamError(context.Background(), account, http.StatusTooManyRequests, http.Header{}, []byte(tt.body))

				require.Equal(t, account.ID, repo.LastRateLimitID)
				require.Equal(t, want.UnixNano(), repo.LastRateLimitReset.UnixNano())
			})
		})
	}
}
