package scheduler

import (
	"time"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

func OpenAIUpstreamCostFactors(accounts []*domain.Account, now time.Time, ratePolicy gatewayprotocol.OpenAISchedulingRatePolicy) map[int64]float64 {
	factors := make(map[int64]float64, len(accounts))
	samples := make([]gatewayprotocol.OpenAIUpstreamCostSample, 0, len(accounts))
	eligibleCount := 0
	for _, account := range accounts {
		if account == nil {
			continue
		}
		factors[account.ID] = appsettings.OpenAIUpstreamCostNeutralFactor
		if !account.IsOpenAIApiKey() && !account.IsOpenAIOAuth() {
			continue
		}
		eligibleCount++
		if rate, ok := gatewayprotocol.OpenAISchedulingRate(account, now, ratePolicy); ok {
			samples = append(samples, gatewayprotocol.OpenAIUpstreamCostSample{AccountID: account.ID, Rate: rate})
		}
	}
	if gatewayprotocol.NormalizeOpenAIUpstreamCostSamples(samples, eligibleCount) {
		for _, sample := range samples {
			factors[sample.AccountID] = sample.Factor
		}
	}
	return factors
}

type OpenAILegacyUpstreamRateOrder struct {
	Enabled bool `json:"-" yaml:"-"`
	rates   map[int64]float64
}

func NewOpenAILegacyUpstreamRateOrder(accounts []*domain.Account, now time.Time, ratePolicy gatewayprotocol.OpenAISchedulingRatePolicy) OpenAILegacyUpstreamRateOrder {
	rates := make(map[int64]float64, len(accounts))
	var first float64
	distinct := false
	for _, account := range accounts {
		if account == nil {
			continue
		}
		if !account.IsOpenAIApiKey() && !account.IsOpenAIOAuth() {
			continue
		}
		rate, ok := gatewayprotocol.OpenAISchedulingRate(account, now, ratePolicy)
		if !ok {
			continue
		}
		if len(rates) == 0 {
			first = rate
		} else if rate != first {
			distinct = true
		}
		rates[account.ID] = rate
	}
	return OpenAILegacyUpstreamRateOrder{Enabled: len(rates) >= 2 && distinct, rates: rates}
}

// compare returns -1 when a should be selected before b, 1 when b should be
// selected first, and 0 when the rate signal does not distinguish them.
func (o OpenAILegacyUpstreamRateOrder) Compare(a, b *domain.Account) int {
	if !o.Enabled || a == nil || b == nil {
		return 0
	}
	aRate, aKnown := o.rates[a.ID]
	bRate, bKnown := o.rates[b.ID]
	if aKnown != bKnown {
		if aKnown {
			return -1
		}
		return 1
	}
	if !aKnown || aRate == bRate {
		return 0
	}
	if aRate < bRate {
		return -1
	}
	return 1
}
