//go:build unit

package gateway

import (
	"context"
	"testing"
	"time"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/mediaprotocol"
	"github.com/stretchr/testify/require"
)

func TestVideoBalanceSweepNeverRefundsBoundTaskByAge(t *testing.T) {
	repo := newReproVideoBillingRepo()
	record := reproExpiredHold(repo, "old-bound", .5)
	record.ExpiresAt = time.Now().Add(-72 * time.Hour)
	(&OpenAIGatewayService{usageBillingRepo: repo}).sweepExpiredVideoBalanceHolds(context.Background())
	require.Empty(t, repo.releaseCalls, "age does not prove that submitted upstream work failed")
	require.Equal(t, appbilling.BalanceHoldStatusPending, record.Status)
}

func TestMultimodalVideoStatusMissingHoldFailsClosed(t *testing.T) {
	repo := newReproVideoBillingRepo()
	svc := &OpenAIGatewayService{usageBillingRepo: repo}
	body := []byte(`{"id":"unknown-task","status":"completed","url":"https://cdn.example.test/video.mp4"}`)
	rendered, err := svc.applyMultimodalVideoBilling(context.Background(), reproHoldModeContext(), nil,
		mediaprotocol.VideoStatus, "unknown-task", nil, body)
	require.ErrorIs(t, err, appbilling.ErrBalanceHoldFailed)
	require.Equal(t, body, rendered)
	require.Empty(t, repo.captureCalls)

	rendered, err = svc.applyMultimodalVideoBilling(context.Background(), reproSubscriptionContext(), nil,
		mediaprotocol.VideoStatus, "unknown-task", nil, body)
	require.NoError(t, err, "subscription requests legitimately have no balance hold")
	require.Equal(t, body, rendered)
}

func TestMultimodalVideoStatusReleasedHoldFailsClosed(t *testing.T) {
	repo := newReproVideoBillingRepo()
	record := reproExpiredHold(repo, "released-status", .5)
	record.Status = appbilling.BalanceHoldStatusReleased
	body := []byte(`{"id":"upstream-released-status","status":"completed","url":"https://cdn.example.test/video.mp4"}`)
	rendered, err := (&OpenAIGatewayService{usageBillingRepo: repo}).applyMultimodalVideoBilling(
		context.Background(), reproHoldModeContext(), nil, mediaprotocol.VideoStatus,
		record.UpstreamRequestID, nil, body)
	require.ErrorIs(t, err, appbilling.ErrBalanceHoldFailed)
	require.Equal(t, body, rendered)
	require.Empty(t, repo.captureCalls)
}
