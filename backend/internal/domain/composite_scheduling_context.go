package domain

import (
	"context"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/ctxkey"
	"strings"
)

func CompositePoolActive(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	if resolved, _ := ctx.Value(ctxkey.ResolvedTargetPlatform).(string); strings.TrimSpace(resolved) != "" {
		return false
	}
	values, _ := ctx.Value(ctxkey.CompositeCandidatePlatforms).([]string)
	return len(values) > 0
}
func CompositePoolPlatformDenied(ctx context.Context, platform string) bool {
	if ctx == nil {
		return false
	}
	values, _ := ctx.Value(ctxkey.CompositePoolDeniedPlatforms).([]string)
	for _, value := range values {
		if value == platform {
			return true
		}
	}
	return false
}
func CompositeSchedulingPlatformMatchesAccount(ctx context.Context, account *Account, platform string) bool {
	if account == nil {
		return false
	}
	if !CompositePoolActive(ctx) {
		return account.Platform == platform
	}
	if CompositePoolPlatformDenied(ctx, account.Platform) {
		return false
	}
	values, _ := ctx.Value(ctxkey.CompositeCandidatePlatforms).([]string)
	for _, candidate := range values {
		if candidate == account.Platform {
			return true
		}
	}
	return false
}
func CompositeSchedulingModelClaimAllowed(ctx context.Context, account *Account, model string) bool {
	if ctx == nil {
		return true
	}
	source, _ := ctx.Value(ctxkey.CompositeRouteSource).(string)
	if source != "account_model" && source != "account_pool" {
		return true
	}
	if public, _ := ctx.Value(ctxkey.RequestedPublicModel).(string); public != "" {
		model = public
	}
	return CompositeAccountMeetsClaimTier(ctx, account, model)
}
