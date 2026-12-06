package scheduler

import (
	"context"
	"log/slog"
	"strings"
	"sync/atomic"
	"time"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"golang.org/x/sync/singleflight"
)

type OpenAIAdvancedSchedulerRuntimeSettings struct {
	LowUpstreamRatePriorityEnabled bool `json:"-" yaml:"-"`
	oauthSchedulingRateMultiplier  float64
	oauthUseAccountRate            bool
	accountRateFallback            bool
	ContentSessionBurstBalance     bool `json:"-" yaml:"-"`
	SessionIDRateLimitEnabled      bool `json:"-" yaml:"-"`
	SessionIDRateLimitPerMinute    int  `json:"-" yaml:"-"`
	OauthGatewayRateLimitEnabled   bool `json:"-" yaml:"-"`
	OauthGatewayRateLimitRPM       int  `json:"-" yaml:"-"`
	OauthGatewayRateLimitBurst     int  `json:"-" yaml:"-"`
	RequestIntegrityObserveEnabled bool `json:"-" yaml:"-"`
	Enabled                        bool `json:"-" yaml:"-"`
	StickyWeightedEnabled          bool `json:"-" yaml:"-"`
	SubscriptionPriorityEnabled    bool `json:"-" yaml:"-"`
	LbTopKOverride                 int  `json:"-" yaml:"-"`
	weightOverrides                map[string]float64
}

