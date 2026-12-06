package testutil

import (
	"context"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/usagestats"
)

type GrokQuotaAccountRepo struct {
	*MockAccountRepoForPlatform
	Updates               map[int64]map[string]any `json:"-" yaml:"-"`
	UpdateCalls           int                      `json:"-" yaml:"-"`
	RateLimitedCalls      int                      `json:"-" yaml:"-"`
	LastRateLimitedID     int64                    `json:"-" yaml:"-"`
	LastRateLimitResetAt  time.Time                `json:"-" yaml:"-"`
	TempUnschedCalls      int                      `json:"-" yaml:"-"`
	LastTempUnschedID     int64                    `json:"-" yaml:"-"`
	LastTempUnschedUntil  time.Time                `json:"-" yaml:"-"`
	LastTempUnschedReason string                   `json:"-" yaml:"-"`
	RecoveryClearCalls    int                      `json:"-" yaml:"-"`
	RecoveryObservedAt    time.Time                `json:"-" yaml:"-"`
	RecoveryObservedReset time.Time                `json:"-" yaml:"-"`
	RecoveryClearResult   bool                     `json:"-" yaml:"-"`
}

func (r *GrokQuotaAccountRepo) UpdateExtra(_ context.Context, id int64, updates map[string]any) error {
	r.UpdateCalls++
	if r.Updates == nil {
		r.Updates = make(map[int64]map[string]any)
	}
	r.Updates[id] = updates
	if r.MockAccountRepoForPlatform != nil {
		account := r.AccountsByID[id]
		if account == nil {
			return nil
		}
		if account.Extra == nil {
			account.Extra = make(map[string]any)
		}
		for key, value := range updates {
			account.Extra[key] = value
		}
	}
	return nil
}

func (r *GrokQuotaAccountRepo) SetRateLimited(_ context.Context, id int64, resetAt time.Time) error {
	r.RateLimitedCalls++
	r.LastRateLimitedID = id
	r.LastRateLimitResetAt = resetAt
	return nil
}

func (r *GrokQuotaAccountRepo) SetRateLimitedIfLater(ctx context.Context, id int64, resetAt time.Time) error {
	return r.SetRateLimited(ctx, id, resetAt)
}

func (r *GrokQuotaAccountRepo) ClearRateLimitIfObserved(_ context.Context, _ int64, observedLimitedAt, observedResetAt time.Time) (bool, error) {
	r.RecoveryClearCalls++
	r.RecoveryObservedAt = observedLimitedAt
	r.RecoveryObservedReset = observedResetAt
	return r.RecoveryClearResult, nil
}

func (r *GrokQuotaAccountRepo) SetTempUnschedulable(_ context.Context, id int64, until time.Time, reason string) error {
	r.TempUnschedCalls++
	r.LastTempUnschedID = id
	r.LastTempUnschedUntil = until
	r.LastTempUnschedReason = reason
	return nil
}

type GrokQuotaUsageLogRepo struct {
	ports.UsageLogRepository
	Stats      *usagestats.AccountStats `json:"-" yaml:"-"`
	Err        error                    `json:"-" yaml:"-"`
	Calls      int                      `json:"-" yaml:"-"`
	StartTimes []time.Time              `json:"-" yaml:"-"`
}

func (r *GrokQuotaUsageLogRepo) GetAccountWindowStats(_ context.Context, _ int64, start time.Time) (*usagestats.AccountStats, error) {
	r.Calls++
	r.StartTimes = append(r.StartTimes, start)
	return r.Stats, r.Err
}

func (r *GrokQuotaUsageLogRepo) GetAccountTodayStats(context.Context, int64) (*usagestats.AccountStats, error) {
	return nil, nil
}

