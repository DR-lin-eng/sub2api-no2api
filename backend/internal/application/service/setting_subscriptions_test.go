//go:build unit

package service

import (
	"context"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/payment"
	"github.com/stretchr/testify/require"
)

func TestPaymentService_ValidateOrderInput_RejectsSubscriptionWhenDisabled(t *testing.T) {
	svc := &PaymentService{}
	_, err := svc.ValidateOrderInput(context.Background(), CreateOrderRequest{
		OrderType: payment.OrderTypeSubscription,
		PlanID:    1,
	}, &PaymentConfig{
		Enabled:              true,
		SubscriptionsEnabled: false,
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "subscription plans have been disabled")
}