// LoadOpenAIAdvancedSchedulerRuntimeSettings reads the shared settings cache and preserves its fallback policy.
func LoadOpenAIAdvancedSchedulerRuntimeSettings(ctx context.Context, repo ports.SettingRepository) OpenAIAdvancedSchedulerRuntimeSettings {
	if cached, ok := appsettings.OpenAIAdvancedSchedulerSettingCache.Load().(*appsettings.CachedOpenAIAdvancedSchedulerSetting); ok && cached != nil {
		if time.Now().UnixNano() < cached.ExpiresAt {
			return OpenAIAdvancedSchedulerRuntimeSettings{
				LowUpstreamRatePriorityEnabled: cached.LowUpstreamRatePriorityEnabled,
				oauthSchedulingRateMultiplier:  cached.OauthSchedulingRateMultiplier,
				oauthUseAccountRate:            cached.OauthUseAccountRate,
				accountRateFallback:            cached.AccountRateFallback,
				ContentSessionBurstBalance:     cached.ContentSessionBurstBalance,
				SessionIDRateLimitEnabled:      cached.SessionIDRateLimitEnabled,
				SessionIDRateLimitPerMinute:    cached.SessionIDRateLimitPerMinute,
				OauthGatewayRateLimitEnabled:   cached.OauthGatewayRateLimitEnabled,
				OauthGatewayRateLimitRPM:       cached.OauthGatewayRateLimitRPM,
				OauthGatewayRateLimitBurst:     cached.OauthGatewayRateLimitBurst,
				RequestIntegrityObserveEnabled: cached.RequestIntegrityObserveEnabled,
				Enabled:                        cached.Enabled,
				StickyWeightedEnabled:          cached.StickyWeightedEnabled,
				SubscriptionPriorityEnabled:    cached.SubscriptionPriorityEnabled,
				LbTopKOverride:                 cached.LbTopKOverride,
				weightOverrides:                cloneOpenAIAdvancedSchedulerWeightOverrides(cached.WeightOverrides),
			}
		}
	}

	result, _, _ := appsettings.OpenAIAdvancedSchedulerSettingSF.Do(appsettings.OpenAIAdvancedSchedulerSettingKey, func() (any, error) {
		if cached, ok := appsettings.OpenAIAdvancedSchedulerSettingCache.Load().(*appsettings.CachedOpenAIAdvancedSchedulerSetting); ok && cached != nil {
			if time.Now().UnixNano() < cached.ExpiresAt {
				return OpenAIAdvancedSchedulerRuntimeSettings{
					LowUpstreamRatePriorityEnabled: cached.LowUpstreamRatePriorityEnabled,
					oauthSchedulingRateMultiplier:  cached.OauthSchedulingRateMultiplier,
					oauthUseAccountRate:            cached.OauthUseAccountRate,
					accountRateFallback:            cached.AccountRateFallback,
					ContentSessionBurstBalance:     cached.ContentSessionBurstBalance,
					SessionIDRateLimitEnabled:      cached.SessionIDRateLimitEnabled,
					SessionIDRateLimitPerMinute:    cached.SessionIDRateLimitPerMinute,
					OauthGatewayRateLimitEnabled:   cached.OauthGatewayRateLimitEnabled,
					OauthGatewayRateLimitRPM:       cached.OauthGatewayRateLimitRPM,
					OauthGatewayRateLimitBurst:     cached.OauthGatewayRateLimitBurst,
					RequestIntegrityObserveEnabled: cached.RequestIntegrityObserveEnabled,
					Enabled:                        cached.Enabled,
					StickyWeightedEnabled:          cached.StickyWeightedEnabled,
					SubscriptionPriorityEnabled:    cached.SubscriptionPriorityEnabled,
					LbTopKOverride:                 cached.LbTopKOverride,
					weightOverrides:                cloneOpenAIAdvancedSchedulerWeightOverrides(cached.WeightOverrides),
				}, nil
			}
		}

		lowUpstreamRatePriorityEnabled := false
		oauthSchedulingRateMultiplier := appsettings.DefaultOpenAIOAuthSchedulingRateMultiplier
		oauthUseAccountRate := false
		accountRateFallback := false
		contentSessionBurstBalance := false
		sessionIDRateLimitEnabled := false
		sessionIDRateLimitPerMinute := 0
		oauthGatewayRateLimitEnabled := false
		oauthGatewayRateLimitRPM := 60
		oauthGatewayRateLimitBurst := 5
		requestIntegrityObserveEnabled := false
		if stale, ok := appsettings.OpenAIAdvancedSchedulerSettingCache.Load().(*appsettings.CachedOpenAIAdvancedSchedulerSetting); ok && stale != nil {
			oauthGatewayRateLimitEnabled = stale.OauthGatewayRateLimitEnabled
			oauthGatewayRateLimitRPM = stale.OauthGatewayRateLimitRPM
			oauthGatewayRateLimitBurst = stale.OauthGatewayRateLimitBurst
			requestIntegrityObserveEnabled = stale.RequestIntegrityObserveEnabled
		}
		enabled := false
		stickyWeightedEnabled := false
		subscriptionPriorityEnabled := false
		lbTopKOverride := 0
		weightOverrides := map[string]float64{}
		if repo != nil {
			dbCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), appsettings.OpenAIAdvancedSchedulerSettingDBTimeout)
			defer cancel()

			if values, err := repo.GetMultiple(dbCtx, openAIAdvancedSchedulerRuntimeSettingKeys()); err == nil {
				lowUpstreamRatePriorityEnabled = strings.EqualFold(strings.TrimSpace(values[domain.SettingKeyOpenAILowUpstreamRatePriorityEnabled]), "true")
				oauthSchedulingRateMultiplier = appsettings.ParseOpenAIOAuthSchedulingRateMultiplier(values[domain.SettingKeyOpenAIOAuthSchedulingRateMultiplier])
				oauthUseAccountRate = strings.EqualFold(strings.TrimSpace(values[domain.SettingKeyOpenAIOAuthSchedulingUseAccountRate]), "true")
				accountRateFallback = strings.EqualFold(strings.TrimSpace(values[domain.SettingKeyOpenAISchedulingAccountRateFallbackEnabled]), "true")
				contentSessionBurstBalance = strings.EqualFold(strings.TrimSpace(values[domain.SettingKeyOpenAIContentSessionBurstBalanceEnabled]), "true")
				sessionIDRateLimitEnabled = strings.EqualFold(strings.TrimSpace(values[domain.SettingKeyOpenAISessionIDRateLimitEnabled]), "true")
				sessionIDRateLimitPerMinute = appsettings.ParseOpenAISessionIDRateLimitPerMinute(values[domain.SettingKeyOpenAISessionIDRateLimitPerMinute])
				oauthGatewayRateLimitEnabled = strings.EqualFold(strings.TrimSpace(values[domain.SettingKeyOpenAIOAuthGatewayRateLimitEnabled]), "true")
				oauthGatewayRateLimitRPM = appsettings.ParseOpenAIOAuthGatewayRateLimitValue(values[domain.SettingKeyOpenAIOAuthGatewayRateLimitRPM], 60)
				oauthGatewayRateLimitBurst = appsettings.ParseOpenAIOAuthGatewayRateLimitValue(values[domain.SettingKeyOpenAIOAuthGatewayRateLimitBurst], 5)
				requestIntegrityObserveEnabled = strings.EqualFold(strings.TrimSpace(values[domain.SettingKeyOpenAIRequestIntegrityObserveEnabled]), "true")
				enabled = strings.EqualFold(strings.TrimSpace(values[appsettings.OpenAIAdvancedSchedulerSettingKey]), "true")
				stickyWeightedEnabled = strings.EqualFold(strings.TrimSpace(values[domain.SettingKeyOpenAIAdvancedSchedulerStickyWeightedEnabled]), "true")
				subscriptionPriorityEnabled = strings.EqualFold(strings.TrimSpace(values[domain.SettingKeyOpenAIAdvancedSchedulerSubscriptionPriorityEnabled]), "true")
				lbTopKOverride = appsettings.ParsePositiveIntOverride(values[domain.SettingKeyOpenAIAdvancedSchedulerLBTopK])
				weightOverrides = appsettings.ParseOpenAIAdvancedSchedulerWeightOverrides(values)
			} else {
				// 批量读取失败时逐键降级，覆盖全部键（含 TopK/权重），避免只加载布尔开关
				// 而静默丢弃管理员配置的覆盖值；降级状态会被缓存一个 TTL，必须留痕。
				slog.Warn("openai_advanced_scheduler_settings_batch_load_failed", "error", err)
				fallbackValues := make(map[string]string)
				for _, key := range openAIAdvancedSchedulerRuntimeSettingKeys() {
					if value, valueErr := repo.GetValue(dbCtx, key); valueErr == nil {
						fallbackValues[key] = value
					}
				}
				lowUpstreamRatePriorityEnabled = strings.EqualFold(strings.TrimSpace(fallbackValues[domain.SettingKeyOpenAILowUpstreamRatePriorityEnabled]), "true")
				oauthSchedulingRateMultiplier = appsettings.ParseOpenAIOAuthSchedulingRateMultiplier(fallbackValues[domain.SettingKeyOpenAIOAuthSchedulingRateMultiplier])
				oauthUseAccountRate = strings.EqualFold(strings.TrimSpace(fallbackValues[domain.SettingKeyOpenAIOAuthSchedulingUseAccountRate]), "true")
				accountRateFallback = strings.EqualFold(strings.TrimSpace(fallbackValues[domain.SettingKeyOpenAISchedulingAccountRateFallbackEnabled]), "true")
				contentSessionBurstBalance = strings.EqualFold(strings.TrimSpace(fallbackValues[domain.SettingKeyOpenAIContentSessionBurstBalanceEnabled]), "true")
				sessionIDRateLimitEnabled = strings.EqualFold(strings.TrimSpace(fallbackValues[domain.SettingKeyOpenAISessionIDRateLimitEnabled]), "true")
				sessionIDRateLimitPerMinute = appsettings.ParseOpenAISessionIDRateLimitPerMinute(fallbackValues[domain.SettingKeyOpenAISessionIDRateLimitPerMinute])
				if raw, ok := fallbackValues[domain.SettingKeyOpenAIOAuthGatewayRateLimitEnabled]; ok {
					oauthGatewayRateLimitEnabled = strings.EqualFold(strings.TrimSpace(raw), "true")
				}
				if raw, ok := fallbackValues[domain.SettingKeyOpenAIOAuthGatewayRateLimitRPM]; ok {
					oauthGatewayRateLimitRPM = appsettings.ParseOpenAIOAuthGatewayRateLimitValue(raw, 60)
				}
				if raw, ok := fallbackValues[domain.SettingKeyOpenAIOAuthGatewayRateLimitBurst]; ok {
					oauthGatewayRateLimitBurst = appsettings.ParseOpenAIOAuthGatewayRateLimitValue(raw, 5)
				}
				if raw, ok := fallbackValues[domain.SettingKeyOpenAIRequestIntegrityObserveEnabled]; ok {
					requestIntegrityObserveEnabled = strings.EqualFold(strings.TrimSpace(raw), "true")
				}
				enabled = strings.EqualFold(strings.TrimSpace(fallbackValues[appsettings.OpenAIAdvancedSchedulerSettingKey]), "true")
				stickyWeightedEnabled = strings.EqualFold(strings.TrimSpace(fallbackValues[domain.SettingKeyOpenAIAdvancedSchedulerStickyWeightedEnabled]), "true")
				subscriptionPriorityEnabled = strings.EqualFold(strings.TrimSpace(fallbackValues[domain.SettingKeyOpenAIAdvancedSchedulerSubscriptionPriorityEnabled]), "true")
				lbTopKOverride = appsettings.ParsePositiveIntOverride(fallbackValues[domain.SettingKeyOpenAIAdvancedSchedulerLBTopK])
				weightOverrides = appsettings.ParseOpenAIAdvancedSchedulerWeightOverrides(fallbackValues)
			}
		}

		appsettings.OpenAIAdvancedSchedulerSettingCache.Store(&appsettings.CachedOpenAIAdvancedSchedulerSetting{
			LowUpstreamRatePriorityEnabled: lowUpstreamRatePriorityEnabled,
			OauthSchedulingRateMultiplier:  oauthSchedulingRateMultiplier,
			OauthUseAccountRate:            oauthUseAccountRate,
			AccountRateFallback:            accountRateFallback,
			ContentSessionBurstBalance:     contentSessionBurstBalance,
			SessionIDRateLimitEnabled:      sessionIDRateLimitEnabled,
			SessionIDRateLimitPerMinute:    sessionIDRateLimitPerMinute,
			OauthGatewayRateLimitEnabled:   oauthGatewayRateLimitEnabled,
			OauthGatewayRateLimitRPM:       oauthGatewayRateLimitRPM,
			OauthGatewayRateLimitBurst:     oauthGatewayRateLimitBurst,
			RequestIntegrityObserveEnabled: requestIntegrityObserveEnabled,
			Enabled:                        enabled,
			StickyWeightedEnabled:          stickyWeightedEnabled,
			SubscriptionPriorityEnabled:    subscriptionPriorityEnabled,
			LbTopKOverride:                 lbTopKOverride,
			WeightOverrides:                cloneOpenAIAdvancedSchedulerWeightOverrides(weightOverrides),
			ExpiresAt:                      time.Now().Add(appsettings.OpenAIAdvancedSchedulerSettingCacheTTL).UnixNano(),
		})
		return OpenAIAdvancedSchedulerRuntimeSettings{
			LowUpstreamRatePriorityEnabled: lowUpstreamRatePriorityEnabled,
			oauthSchedulingRateMultiplier:  oauthSchedulingRateMultiplier,
			oauthUseAccountRate:            oauthUseAccountRate,
			accountRateFallback:            accountRateFallback,
			ContentSessionBurstBalance:     contentSessionBurstBalance,
			SessionIDRateLimitEnabled:      sessionIDRateLimitEnabled,
			SessionIDRateLimitPerMinute:    sessionIDRateLimitPerMinute,
			OauthGatewayRateLimitEnabled:   oauthGatewayRateLimitEnabled,
			OauthGatewayRateLimitRPM:       oauthGatewayRateLimitRPM,
			OauthGatewayRateLimitBurst:     oauthGatewayRateLimitBurst,
			RequestIntegrityObserveEnabled: requestIntegrityObserveEnabled,
			Enabled:                        enabled,
			StickyWeightedEnabled:          stickyWeightedEnabled,
			SubscriptionPriorityEnabled:    subscriptionPriorityEnabled,
			LbTopKOverride:                 lbTopKOverride,
			weightOverrides:                weightOverrides,
		}, nil
	})

	settings, _ := result.(OpenAIAdvancedSchedulerRuntimeSettings)
	return settings
}

