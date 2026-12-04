package service

import (
	"context"
	"encoding/json"
	"log/slog"
	"math"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/redis/go-redis/v9"
	"golang.org/x/sync/singleflight"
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
	plazaHealthRedisKey          = "sub2api:model_plaza:health:v1"
	plazaHealthRedisTTL          = 120 * time.Second
	plazaHealthLocalFreshWindow  = 90 * time.Second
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
	UpdatedAt time.Time                   `json:"updated_at"`
	Groups    map[int64]*PlazaGroupHealth `json:"groups"`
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

// ModelPlazaHealthRepository queries passive gateway logs for Model Plaza health aggregation.
type ModelPlazaHealthRepository interface {
	QueryPassiveHealthWindow(ctx context.Context, start60m, start15m, end time.Time) ([]ModelPlazaSuccessAggRow, []ModelPlazaFailureAggRow, error)
	QueryPassiveHealthBuckets6h(ctx context.Context, start6h, end time.Time) ([]ModelPlazaBucketRow, error)
}

// ModelPlazaHealthService periodically aggregates passive health snapshots for Model Plaza.
type ModelPlazaHealthService struct {
	repo              ModelPlazaHealthRepository
	rdb               *redis.Client
	opsMonitorEnabled func(context.Context) bool
	nowFn             func() time.Time
	interval          time.Duration

	snapshot atomic.Pointer[PlazaHealthSnapshot]
	sf       singleflight.Group

	stopOnce sync.Once
	stopCh   chan struct{}
	wg       sync.WaitGroup
}

// NewModelPlazaHealthService creates a ModelPlazaHealthService.
func NewModelPlazaHealthService(repo ModelPlazaHealthRepository, rdb *redis.Client) *ModelPlazaHealthService {
	return &ModelPlazaHealthService{
		repo:     repo,
		rdb:      rdb,
		nowFn:    func() time.Time { return time.Now().UTC() },
		interval: plazaHealthRefreshInterval,
		stopCh:   make(chan struct{}),
	}
}

// ProvideModelPlazaHealthService constructs and starts the background snapshot worker.
func ProvideModelPlazaHealthService(
	repo ModelPlazaHealthRepository,
	rdb *redis.Client,
	opsService *OpsService,
) *ModelPlazaHealthService {
	svc := NewModelPlazaHealthService(repo, rdb)
	if opsService != nil {
		svc.opsMonitorEnabled = opsService.IsMonitoringEnabled
	}
	svc.Start()
	return svc
}

// Start launches the 60s background refresh loop.
func (s *ModelPlazaHealthService) Start() {
	if s == nil || s.repo == nil {
		return
	}
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		// Initial warm-up refresh without blocking server startup.
		s.refreshWithLog(context.Background())

		ticker := time.NewTicker(s.interval)
		defer ticker.Stop()
		for {
			select {
			case <-s.stopCh:
				return
			case <-ticker.C:
				s.refreshWithLog(context.Background())
			}
		}
	}()
}

// Stop stops the background refresh loop and waits for completion.
func (s *ModelPlazaHealthService) Stop() {
	if s == nil {
		return
	}
	s.stopOnce.Do(func() {
		close(s.stopCh)
	})
	s.wg.Wait()
}

func (s *ModelPlazaHealthService) refreshWithLog(parent context.Context) {
	ctx, cancel := context.WithTimeout(parent, plazaHealthQueryTimeout)
	defer cancel()
	if _, err := s.RefreshSnapshot(ctx); err != nil {
		slog.Warn("model_plaza_health_refresh_failed", "error", err)
	}
}

// GetSnapshot returns the latest passive health snapshot, checking memory, Redis, and DB via singleflight.
func (s *ModelPlazaHealthService) GetSnapshot(ctx context.Context) (*PlazaHealthSnapshot, error) {
	if s == nil {
		return &PlazaHealthSnapshot{
			UpdatedAt: time.Now().UTC(),
			Groups:    map[int64]*PlazaGroupHealth{},
		}, nil
	}
	if s.opsMonitorEnabled != nil && !s.opsMonitorEnabled(ctx) {
		empty := &PlazaHealthSnapshot{
			UpdatedAt: s.nowFn().UTC(),
			Groups:    map[int64]*PlazaGroupHealth{},
		}
		return empty, nil
	}

	if snap := s.snapshot.Load(); snap != nil && s.nowFn().Sub(snap.UpdatedAt) < plazaHealthLocalFreshWindow {
		return snap, nil
	}

	val, err, _ := s.sf.Do("snapshot", func() (any, error) {
		if snap := s.snapshot.Load(); snap != nil && s.nowFn().Sub(snap.UpdatedAt) < plazaHealthLocalFreshWindow {
			return snap, nil
		}
		if s.rdb != nil {
			if cached, ok := s.loadFromRedis(ctx); ok {
				s.snapshot.Store(cached)
				return cached, nil
			}
		}
		if s.repo == nil {
			empty := &PlazaHealthSnapshot{
				UpdatedAt: s.nowFn(),
				Groups:    map[int64]*PlazaGroupHealth{},
			}
			return empty, nil
		}
		qCtx, cancel := context.WithTimeout(ctx, plazaHealthQueryTimeout)
		defer cancel()
		return s.RefreshSnapshot(qCtx)
	})
	if err != nil {
		// Preserve previous valid snapshot on transient DB errors.
		if prev := s.snapshot.Load(); prev != nil {
			return prev, nil
		}
		return nil, err
	}
	return val.(*PlazaHealthSnapshot), nil
}

