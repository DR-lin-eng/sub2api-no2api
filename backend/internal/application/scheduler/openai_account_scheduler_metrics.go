package scheduler

import (
	"math"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

const (
	OpenAIAccountRuntimeStatsMaxEntries = 10000
	openAIAccountRuntimeStatsTrimBatch  = 1000
	OpenAIAccountRuntimeStatsStaleTTL   = 24 * time.Hour
	openAIAccountRuntimeStatsSweepEvery = time.Minute
)

type openAIAccountSchedulerMetrics struct {
	selectTotal            atomic.Int64
	stickyPreviousHitTotal atomic.Int64
	stickySessionHitTotal  atomic.Int64
	stickyHitTotal         atomic.Int64
	loadBalanceSelectTotal atomic.Int64
	accountSwitchTotal     atomic.Int64
	latencyMsTotal         atomic.Int64
	loadSkewMilliTotal     atomic.Int64
}

func (m *openAIAccountSchedulerMetrics) RecordSelect(decision domain.OpenAIAccountScheduleDecision) {
	if m == nil {
		return
	}
	m.selectTotal.Add(1)
	m.latencyMsTotal.Add(decision.LatencyMs)
	m.loadSkewMilliTotal.Add(int64(math.Round(decision.LoadSkew * 1000)))
	if decision.StickyPreviousHit {
		m.stickyPreviousHitTotal.Add(1)
	}
	if decision.StickySessionHit {
		m.stickySessionHitTotal.Add(1)
	}
	if decision.StickyPreviousHit || decision.StickySessionHit {
		m.stickyHitTotal.Add(1)
	}
	if decision.Layer == appsettings.OpenAIAccountScheduleLayerLoadBalance {
		m.loadBalanceSelectTotal.Add(1)
	}
}

func (m *openAIAccountSchedulerMetrics) recordSwitch() {
	if m == nil {
		return
	}
	m.accountSwitchTotal.Add(1)
}

type OpenAIAccountRuntimeStats struct {
	accounts     sync.Map
	accountCount atomic.Int64
	lastSweep    atomic.Int64
	sweepMu      sync.Mutex
}

type openAIAccountRuntimeStat struct {
	errorRateEWMABits atomic.Uint64
	ttftEWMABits      atomic.Uint64
	lastUsedUnixNano  atomic.Int64
}

func NewOpenAIAccountRuntimeStats() *OpenAIAccountRuntimeStats {
	return &OpenAIAccountRuntimeStats{}
}

func (s *OpenAIAccountRuntimeStats) LoadOrCreate(accountID int64) *openAIAccountRuntimeStat {
	now := time.Now()
	if value, ok := s.accounts.Load(accountID); ok {
		stat, _ := value.(*openAIAccountRuntimeStat)
		if stat != nil {
			stat.lastUsedUnixNano.Store(now.UnixNano())
			return stat
		}
	}

	stat := &openAIAccountRuntimeStat{}
	stat.ttftEWMABits.Store(math.Float64bits(math.NaN()))
	stat.lastUsedUnixNano.Store(now.UnixNano())
	actual, loaded := s.accounts.LoadOrStore(accountID, stat)
	if !loaded {
		s.accountCount.Add(1)
		s.Sweep(now, s.accountCount.Load() > OpenAIAccountRuntimeStatsMaxEntries)
		return stat
	}
	existing, _ := actual.(*openAIAccountRuntimeStat)
	if existing != nil {
		existing.lastUsedUnixNano.Store(now.UnixNano())
		return existing
	}
	return stat
}

func updateEWMAAtomic(target *atomic.Uint64, sample float64, alpha float64) {
	for {
		oldBits := target.Load()
		oldValue := math.Float64frombits(oldBits)
		newValue := alpha*sample + (1-alpha)*oldValue
		if target.CompareAndSwap(oldBits, math.Float64bits(newValue)) {
			return
		}
	}
}

func (s *OpenAIAccountRuntimeStats) Report(accountID int64, success bool, firstTokenMs *int) {
	if s == nil || accountID <= 0 {
		return
	}
	const alpha = 0.2
	stat := s.LoadOrCreate(accountID)

	errorSample := 1.0
	if success {
		errorSample = 0.0
	}
	updateEWMAAtomic(&stat.errorRateEWMABits, errorSample, alpha)

	if firstTokenMs != nil && *firstTokenMs > 0 {
		ttft := float64(*firstTokenMs)
		ttftBits := math.Float64bits(ttft)
		for {
			oldBits := stat.ttftEWMABits.Load()
			oldValue := math.Float64frombits(oldBits)
			if math.IsNaN(oldValue) {
				if stat.ttftEWMABits.CompareAndSwap(oldBits, ttftBits) {
					break
				}
				continue
			}
			newValue := alpha*ttft + (1-alpha)*oldValue
			if stat.ttftEWMABits.CompareAndSwap(oldBits, math.Float64bits(newValue)) {
				break
			}
		}
	}
}

func (s *OpenAIAccountRuntimeStats) Snapshot(accountID int64) (errorRate float64, ttft float64, hasTTFT bool) {
	if s == nil || accountID <= 0 {
		return 0, 0, false
	}
	value, ok := s.accounts.Load(accountID)
	if !ok {
		return 0, 0, false
	}
	stat, _ := value.(*openAIAccountRuntimeStat)
	if stat == nil {
		return 0, 0, false
	}
	stat.lastUsedUnixNano.Store(time.Now().UnixNano())
	errorRate = gatewayprotocol.Clamp01(math.Float64frombits(stat.errorRateEWMABits.Load()))
	ttftValue := math.Float64frombits(stat.ttftEWMABits.Load())
	if math.IsNaN(ttftValue) {
		return errorRate, 0, false
	}
	return errorRate, ttftValue, true
}

func (s *OpenAIAccountRuntimeStats) Delete(accountID int64) {
	if s == nil || accountID <= 0 {
		return
	}
	if _, loaded := s.accounts.LoadAndDelete(accountID); loaded {
		s.accountCount.Add(-1)
	}
}

func (s *OpenAIAccountRuntimeStats) Sweep(now time.Time, force bool) {
	if s == nil {
		return
	}
	lastSweep := time.Unix(0, s.lastSweep.Load())
	if !force && !lastSweep.IsZero() && now.Sub(lastSweep) < openAIAccountRuntimeStatsSweepEvery {
		return
	}
	s.sweepMu.Lock()
	defer s.sweepMu.Unlock()
	lastSweep = time.Unix(0, s.lastSweep.Load())
	if !force && !lastSweep.IsZero() && now.Sub(lastSweep) < openAIAccountRuntimeStatsSweepEvery {
		return
	}
	s.lastSweep.Store(now.UnixNano())

	type candidate struct {
		accountID int64
		lastUsed  int64
	}
	candidates := make([]candidate, 0, s.Size())
	cutoff := now.Add(-OpenAIAccountRuntimeStatsStaleTTL).UnixNano()
	s.accounts.Range(func(key, value any) bool {
		accountID, idOK := key.(int64)
		stat, statOK := value.(*openAIAccountRuntimeStat)
		if !idOK || !statOK || stat == nil {
			if idOK {
				s.Delete(accountID)
			}
			return true
		}
		lastUsed := stat.lastUsedUnixNano.Load()
		if lastUsed <= cutoff {
			s.Delete(accountID)
			return true
		}
		candidates = append(candidates, candidate{accountID: accountID, lastUsed: lastUsed})
		return true
	})
	if s.Size() <= OpenAIAccountRuntimeStatsMaxEntries {
		return
	}
	sort.Slice(candidates, func(i, j int) bool { return candidates[i].lastUsed < candidates[j].lastUsed })
	targetSize := OpenAIAccountRuntimeStatsMaxEntries - openAIAccountRuntimeStatsTrimBatch
	for _, candidate := range candidates {
		if s.Size() <= targetSize {
			break
		}
		s.Delete(candidate.accountID)
	}
}

func (s *OpenAIAccountRuntimeStats) Size() int {
	if s == nil {
		return 0
	}
	return int(s.accountCount.Load())
}

func (s *DefaultOpenAIAccountScheduler) ReportResult(accountID int64, success bool, firstTokenMs *int) {
	if s == nil || s.stats == nil {
		return
	}
	s.stats.Report(accountID, success, firstTokenMs)
}

func (s *DefaultOpenAIAccountScheduler) ReportSwitch() {
	if s == nil {
		return
	}
	s.metrics.recordSwitch()
}

func (s *DefaultOpenAIAccountScheduler) SnapshotMetrics() domain.OpenAIAccountSchedulerMetricsSnapshot {
	if s == nil {
		return domain.OpenAIAccountSchedulerMetricsSnapshot{}
	}

	selectTotal := s.metrics.selectTotal.Load()
	prevHit := s.metrics.stickyPreviousHitTotal.Load()
	sessionHit := s.metrics.stickySessionHitTotal.Load()
	stickyHit := s.metrics.stickyHitTotal.Load()
	switchTotal := s.metrics.accountSwitchTotal.Load()
	latencyTotal := s.metrics.latencyMsTotal.Load()
	loadSkewTotal := s.metrics.loadSkewMilliTotal.Load()

	snapshot := domain.OpenAIAccountSchedulerMetricsSnapshot{
		SelectTotal:              selectTotal,
		StickyPreviousHitTotal:   prevHit,
		StickySessionHitTotal:    sessionHit,
		LoadBalanceSelectTotal:   s.metrics.loadBalanceSelectTotal.Load(),
		AccountSwitchTotal:       switchTotal,
		SchedulerLatencyMsTotal:  latencyTotal,
		RuntimeStatsAccountCount: s.stats.Size(),
	}
	if selectTotal > 0 {
		snapshot.SchedulerLatencyMsAvg = float64(latencyTotal) / float64(selectTotal)
		snapshot.StickyHitRatio = float64(stickyHit) / float64(selectTotal)
		snapshot.AccountSwitchRate = float64(switchTotal) / float64(selectTotal)
		snapshot.LoadSkewAvg = float64(loadSkewTotal) / 1000 / float64(selectTotal)
	}
	return snapshot
}
