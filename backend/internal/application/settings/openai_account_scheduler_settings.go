package settings

import (
	"math"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"golang.org/x/sync/singleflight"
)

const (
	OpenAIAdvancedSchedulerSettingCacheTTL  = 5 * time.Second
	OpenAIAdvancedSchedulerSettingDBTimeout = 2 * time.Second
	// ponytail: cap probes added when cost ordering expands configured Top-K;
	// use bulk acquisition if a measured workload needs a higher ceiling.
	OpenAIAccountSelectionProbeLimit = 64
)

type CachedOpenAIAdvancedSchedulerSetting struct {
	LowUpstreamRatePriorityEnabled bool               `json:"-" yaml:"-"`
	OauthSchedulingRateMultiplier  float64            `json:"-" yaml:"-"`
	OauthUseAccountRate            bool               `json:"-" yaml:"-"`
	AccountRateFallback            bool               `json:"-" yaml:"-"`
	ContentSessionBurstBalance     bool               `json:"-" yaml:"-"`
	SessionIDRateLimitEnabled      bool               `json:"-" yaml:"-"`
	SessionIDRateLimitPerMinute    int                `json:"-" yaml:"-"`
	OauthGatewayRateLimitEnabled   bool               `json:"-" yaml:"-"`
	OauthGatewayRateLimitRPM       int                `json:"-" yaml:"-"`
	OauthGatewayRateLimitBurst     int                `json:"-" yaml:"-"`
	RequestIntegrityObserveEnabled bool               `json:"-" yaml:"-"`
	Enabled                        bool               `json:"-" yaml:"-"`
	StickyWeightedEnabled          bool               `json:"-" yaml:"-"`
	SubscriptionPriorityEnabled    bool               `json:"-" yaml:"-"`
	LbTopKOverride                 int                `json:"-" yaml:"-"`
	WeightOverrides                map[string]float64 `json:"-" yaml:"-"`
	ExpiresAt                      int64              `json:"-" yaml:"-"`
}

var OpenAIAdvancedSchedulerSettingCache atomic.Value

var OpenAIAdvancedSchedulerSettingSF singleflight.Group

type openAIAdvancedSchedulerWeightOverrideSpec struct {
	Key  string `json:"-" yaml:"-"`
	name string
}

func OpenAIAdvancedSchedulerWeightOverrideSpecs() []openAIAdvancedSchedulerWeightOverrideSpec {
	return []openAIAdvancedSchedulerWeightOverrideSpec{
		{Key: domain.SettingKeyOpenAIAdvancedSchedulerWeightPriority, name: "priority"},
		{Key: domain.SettingKeyOpenAIAdvancedSchedulerWeightLoad, name: "load"},
		{Key: domain.SettingKeyOpenAIAdvancedSchedulerWeightQueue, name: "queue"},
		{Key: domain.SettingKeyOpenAIAdvancedSchedulerWeightErrorRate, name: "error_rate"},
		{Key: domain.SettingKeyOpenAIAdvancedSchedulerWeightTTFT, name: "ttft"},
		{Key: domain.SettingKeyOpenAIAdvancedSchedulerWeightReset, name: "reset"},
		{Key: domain.SettingKeyOpenAIAdvancedSchedulerWeightQuotaHeadroom, name: "quota_headroom"},
		{Key: domain.SettingKeyOpenAIAdvancedSchedulerWeightUpstreamCost, name: "upstream_cost"},
		{Key: domain.SettingKeyOpenAIAdvancedSchedulerWeightPreviousResponse, name: "previous_response"},
		{Key: domain.SettingKeyOpenAIAdvancedSchedulerWeightSessionSticky, name: "session_sticky"},
	}
}

func ParsePositiveIntOverride(raw string) int {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value <= 0 {
		return 0
	}
	return value
}

func ParseOpenAIAdvancedSchedulerWeightOverrides(values map[string]string) map[string]float64 {
	overrides := map[string]float64{}
	for _, spec := range OpenAIAdvancedSchedulerWeightOverrideSpecs() {
		raw := strings.TrimSpace(values[spec.Key])
		if raw == "" {
			continue
		}
		value, err := strconv.ParseFloat(raw, 64)
		if err != nil || value < 0 || math.IsNaN(value) || math.IsInf(value, 0) {
			continue
		}
		overrides[spec.name] = value
	}
	return overrides
}