func openAIAdvancedSchedulerRuntimeSettingKeys() []string {
	keys := []string{
		domain.SettingKeyOpenAILowUpstreamRatePriorityEnabled,
		domain.SettingKeyOpenAIOAuthSchedulingRateMultiplier,
		domain.SettingKeyOpenAIOAuthSchedulingUseAccountRate,
		domain.SettingKeyOpenAISchedulingAccountRateFallbackEnabled,
		domain.SettingKeyOpenAIContentSessionBurstBalanceEnabled,
		domain.SettingKeyOpenAISessionIDRateLimitEnabled,
		domain.SettingKeyOpenAISessionIDRateLimitPerMinute,
		domain.SettingKeyOpenAIOAuthGatewayRateLimitEnabled,
		domain.SettingKeyOpenAIOAuthGatewayRateLimitRPM,
		domain.SettingKeyOpenAIOAuthGatewayRateLimitBurst,
		domain.SettingKeyOpenAIRequestIntegrityObserveEnabled,
		appsettings.OpenAIAdvancedSchedulerSettingKey,
		domain.SettingKeyOpenAIAdvancedSchedulerStickyWeightedEnabled,
		domain.SettingKeyOpenAIAdvancedSchedulerSubscriptionPriorityEnabled,
		domain.SettingKeyOpenAIAdvancedSchedulerLBTopK,
	}
	for _, spec := range appsettings.OpenAIAdvancedSchedulerWeightOverrideSpecs() {
		keys = append(keys, spec.Key)
	}
	return keys
}

