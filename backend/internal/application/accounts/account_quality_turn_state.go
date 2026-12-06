package accounts

import (
	"context"
	"encoding/json"

	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// loadAccountQualityTurnStateSettings reads the control-plane pool once per
// quality round. A missing or malformed pool disables injection for that round
// without turning an otherwise valid quality check into an operational error.
func (s *AccountQualityMonitoringService) loadAccountQualityTurnStateSettings(ctx context.Context) appsettings.CodexSimulationSettings {
	if s == nil || s.settingRepo == nil {
		return appsettings.CodexSimulationSettings{}
	}
	raw, err := s.settingRepo.GetValue(ctx, domain.SettingKeyCodexSimulationSettings)
	if err != nil {
		return appsettings.CodexSimulationSettings{}
	}
	var settings appsettings.CodexSimulationSettings
	if json.Unmarshal([]byte(raw), &settings) != nil {
		return appsettings.CodexSimulationSettings{}
	}
	settings, err = appsettings.ValidateCodexSimulationSettings(settings)
	if err != nil {
		return appsettings.CodexSimulationSettings{}
	}
	return settings
}
