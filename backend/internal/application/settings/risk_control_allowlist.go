package settings

import (
	"context"
	"strconv"
	"strings"
	"unicode"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// NormalizeCyberPolicyUserAllowlist validates and canonicalizes the stored value.
func NormalizeCyberPolicyUserAllowlist(raw string) (string, error) {
	if _, err := domain.ParseCyberPolicyUserAllowlist(raw); err != nil {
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
