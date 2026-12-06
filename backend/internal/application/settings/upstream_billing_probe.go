package settings

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
)

const (
	// These values live in accounts.extra so PR2 does not require a schema migration.
	UpstreamBillingProbeExtraKey           = domain.UpstreamBillingProbeExtraKey
	UpstreamBillingProbeEnabledExtraKey    = domain.UpstreamBillingProbeEnabledExtraKey
	UpstreamBillingRateSyncEnabledExtraKey = domain.UpstreamBillingRateSyncEnabledExtraKey
	// Sort metadata is written only after the probe payload has passed the
	// service's multiplier, clock-window, and timezone validation.
	UpstreamBillingProbeSortMetadataVersionKey = domain.UpstreamBillingProbeSortMetadataVersionKey
	UpstreamBillingProbePeakStartMinuteKey     = domain.UpstreamBillingProbePeakStartMinuteKey
	UpstreamBillingProbePeakEndMinuteKey       = domain.UpstreamBillingProbePeakEndMinuteKey
	UpstreamBillingProbeSortMetadataVersion    = domain.UpstreamBillingProbeSortMetadataVersion

	upstreamBillingProbeDefaultIntervalMinutes = 30
	UpstreamBillingProbeMinIntervalMinutes     = 5
	upstreamBillingProbeMaxIntervalMinutes     = 24 * 60
	UpstreamBillingProbeCycleInterval          = time.Minute
	UpstreamBillingProbeRequestTimeout         = 10 * time.Second
	UpstreamBillingProbeMaxBodyBytes           = 64 * 1024
	UpstreamBillingProbeMaxPerCycle            = 20
	UpstreamBillingProbeConcurrency            = 4
	UpstreamBillingProbeMaxDelay               = 24 * time.Hour
	UpstreamBillingProbeUnsupportedDelayFactor = 8
	UpstreamBillingProbeAccountRateScale       = 10000.0
	UpstreamBillingProbeLeaderLockKey          = "upstream:billing:probe:leader"
	UpstreamBillingProbeLeaderLockTTL          = 2 * time.Minute
)

// UpstreamBillingProbeSettings controls the periodic probe runner.
type UpstreamBillingProbeSettings struct {
	Enabled         bool `json:"enabled"`
	IntervalMinutes int  `json:"interval_minutes"`
}

// GetUpstreamBillingProbeSettings returns defaults when the setting is absent.
func (s *SettingService) GetUpstreamBillingProbeSettings(ctx context.Context) (*UpstreamBillingProbeSettings, error) {
	defaults := DefaultUpstreamBillingProbeSettings()
	if s == nil || s.settingRepo == nil {
		return defaults, nil
	}
	value, err := s.settingRepo.GetValue(ctx, domain.SettingKeyUpstreamBillingProbeSettings)
	if err != nil {
		if errors.Is(err, domain.ErrSettingNotFound) {
			return defaults, nil
		}
		return nil, fmt.Errorf("get upstream billing probe settings: %w", err)
	}
	if strings.TrimSpace(value) == "" {
		return defaults, nil
	}
	settings := *defaults
	if err := json.Unmarshal([]byte(value), &settings); err != nil {
		return nil, fmt.Errorf("parse upstream billing probe settings: %w", err)
	}
	if settings.IntervalMinutes == 0 {
		settings.IntervalMinutes = defaults.IntervalMinutes
	}
	normalizeUpstreamBillingProbeSettings(&settings)
	return &settings, nil
}

// SetUpstreamBillingProbeSettings validates and persists the runner settings.
func (s *SettingService) SetUpstreamBillingProbeSettings(ctx context.Context, settings *UpstreamBillingProbeSettings) error {
	if s == nil || s.settingRepo == nil {
		return fmt.Errorf("setting repository is unavailable")
	}
	if settings == nil {
		return infraerrors.BadRequest("INVALID_UPSTREAM_BILLING_PROBE_SETTINGS", "settings cannot be nil")
	}
	if settings.IntervalMinutes < UpstreamBillingProbeMinIntervalMinutes || settings.IntervalMinutes > upstreamBillingProbeMaxIntervalMinutes {
		return infraerrors.BadRequest(
			"INVALID_UPSTREAM_BILLING_PROBE_INTERVAL",
			fmt.Sprintf("interval_minutes must be between %d and %d", UpstreamBillingProbeMinIntervalMinutes, upstreamBillingProbeMaxIntervalMinutes),
		)
	}
	normalizeUpstreamBillingProbeSettings(settings)
	data, err := json.Marshal(settings)
	if err != nil {
		return fmt.Errorf("marshal upstream billing probe settings: %w", err)
	}
	return s.settingRepo.Set(ctx, domain.SettingKeyUpstreamBillingProbeSettings, string(data))
}

func DefaultUpstreamBillingProbeSettings() *UpstreamBillingProbeSettings {
	return &UpstreamBillingProbeSettings{Enabled: true, IntervalMinutes: upstreamBillingProbeDefaultIntervalMinutes}
}

func normalizeUpstreamBillingProbeSettings(settings *UpstreamBillingProbeSettings) {
	if settings.IntervalMinutes < UpstreamBillingProbeMinIntervalMinutes {
		settings.IntervalMinutes = UpstreamBillingProbeMinIntervalMinutes
	}
	if settings.IntervalMinutes > upstreamBillingProbeMaxIntervalMinutes {
		settings.IntervalMinutes = upstreamBillingProbeMaxIntervalMinutes
	}
}