func cloneOpenAIAdvancedSchedulerWeightOverrides(in map[string]float64) map[string]float64 {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]float64, len(in))
	for key, value := range in {
		out[key] = value
	}
	return out
}

func applyOpenAIAdvancedSchedulerWeightOverrides(
	weights gatewayprotocol.GatewayOpenAIWSSchedulerScoreWeightsView,
	overrides map[string]float64,
) gatewayprotocol.GatewayOpenAIWSSchedulerScoreWeightsView {
	for key, value := range overrides {
		switch key {
		case "priority":
			weights.Priority = value
		case "load":
			weights.Load = value
		case "queue":
			weights.Queue = value
		case "error_rate":
			weights.ErrorRate = value
		case "ttft":
			weights.TTFT = value
		case "reset":
			weights.Reset = value
		case "quota_headroom":
			weights.QuotaHeadroom = value
		case "upstream_cost":
			weights.UpstreamCost = value
		case "previous_response":
			weights.Previous = value
		case "session_sticky":
			weights.SessionSticky = value
		}
	}
	return weights
}

func OpenAIWSSchedulerWeightsFromConfig(cfg *config.Config) gatewayprotocol.GatewayOpenAIWSSchedulerScoreWeightsView {
	if cfg != nil {
		return gatewayprotocol.GatewayOpenAIWSSchedulerScoreWeightsView{
			Priority:      cfg.Gateway.OpenAIWS.SchedulerScoreWeights.Priority,
			Load:          cfg.Gateway.OpenAIWS.SchedulerScoreWeights.Load,
			Queue:         cfg.Gateway.OpenAIWS.SchedulerScoreWeights.Queue,
			ErrorRate:     cfg.Gateway.OpenAIWS.SchedulerScoreWeights.ErrorRate,
			TTFT:          cfg.Gateway.OpenAIWS.SchedulerScoreWeights.TTFT,
			Reset:         cfg.Gateway.OpenAIWS.SchedulerScoreWeights.Reset,
			QuotaHeadroom: cfg.Gateway.OpenAIWS.SchedulerScoreWeights.QuotaHeadroom,
			UpstreamCost:  cfg.Gateway.OpenAIWS.SchedulerScoreWeights.UpstreamCost,
			Previous:      cfg.Gateway.OpenAIWS.SchedulerScoreWeights.PreviousResponse,
			SessionSticky: cfg.Gateway.OpenAIWS.SchedulerScoreWeights.SessionSticky,
		}
	}
	return gatewayprotocol.GatewayOpenAIWSSchedulerScoreWeightsView{
		Priority:      1.0,
		Load:          1.0,
		Queue:         0.7,
		ErrorRate:     0.8,
		TTFT:          0.5,
		Reset:         0.0,
		QuotaHeadroom: 0.0,
		UpstreamCost:  0.0,
		Previous:      5.0,
		SessionSticky: 3.0,
	}
}