// RefreshSnapshot queries the DB and updates both the in-memory pointer and Redis cache.
func (s *ModelPlazaHealthService) RefreshSnapshot(ctx context.Context) (*PlazaHealthSnapshot, error) {
	now := s.nowFn().UTC()
	if s.opsMonitorEnabled != nil && !s.opsMonitorEnabled(ctx) {
		empty := &PlazaHealthSnapshot{
			UpdatedAt: now,
			Groups:    map[int64]*PlazaGroupHealth{},
		}
		s.snapshot.Store(empty)
		return empty, nil
	}
	start60m := now.Add(-60 * time.Minute)
	start15m := now.Add(-15 * time.Minute)
	start6h := now.Add(-6 * time.Hour)

	succRows, failRows, err := s.repo.QueryPassiveHealthWindow(ctx, start60m, start15m, now)
	if err != nil {
		return nil, err
	}
	bucketRows, err := s.repo.QueryPassiveHealthBuckets6h(ctx, start6h, now)
	if err != nil {
		return nil, err
	}

	snap := BuildPlazaHealthSnapshot(now, succRows, failRows, bucketRows)
	s.snapshot.Store(snap)
	s.saveToRedis(ctx, snap)
	return snap, nil
}

func (s *ModelPlazaHealthService) loadFromRedis(ctx context.Context) (*PlazaHealthSnapshot, bool) {
	if s.rdb == nil {
		return nil, false
	}
	rCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	raw, err := s.rdb.Get(rCtx, plazaHealthRedisKey).Bytes()
	if err != nil || len(raw) == 0 {
		return nil, false
	}
	var snap PlazaHealthSnapshot
	if err := json.Unmarshal(raw, &snap); err != nil {
		return nil, false
	}
	if snap.Groups == nil {
		snap.Groups = map[int64]*PlazaGroupHealth{}
	}
	return &snap, true
}

func (s *ModelPlazaHealthService) saveToRedis(ctx context.Context, snap *PlazaHealthSnapshot) {
	if s.rdb == nil || snap == nil {
		return
	}
	raw, err := json.Marshal(snap)
	if err != nil {
		return
	}
	rCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if err := s.rdb.Set(rCtx, plazaHealthRedisKey, raw, plazaHealthRedisTTL).Err(); err != nil {
		slog.Warn("model_plaza_health_redis_set_failed", "error", err)
	}
}

// FilterSnapshotByGroups returns a pruned copy of snap containing only visibleGroupIDs.
func FilterSnapshotByGroups(snap *PlazaHealthSnapshot, visibleGroupIDs map[int64]struct{}) *PlazaHealthSnapshot {
	out := &PlazaHealthSnapshot{
		Groups: make(map[int64]*PlazaGroupHealth),
	}
	if snap == nil {
		out.UpdatedAt = time.Now().UTC()
		return out
	}
	out.UpdatedAt = snap.UpdatedAt
	for gid := range visibleGroupIDs {
		if gh, ok := snap.Groups[gid]; ok && gh != nil {
			out.Groups[gid] = gh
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
			gh = &PlazaGroupHealth{
				Status:     PlazaHealthStatusIdle,
				WindowUsed: "60m",
				Buckets6h:  plazaHealthEmptyBuckets,
				Models:     make(map[string]*PlazaModelHealth),
			}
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
		if mh.Status == PlazaHealthStatusDegraded {
			gh.DegradedModels++
		} else if mh.Status == PlazaHealthStatusUnhealthy {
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
				if gh.P50TTFTMs == nil {
					gh.P50TTFTMs = positiveRoundedIntPtr(rollup.P50TTFT60m)
				}
			} else {
				gh.P50TTFTMs = positiveRoundedIntPtr(rollup.P50TTFT60m)
			}
		} else if gh.WindowUsed == "15m" && acc.ttft15mSamples > 0 {
			avgTTFT := int(math.Round(acc.ttft15mWeighted / float64(acc.ttft15mSamples)))
			if avgTTFT > 0 {
				gh.P50TTFTMs = &avgTTFT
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
