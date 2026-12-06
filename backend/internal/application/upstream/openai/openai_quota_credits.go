package openai

import (
	"encoding/json"
)

// OpenAIQuotaCreditsSnapshotKey stores the display-only Codex credit balance
// observed by the last explicit quota refresh.
const OpenAIQuotaCreditsSnapshotKey = "codex_credits_snapshot"

const maxOpenAICreditsBalanceLen = 64

// OpenAICredits is the spendable Codex credit balance from /wham/usage. It is
// separate from reset credits. The balance stays a decimal string to preserve
// precision.
type OpenAICredits struct {
	HasCredits bool    `json:"has_credits"`
	Unlimited  bool    `json:"unlimited"`
	Balance    *string `json:"balance"`
}

type openAICreditsSnapshot struct {
	Credits   *OpenAICredits `json:"credits"`
	FetchedAt int64          `json:"fetched_at"`
}

// parseOpenAICredits returns nil (unknown) for absent or malformed payloads so
// a missing balance is never shown as a fabricated zero.
func parseOpenAICredits(raw json.RawMessage) *OpenAICredits {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var payload struct {
		HasCredits *bool           `json:"has_credits"`
		Unlimited  *bool           `json:"unlimited"`
		Balance    json.RawMessage `json:"balance"`
	}
	if json.Unmarshal(raw, &payload) != nil || payload.HasCredits == nil || payload.Unlimited == nil {
		return nil
	}
	credits := &OpenAICredits{HasCredits: *payload.HasCredits, Unlimited: *payload.Unlimited}
	if len(payload.Balance) > 0 && string(payload.Balance) != "null" {
		var text string
		if json.Unmarshal(payload.Balance, &text) != nil {
			var number json.Number
			if json.Unmarshal(payload.Balance, &number) != nil {
				return nil
			}
			text = number.String()
		}
		if len(text) > maxOpenAICreditsBalanceLen {
			return nil
		}
		credits.Balance = &text
	}
	return credits
}