func OpenAIWSSchedulerWeightsWithRuntime(weights gatewayprotocol.GatewayOpenAIWSSchedulerScoreWeightsView, settings OpenAIAdvancedSchedulerRuntimeSettings) gatewayprotocol.GatewayOpenAIWSSchedulerScoreWeightsView {
	// 同 openAIWSLBTopKForRequest：总开关关闭时不应用 DB 覆盖值。
	if !settings.Enabled {
		return weights
	}
	overridden := applyOpenAIAdvancedSchedulerWeightOverrides(weights, settings.weightOverrides)
	if !overridden.ConfigWeights().IsValid() {
		return weights
	}
	return overridden
}

func OpenAISchedulingRatePolicyFromRuntime(settings OpenAIAdvancedSchedulerRuntimeSettings) gatewayprotocol.OpenAISchedulingRatePolicy {
	return gatewayprotocol.OpenAISchedulingRatePolicy{
		OauthMultiplier:     settings.oauthSchedulingRateMultiplier,
		OauthUseAccountRate: settings.oauthUseAccountRate,
		AccountRateFallback: settings.accountRateFallback,
	}
}

func openAIAdvancedSchedulerStickyWeighted(settings OpenAIAdvancedSchedulerRuntimeSettings) bool {
	return settings.Enabled && settings.StickyWeightedEnabled
}

func ResetOpenAIAdvancedSchedulerSettingCacheForTest() {
	appsettings.OpenAIAdvancedSchedulerSettingCache = atomic.Value{}
	appsettings.OpenAIAdvancedSchedulerSettingSF = singleflight.Group{}
}
