package repository

import (
	"errors"
	"strconv"
	"strings"

	dbent "github.com/DR-lin-eng/sub2api-no2api/ent"
	dbaccount "github.com/DR-lin-eng/sub2api-no2api/ent/account"
	dbpredicate "github.com/DR-lin-eng/sub2api-no2api/ent/predicate"
	appaccounts "github.com/DR-lin-eng/sub2api-no2api/internal/application/accounts"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"

	entsql "entgo.io/ent/dialect/sql"
)

// oauthQuotaExhaustedPredicate matches persisted OAuth quota observations.
// OpenAI/Codex stores percentages in the 0..100 range, while Anthropic's
// passive windows store utilization as a 0..1 ratio. jsonb_path_exists keeps
// malformed or string-valued custom extra fields from causing a numeric cast
// error and naturally treats missing observations as unknown (not exhausted).
func oauthQuotaExhaustedPredicate() dbpredicate.Account {
	return dbpredicate.Account(func(s *entsql.Selector) {
		extra := s.C(dbaccount.FieldExtra)
		s.Where(entsql.ExprP(oauthQuotaExhaustedExpression(extra, s.C(dbaccount.FieldSessionWindowEnd))))
	})
}

func oauthQuotaExhaustedExpression(extra, sessionWindowEnd string) string {
	branches := []string{
		jsonQuotaWindowPredicate(extra, "codex_5h_used_percent", 100, jsonQuotaWindowActivePredicate(extra, "codex_5h_reset_at", "codex_5h_reset_after_seconds")),
		jsonQuotaWindowPredicate(extra, "codex_7d_used_percent", 100, jsonQuotaWindowActivePredicate(extra, "codex_7d_reset_at", "codex_7d_reset_after_seconds")),
		jsonQuotaWindowPredicate(extra, "codex_primary_used_percent", 100, jsonQuotaWindowActivePredicate(extra, "codex_primary_reset_at", "codex_primary_reset_after_seconds")),
		jsonQuotaWindowPredicate(extra, "codex_secondary_used_percent", 100, jsonQuotaWindowActivePredicate(extra, "codex_secondary_reset_at", "codex_secondary_reset_after_seconds")),
		jsonQuotaWindowPredicate(extra, "session_window_utilization", 1, "("+sessionWindowEnd+" IS NULL OR "+sessionWindowEnd+" > NOW())"),
		jsonQuotaWindowPredicate(extra, "passive_usage_7d_utilization", 1, jsonFutureUnixPredicate(extra, "passive_usage_7d_reset")),
		jsonQuotaWindowPredicate(extra, "passive_usage_7d_oi_utilization", 1, jsonFutureUnixPredicate(extra, "passive_usage_7d_oi_reset")),
		jsonQuotaWindowPredicate(extra, "grok_billing_snapshot.usage_percent", 100, grokBillingWindowActivePredicate(extra)),
		jsonQuotaWindowPredicate(extra, "grok_billing_snapshot.used_percent", 100, grokBillingWindowActivePredicate(extra)),
		// The active App Server snapshot stores epoch reset times below dynamic
		// limit IDs. These branches cover it without treating an expired window
		// as exhausted.
		jsonSnapshotWindowExhaustedPredicate(extra, "primary"),
		jsonSnapshotWindowExhaustedPredicate(extra, "secondary"),
		jsonSnapshotFlatWindowExhaustedPredicate(extra),
		jsonLegacySnapshotWindowExhaustedPredicate(extra, "primary_window"),
		jsonLegacySnapshotWindowExhaustedPredicate(extra, "secondary_window"),
	}
	return "(" + strings.Join(branches, " OR ") + ")"
}

func oauthQuotaKnownExpression(extra string) string {
	paths := []string{
		"codex_5h_used_percent",
		"codex_7d_used_percent",
		"codex_primary_used_percent",
		"codex_secondary_used_percent",
		"session_window_utilization",
		"passive_usage_7d_utilization",
		"passive_usage_7d_oi_utilization",
		"grok_billing_snapshot.usage_percent",
		"grok_billing_snapshot.used_percent",
		"codex_rate_limit_snapshot.rate_limits_by_limit_id.*.primary.used_percent",
		"codex_rate_limit_snapshot.rate_limits_by_limit_id.*.secondary.used_percent",
		"codex_rate_limit_snapshot.rate_limits_by_limit_id.*.used_percent",
		"codex_rate_limit_snapshot.rate_limit.primary_window.used_percent",
		"codex_rate_limit_snapshot.rate_limit.secondary_window.used_percent",
	}
	known := make([]string, 0, len(paths))
	for _, path := range paths {
		known = append(known, jsonNumericPathExists(extra, path, ">=", 0))
	}
	return "(" + strings.Join(known, " OR ") + ")"
}

