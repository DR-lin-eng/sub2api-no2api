package protocol

import (
	"time"

	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

type OpenAIAccountCandidateScore struct {
	Account            *domain.Account         `json:"-" yaml:"-"`
	LoadInfo           *domain.AccountLoadInfo `json:"-" yaml:"-"`
	LoadKnown          bool                    `json:"-" yaml:"-"`
	ChannelKey         string                  `json:"-" yaml:"-"`
	SelectionTieBreak  uint64                  `json:"-" yaml:"-"`
	Score              float64                 `json:"-" yaml:"-"`
	UpstreamCostFactor float64                 `json:"-" yaml:"-"`
	Priority           int                     `json:"-" yaml:"-"`
	ErrorRate          float64                 `json:"-" yaml:"-"`
	Ttft               float64                 `json:"-" yaml:"-"`
	HasTTFT            bool                    `json:"-" yaml:"-"`
	StreamTier         int                     `json:"-" yaml:"-"`
	StreamDegraded     bool                    `json:"-" yaml:"-"`
}

type OpenAIAccountSchedulerScoreSnapshot struct {
	BaseScore             float64
	StickyScore           float64
	StickyScoreInfinity   bool
	StickyWeightedEnabled bool
}

func InternalBuildOpenAIAccountSchedulerScoreSnapshot(
	accounts []*domain.Account,
	loadMap map[int64]*domain.AccountLoadInfo,
	weights GatewayOpenAIWSSchedulerScoreWeightsView,
	stickyWeightedEnabled bool,
	ratePolicy OpenAISchedulingRatePolicy,
) map[int64]OpenAIAccountSchedulerScoreSnapshot {
	if len(accounts) == 0 {
		return nil
	}
	candidates := make([]OpenAIAccountCandidateScore, 0, len(accounts))
	for _, account := range accounts {
		if account == nil {
			continue
		}
		loadInfo := loadMap[account.ID]
		if loadInfo == nil {
			loadInfo = &domain.AccountLoadInfo{AccountID: account.ID}
		}
		candidates = append(candidates, OpenAIAccountCandidateScore{
			Account:   account,
			LoadInfo:  loadInfo,
			ErrorRate: 0,
			Ttft:      0,
			HasTTFT:   false,
		})
	}
	if len(candidates) == 0 {
		return nil
	}

	minPriority, maxPriority := OpenAIAccountSchedulingPriority(candidates[0].Account), OpenAIAccountSchedulingPriority(candidates[0].Account)
	maxWaiting := 1
	for i := range candidates {
		candidate := &candidates[i]
		candidate.Priority = OpenAIAccountSchedulingPriority(candidate.Account)
		if candidate.Priority < minPriority {
			minPriority = candidate.Priority
		}
		if candidate.Priority > maxPriority {
			maxPriority = candidate.Priority
		}
		if candidate.LoadInfo.WaitingCount > maxWaiting {
			maxWaiting = candidate.LoadInfo.WaitingCount
		}
	}

	minResetRemaining, maxResetRemaining := 0.0, 0.0
	hasResetSample := false
	now := time.Now()
	if weights.UpstreamCost > 0 {
		ApplyOpenAIUpstreamCostFactors(candidates, now, ratePolicy)
	}
	if weights.Reset > 0 {
		for _, candidate := range candidates {
			end, ok := OpenAISchedulingResetWindowEnd(candidate.Account, now)
			if !ok {
				continue
			}
			remaining := end.Sub(now).Seconds()
			if !hasResetSample {
				minResetRemaining, maxResetRemaining = remaining, remaining
				hasResetSample = true
				continue
			}
			if remaining < minResetRemaining {
				minResetRemaining = remaining
			}
			if remaining > maxResetRemaining {
				maxResetRemaining = remaining
			}
		}
	}

	result := make(map[int64]OpenAIAccountSchedulerScoreSnapshot, len(candidates))
	for _, candidate := range candidates {
		priorityFactor := 1.0
		if maxPriority > minPriority {
			priorityFactor = 1 - float64(candidate.Priority-minPriority)/float64(maxPriority-minPriority)
		}
		loadFactor := 1 - Clamp01(float64(candidate.LoadInfo.LoadRate)/100.0)
		queueFactor := 1 - Clamp01(float64(candidate.LoadInfo.WaitingCount)/float64(maxWaiting))
		errorFactor := 1.0
		ttftFactor := 0.5
		resetFactor := 0.0
		if weights.Reset > 0 && hasResetSample {
			if end, ok := OpenAISchedulingResetWindowEnd(candidate.Account, now); ok {
				if maxResetRemaining > minResetRemaining {
					resetFactor = 1 - Clamp01((end.Sub(now).Seconds()-minResetRemaining)/(maxResetRemaining-minResetRemaining))
				} else {
					resetFactor = 1
				}
			}
		}
		quotaHeadroomFactor := 0.0
		if weights.QuotaHeadroom > 0 {
			quotaHeadroomFactor = OpenAIQuotaHeadroomFactor(candidate.Account, now)
		}
		upstreamCostFactor := appsettings.OpenAIUpstreamCostNeutralFactor
		if weights.UpstreamCost > 0 {
			upstreamCostFactor = candidate.UpstreamCostFactor
		}
		baseScore := weights.Priority*priorityFactor +
			weights.Load*loadFactor +
			weights.Queue*queueFactor +
			weights.ErrorRate*errorFactor +
			weights.TTFT*ttftFactor +
			weights.Reset*resetFactor +
			weights.QuotaHeadroom*quotaHeadroomFactor +
			weights.UpstreamCost*(upstreamCostFactor-appsettings.OpenAIUpstreamCostNeutralFactor)
		score := OpenAIAccountSchedulerScoreSnapshot{
			BaseScore:             baseScore,
			StickyWeightedEnabled: stickyWeightedEnabled,
			StickyScoreInfinity:   !stickyWeightedEnabled,
		}
		if stickyWeightedEnabled {
			score.StickyScore = baseScore + weights.Previous + weights.SessionSticky
		}
		result[candidate.Account.ID] = score
	}
	return result
}