type GrokHybridUpstream struct {
	HttpUpstreamRecorder
	mu                   sync.Mutex
	requests             []*http.Request
	bodies               [][]byte
	WeeklyUsagePercent   *float64        `json:"-" yaml:"-"`
	MonthlyLimitCents    *float64        `json:"-" yaml:"-"`
	ActiveStatus         int             `json:"-" yaml:"-"`
	ActiveHeaders        http.Header     `json:"-" yaml:"-"`
	BillingStarted       chan struct{}   `json:"-" yaml:"-"`
	BillingRelease       <-chan struct{} `json:"-" yaml:"-"`
	billingStartOnce     sync.Once
	BillingStatus        int         `json:"-" yaml:"-"`
	WeeklyBillingStatus  int         `json:"-" yaml:"-"`
	MonthlyBillingStatus int         `json:"-" yaml:"-"`
	BillingHeaders       http.Header `json:"-" yaml:"-"`
}

func (u *GrokHybridUpstream) Do(req *http.Request, _ string, _ int64, _ int) (*http.Response, error) {
	var body []byte
	if req != nil && req.Body != nil {
		body, _ = io.ReadAll(req.Body)
	}
	u.mu.Lock()
	u.requests = append(u.requests, req)
	u.bodies = append(u.bodies, body)
	u.mu.Unlock()

	if req.URL.Path == "/v1/responses" {
		status := u.ActiveStatus
		if status == 0 {
			status = http.StatusOK
		}
		headers := u.ActiveHeaders
		if headers == nil {
			headers = http.Header{
				"X-Ratelimit-Limit-Tokens":     []string{"2000000"},
				"X-Ratelimit-Remaining-Tokens": []string{"1500000"},
			}
		}
		return &http.Response{StatusCode: status, Header: headers, Body: io.NopCloser(strings.NewReader(`{"id":"resp_probe"}`))}, nil
	}
	if u.BillingStarted != nil {
		u.billingStartOnce.Do(func() { close(u.BillingStarted) })
	}
	if u.BillingRelease != nil {
		select {
		case <-u.BillingRelease:
		case <-req.Context().Done():
			return nil, req.Context().Err()
		}
	}
	billingStatus := u.BillingStatus
	if req.URL.RawQuery == "format=credits" && u.WeeklyBillingStatus != 0 {
		billingStatus = u.WeeklyBillingStatus
	}
	if req.URL.RawQuery != "format=credits" && u.MonthlyBillingStatus != 0 {
		billingStatus = u.MonthlyBillingStatus
	}
	if billingStatus != 0 && billingStatus != http.StatusOK {
		return &http.Response{
			StatusCode: billingStatus,
			Header:     u.BillingHeaders,
			Body:       io.NopCloser(strings.NewReader(`{"error":{"message":"billing limited"}}`)),
		}, nil
	}

	if req.URL.RawQuery == "format=credits" {
		usage := ""
		if u.WeeklyUsagePercent != nil {
			usage = `,"creditUsagePercent":` + strconv.FormatFloat(*u.WeeklyUsagePercent, 'f', -1, 64)
		}
		payload := `{"config":{"currentPeriod":{"type":"WEEKLY","start":"2026-07-09T03:25:00Z","end":"2026-07-16T03:25:00Z"}` + usage + `}}`
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(payload))}, nil
	}
	monthlyLimit := ""
	if u.MonthlyLimitCents != nil {
		monthlyLimit = `,"monthlyLimit":{"val":` + strconv.FormatFloat(*u.MonthlyLimitCents, 'f', -1, 64) + `}`
	}
	monthlyPayload := `{"config":{"billingPeriodStart":"2026-07-01T00:00:00Z","billingPeriodEnd":"2026-08-01T00:00:00Z"` + monthlyLimit + `}}`
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(monthlyPayload)),
	}, nil
}

func (u *GrokHybridUpstream) Snapshot() ([]*http.Request, [][]byte) {
	u.mu.Lock()
	defer u.mu.Unlock()
	requests := append([]*http.Request(nil), u.requests...)
	bodies := make([][]byte, len(u.bodies))
	for i := range u.bodies {
		bodies[i] = append([]byte(nil), u.bodies[i]...)
	}
	return requests, bodies
}
