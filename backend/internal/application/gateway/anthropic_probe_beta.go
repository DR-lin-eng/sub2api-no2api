package gateway

import (
	"context"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// EvaluateAnthropicBetaHeader applies the same runtime beta policy used by
// gateway forwarding to an account connection probe. The request model is the
// client model before account mapping, matching the forwarding policy boundary.
func EvaluateAnthropicBetaHeader(
	ctx context.Context,
	reader GatewaySettingsReader,
	header string,
	account *domain.Account,
	model string,
) (string, error) {
	if account == nil || header == "" || account.Platform != domain.PlatformAnthropic || account.IsAnthropicAPIKeyPassthroughEnabled() {
		return header, nil
	}
	policy := evaluateAnthropicBetaPolicy(ctx, reader, header, account, model)
	if policy.blockErr != nil {
		return "", policy.blockErr
	}
	return stripBetaTokensWithSet(header, mergeDropSets(policy.filterSet)), nil
}
