package gateway

import (
	"fmt"
	"strings"

	grokupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/grok"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/mediaprotocol"
	"github.com/tidwall/gjson"
)

// Only advertise a native price and limits when every account claiming a
// public name agrees on the release. Walk declarations once for large pools.
func seedanceCatalog(accounts []domain.Account, models []string) map[string]string {
	if len(models) == 0 {
		return nil
	}
	native := make(map[string]string)
	set := func(id, target string) {
		if previous, exists := native[id]; exists && previous != target {
			native[id] = ""
			return
		}
		native[id] = target
	}
	for i := range accounts {
		account := &accounts[i]
		mapping := account.GetModelMapping()
		if len(mapping) == 0 {
			if !account.IsArkMediaAccount() {
				return nil
			}
			for _, id := range models {
				set(id, SeedanceModelForAccount(account, id))
			}
			continue
		}
		for id, mapped := range mapping {
			if strings.Contains(id, "*") {
				for _, public := range models {
					if strings.HasPrefix(public, strings.TrimSuffix(id, "*")) {
						if _, exact := mapping[public]; !exact {
							set(public, seedanceTarget(account, public, mapped))
						}
					}
				}
				continue
			}
			set(id, seedanceTarget(account, id, mapped))
		}
	}
	for id, target := range native {
		if target == "" {
			delete(native, id)
		}
	}
	return native
}

// SeedanceModelForAccount resolves only the selected native account. Pricing
// the public alias when it maps to a more expensive release is unsafe. An
// explicit public release mapped to an opaque ep- endpoint declares its tier.
func SeedanceModelForAccount(account *domain.Account, public string) string {
	if !account.IsArkMediaAccount() {
		return ""
	}
	return seedanceTarget(account, public, account.GetMappedModel(public))
}

func seedanceTarget(account *domain.Account, public, mapped string) string {
	if !account.IsArkMediaAccount() {
		return ""
	}
	mapped = strings.TrimSpace(mapped)
	if mediaprotocol.SeedanceVersion(mapped) != "" {
		return mapped
	}
	if strings.HasPrefix(mapped, "ep-") && mediaprotocol.SeedanceVersion(public) != "" {
		return public
	}
	return ""
}

// SeedanceVideoDimensions normalizes the provider's default tier and reserves
// the maximum output for smart duration. Other platforms keep their own limits.
func SeedanceVideoDimensions(model, rawTier string, duration int, requireTier bool) (string, int, error) {
	tier := strings.ToLower(strings.TrimSpace(rawTier))
	switch tier {
	case "":
		if requireTier {
			return "", 0, ValidateMultimodalVideoRequestTierResolution("")
		}
		tier = domain.VideoBillingResolution720P
	case mediaprotocol.Seedance4K:
	default:
		tier = VideoBillingResolutionTier(tier)
	}
	if err := mediaprotocol.ValidateSeedanceSettings(model, duration, tier); err != nil {
		return "", 0, err
	}
	if duration == -1 {
		duration = mediaprotocol.SeedanceMaxSeconds(model)
	}
	return tier, duration, nil
}

// Use exactly the evidence in the request, never a client-provided price flag.
// The native encoder rechecks this against its final content before sending.
func seedanceHasVideoInput(body []byte) bool {
	refs := gjson.GetBytes(body, "videos")
	if (refs.IsArray() && refs.Get("0").Exists()) || (refs.Type == gjson.String && refs.Str != "") {
		return true
	}
	return gjson.GetBytes(body, `content.#(type=="video_url")`).Exists()
}

// NewVideoBalanceHoldRequest is shared between admission and forwarding. The
// returned dimensions are specific to this account, including after failover.
func NewVideoBalanceHoldRequest(key *domain.APIKey, account *domain.Account, info grokupstream.GrokMediaRequestInfo, body []byte) (VideoBalanceHoldRequest, error) {
	req := VideoBalanceHoldRequest{
		APIKey: key, AccountID: account.ID, Model: info.Model, Resolution: info.Resolution,
		DurationSeconds: MultimodalVideoBillingDurationSeconds(info, body), TierBilling: info.ResolutionTierLocked,
	}
	if key != nil {
		req.UserID = key.UserID
		if key.GroupID != nil {
			req.GroupID = *key.GroupID
		}
	}
	req.SeedanceModel = SeedanceModelForAccount(account, info.Model)
	if req.SeedanceModel == "" {
		if account.IsThirdPartyVideoProvider() {
			// Both entry points now have the canonical, priced duration. The
			// shared Grok parser caps it at 15 seconds for legacy accounts.
			if seconds := gjson.GetBytes(body, "duration").Int(); seconds > 0 && seconds <= mediaprotocol.ThirdPartyVideoMaxSeconds {
				req.DurationSeconds = int(seconds)
			}
		}
		if req.TierBilling {
			req.Resolution = info.ResolutionRaw
		}
		return req, ValidateMultimodalVideoResolution(info.ResolutionRaw, req.TierBilling)
	}
	duration := info.DurationSeconds
	if raw := gjson.GetBytes(body, "duration"); raw.Exists() && gjson.ValidBytes(body) {
		if raw.Type != gjson.Number || float64(raw.Int()) != raw.Float() {
			return req, fmt.Errorf("%w: duration must be an integer", mediaprotocol.ErrUnsupported)
		}
		duration = int(raw.Int())
	}
	req.VideoHasInput = seedanceHasVideoInput(body)
	var err error
	req.Resolution, req.DurationSeconds, err = SeedanceVideoDimensions(req.SeedanceModel, info.ResolutionRaw, duration, req.TierBilling)
	return req, err
}

// A change of account can change both the tier and the reference-video rate.
// Reuse the pending reservation only if the price inputs are identical.
func (req VideoBalanceHoldRequest) SamePriceInputs(other VideoBalanceHoldRequest) bool {
	return req.Model == other.Model && req.SeedanceModel == other.SeedanceModel &&
		req.Resolution == other.Resolution && req.DurationSeconds == other.DurationSeconds &&
		req.VideoHasInput == other.VideoHasInput && req.TierBilling == other.TierBilling
}

func (req VideoBalanceHoldRequest) billingResult() *domain.OpenAIForwardResult {
	return &domain.OpenAIForwardResult{
		VideoCount: 1, VideoResolution: req.Resolution, VideoDurationSeconds: req.DurationSeconds,
		SeedanceModel: req.SeedanceModel, VideoHasInput: req.VideoHasInput,
	}
}
