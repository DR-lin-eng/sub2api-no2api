package subscription

import "context"

// BillingCacheInvalidator is the cache coordination used by subscription mutations.
type BillingCacheInvalidator interface {
	InvalidateSubscription(context.Context, int64, int64) error
	PublishSubscriptionCacheInvalidation(context.Context, string) error
	SubscribeSubscriptionCacheInvalidation(context.Context, func(string)) error
}