func oauthQuotaHasQuotaPredicate() dbpredicate.Account {
	return dbpredicate.Account(func(s *entsql.Selector) {
		extra := s.C(dbaccount.FieldExtra)
		known := oauthQuotaKnownExpression(extra)
		exhausted := oauthQuotaExhaustedExpression(extra, s.C(dbaccount.FieldSessionWindowEnd))
		// A row is available only when it has a known supported snapshot and no
		// currently active window is full. Expired windows are therefore usable
		// again, while unknown snapshots stay out of this filter.
		s.Where(entsql.ExprP("(" + known + " AND NOT " + exhausted + ")"))
	})
}

func openAIQuotaWithResetPredicate() dbpredicate.Account {
	return dbpredicate.Account(func(s *entsql.Selector) {
		extra := s.C(dbaccount.FieldExtra)
		s.Where(entsql.ExprP(jsonResetCreditAvailablePredicate(extra)))
	})
}

func openAIQuotaWindowExhaustedPredicate(window string) dbpredicate.Account {
	return dbpredicate.Account(func(s *entsql.Selector) {
		extra := s.C(dbaccount.FieldExtra)
		var branches []string
		switch window {
		case "5h":
			branches = []string{
				jsonQuotaWindowPredicate(extra, "codex_5h_used_percent", 100, jsonQuotaWindowActivePredicate(extra, "codex_5h_reset_at", "codex_5h_reset_after_seconds")),
				jsonLegacyCodexWindowExhaustedPredicate(extra, "primary", 240, 360),
				jsonLegacyCodexWindowExhaustedPredicate(extra, "secondary", 240, 360),
				jsonLegacyCodexWindowExhaustedWithoutDurationPredicate(extra, "secondary"),
				jsonSnapshotWindowExhaustedPredicateForDuration(extra, "primary", 240, 360),
				jsonSnapshotWindowExhaustedPredicateForDuration(extra, "secondary", 240, 360),
				jsonSnapshotFlatWindowExhaustedPredicateForDuration(extra, 240, 360),
				jsonLegacySnapshotWindowExhaustedPredicateForDuration(extra, "primary_window", 10800, 21600),
				jsonLegacySnapshotWindowExhaustedPredicateForDuration(extra, "secondary_window", 10800, 21600),
			}
		case "7d":
			branches = []string{
				jsonQuotaWindowPredicate(extra, "codex_7d_used_percent", 100, jsonQuotaWindowActivePredicate(extra, "codex_7d_reset_at", "codex_7d_reset_after_seconds")),
				jsonLegacyCodexWindowExhaustedPredicate(extra, "primary", 10000, 10160),
				jsonLegacyCodexWindowExhaustedPredicate(extra, "secondary", 10000, 10160),
				jsonLegacyCodexWindowExhaustedWithoutDurationPredicate(extra, "primary"),
				jsonSnapshotWindowExhaustedPredicateForDuration(extra, "primary", 10000, 10160),
				jsonSnapshotWindowExhaustedPredicateForDuration(extra, "secondary", 10000, 10160),
				jsonSnapshotFlatWindowExhaustedPredicateForDuration(extra, 10000, 10160),
				jsonLegacySnapshotWindowExhaustedPredicateForDuration(extra, "primary_window", 604000, 605600),
				jsonLegacySnapshotWindowExhaustedPredicateForDuration(extra, "secondary_window", 604000, 605600),
			}
		}
		if len(branches) > 0 {
			s.Where(entsql.ExprP("(" + strings.Join(branches, " OR ") + ")"))
		}
	})
}

func jsonPathExists(extra, path string) string {
	return "jsonb_path_exists(" + extra + ", '" + path + "')"
}

func jsonPathExistsWithNow(extra, path string) string {
	return "jsonb_path_exists(" + extra + ", '" + path + "', jsonb_build_object('now', EXTRACT(EPOCH FROM NOW())))"
}

func jsonNumericPathExists(extra, path, operator string, threshold float64) string {
	thresholdText := strconv.FormatFloat(threshold, 'f', -1, 64)
	return jsonPathExists(extra, "$."+path+" ? (@ "+operator+" "+thresholdText+")")
}

func jsonQuotaWindowPredicate(extra, key string, threshold float64, activePredicate string) string {
	return "(" + jsonNumericPathExists(extra, key, ">=", threshold) + " AND " + activePredicate + ")"
}

