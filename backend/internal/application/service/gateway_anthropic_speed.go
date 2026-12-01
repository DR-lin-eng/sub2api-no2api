package service

import (
	"log/slog"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/claude"
	"github.com/tidwall/gjson"
)

// anthropicFastServiceTier is the billing tier of an Anthropic speed=fast
// request. Billing treats it like "priority": 2x the Standard price unless the
// channel configures its own Fast multiplier.
const anthropicFastServiceTier = "fast"

// anthropicSpeedServiceTier maps Anthropic speed=fast onto the billable "fast"
// tier. Fast mode exists only on native Anthropic accounts for Claude
// Fable/Mythos 5.2, Opus 5 and Opus 4.8; everything else stays at the Standard
// price so a request the upstream never ran fast is not charged 2x.
func anthropicSpeedServiceTier(account *Account, speed, model string) *string {
	if account == nil || account.Platform != PlatformAnthropic || speed != "fast" {
		return nil
	}
	if account.IsBedrock() || !modelSupportsAnthropicFastMode(model) {
		return nil
	}
	tier := anthropicFastServiceTier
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

func anthropicSpeedModel(parsed *ParsedRequest, result *ForwardResult) string {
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
func attachAnthropicSpeedServiceTier(result *ForwardResult, account *Account, parsed *ParsedRequest, observer *upstreamResponseModelObserver) {
	if result == nil || parsed == nil {
		return
	}
	tier := anthropicSpeedServiceTier(account, parsed.Speed, anthropicSpeedModel(parsed, result))
	if tier == nil {
		return
	}
	result.ServiceTier = tier
	result.UpstreamResponseServiceTier = observer.ServiceTier()
}

func (o *upstreamResponseModelObserver) observeAnthropicSpeed(payload []byte) {
	speed := gjson.GetBytes(payload, "message.usage.speed")
	if !speed.Exists() {
		speed = gjson.GetBytes(payload, "usage.speed")
	}
	if speed.Type != gjson.String {
		return
	}
	var tier string
	switch {
	case strings.EqualFold(speed.Str, "fast"):
		tier = anthropicFastServiceTier
	case strings.EqualFold(speed.Str, "standard"):
		tier = "standard"
	default:
		return
	}
	if o.tier == "" {
		o.tier = tier
	} else if o.tier != tier {
		o.tierConflict = true
	}
}

// ServiceTier returns the tier the upstream reports having used, or "" when
// the response never declared one unambiguously.
func (o *upstreamResponseModelObserver) ServiceTier() string {
	if o == nil || o.tierConflict {
		return ""
	}
	return o.tier
}

// applyForwardServiceTierBillingResolution trusts the upstream declaration
// only to lower the bill: speed=fast answered with usage.speed=standard is
// billed at the Standard price. A missing or unknown declaration keeps the
// requested tier.
func applyForwardServiceTierBillingResolution(account *Account, result *ForwardResult) {
	if result == nil || result.ServiceTier == nil {
		return
	}
	if *result.ServiceTier != anthropicFastServiceTier || result.UpstreamResponseServiceTier != "standard" {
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
