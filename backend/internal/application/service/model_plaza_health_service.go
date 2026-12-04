package service

import (
	"context"
	"log/slog"
	"math"
	"strings"
	"sync/atomic"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/google/uuid"
)

// PlazaHealthStatus represents the passive health state of a group or model.
type PlazaHealthStatus string

const (
	PlazaHealthStatusHealthy   PlazaHealthStatus = "healthy"
	PlazaHealthStatusDegraded  PlazaHealthStatus = "degraded"
	PlazaHealthStatusUnhealthy PlazaHealthStatus = "unhealthy"
	PlazaHealthStatusIdle      PlazaHealthStatus = "idle"
)

const (
	plazaHealthRefreshInterval   = 60 * time.Second
	plazaHealthQueryTimeout      = 10 * time.Second
	plazaHealthRedisTTL          = 120 * time.Second
	plazaHealthPollInterval      = 15 * time.Second
	plazaHealthTrendInterval     = 5 * time.Minute
	plazaHealthTrendTimeout      = 3 * time.Second
	plazaHealthRefreshLease      = "model-plaza-health-refresh-v2"
	plazaHealthPrimaryMinSamples = 5
	plazaHealthIdleMinSamples    = 3
	plazaHealthBucketMinSamples  = 2
	plazaHealthBucketCount       = 12
	plazaHealthHealthyRate       = 95.0
	plazaHealthDegradedRate      = 80.0
	plazaHealthUnhealthyMinFails = 3
	plazaHealthSlowTTFTMs        = 10000
	plazaHealthMaxReasonableTPS  = 10000.0
	plazaHealthEmptyBuckets      = "iiiiiiiiiiii"
)

// PlazaModelHealth is the passive health & performance summary for a single (group_id, model_key).
type PlazaModelHealth struct {
	Status        PlazaHealthStatus `json:"status"`
	SuccessRate   *float64          `json:"success_rate"`
	P50TTFTMs     *int              `json:"p50_ttft_ms"`
	P95TTFTMs     *int              `json:"p95_ttft_ms"`
	AvgTPS        *float64          `json:"avg_tps"`
	AvgDurationMs *int              `json:"avg_duration_ms"`
	SampleCount   int64             `json:"sample_count"`
	WindowUsed    string            `json:"window_used"`
	Buckets6h     string            `json:"buckets_6h"`
}

// PlazaGroupHealth is the passive health summary for a single group and its models.
type PlazaGroupHealth struct {
	Status          PlazaHealthStatus            `json:"status"`
	SuccessRate     *float64                     `json:"success_rate"`
	P50TTFTMs       *int                         `json:"p50_ttft_ms"`
	SampleCount     int64                        `json:"sample_count"`
	WindowUsed      string                       `json:"window_used"`
	DegradedModels  int                          `json:"degraded_models"`
	UnhealthyModels int                          `json:"unhealthy_models"`
	Buckets6h       string                       `json:"buckets_6h"`
	Models          map[string]*PlazaModelHealth `json:"models"`
}

// PlazaHealthSnapshot is an immutable point-in-time snapshot of passive health across all groups.
type PlazaHealthSnapshot struct {
	TrendUpdatedAt time.Time                   `json:"trend_updated_at"`
	UpdatedAt      time.Time                   `json:"updated_at"`
	Groups         map[int64]*PlazaGroupHealth `json:"groups"`
}

// ModelPlazaSuccessAggRow is one aggregated row from usage_logs over the 60m/15m windows.
type ModelPlazaSuccessAggRow struct {
	GroupID        int64
	ModelKey       string
	Succ15m        int64
	Succ60m        int64
	P50TTFT15m     *float64
	P95TTFT15m     *float64
	P50TTFT60m     *float64
	P95TTFT60m     *float64
	OutTok15m      int64
	GenMs15m       int64
	OutTok60m      int64
	GenMs60m       int64
	MediaAvgDur60m *float64
}

// ModelPlazaFailureAggRow is one aggregated row from ops_error_logs over the 60m/15m windows.
type ModelPlazaFailureAggRow struct {
	GroupID  int64
	ModelKey string
	Fail15m  int64
	Fail60m  int64
}

// ModelPlazaBucketRow is one 30-minute bucket count for (group_id, model_key) over the last 6 hours.
type ModelPlazaBucketRow struct {
	GroupID      int64
	ModelKey     string
	BucketIndex  int
	SuccessCount int64
	FailureCount int64
}

