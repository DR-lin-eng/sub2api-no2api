package settings

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
)

const (
	DefaultProxyHealthCheckIntervalMinutes = 15
	minProxyHealthCheckIntervalMinutes     = 1
	maxProxyHealthCheckIntervalMinutes     = 24 * 60
	DefaultProxyHealthFailureThreshold     = 3
	minProxyHealthFailureThreshold         = 1
	MaxProxyHealthFailureThreshold         = 10
)

var (
	ErrProxyAutoAssignmentUnavailable = infraerrors.ServiceUnavailable(
		"PROXY_AUTO_ASSIGNMENT_UNAVAILABLE", "proxy auto-assignment is unavailable",
	)
	ErrProxyAutoAssignmentNoActiveProxy = infraerrors.Conflict(
		"PROXY_AUTO_ASSIGNMENT_NO_ACTIVE_PROXY", "proxy auto-assignment requires at least one active proxy",
	)
)

// ProxyAutoAssignmentSettings controls forced account assignment and periodic
// proxy health checks. The feature is opt-in to preserve existing deployments.
type ProxyAutoAssignmentSettings struct {
	Enabled                    bool `json:"enabled"`
	HealthCheckEnabled         bool `json:"health_check_enabled"`
	HealthCheckIntervalMinutes int  `json:"health_check_interval_minutes"`
	FailureThreshold           int  `json:"failure_threshold"`
}

func DefaultProxyAutoAssignmentSettings() *ProxyAutoAssignmentSettings {
	return &ProxyAutoAssignmentSettings{
		Enabled:                    false,
		HealthCheckEnabled:         false,
		HealthCheckIntervalMinutes: DefaultProxyHealthCheckIntervalMinutes,
		FailureThreshold:           DefaultProxyHealthFailureThreshold,
	}
}

func normalizeProxyAutoAssignmentSettings(settings *ProxyAutoAssignmentSettings) {
	if settings.HealthCheckIntervalMinutes == 0 {
		settings.HealthCheckIntervalMinutes = DefaultProxyHealthCheckIntervalMinutes
	}
	if settings.FailureThreshold == 0 {
		settings.FailureThreshold = DefaultProxyHealthFailureThreshold
	}
}

func ValidateProxyAutoAssignmentSettings(settings *ProxyAutoAssignmentSettings) error {
	if settings == nil {
		return infraerrors.BadRequest("INVALID_PROXY_AUTO_ASSIGNMENT_SETTINGS", "settings cannot be nil")
	}
	normalizeProxyAutoAssignmentSettings(settings)
	if settings.HealthCheckIntervalMinutes < minProxyHealthCheckIntervalMinutes ||
		settings.HealthCheckIntervalMinutes > maxProxyHealthCheckIntervalMinutes {
		return infraerrors.BadRequest(
			"INVALID_PROXY_HEALTH_CHECK_INTERVAL",
			fmt.Sprintf("health_check_interval_minutes must be between %d and %d", minProxyHealthCheckIntervalMinutes, maxProxyHealthCheckIntervalMinutes),
		)
	}
	if settings.FailureThreshold < minProxyHealthFailureThreshold ||
		settings.FailureThreshold > MaxProxyHealthFailureThreshold {
		return infraerrors.BadRequest(
			"INVALID_PROXY_HEALTH_FAILURE_THRESHOLD",
			fmt.Sprintf("failure_threshold must be between %d and %d", minProxyHealthFailureThreshold, MaxProxyHealthFailureThreshold),
		)
	}
	return nil
}

func (s *SettingService) GetProxyAutoAssignmentSettings(ctx context.Context) (*ProxyAutoAssignmentSettings, error) {
	defaults := DefaultProxyAutoAssignmentSettings()
	if s == nil || s.settingRepo == nil {
		return defaults, nil
	}
	raw, err := s.settingRepo.GetValue(ctx, domain.SettingKeyProxyAutoAssignmentSettings)
	if err != nil {
		if errors.Is(err, domain.ErrSettingNotFound) {
			return defaults, nil
		}
		return nil, fmt.Errorf("get proxy auto-assignment settings: %w", err)
	}
	if strings.TrimSpace(raw) == "" {
		return defaults, nil
	}
	settings := *defaults
	if err := json.Unmarshal([]byte(raw), &settings); err != nil {
		return nil, fmt.Errorf("parse proxy auto-assignment settings: %w", err)
	}
	normalizeProxyAutoAssignmentSettings(&settings)
	return &settings, nil
}

func (s *SettingService) SetProxyAutoAssignmentSettings(ctx context.Context, settings *ProxyAutoAssignmentSettings) error {
	if s == nil || s.settingRepo == nil {
		return ErrProxyAutoAssignmentUnavailable
	}
	if err := ValidateProxyAutoAssignmentSettings(settings); err != nil {
		return err
	}
	payload, err := json.Marshal(settings)
	if err != nil {
		return fmt.Errorf("marshal proxy auto-assignment settings: %w", err)
	}
	if err := s.settingRepo.Set(ctx, domain.SettingKeyProxyAutoAssignmentSettings, string(payload)); err != nil {
		return fmt.Errorf("set proxy auto-assignment settings: %w", err)
	}
	return nil
}
