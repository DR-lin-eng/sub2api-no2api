//go:build unit

package usecase

import (
	"context"
	"errors"
	"testing"

	dbent "github.com/DR-lin-eng/sub2api-no2api/ent"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/redeem"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestUpstreamSyncPaymentLookupFailureStopsFulfillment(t *testing.T) {
	lookupErr := errors.New("temporary database failure")
	service := &PaymentService{redeemService: redeem.NewRedeemService(testutil.UpstreamSyncRedeemLookup{Err: lookupErr}, nil, nil, nil, nil, nil, nil, nil)}
	err := service.doBalance(context.Background(), &dbent.PaymentOrder{RechargeCode: "TEST"}, nil)
	require.ErrorIs(t, err, lookupErr)
}