func jsonQuotaWindowActivePredicate(extra, resetAtKey, resetAfterKey string) string {
	resetAtValue := extra + " #> '{" + resetAtKey + "}'"
	resetAtText := extra + " #>> '{" + resetAtKey + "}'"
	if resetAfterKey == "" {
		return "(CASE WHEN jsonb_typeof(" + resetAtValue + ") = 'string' AND " + resetAtText + " ~ '^[0-9]{4}-[0-9]{2}-[0-9]{2}T' THEN (" + resetAtText + ")::timestamptz > NOW() ELSE TRUE END)"
	}
	resetAfterValue := extra + " #> '{" + resetAfterKey + "}'"
	resetAfterText := extra + " #>> '{" + resetAfterKey + "}'"
	updatedAtValue := extra + " #> '{codex_usage_updated_at}'"
	updatedAtText := extra + " #>> '{codex_usage_updated_at}'"
	return "(CASE " +
		"WHEN jsonb_typeof(" + resetAtValue + ") = 'string' AND " + resetAtText + " ~ '^[0-9]{4}-[0-9]{2}-[0-9]{2}T' THEN (" + resetAtText + ")::timestamptz > NOW() " +
		"WHEN jsonb_typeof(" + resetAfterValue + ") = 'number' AND jsonb_typeof(" + updatedAtValue + ") = 'string' AND " + updatedAtText + " ~ '^[0-9]{4}-[0-9]{2}-[0-9]{2}T' THEN (" + updatedAtText + ")::timestamptz + (" + resetAfterText + ")::double precision * INTERVAL '1 second' > NOW() " +
		"ELSE TRUE END)"
}

func jsonResetCreditAvailablePredicate(extra string) string {
	positiveCount := "(" +
		jsonNumericPathExists(extra, "codex_reset_credit_snapshot.available_count", ">", 0) + " OR " +
		jsonNumericPathExists(extra, "codex_reset_credit_snapshot.availableCount", ">", 0) + ")"
	credits := extra + " #> '{codex_reset_credit_snapshot,credits}'"
	expiresAt := "COALESCE(credit #>> '{expires_at}', credit #>> '{expiresAt}')"
	return "(" + positiveCount + " AND EXISTS (SELECT 1 FROM jsonb_array_elements(" +
		"CASE WHEN jsonb_typeof(" + credits + ") = 'array' THEN " + credits + " ELSE '[]'::jsonb END" +
		") AS credit WHERE " + expiresAt + " <> '' AND CASE WHEN " + expiresAt +
		" ~ '^[0-9]{4}-[0-9]{2}-[0-9]{2}T' THEN (" + expiresAt + ")::timestamptz > NOW() ELSE TRUE END))"
}

func jsonLegacyCodexWindowExhaustedPredicate(extra, window string, minMinutes, maxMinutes int) string {
	return "(" +
		jsonNumericPathExists(extra, "codex_"+window+"_used_percent", ">=", 100) + " AND " +
		jsonNumericPathExists(extra, "codex_"+window+"_window_minutes", ">=", float64(minMinutes)) + " AND " +
		jsonNumericPathExists(extra, "codex_"+window+"_window_minutes", "<=", float64(maxMinutes)) + " AND " +
		jsonQuotaWindowActivePredicate(extra, "codex_"+window+"_reset_at", "codex_"+window+"_reset_after_seconds") + ")"
}

func jsonLegacyCodexWindowExhaustedWithoutDurationPredicate(extra, window string) string {
	return "(" +
		jsonNumericPathExists(extra, "codex_"+window+"_used_percent", ">=", 100) + " AND NOT " +
		jsonPathExists(extra, "$.codex_"+window+"_window_minutes") + " AND " +
		jsonQuotaWindowActivePredicate(extra, "codex_"+window+"_reset_at", "codex_"+window+"_reset_after_seconds") + ")"
}

func jsonSnapshotWindowExhaustedPredicate(extra, window string) string {
	return jsonPathExistsWithNow(extra, "$.codex_rate_limit_snapshot.rate_limits_by_limit_id.*."+window+" ? (@.used_percent >= 100 && (!exists(@.resets_at) || @.resets_at > $now))")
}

func jsonSnapshotFlatWindowExhaustedPredicate(extra string) string {
	return jsonPathExistsWithNow(extra, "$.codex_rate_limit_snapshot.rate_limits_by_limit_id.* ? (@.used_percent >= 100 && (!exists(@.resets_at) || @.resets_at > $now))")
}

func jsonSnapshotWindowExhaustedPredicateForDuration(extra, window string, minMinutes, maxMinutes int) string {
	return jsonPathExistsWithNow(extra, "$.codex_rate_limit_snapshot.rate_limits_by_limit_id.*."+window+" ? (@.used_percent >= 100 && @.window_duration_mins >= "+strconv.Itoa(minMinutes)+" && @.window_duration_mins <= "+strconv.Itoa(maxMinutes)+" && (!exists(@.resets_at) || @.resets_at > $now))")
}