// PlazaHealthScope holds the catalog model keys of each group eligible for aggregation.
type PlazaHealthScope map[int64][]string

// ModelPlazaHealthRepository queries passive gateway logs for Model Plaza health aggregation.
type ModelPlazaHealthRepository interface {
	QueryPassiveHealthWindow(ctx context.Context, scope PlazaHealthScope, start60m, start15m, end time.Time) ([]ModelPlazaSuccessAggRow, []ModelPlazaFailureAggRow, error)
	QueryPassiveHealthBuckets6h(ctx context.Context, scope PlazaHealthScope, start6h, end time.Time) ([]ModelPlazaBucketRow, error)
}

// ModelPlazaHealthCache caches serialized Model Plaza passive health snapshots (e.g. in Redis).
type ModelPlazaHealthCache interface {
	Get(ctx context.Context) (*PlazaHealthSnapshot, bool)
	Set(ctx context.Context, snap *PlazaHealthSnapshot, ttl time.Duration)
}

// ModelPlazaHealthService publishes an immutable snapshot from a shared background refresh.
type ModelPlazaHealthService struct {
	repo              ModelPlazaHealthRepository
	cache             ModelPlazaHealthCache
	locks             LeaderLockCache
	loadScope         func(context.Context) (PlazaHealthScope, error)
	opsMonitorEnabled func(context.Context) bool
	enabled           bool
	workerEnabled     bool
	nowFn             func() time.Time

	snapshot atomic.Pointer[PlazaHealthSnapshot]
	stop     context.CancelFunc
	done     chan struct{}
}

// ProvideModelPlazaHealthService starts background snapshot sync and enables aggregation on worker nodes.
func ProvideModelPlazaHealthService(
	cfg *config.Config,
	repo ModelPlazaHealthRepository,
	cache ModelPlazaHealthCache,
	locks LeaderLockCache,
	opsService *OpsService,
	settings *SettingService,
	channels *ChannelService,
	gateway *GatewayService,
) *ModelPlazaHealthService {
	s := &ModelPlazaHealthService{
		repo: repo, cache: cache, locks: locks, nowFn: time.Now,
		enabled:       cfg != nil && cfg.Ops.ModelPlazaPassiveHealthEnabled && repo != nil && cache != nil && locks != nil,
		workerEnabled: cfg != nil && cfg.Deployment.WorkerEnabledResolved(),
	}
	if opsService != nil {
		s.opsMonitorEnabled = opsService.IsMonitoringEnabled
	}
	s.loadScope = func(ctx context.Context) (PlazaHealthScope, error) {
		runtime := settings.GetModelPlazaRuntime(ctx)
		if !runtime.Enabled {
			return nil, nil
		}
		groups, err := channels.buildPlazaGroups(ctx, PlazaListOptions{
			AutoPublicModels: runtime.AutoPublicModels, ModelSource: gateway,
		})
		if err != nil {
			return nil, err
		}
		return newPlazaHealthScope(groups), nil
	}
	if s.enabled {
		ctx, cancel := context.WithCancel(context.Background())
		s.stop = cancel
		s.done = make(chan struct{})
		go s.run(ctx)
	}
	return s
}

func newPlazaHealthScope(groups []PlazaGroup) PlazaHealthScope {
	scope := make(PlazaHealthScope, len(groups))
	for _, group := range groups {
		keys := make([]string, 0, len(group.Models))
		seen := make(map[string]struct{}, len(group.Models))
		for _, model := range group.Models {
			key := strings.ToLower(strings.TrimSpace(model.Name))
			if _, exists := seen[key]; key != "" && !exists {
				seen[key] = struct{}{}
				keys = append(keys, key)
			}
		}
		if len(keys) != 0 {
			scope[group.ID] = keys
		}
	}
	return scope
}

func (s *ModelPlazaHealthService) Enabled(ctx context.Context) bool {
	return s != nil && s.enabled && (s.opsMonitorEnabled == nil || s.opsMonitorEnabled(ctx))
}

// Stop cancels the active query and waits for the refresh loop to exit.
func (s *ModelPlazaHealthService) Stop() {
	if s != nil && s.stop != nil {
		s.stop()
		<-s.done
	}
}

