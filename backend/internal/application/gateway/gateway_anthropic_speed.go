package gateway

import (
	"log/slog"
	"strings"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/claude"
)

// anthropicSpeedServiceTier maps Anthropic speed=fast onto the billable "fast"
// tier. Fast mode exists only on native Anthropic accounts for Claude
// Fable/Mythos 5.2, Opus 5 and Opus 4.8; everything else stays at the Standard
// price so a request the upstream never ran fast is not charged 2x.
func AnthropicSpeedServiceTier(account *domain.Account, speed, model string) *string {
	if account == nil || account.Platform != domain.PlatformAnthropic || speed != "fast" {
		return nil
	}
	if account.IsBedrock() || !modelSupportsAnthropicFastMode(model) {
		return nil
	}
	tier := gatewayprotocol.AnthropicFastServiceTier
	return &tier
}

func modelSupportsAnthropicFastMode(model string) bool {
	if claude.IsFable52(model) || claude.IsMythos52(model) {
		return true
	}
	modelLower := strings.ToLower(strings.TrimSpace(model))
	if !strings.Contains(modelLower, "opus") {
		return false
	}
	// Match "opus-5" as a unit: a bare "5" would also match claude-opus-4-5.
	if strings.Contains(modelLower, "opus-5") || strings.Contains(modelLower, "opus5") {
		return true
	}
	return strings.Contains(modelLower, "4.8") || strings.Contains(modelLower, "4-8")
}

func anthropicSpeedModel(parsed *gatewayprotocol.ParsedRequest, result *domain.ForwardResult) string {
	if result != nil {
		if upstreamModel := strings.TrimSpace(result.UpstreamModel); upstreamModel != "" {
			return upstreamModel
		}
	}
	if parsed == nil {
		return ""
	}
	return parsed.Model
}

// attachAnthropicSpeedServiceTier records the requested tier and the tier the
// upstream reports (usage.speed) on a finished forward result.
func AttachAnthropicSpeedServiceTier(result *domain.ForwardResult, account *domain.Account, parsed *gatewayprotocol.ParsedRequest, observer *gatewayprotocol.UpstreamResponseModelObserver) {
	if result == nil || parsed == nil {
		return
	}
	tier := AnthropicSpeedServiceTier(account, parsed.Speed, anthropicSpeedModel(parsed, result))
	if tier == nil {
		return
	}
	result.ServiceTier = tier
	result.UpstreamResponseServiceTier = observer.ServiceTier()
}

// applyForwardServiceTierBillingResolution trusts the upstream declaration
// only to lower the bill: speed=fast answered with usage.speed=standard is
// billed at the Standard price. A missing or unknown declaration keeps the
// requested tier.
func ApplyForwardServiceTierBillingResolution(account *domain.Account, result *domain.ForwardResult) {
	if result == nil || result.ServiceTier == nil {
		return
	}
	if *result.ServiceTier != gatewayprotocol.AnthropicFastServiceTier || result.UpstreamResponseServiceTier != "standard" {
		return
	}
	attrs := []any{
		"component", "service.gateway",
		"request_id", strings.TrimSpace(result.RequestID),
		"requested_tier", *result.ServiceTier,
		"response_tier", result.UpstreamResponseServiceTier,
		"billed_tier", "standard",
	}
	if account != nil {
		attrs = append(attrs, "platform", account.Platform, "account_id", account.ID)
	}
	slog.Info("billing.service_tier_downgraded", attrs...)
	result.ServiceTier = nil
}
