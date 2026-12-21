package openai

import (
	"context"
	"fmt"
	"net/http"
	"sync/atomic"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
	req "github.com/imroc/req/v3"
	"github.com/stretchr/testify/require"
)

type quotaReadSignalCounter struct{ calls atomic.Int32 }

func (n *quotaReadSignalCounter) Notify(int64) { n.calls.Add(1) }

func TestQuotaReadsDoNotScheduleAutoRedemption(t *testing.T) {
	signals := &quotaReadSignalCounter{}
	scheduler.SetOpenAIAutoResetNotifier(signals)
	t.Cleanup(func() { scheduler.ClearOpenAIAutoResetNotifier(signals) })
	var posts atomic.Int32
	svc, repo := newUsageTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			posts.Add(1)
		}
		_, _ = fmt.Fprint(w, `{"rate_limit":{"allowed":false,"limit_reached":true},"rate_limit_reset_credits":{"available_count":1}}`)
	})
	account := repo.accounts[41]
	account.Schedulable = true
	account.Extra = map[string]any{domain.OpenAIAutoResetCreditEnabledExtraKey: true}
	_, err := svc.QueryUsage(t.Context(), 41)
	require.NoError(t, err)
	_, err = svc.QueryUsageWithServerUsage(t.Context(), 41)
	require.NoError(t, err)
	require.Zero(t, signals.calls.Load())
	require.Zero(t, posts.Load())
}

func TestAutoResetRechecksOptInBeforeConsumption(t *testing.T) {
	var posts atomic.Int32
	svc, repo := newUsageTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			posts.Add(1)
		}
		_, _ = fmt.Fprint(w, `{"code":"ok","windows_reset":1}`)
	})
	account := repo.accounts[41]
	account.Schedulable = true
	account.Extra = map[string]any{domain.OpenAIAutoResetCreditEnabledExtraKey: true}
	factory := svc.privacyClientFactory
	svc.privacyClientFactory = func(ctx context.Context, proxy string) (*req.Client, error) {
		account.Extra[domain.OpenAIAutoResetCreditEnabledExtraKey] = false
		return factory(ctx, proxy)
	}
	_, err := svc.ResetCreditTargeted(t.Context(), 41, "test-credit", "test-redeem")
	require.Equal(t, "OPENAI_AUTO_RESET_DISABLED", infraerrors.Reason(err))
	require.Zero(t, posts.Load())
	_, err = svc.ResetCredit(t.Context(), 41)
	require.NoError(t, err)
	require.EqualValues(t, 1, posts.Load())
	capture := &quotaAccountTransportCapture{responseBody: `{"code":"ok","windows_reset":1}`}
	svc.SetHTTPUpstream(capture, nil)
	for _, val := range []any{false, "true", 1, true} {
		account.Extra[domain.OpenAIAutoResetCreditEnabledExtraKey] = val
		account.Schedulable = val != true
		_, err = svc.resetCreditWithAccountTransport(t.Context(), 41, "test-credit", "test-redeem")
		require.Equal(t, "OPENAI_AUTO_RESET_DISABLED", infraerrors.Reason(err))
		require.Nil(t, capture.request)
	}
}
