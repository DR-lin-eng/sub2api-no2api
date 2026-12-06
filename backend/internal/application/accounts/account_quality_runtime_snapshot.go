package accounts

import (
	context "context"
	sha256 "crypto/sha256"
	hex "encoding/hex"
	json "encoding/json"
	strconv "strconv"
	strings "strings"

	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	domain "github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	geminicli "github.com/DR-lin-eng/sub2api-no2api/internal/shared/geminicli"
	openai "github.com/DR-lin-eng/sub2api-no2api/internal/shared/openai"
)

type accountQualityRuntimeConfig struct {
	simulation                     appsettings.CodexSimulationSettings
	globalUserAgent                bool
	accountRateLimitEnabled        bool
	accountRateLimitRPM            int
	accountRateLimitBurst          int
	requestIntegrityObserveEnabled bool
}

func (s *AccountQualityMonitoringService) loadQualityRuntimeConfig(ctx context.Context) accountQualityRuntimeConfig {
	config := accountQualityRuntimeConfig{
		simulation:            appsettings.CodexSimulationSettings{ContinuationMode: string(appsettings.CodexContinuationOff)},
		accountRateLimitRPM:   60,
		accountRateLimitBurst: 5,
	}
	if s == nil || s.settingRepo == nil {
		return config
	}
	keys := []string{
		domain.SettingKeyCodexSimulationSettings,
		domain.SettingKeyOpenAICodexUserAgent,
		domain.SettingKeyOpenAIOAuthGatewayRateLimitEnabled,
		domain.SettingKeyOpenAIOAuthGatewayRateLimitRPM,
		domain.SettingKeyOpenAIOAuthGatewayRateLimitBurst,
		domain.SettingKeyOpenAIRequestIntegrityObserveEnabled,
	}
	values, err := s.settingRepo.GetMultiple(ctx, keys)
	if err != nil {
		return config
	}
	_ = json.Unmarshal([]byte(values[domain.SettingKeyCodexSimulationSettings]), &config.simulation)
	config.globalUserAgent = strings.TrimSpace(values[domain.SettingKeyOpenAICodexUserAgent]) != ""
	config.accountRateLimitEnabled = strings.EqualFold(strings.TrimSpace(values[domain.SettingKeyOpenAIOAuthGatewayRateLimitEnabled]), "true")
	config.accountRateLimitRPM = qualitySnapshotInt(values[domain.SettingKeyOpenAIOAuthGatewayRateLimitRPM], 60)
	config.accountRateLimitBurst = qualitySnapshotInt(values[domain.SettingKeyOpenAIOAuthGatewayRateLimitBurst], 5)
	config.requestIntegrityObserveEnabled = strings.EqualFold(strings.TrimSpace(values[domain.SettingKeyOpenAIRequestIntegrityObserveEnabled]), "true")
	return config
}

func qualityRuntimeSnapshot(account domain.Account, model string, config accountQualityRuntimeConfig) *domain.AccountQualityRuntimeSnapshot {
	requestedModel := strings.TrimSpace(model)
	if requestedModel == "" {
		switch account.Platform {
		case domain.PlatformOpenAI:
			requestedModel = openai.DefaultTestModel
		case domain.PlatformGemini:
			requestedModel = geminicli.DefaultTestModel
		}
	}
	mappedModel := strings.TrimSpace(account.GetMappedModel(requestedModel))
	upstreamModel := mappedModel
	if account.IsOpenAIOAuth() {
		upstreamModel = domain.NormalizeOpenAIModelForUpstream(&account, mappedModel)
	}
	codexAccount := account.IsOpenAIOAuth()
	fullSimulationActive := codexAccount && account.GetCodexFingerprintMode() == domain.CodexFingerprintFull && config.simulation.FullSimulationEnabled
	cLevelActive := codexAccount && config.simulation.CLevelSimulationEnabled
	accountLimitActive := codexAccount && config.accountRateLimitEnabled
	snapshot := &domain.AccountQualityRuntimeSnapshot{
		RequestedModel:                 requestedModel,
		MappedModel:                    mappedModel,
		UpstreamModel:                  upstreamModel,
		ProbeTransport:                 "http_sse",
		CodexFingerprintMode:           string(account.GetCodexFingerprintMode()),
		CodexFullSimulationActive:      fullSimulationActive,
		CodexCLevelSimulationActive:    cLevelActive,
		CodexExperimentalTransport:     cLevelActive && config.simulation.ExperimentalTransportEnabled,
		CodexContinuationMode:          string(appsettings.CodexContinuationOff),
		UserAgentSource:                "default",
		TLSFingerprintConfigured:       account.IsTLSFingerprintEnabled(),
		TLSFingerprintProfileID:        account.GetTLSFingerprintProfileID(),
		EgressMode:                     string(account.EgressRoute().Mode),
		ProxyID:                        CloneAccountValuePointer(account.ProxyID),
		IPv6PoolID:                     account.EgressRoute().PoolID,
		AccountConcurrency:             account.Concurrency,
		AccountWebSocketMode:           account.ResolveOpenAIResponsesWebSocketV2Mode("off"),
		AccountRevisionUnixMicro:       account.UpdatedAt.UnixMicro(),
		AccountRateLimitEnabled:        accountLimitActive,
		RequestIntegrityObserveEnabled: codexAccount && config.requestIntegrityObserveEnabled,
	}
	if codexAccount {
		snapshot.CodexContinuationMode = string(config.simulation.InternalContinuationMode())
	}
	if accountLimitActive {
		snapshot.AccountRateLimitBucketID = gatewaycore.OpenAIOAuthGatewayRateLimitAccountID(&account)
		snapshot.AccountRateLimitRPM = config.accountRateLimitRPM
		snapshot.AccountRateLimitBurst = config.accountRateLimitBurst
	}
	if strings.TrimSpace(account.GetOpenAIUserAgent()) != "" {
		snapshot.UserAgentSource = "account"
	} else if config.globalUserAgent {
		snapshot.UserAgentSource = "global"
	}
	encoded, _ := json.Marshal(snapshot)
	digest := sha256.Sum256(encoded)
	snapshot.ConfigurationDigest = hex.EncodeToString(digest[:])
	return snapshot
}

func qualitySnapshotInt(raw string, fallback int) int {
	value, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || value < 0 {
		return fallback
	}
	return value
}
