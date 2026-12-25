package usecase

import (
	"github.com/stretchr/testify/require"
	"math"
	"testing"
)

func TestPaymentToleranceUsesExactDecimalBoundary(t *testing.T) {
	for _, test := range []struct {
		actual, expected float64
		exceeds          bool
	}{
		{10.01, 10, false}, {10.02, 10, true}, {9.99, 10, false}, {9.98, 10, true},
		{1000.01, 1000, false}, {math.NaN(), 10, true}, {10, math.Inf(1), true},
	} {
		require.Equal(t, test.exceeds, paymentAmountDiffExceedsTolerance(test.actual, test.expected, "CNY"))
	}
	require.False(t, paymentAmountExceedsByMoreThanTolerance(10.01, 10, "CNY"))
	require.True(t, paymentAmountExceedsByMoreThanTolerance(10.02, 10, "CNY"))
	require.True(t, paymentAmountDiffExceedsTolerance(1.0006, 1, "BHD"))
}
