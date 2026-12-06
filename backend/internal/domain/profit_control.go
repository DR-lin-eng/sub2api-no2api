package domain

import (
	"context"
	"time"
)

type TokenRequestPricingAtCtxKey struct{}

type TokenRequestBillingGroupCtxKey struct{}

func TokenRequestPricingAtFromContext(ctx context.Context) (time.Time, bool) {
	if ctx == nil {
		return time.Time{}, false
	}
	pricingAt, ok := ctx.Value(TokenRequestPricingAtCtxKey{}).(time.Time)
	return pricingAt, ok && !pricingAt.IsZero()
}
