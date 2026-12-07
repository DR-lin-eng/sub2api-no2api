package routing

import (
	"context"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"strings"
)

func CompositePoolActive(ctx context.Context) bool {
	if _, resolved := ResolvedTargetPlatformFromContext(ctx); resolved {
		return false
	}
	return len(CompositeCandidatePlatformsFromContext(ctx)) > 0
}

func CompositeSchedulingPlatformMatchesAccount(ctx context.Context, account *domain.Account, platform string) bool {
	if account == nil {
		return false
	}
	if CompositePoolActive(ctx) {
		return !CompositePoolPlatformDenied(ctx, account.Platform) && CompositePoolContainsPlatform(ctx, account.Platform)
	}
	return account.Platform == platform
}

func CompositeSchedulingModelClaimAllowed(ctx context.Context, account *domain.Account, model string) bool {
	source, _ := CompositeRouteSourceFromContext(ctx)
	if source != CompositeRouteSourceAccount && source != CompositeRouteSourceAccountPool {
		return true
	}
	if public, ok := RequestedPublicModelFromContext(ctx); ok {
		model = public
	}
	return domain.CompositeAccountMeetsClaimTier(ctx, account, model)
}

func GenericCompositePoolActive(ctx context.Context) bool { return CompositePoolActive(ctx) }

func GenericCompositePoolAccountServable(account *domain.Account) bool {
	if account == nil {
		return false
	}
	switch account.Platform {
	case domain.PlatformAnthropic, domain.PlatformGemini, domain.PlatformAntigravity:
		return true
	}
	if account.RequiresOpenAIProtocolChain() {
		return true
	}
	if account.IsAnthropicProtocol() || account.IsAdaptiveAPIProtocol() {
		return account.Type == domain.AccountTypeAPIKey && strings.TrimSpace(account.GetAnthropicProtocolBaseURL()) != ""
	}
	return account.IsOpenAICompatible()
}

func GenericCompositePoolCountableAccount(account *domain.Account) bool {
	if account == nil {
		return false
	}
	switch account.Platform {
	case domain.PlatformAnthropic, domain.PlatformGemini, domain.PlatformAntigravity:
		return true
	}
	return !account.RequiresOpenAIProtocolChain() && (account.IsAnthropicProtocol() || account.IsAdaptiveAPIProtocol())
}
