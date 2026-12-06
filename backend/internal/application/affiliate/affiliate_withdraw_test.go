//go:build unit

package affiliate

import (
	"context"
	"math"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/stretchr/testify/require"
)

type affiliateWithdrawRepoStub struct {
	affiliateDashboardRepoStub
	calls       int
	userID      int64
	amount      float64
	operationID string
}

func (s *affiliateWithdrawRepoStub) WithdrawQuota(_ context.Context, userID int64, amount float64, operationID string) (*domain.AffiliateWithdrawResult, error) {
	s.calls++
	s.userID, s.amount, s.operationID = userID, amount, operationID
	return &domain.AffiliateWithdrawResult{UserID: userID, Amount: amount, Replayed: true}, nil
}

func TestAffiliateServiceAdminWithdrawQuotaValidation(t *testing.T) {
	repo := &affiliateWithdrawRepoStub{}
	svc := &AffiliateService{repo: repo}
	ctx := context.Background()

	_, err := svc.AdminWithdrawQuota(ctx, 7, 1, "")
	require.ErrorIs(t, err, domain.ErrIdempotencyKeyRequired)
	_, err = svc.AdminWithdrawQuota(ctx, 7, 1, "bad key")
	require.ErrorIs(t, err, domain.ErrIdempotencyKeyInvalid)
	for _, amount := range []float64{0, -1, 1e-9, math.NaN(), math.Inf(1), 2e11} {
		_, err = svc.AdminWithdrawQuota(ctx, 7, amount, "key-1")
		require.ErrorIs(t, err, domain.ErrAffiliateWithdrawAmountInvalid, amount)
	}
	require.Zero(t, repo.calls)

	result, err := svc.AdminWithdrawQuota(ctx, 7, 1.123456789, " key-1 ")
	require.NoError(t, err)
	require.True(t, result.Replayed)
	require.Equal(t, 1, repo.calls)
	require.InDelta(t, 1.12345679, repo.amount, 1e-12)
	require.Len(t, repo.operationID, 64)
	require.Equal(t, affiliateWithdrawOperationID("key-1"), repo.operationID)
	require.NotEqual(t, affiliateWithdrawOperationID("key-2"), repo.operationID)
}
