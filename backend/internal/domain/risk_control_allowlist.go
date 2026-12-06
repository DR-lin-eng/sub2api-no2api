package domain

import (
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
	RiskControlUserAllowlistMaxBytes        = 16384
)

// ParseCyberPolicyUserAllowlist accepts positive user IDs separated by commas
// or whitespace. Invalid input rejects the whole list so a privilege setting is
// never partially applied.
func ParseCyberPolicyUserAllowlist(raw string) (map[int64]struct{}, error) {
	if len(raw) > RiskControlUserAllowlistMaxBytes {
		return nil, fmt.Errorf("cyber_policy_user_allowlist must not exceed %d bytes", RiskControlUserAllowlistMaxBytes)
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
