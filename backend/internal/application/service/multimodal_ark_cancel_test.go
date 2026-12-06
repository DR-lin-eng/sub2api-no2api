//go:build unit

package service

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/mediaprotocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type arkCancelFixture struct {
	mu      sync.Mutex
	status  string
	deleted bool
	deletes int
}

func TestArkNativeVideoTaskCancelSettlesBeforeDelete(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const rawID = "cgt-cancel1"
	fx := &arkCancelFixture{status: "queued"}
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fx.mu.Lock()
		defer fx.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		path := "/api/v3/contents/generations/tasks/" + rawID
		switch {
		case r.Method == http.MethodPost:
			fmt.Fprintf(w, `{"id":%q}`, rawID)
		case r.URL.Path == path && fx.deleted:
			w.WriteHeader(http.StatusNotFound)
			fmt.Fprint(w, `{"error":{"code":"ResourceNotFound","message":"not found"}}`)
		case r.Method == http.MethodGet && r.URL.Path == path:
			fmt.Fprintf(w, `{"id":%q,"status":%q,"duration":5,"resolution":"720p","content":{"video_url":"https://cdn.example/out.mp4"},"usage":{"completion_tokens":100}}`, rawID, fx.status)
		case r.Method == http.MethodDelete && r.URL.Path == path:
			fx.deletes++
			fx.deleted = true
			fmt.Fprint(w, `{}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(up.Close)
	account := &Account{ID: 99, Platform: PlatformMultimodal, Type: AccountTypeAPIKey,
		Credentials: map[string]any{"base_url": up.URL + "/api/v3", "api_key": "fixture-key", "media_protocol": "ark"}}
	repo := newReproVideoBillingRepo()
	svc := newOpenAIGatewayForComposition(OpenAIGatewayCompositionFixture{cfg: &config.Config{}, cache: &reproGatewayCache{}, usageBillingRepo: repo, httpUpstream: mediaProtocolHTTP{client: up.Client()}})
	group := Group{ID: 3, Platform: PlatformMultimodal}
	key := &APIKey{ID: 7, UserID: 42, GroupID: &group.ID, Group: &group}
	call := func(op MultimodalMediaEndpoint, id string, body []byte, hold *BalanceHoldRecord) (*httptest.ResponseRecorder, *OpenAIForwardResult, error) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPost, "/api/v3/contents/generations/tasks", bytes.NewReader(body))
		c.Set("api_key", key)
		gatewaycore.MarkMultimodalArkNativeTask(c)
		result, err := svc.ForwardMultimodalMedia(context.Background(), c, account, op, id, body, "application/json", hold)
		return w, result, err
	}
	body, err := gatewaycore.NormalizeArkNativeVideoTaskRequest([]byte(`{"model":"m","content":[{"type":"text","text":"x"}],"duration":5,"resolution":"720p"}`))
	require.NoError(t, err)
	create := func(holdKey string) (string, *BalanceHoldRecord) {
		fx.mu.Lock()
		fx.deleted = false
		fx.mu.Unlock()
		hold := reproExpiredHold(repo, holdKey, 1)
		_, result, err := call(mediaprotocol.VideoGenerate, "", body, hold)
		require.NoError(t, err)
		return result.ResponseID, hold
	}

	// Queued: Ark cancels, then the pending hold is released.
	id, hold := create("ark-cancel-queued")
	w, _, err := call(mediaprotocol.VideoCancel, id, nil, nil)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, BalanceHoldStatusReleased, repo.holds[hold.HoldKey].Status)
	require.Empty(t, repo.captureCalls)
	// Repeating the cancel is idempotent and never deletes twice.
	w, _, err = call(mediaprotocol.VideoCancel, id, nil, nil)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, 1, fx.deletes)
	require.Len(t, repo.releaseCalls, 1)

	// Running: rejected locally, nothing is deleted or released.
	delete(repo.holds, hold.HoldKey)
	fx.status = "running"
	id, hold = create("ark-cancel-running")
	w, _, err = call(mediaprotocol.VideoCancel, id, nil, nil)
	require.NoError(t, err)
	require.Equal(t, http.StatusConflict, w.Code)
	require.Equal(t, 1, fx.deletes)
	require.Equal(t, BalanceHoldStatusPending, repo.holds[hold.HoldKey].Status)

	// Succeeded: settled before the delete reaches Ark.
	fx.status = "succeeded"
	w, _, err = call(mediaprotocol.VideoCancel, id, nil, nil)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, 2, fx.deletes)
	require.Equal(t, BalanceHoldStatusSettled, repo.holds[hold.HoldKey].Status)
	require.Len(t, repo.captureCalls, 1)

	// A settlement failure keeps the finished task upstream.
	delete(repo.holds, hold.HoldKey)
	id, hold = create("ark-cancel-capture-fail")
	repo.captureErr = fmt.Errorf("fixture ledger unavailable")
	_, _, err = call(mediaprotocol.VideoCancel, id, nil, nil)
	require.Error(t, err)
	require.Equal(t, 2, fx.deletes)
	require.Equal(t, BalanceHoldStatusPending, repo.holds[hold.HoldKey].Status)
	repo.captureErr = nil

	// Relay accounts and non-native requests cannot cancel.
	w = httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodDelete, "/v1/videos/"+id, nil)
	c.Set("api_key", key)
	_, err = svc.ForwardMultimodalMedia(context.Background(), c, account, mediaprotocol.VideoCancel, id, nil, "", nil)
	require.ErrorIs(t, err, mediaprotocol.ErrUnsupported)
	require.Equal(t, 2, fx.deletes)
}

func TestMultimodalVideoTokenSettlementRatio(t *testing.T) {
	record := &BalanceHoldRecord{Resolution: VideoBillingResolution720P, DurationSeconds: 5}
	estimate := gatewaycore.EstimateMultimodalVideoCompletionTokens(record.Resolution, record.DurationSeconds)
	require.Greater(t, estimate, 108900)
	require.InDelta(t, 0.5, gatewaycore.MultimodalVideoTokenSettlementRatio(record, estimate/2), 0.001)
	require.Equal(t, 1.0, gatewaycore.MultimodalVideoTokenSettlementRatio(record, 0))
	require.Equal(t, 1.0, gatewaycore.MultimodalVideoTokenSettlementRatio(record, estimate*3))
}

func TestMultimodalVideoTokenCaptureUsesReportedTokens(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Set("api_key", &APIKey{ID: 7, UserID: 42})
	estimate := gatewaycore.EstimateMultimodalVideoCompletionTokens(VideoBillingResolution720P, 5)
	record := &BalanceHoldRecord{HoldKey: "token-hold", UserID: 42, APIKeyID: 7, GroupID: 3, AccountID: 99,
		Model: "seedance", Resolution: VideoBillingResolution720P, DurationSeconds: 5,
		BillingMode: string(BillingModeToken), HoldAmount: 2, BaseAmount: 2, RateMultiplier: 1}
	capture, err := (newOpenAIGatewayForComposition(OpenAIGatewayCompositionFixture{})).MultimodalVideoCapture(context.Background(), c, nil, record, 5, estimate/4)
	require.NoError(t, err)
	require.Equal(t, estimate/4, capture.UsageLog.OutputTokens)
	require.InDelta(t, 0.5, capture.UsageLog.ActualCost, 0.01)
	require.InDelta(t, capture.UsageLog.TotalCost, capture.UsageLog.OutputCost, 1e-9)
}