func jsonSnapshotFlatWindowExhaustedPredicateForDuration(extra string, minMinutes, maxMinutes int) string {
	return jsonPathExistsWithNow(extra, "$.codex_rate_limit_snapshot.rate_limits_by_limit_id.* ? (@.used_percent >= 100 && @.window_duration_mins >= "+strconv.Itoa(minMinutes)+" && @.window_duration_mins <= "+strconv.Itoa(maxMinutes)+" && (!exists(@.resets_at) || @.resets_at > $now))")
}

func jsonLegacySnapshotWindowExhaustedPredicate(extra, window string) string {
	return jsonPathExistsWithNow(extra, "$.codex_rate_limit_snapshot.rate_limit."+window+" ? (@.used_percent >= 100 && (!exists(@.reset_at) || @.reset_at > $now))")
}

func jsonLegacySnapshotWindowExhaustedPredicateForDuration(extra, window string, minSeconds, maxSeconds int) string {
	return jsonPathExistsWithNow(extra, "$.codex_rate_limit_snapshot.rate_limit."+window+" ? (@.used_percent >= 100 && @.limit_window_seconds >= "+strconv.Itoa(minSeconds)+" && @.limit_window_seconds <= "+strconv.Itoa(maxSeconds)+" && (!exists(@.reset_at) || @.reset_at > $now))")
}

func grokBillingWindowActivePredicate(extra string) string {
	return "(" +
		jsonFutureTimestampPredicatePath(extra, "grok_billing_snapshot,period_end") +
		" AND " +
		jsonFutureTimestampPredicatePath(extra, "grok_billing_snapshot,billing_period_end") +
		")"
}

func jsonFutureTimestampPredicatePath(extra, path string) string {
	jsonValue := extra + " #> '{" + path + "}'"
	textValue := extra + " #>> '{" + path + "}'"
	return "(CASE WHEN jsonb_typeof(" + jsonValue + ") = 'string' AND " + textValue + " ~ '^[0-9]{4}-[0-9]{2}-[0-9]{2}T' THEN (" + textValue + ")::timestamptz > NOW() ELSE TRUE END)"
}

func jsonFutureUnixPredicate(extra, key string) string {
	jsonValue := extra + " #> '{" + key + "}'"
	textValue := extra + " #>> '{" + key + "}'"
	return "(CASE WHEN jsonb_typeof(" + jsonValue + ") = 'number' AND " + textValue + " ~ '^[0-9]+(\\.[0-9]+)?$' THEN (" + textValue + ")::numeric > EXTRACT(EPOCH FROM NOW()) ELSE TRUE END)"
}

func applyOAuthQuotaFilter(q *dbent.AccountQuery, filter string) (*dbent.AccountQuery, error) {
	normalized, err := appaccounts.NormalizeAccountOAuthQuotaFilter(filter)
	if err != nil {
		return nil, err
	}
	filter = normalized
	switch filter {
	case "":
		return q, nil
	case appaccounts.AccountOAuthQuotaFilterExhausted:
		// The filter is specifically for OAuth accounts. Combining it with an
		// explicit non-OAuth type in the UI correctly yields an empty result.
		return q.Where(
			dbaccount.TypeEQ(domain.AccountTypeOAuth),
			oauthQuotaExhaustedPredicate(),
		), nil
	case appaccounts.AccountOAuthQuotaFilterHasQuota:
		return q.Where(
			dbaccount.TypeEQ(domain.AccountTypeOAuth),
			oauthQuotaHasQuotaPredicate(),
		), nil
	case appaccounts.AccountOAuthQuotaFilterWithReset:
		return q.Where(
			dbaccount.PlatformEQ(domain.PlatformOpenAI),
			dbaccount.TypeEQ(domain.AccountTypeOAuth),
			openAIQuotaWithResetPredicate(),
		), nil
	case appaccounts.AccountOAuthQuotaFilter5hExhausted:
		return q.Where(
			dbaccount.PlatformEQ(domain.PlatformOpenAI),
			dbaccount.TypeEQ(domain.AccountTypeOAuth),
			openAIQuotaWindowExhaustedPredicate("5h"),
		), nil
	case appaccounts.AccountOAuthQuotaFilter7dExhausted:
		return q.Where(
			dbaccount.PlatformEQ(domain.PlatformOpenAI),
			dbaccount.TypeEQ(domain.AccountTypeOAuth),
			openAIQuotaWindowExhaustedPredicate("7d"),
		), nil
	default:
		return nil, errors.New("invalid OAuth quota filter")
	}
}
