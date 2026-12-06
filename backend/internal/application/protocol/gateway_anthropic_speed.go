package protocol

import (
	"strings"

	"github.com/tidwall/gjson"
)

// anthropicFastServiceTier is the billing tier of an Anthropic speed=fast
// request. Billing treats it like "priority": 2x the Standard price unless the
// channel configures its own Fast multiplier.
const AnthropicFastServiceTier = "fast"

func (o *UpstreamResponseModelObserver) observeAnthropicSpeed(payload []byte) {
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
		tier = AnthropicFastServiceTier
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
func (o *UpstreamResponseModelObserver) ServiceTier() string {
	if o == nil || o.tierConflict {
		return ""
	}
	return o.tier
}
