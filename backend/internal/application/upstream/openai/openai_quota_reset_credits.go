package openai

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
)

const openAIQuotaResetCreditsKey = "codex_reset_credit_snapshot"

// CacheResetCreditsSnapshot persists a complete display snapshot after an
// explicit admin refresh. Positive counts without expiration details are not
// cacheable because readers would have no safe way to expire them.
func (s *OpenAIQuotaService) CacheResetCreditsSnapshot(ctx context.Context, accountID int64, credits *gatewayprotocol.OpenAIRateLimitResetCredits) error {
	if credits == nil || (credits.AvailableCount > 0 && len(credits.Credits) == 0) {
		return infraerrors.New(
			http.StatusBadGateway,
			"OPENAI_QUOTA_RESET_CREDITS_REFRESH_FAILED",
			"failed to refresh reset-credit expiration details; cached data was preserved",
		)
	}
	if err := s.accountRepo.UpdateExtra(ctx, accountID, map[string]any{
		openAIQuotaResetCreditsKey: credits,
	}); err != nil {
		return infraerrors.New(
			http.StatusInternalServerError,
			"OPENAI_QUOTA_CACHE_WRITE_FAILED",
			"failed to cache reset-credit details",
		).WithCause(err)
	}
	return nil
}

type openAIRateLimitResetCreditDetailPayload struct {
	ID             string `json:"id,omitempty"`
	CreditID       string `json:"credit_id,omitempty"`
	CreditIDCamel  string `json:"creditId,omitempty"`
	ExpiresAt      string `json:"expires_at,omitempty"`
	ExpiresAtCamel string `json:"expiresAt,omitempty"`
	ResetType      string `json:"reset_type,omitempty"`
	ResetTypeCamel string `json:"resetType,omitempty"`
	Status         string `json:"status,omitempty"`
}

type openAIRateLimitResetCreditDetailsPayload struct {
	AvailableCount        json.RawMessage `json:"available_count,omitempty"`
	AvailableCountCamel   json.RawMessage `json:"availableCount,omitempty"`
	Credits               json.RawMessage `json:"credits,omitempty"`
	RateLimitResetCredits json.RawMessage `json:"rate_limit_reset_credits,omitempty"`
	Items                 json.RawMessage `json:"items,omitempty"`
	Data                  json.RawMessage `json:"data,omitempty"`
}

type openAIRateLimitResetCreditDetails struct {
	AvailableCount       *int
	AvailableCreditCount int
	CreditListPresent    bool
	Credits              []gatewayprotocol.OpenAIRateLimitResetCreditDetail
	AutoResetCandidates  []openAIAutoResetCreditCandidate
	earliestCreditID     string
	earliestCreditExpiry time.Time
}

func ParseOpenAIRateLimitResetCreditDetails(body []byte) (openAIRateLimitResetCreditDetails, error) {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 {
		return openAIRateLimitResetCreditDetails{}, nil
	}

	var rawCredits []*openAIRateLimitResetCreditDetailPayload
	var availableCount *int
	var creditListPresent bool
	if trimmed[0] == '[' {
		if err := json.Unmarshal(trimmed, &rawCredits); err != nil {
			return openAIRateLimitResetCreditDetails{}, err
		}
		creditListPresent = true
	} else {
		var payload openAIRateLimitResetCreditDetailsPayload
		if err := json.Unmarshal(trimmed, &payload); err != nil {
			return openAIRateLimitResetCreditDetails{}, err
		}
		availableCount = parseOpenAIResetCreditAvailableCount(payload.AvailableCount, payload.AvailableCountCamel)
		var err error
		rawCredits, creditListPresent, err = firstPresentResetCreditPayload(
			payload.Credits,
			payload.RateLimitResetCredits,
			payload.Items,
			payload.Data,
		)
		if err != nil {
			return openAIRateLimitResetCreditDetails{AvailableCount: availableCount}, err
		}
	}

	credits := make([]gatewayprotocol.OpenAIRateLimitResetCreditDetail, 0, len(rawCredits))
	availableCreditCount := 0
	var earliestExpiry time.Time
	earliestID := ""
	namedCredits := 0
	candidates := make([]openAIAutoResetCreditCandidate, 0, len(rawCredits))
	for _, raw := range rawCredits {
		if raw == nil {
			continue
		}
		resetType := strings.TrimSpace(raw.ResetType)
		if resetType == "" {
			resetType = strings.TrimSpace(raw.ResetTypeCamel)
		}
		if resetType != "" && !strings.EqualFold(resetType, "codex_rate_limits") {
			continue
		}
		if status := strings.TrimSpace(raw.Status); status != "" && !strings.EqualFold(status, "available") {
			continue
		}
		availableCreditCount++
		expiresAt := strings.TrimSpace(raw.ExpiresAt)
		if expiresAt == "" {
			expiresAt = strings.TrimSpace(raw.ExpiresAtCamel)
		}
		if expiresAt == "" {
			continue
		}
		credits = append(credits, gatewayprotocol.OpenAIRateLimitResetCreditDetail{ExpiresAt: expiresAt})
		id := strings.TrimSpace(appsettings.FirstNonEmpty(raw.ID, raw.CreditID, raw.CreditIDCamel))
		candidates = append(candidates, openAIAutoResetCreditCandidate{ID: id, ExpiresAt: expiresAt})
		if expires, err := time.Parse(time.RFC3339, expiresAt); err == nil && id != "" {
			namedCredits++
			if earliestID == "" || expires.Before(earliestExpiry) {
				earliestID, earliestExpiry = id, expires
			}
		}
	}
	if namedCredits != availableCreditCount || (availableCount != nil && namedCredits != *availableCount) {
		earliestID = ""
	}
	return openAIRateLimitResetCreditDetails{
		AvailableCount:       availableCount,
		AvailableCreditCount: availableCreditCount,
		CreditListPresent:    creditListPresent,
		Credits:              credits,
		AutoResetCandidates:  candidates,
		earliestCreditID:     earliestID,
		earliestCreditExpiry: earliestExpiry,
	}, nil
}

const openAIManualResetCreditLookupTimeout = time.Second

func OpenAIManualResetCreditBody(redeemID string, details *openAIRateLimitResetCreditDetails, now time.Time) map[string]string {
	body := map[string]string{"redeem_request_id": redeemID}
	if details != nil && details.earliestCreditID != "" && details.earliestCreditExpiry.After(now) {
		body["credit_id"] = details.earliestCreditID
	}
	return body
}

func parseOpenAIResetCreditAvailableCount(values ...json.RawMessage) *int {
	for _, value := range values {
		trimmed := bytes.TrimSpace(value)
		if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
			continue
		}

		var count int
		if trimmed[0] == '"' {
			var text string
			if err := json.Unmarshal(trimmed, &text); err != nil {
				continue
			}
			parsed, err := strconv.Atoi(strings.TrimSpace(text))
			if err != nil {
				continue
			}
			count = parsed
		} else if err := json.Unmarshal(trimmed, &count); err != nil {
			continue
		}
		if count >= 0 {
			return &count
		}
	}
	return nil
}

func firstPresentResetCreditPayload(values ...json.RawMessage) ([]*openAIRateLimitResetCreditDetailPayload, bool, error) {
	for _, value := range values {
		trimmed := bytes.TrimSpace(value)
		if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
			continue
		}
		var credits []*openAIRateLimitResetCreditDetailPayload
		if err := json.Unmarshal(trimmed, &credits); err != nil {
			return nil, false, err
		}
		return credits, true, nil
	}
	return nil, false, nil
}
