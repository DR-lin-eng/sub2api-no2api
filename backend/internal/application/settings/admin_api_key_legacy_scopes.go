package settings

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

const LegacyAdminKeyOptionsSetting = "legacy_admin_api_key_options"

// Options are bound to the current secret's digest. Existing software can keep
// its legacy header value; rotating that value does not inherit old privileges.
func (s *SettingService) legacyAdminKeyRecord(ctx context.Context, secret string) (*adminAPIKeyRecord, error) {
	now := time.Now().UTC()
	record := &adminAPIKeyRecord{AdminAPIKey: AdminAPIKey{ID: "legacy", Name: "Legacy Admin API Key",
		KeyPrefix: secret[:adminMinInt(10, len(secret))], LastFour: secret[adminMaxInt(0, len(secret)-4):],
		Scopes: []string{AdminAPIKeyScopeRead}, Status: "active", CreatedAt: now, UpdatedAt: now}, KeyHash: adminAPIKeyDigest(secret)}
	value, err := s.settingRepo.GetValue(ctx, LegacyAdminKeyOptionsSetting)
	if errors.Is(err, domain.ErrSettingNotFound) || err == nil && strings.TrimSpace(value) == "" {
		return record, nil
	}
	if err != nil {
		return nil, err
	}
	var options adminAPIKeyRecord
	if err := json.Unmarshal([]byte(value), &options); err != nil {
		return nil, err
	}
	if options.KeyHash != record.KeyHash {
		return record, nil
	}
	if _, err := normalizeAdminAPIKeyScopes(options.Scopes); err != nil {
		return nil, err
	}
	options.ID = "legacy"
	// Stored legacy options never carry resource restrictions.
	options.AllowedIPs, options.ResourcePolicy = nil, nil
	options.KeyPrefix, options.LastFour = record.KeyPrefix, record.LastFour
	return &options, nil
}

func (s *SettingService) updateLegacyAdminKeyOptions(ctx context.Context, input AdminAPIKeyUpdateInput) (AdminAPIKey, error) {
	if input.FullAccess != nil && *input.FullAccess {
		return AdminAPIKey{}, ErrLegacyAdminAPIKeyFullAccess
	}
	if input.AllowedIPs != nil && len(*input.AllowedIPs) > 0 || input.ResourcePolicy != nil && *input.ResourcePolicy != nil {
		return AdminAPIKey{}, ErrLegacyAdminAPIKeyResourcePolicy
	}
	secret, err := s.settingRepo.GetValue(ctx, domain.SettingKeyAdminAPIKey)
	if err != nil {
		return AdminAPIKey{}, err
	}
	if secret == "" {
		return AdminAPIKey{}, domain.ErrSettingNotFound
	}
	record, err := s.legacyAdminKeyRecord(ctx, secret)
	if err != nil {
		return AdminAPIKey{}, err
	}
	if input.Name != nil {
		name := strings.TrimSpace(*input.Name)
		if name == "" || len(name) > 100 {
			return AdminAPIKey{}, errors.New("name must be between 1 and 100 characters")
		}
		record.Name = name
	}
	if input.Scopes != nil {
		scopes, err := normalizeAdminAPIKeyScopes(*input.Scopes)
		if err != nil {
			return AdminAPIKey{}, err
		}
		record.Scopes = scopes
	}
	if input.ExpiresAt != nil {
		if *input.ExpiresAt != nil && !(*input.ExpiresAt).After(time.Now()) {
			return AdminAPIKey{}, errors.New("expires_at must be in the future")
		}
		record.ExpiresAt = *input.ExpiresAt
	}
	record.UpdatedAt = time.Now().UTC()
	raw, err := json.Marshal(record)
	if err != nil {
		return AdminAPIKey{}, err
	}
	if err := s.settingRepo.Set(ctx, LegacyAdminKeyOptionsSetting, string(raw)); err != nil {
		return AdminAPIKey{}, err
	}
	return cloneAdminAPIKey(record), nil
}
