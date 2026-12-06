//go:build unit

package identity

import (
	"context"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/redeem"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestRedeemService_InvalidateRedeemCaches_AuthCache(t *testing.T) {
	invalidator := &testutil.AuthCacheInvalidatorStub{}
	svc := redeem.NewRedeemService(nil, nil, nil, nil, nil, nil, invalidator, nil)

	svc.InvalidateRedeemCaches(context.Background(), 11, &domain.RedeemCode{Type: domain.RedeemTypeBalance})
	svc.InvalidateRedeemCaches(context.Background(), 11, &domain.RedeemCode{Type: domain.RedeemTypeConcurrency})
	groupID := int64(3)
	svc.InvalidateRedeemCaches(context.Background(), 11, &domain.RedeemCode{Type: domain.RedeemTypeSubscription, GroupID: &groupID})

	require.Equal(t, []int64{11, 11, 11}, invalidator.UserIDs)
}
