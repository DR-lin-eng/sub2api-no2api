package service

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"unicode"
)

// Trusted users keep moderation and cyber-policy evidence, but these modes are
// excluded from local automatic penalties even after the user leaves the list.
const (
	ContentModerationModeCyberLogOnly       = "cyber_log_only"
	ContentModerationModeRiskControlLogOnly = "risk_control_log_only"
	riskControlUserAllowlistMaxBytes        = 16384
)

// ParseCyberPolicyUserAllowlist accepts positive user IDs separated by commas
// or whitespace. Invalid input rejects the whole list so a privilege setting is
// never partially applied.
func ParseCyberPolicyUserAllowlist(raw string) (map[int64]struct{}, error) {
	if len(raw) > riskControlUserAllowlistMaxBytes {
		return nil, fmt.Errorf("cyber_policy_user_allowlist must not exceed %d bytes", riskControlUserAllowlistMaxBytes)
	}
	ids := make(map[int64]struct{})
	for _, field := range strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || unicode.IsSpace(r) }) {
		id, err := strconv.ParseInt(field, 10, 64)
		if err != nil || id <= 0 {
			return nil, fmt.Errorf("cyber_policy_user_allowlist must contain positive user IDs separated by commas or whitespace")
		}
		ids[id] = struct{}{}
	}
	return ids, nil
}

// NormalizeCyberPolicyUserAllowlist validates and canonicalizes the stored value.
func NormalizeCyberPolicyUserAllowlist(raw string) (string, error) {
	if _, err := ParseCyberPolicyUserAllowlist(raw); err != nil {
		return "", err
	}
	fields := strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || unicode.IsSpace(r) })
	seen := make(map[string]struct{}, len(fields))
	out := make([]string, 0, len(fields))
	for _, field := range fields {
		id, _ := strconv.ParseInt(field, 10, 64)
		canonical := strconv.FormatInt(id, 10)
		if _, ok := seen[canonical]; ok {
			continue
		}
		seen[canonical] = struct{}{}
		out = append(out, canonical)
	}
	return strings.Join(out, ","), nil
}

// IsCyberPolicyUserAllowlisted reads the cached runtime used by the gateway hot path.
func (s *SettingService) IsCyberPolicyUserAllowlisted(ctx context.Context, userID int64) bool {
	if s == nil || s.settingRepo == nil || userID <= 0 {
		return false
	}
	entry := s.cyberSessionBlockRuntime(ctx)
	if entry == nil {
		return false
	}
	_, ok := entry.allowlistedUsers[userID]
	return ok
}

// CyberPolicyLogOnly reports whether cyber-policy hits for this key's owner are
// recorded without session blocks, ban counting or notifications.
func (s *OpenAIGatewayService) CyberPolicyLogOnly(ctx context.Context, apiKey *APIKey) bool {
	if s == nil || s.settingService == nil || apiKey == nil {
		return false
	}
	userID := apiKey.UserID
	if userID <= 0 && apiKey.User != nil {
		userID = apiKey.User.ID
	}
	return s.settingService.IsCyberPolicyUserAllowlisted(ctx, userID)
}