func (s *ModelPlazaHealthService) run(ctx context.Context) {
	defer close(s.done)
	ticker := time.NewTicker(plazaHealthPollInterval)
	defer ticker.Stop()
	for ctx.Err() == nil {
		qCtx, cancel := context.WithTimeout(ctx, plazaHealthQueryTimeout)
		err := s.refresh(qCtx)
		cancel()
		if err != nil && ctx.Err() == nil {
			slog.Warn("model_plaza_health_refresh_failed", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// GetSnapshot reads memory only. A cold or expired snapshot leaves the catalog usable.
func (s *ModelPlazaHealthService) GetSnapshot(ctx context.Context) *PlazaHealthSnapshot {
	if !s.Enabled(ctx) {
		return nil
	}
	snap := s.snapshot.Load()
	if snap == nil || s.nowFn().Sub(snap.UpdatedAt) >= plazaHealthRedisTTL {
		return nil
	}
	return snap
}

func (s *ModelPlazaHealthService) refresh(ctx context.Context) error {
	if !s.Enabled(ctx) {
		s.snapshot.Store(nil)
		return nil
	}
	now := s.nowFn().UTC()
	previous := s.snapshot.Load()
	if previous != nil && now.Sub(previous.UpdatedAt) < plazaHealthRefreshInterval-plazaHealthPollInterval {
		return nil
	}
	if cached, ok := s.cache.Get(ctx); ok && (previous == nil || cached.UpdatedAt.After(previous.UpdatedAt)) {
		s.snapshot.Store(cached)
		previous = cached
	}
	if !s.workerEnabled {
		return nil
	}
	if previous != nil && now.Sub(previous.UpdatedAt) < plazaHealthRefreshInterval {
		return nil
	}
	// Keep the lease until its TTL, including on a failed query. That bounds
	// cluster-wide scans during outages and makes a Redis failure fail closed.
	won, err := s.locks.TryAcquireLeaderLock(ctx, plazaHealthRefreshLease, uuid.NewString(), plazaHealthRefreshInterval)
	if err != nil || !won {
		return err
	}

	scope, err := s.loadScope(ctx)
	if err != nil || len(scope) == 0 {
		return err
	}
	successes, failures, err := s.repo.QueryPassiveHealthWindow(ctx, scope, now.Add(-time.Hour), now.Add(-15*time.Minute), now)
	if err != nil {
		return err
	}
	var buckets []ModelPlazaBucketRow
	refreshTrend := previous == nil || now.Sub(previous.TrendUpdatedAt) >= plazaHealthTrendInterval
	if refreshTrend {
		trendCtx, cancel := context.WithTimeout(ctx, plazaHealthTrendTimeout)
		buckets, err = s.repo.QueryPassiveHealthBuckets6h(trendCtx, scope, now.Add(-6*time.Hour), now)
		cancel()
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			slog.Warn("model_plaza_health_trend_refresh_failed", "error", err)
			refreshTrend = false
		}
	}
	snap := BuildPlazaHealthSnapshot(now, successes, failures, buckets)
	if refreshTrend {
		snap.TrendUpdatedAt = now
	} else if previous != nil && now.Sub(previous.TrendUpdatedAt) < 2*plazaHealthTrendInterval {
		snap.TrendUpdatedAt = previous.TrendUpdatedAt
		copyPlazaHealthTrends(snap, previous, scope)
	}
	s.snapshot.Store(snap)
	s.cache.Set(ctx, snap, plazaHealthRedisTTL)
	return nil
}

func copyPlazaHealthTrends(snap, previous *PlazaHealthSnapshot, scope PlazaHealthScope) {
	for groupID, models := range scope {
		oldGroup := previous.Groups[groupID]
		if oldGroup == nil {
			continue
		}
		group := snap.Groups[groupID]
		copied := 0
		for _, key := range models {
			oldModel := oldGroup.Models[key]
			if oldModel == nil {
				continue
			}
			copied++
			if group == nil {
				group = newIdlePlazaGroupHealth()
				snap.Groups[groupID] = group
			}
			model := group.Models[key]
			if model == nil {
				model = &PlazaModelHealth{Status: PlazaHealthStatusIdle, WindowUsed: "60m"}
				group.Models[key] = model
			}
			model.Buckets6h = oldModel.Buckets6h
		}
		if group != nil && copied == len(oldGroup.Models) {
			group.Buckets6h = oldGroup.Buckets6h
		}
	}
}

func newIdlePlazaGroupHealth() *PlazaGroupHealth {
	return &PlazaGroupHealth{
		Status: PlazaHealthStatusIdle, WindowUsed: "60m", Buckets6h: plazaHealthEmptyBuckets,
		Models: make(map[string]*PlazaModelHealth),
	}
}

// FilterPlazaHealthSnapshot applies the caller's current catalog, including model names.
func FilterPlazaHealthSnapshot(snap *PlazaHealthSnapshot, groups []PlazaGroup) *PlazaHealthSnapshot {
	out := &PlazaHealthSnapshot{Groups: make(map[int64]*PlazaGroupHealth)}
	if snap == nil {
		return out
	}
	out.UpdatedAt = snap.UpdatedAt
	out.TrendUpdatedAt = snap.TrendUpdatedAt
	for id, models := range newPlazaHealthScope(groups) {
		source := snap.Groups[id]
		if source == nil {
			continue
		}
		group := *source
		group.Models = make(map[string]*PlazaModelHealth, min(len(models), len(source.Models)))
		group.DegradedModels, group.UnhealthyModels = 0, 0
		for _, model := range models {
			if health := source.Models[model]; health != nil {
				group.Models[model] = health
				switch health.Status {
				case PlazaHealthStatusDegraded:
					group.DegradedModels++
				case PlazaHealthStatusUnhealthy:
					group.UnhealthyModels++
				}
			}
		}
		if len(group.Models) != 0 {
			if len(group.Models) < len(source.Models) {
				// Group aggregates may still include recently delisted models.
				group.Status = PlazaHealthStatusIdle
				group.SuccessRate, group.P50TTFTMs = nil, nil
				group.SampleCount = 0
				group.Buckets6h = plazaHealthEmptyBuckets
			}
			out.Groups[id] = &group
		}
	}
	return out
}

type groupModelKey struct {
	groupID  int64
	modelKey string
}

type plazaBucketCounts struct {
	succ [plazaHealthBucketCount]int64
	fail [plazaHealthBucketCount]int64
}

type groupWindowAcc struct {
	succ15m         int64
	fail15m         int64
	succ60m         int64
	fail60m         int64
	ttft15mWeighted float64
	ttft15mSamples  int64
	ttft60mWeighted float64
	ttft60mSamples  int64
	buckets         plazaBucketCounts
}

// BuildPlazaHealthSnapshot assembles an immutable PlazaHealthSnapshot from raw repository rows.
func BuildPlazaHealthSnapshot(
	now time.Time,
	succRows []ModelPlazaSuccessAggRow,
	failRows []ModelPlazaFailureAggRow,
	bucketRows []ModelPlazaBucketRow,
) *PlazaHealthSnapshot {
	succMap := make(map[groupModelKey]ModelPlazaSuccessAggRow, len(succRows))
	groupRollup := make(map[int64]ModelPlazaSuccessAggRow)
	allKeys := make(map[groupModelKey]struct{}, len(succRows)+len(failRows))

	for _, r := range succRows {
		if r.GroupID <= 0 {
			continue
		}
		mk := strings.ToLower(strings.TrimSpace(r.ModelKey))
		if mk == "" {
			groupRollup[r.GroupID] = r
			continue
		}
		r.ModelKey = mk
		k := groupModelKey{groupID: r.GroupID, modelKey: mk}
		succMap[k] = r
		allKeys[k] = struct{}{}
	}

	failMap := make(map[groupModelKey]ModelPlazaFailureAggRow, len(failRows))
	for _, r := range failRows {
		mk := strings.ToLower(strings.TrimSpace(r.ModelKey))
		if r.GroupID <= 0 || mk == "" {
			continue
		}
		r.ModelKey = mk
		k := groupModelKey{groupID: r.GroupID, modelKey: mk}
		failMap[k] = r
		allKeys[k] = struct{}{}
	}

	modelBuckets := make(map[groupModelKey]*plazaBucketCounts)
	groupAccs := make(map[int64]*groupWindowAcc)
	getGroupAcc := func(gid int64) *groupWindowAcc {
		acc, ok := groupAccs[gid]
		if !ok {
			acc = &groupWindowAcc{}
			groupAccs[gid] = acc
		}
		return acc
	}

	for _, r := range bucketRows {
		mk := strings.ToLower(strings.TrimSpace(r.ModelKey))
		if r.GroupID <= 0 || mk == "" || r.BucketIndex < 0 || r.BucketIndex >= plazaHealthBucketCount {
			continue
		}
		k := groupModelKey{groupID: r.GroupID, modelKey: mk}
		allKeys[k] = struct{}{}
		bc, ok := modelBuckets[k]
		if !ok {
			bc = &plazaBucketCounts{}
			modelBuckets[k] = bc
		}
		bc.succ[r.BucketIndex] += r.SuccessCount
		bc.fail[r.BucketIndex] += r.FailureCount

		gAcc := getGroupAcc(r.GroupID)
		gAcc.buckets.succ[r.BucketIndex] += r.SuccessCount
		gAcc.buckets.fail[r.BucketIndex] += r.FailureCount
	}

	groups := make(map[int64]*PlazaGroupHealth)
	getGroupHealth := func(gid int64) *PlazaGroupHealth {
		gh, ok := groups[gid]
		if !ok {
			gh = newIdlePlazaGroupHealth()
			groups[gid] = gh
		}
		return gh
	}

	for k := range allKeys {
		sr := succMap[k]
		fr := failMap[k]
		mh := computeModelHealth(sr, fr, modelBuckets[k])

		gh := getGroupHealth(k.groupID)
		gh.Models[k.modelKey] = mh
		switch mh.Status {
		case PlazaHealthStatusDegraded:
			gh.DegradedModels++
		case PlazaHealthStatusUnhealthy:
			gh.UnhealthyModels++
		}

		gAcc := getGroupAcc(k.groupID)
		gAcc.succ15m += sr.Succ15m
		gAcc.fail15m += fr.Fail15m
		gAcc.succ60m += sr.Succ60m
		gAcc.fail60m += fr.Fail60m
		if sr.P50TTFT15m != nil && *sr.P50TTFT15m > 0 && sr.Succ15m > 0 {
			gAcc.ttft15mWeighted += *sr.P50TTFT15m * float64(sr.Succ15m)
			gAcc.ttft15mSamples += sr.Succ15m
		}
		if sr.P50TTFT60m != nil && *sr.P50TTFT60m > 0 && sr.Succ60m > 0 {
			gAcc.ttft60mWeighted += *sr.P50TTFT60m * float64(sr.Succ60m)
			gAcc.ttft60mSamples += sr.Succ60m
		}
	}

	for gid, gh := range groups {
		acc := groupAccs[gid]
		if acc == nil {
			continue
		}
		gh.Buckets6h = formatBuckets6h(&acc.buckets)

		total15m := acc.succ15m + acc.fail15m
		total60m := acc.succ60m + acc.fail60m
		if total60m < plazaHealthIdleMinSamples {
			gh.Status = PlazaHealthStatusIdle
			gh.SampleCount = total60m
			gh.WindowUsed = "60m"
			gh.SuccessRate = nil
			gh.P50TTFTMs = nil
			continue
		}

		var succ, fail int64
		if total15m >= plazaHealthPrimaryMinSamples {
			succ, fail = acc.succ15m, acc.fail15m
			gh.WindowUsed = "15m"
			gh.SampleCount = total15m
		} else {
			succ, fail = acc.succ60m, acc.fail60m
			gh.WindowUsed = "60m"
			gh.SampleCount = total60m
		}

		rate := roundOneDecimal(float64(succ) * 100.0 / float64(succ+fail))
		gh.SuccessRate = &rate
		if rollup, ok := groupRollup[gid]; ok {
			if gh.WindowUsed == "15m" {
				gh.P50TTFTMs = positiveRoundedIntPtr(rollup.P50TTFT15m)
			} else {
				gh.P50TTFTMs = positiveRoundedIntPtr(rollup.P50TTFT60m)
			}
		} else if gh.WindowUsed == "15m" {
			if acc.ttft15mSamples > 0 {
				avgTTFT := int(math.Round(acc.ttft15mWeighted / float64(acc.ttft15mSamples)))
				if avgTTFT > 0 {
					gh.P50TTFTMs = &avgTTFT
				}
			}
		} else if acc.ttft60mSamples > 0 {
			avgTTFT := int(math.Round(acc.ttft60mWeighted / float64(acc.ttft60mSamples)))
			if avgTTFT > 0 {
				gh.P50TTFTMs = &avgTTFT
			}
		}
		gh.Status = classifyHealthStatus(rate, fail, gh.P50TTFTMs)
	}

	return &PlazaHealthSnapshot{
		UpdatedAt: now.UTC(),
		Groups:    groups,
	}
}

func computeModelHealth(sr ModelPlazaSuccessAggRow, fr ModelPlazaFailureAggRow, bc *plazaBucketCounts) *PlazaModelHealth {
	buckets := formatBuckets6h(bc)
	total15m := sr.Succ15m + fr.Fail15m
	total60m := sr.Succ60m + fr.Fail60m

	if total60m < plazaHealthIdleMinSamples {
		return &PlazaModelHealth{
			Status:      PlazaHealthStatusIdle,
			SampleCount: total60m,
			WindowUsed:  "60m",
			Buckets6h:   buckets,
		}
	}

	var (
		succ, fail int64
		windowUsed string
		p50Raw     *float64
		p95Raw     *float64
		outTok     int64
		genMs      int64
	)

	if total15m >= plazaHealthPrimaryMinSamples {
		succ, fail = sr.Succ15m, fr.Fail15m
		windowUsed = "15m"
		p50Raw, p95Raw = sr.P50TTFT15m, sr.P95TTFT15m
		outTok, genMs = sr.OutTok15m, sr.GenMs15m
	} else {
		succ, fail = sr.Succ60m, fr.Fail60m
		windowUsed = "60m"
		p50Raw, p95Raw = sr.P50TTFT60m, sr.P95TTFT60m
		outTok, genMs = sr.OutTok60m, sr.GenMs60m
	}

	total := succ + fail
	rate := roundOneDecimal(float64(succ) * 100.0 / float64(total))
	p50 := positiveRoundedIntPtr(p50Raw)
	p95 := positiveRoundedIntPtr(p95Raw)
	avgDur := positiveRoundedIntPtr(sr.MediaAvgDur60m)

	var avgTPS *float64
	if outTok > 0 && genMs > 0 {
		tps := float64(outTok) * 1000.0 / float64(genMs)
		if !math.IsNaN(tps) && !math.IsInf(tps, 0) && tps > 0 {
			if tps > plazaHealthMaxReasonableTPS {
				tps = plazaHealthMaxReasonableTPS
			}
			rounded := roundOneDecimal(tps)
			avgTPS = &rounded
		}
	}

	return &PlazaModelHealth{
		Status:        classifyHealthStatus(rate, fail, p50),
		SuccessRate:   &rate,
		P50TTFTMs:     p50,
		P95TTFTMs:     p95,
		AvgTPS:        avgTPS,
		AvgDurationMs: avgDur,
		SampleCount:   total,
		WindowUsed:    windowUsed,
		Buckets6h:     buckets,
	}
}

func classifyHealthStatus(successRate float64, failureCount int64, p50TTFTMs *int) PlazaHealthStatus {
	if successRate < plazaHealthDegradedRate && failureCount >= plazaHealthUnhealthyMinFails {
		return PlazaHealthStatusUnhealthy
	}
	if successRate < plazaHealthHealthyRate {
		return PlazaHealthStatusDegraded
	}
	if p50TTFTMs != nil && *p50TTFTMs >= plazaHealthSlowTTFTMs {
		return PlazaHealthStatusDegraded
	}
	return PlazaHealthStatusHealthy
}

func formatBuckets6h(bc *plazaBucketCounts) string {
	if bc == nil {
		return plazaHealthEmptyBuckets
	}
	var b [plazaHealthBucketCount]byte
	for i := range plazaHealthBucketCount {
		tot := bc.succ[i] + bc.fail[i]
		if tot < plazaHealthBucketMinSamples {
			b[i] = 'i'
			continue
		}
		rate := float64(bc.succ[i]) * 100.0 / float64(tot)
		switch {
		case rate >= plazaHealthHealthyRate:
			b[i] = 'g'
		case rate >= plazaHealthDegradedRate:
			b[i] = 'w'
		default:
			b[i] = 'r'
		}
	}
	return string(b[:])
}

func positiveRoundedIntPtr(v *float64) *int {
	if v == nil || math.IsNaN(*v) || math.IsInf(*v, 0) || *v <= 0 {
		return nil
	}
	n := int(math.Round(*v))
	if n <= 0 {
		return nil
	}
	return &n
}

func roundOneDecimal(v float64) float64 {
	return math.Round(v*10) / 10
}
