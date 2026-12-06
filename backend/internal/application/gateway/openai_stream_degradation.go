package gateway

import (
	"context"
	"sort"
	"sync"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/accounttransport"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

var openAIStreamDegradationProbeBackoff = [...]time.Duration{
	20 * time.Second,
	40 * time.Second,
	80 * time.Second,
	160 * time.Second,
}

type openAIStreamDegradationEntry struct {
	level               int
	consecutiveTimeouts int
	degradedSince       time.Time
	lastTimeoutAt       time.Time
	nextProbeAt         time.Time
	probeClaimedUntil   time.Time
	lastTouchedAt       time.Time
}

type openAIStreamDegradationState struct {
	mu      sync.RWMutex
	entries map[int64]openAIStreamDegradationEntry
}

func newOpenAIStreamDegradationState() *openAIStreamDegradationState {
	return &openAIStreamDegradationState{entries: make(map[int64]openAIStreamDegradationEntry)}
}

func (s *openAIStreamDegradationState) recordTimeout(accountID int64, now time.Time) gatewayprotocol.OpenAIStreamDegradationSnapshot {
	if s == nil || accountID <= 0 {
		return gatewayprotocol.OpenAIStreamDegradationSnapshot{}
	}
	if now.IsZero() {
		now = time.Now()
	}
	s.mu.Lock()
	entry := s.entries[accountID]
	if entry.level == 0 {
		entry.level = 1
		entry.degradedSince = now
	} else if entry.level < scheduler.OpenAIStreamDegradationMaxLevel {
		entry.level++
	}
	entry.consecutiveTimeouts++
	entry.lastTimeoutAt = now
	entry.nextProbeAt = now.Add(openAIStreamDegradationProbeBackoff[entry.level-1])
	entry.probeClaimedUntil = time.Time{}
	entry.lastTouchedAt = now
	s.entries[accountID] = entry
	if len(s.entries) > scheduler.OpenAIStreamDegradationMaxEntries {
		s.trimOldestLocked()
	}
	snapshot := openAIStreamDegradationSnapshot(entry)
	s.mu.Unlock()
	return snapshot
}

func (s *openAIStreamDegradationState) snapshot(accountID int64, now time.Time) (gatewayprotocol.OpenAIStreamDegradationSnapshot, bool, bool) {
	if s == nil || accountID <= 0 {
		return gatewayprotocol.OpenAIStreamDegradationSnapshot{}, false, false
	}
	if now.IsZero() {
		now = time.Now()
	}
	s.mu.RLock()
	entry, ok := s.entries[accountID]
	s.mu.RUnlock()
	if !ok || entry.level <= 0 {
		return gatewayprotocol.OpenAIStreamDegradationSnapshot{}, false, false
	}
	probeDue := !now.Before(entry.nextProbeAt) && !now.Before(entry.probeClaimedUntil)
	return openAIStreamDegradationSnapshot(entry), true, probeDue
}

func (s *openAIStreamDegradationState) claimProbe(accountID int64, now time.Time, lease time.Duration) bool {
	if s == nil || accountID <= 0 {
		return false
	}
	if now.IsZero() {
		now = time.Now()
	}
	if lease <= 0 {
		lease = openAIStreamDegradationProbeBackoff[0] + scheduler.OpenAIStreamProbeLeasePadding
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	entry, ok := s.entries[accountID]
	if !ok || entry.level <= 0 || now.Before(entry.nextProbeAt) || now.Before(entry.probeClaimedUntil) {
		return false
	}
	entry.probeClaimedUntil = now.Add(lease)
	entry.lastTouchedAt = now
	s.entries[accountID] = entry
	return true
}

func (s *openAIStreamDegradationState) releaseProbe(accountID int64) {
	if s == nil || accountID <= 0 {
		return
	}
	s.mu.Lock()
	entry, ok := s.entries[accountID]
	if ok {
		entry.probeClaimedUntil = time.Time{}
		entry.lastTouchedAt = time.Now()
		s.entries[accountID] = entry
	}
	s.mu.Unlock()
}

func (s *openAIStreamDegradationState) clear(accountID int64) {
	if s == nil || accountID <= 0 {
		return
	}
	s.mu.Lock()
	delete(s.entries, accountID)
	s.mu.Unlock()
}

func (s *openAIStreamDegradationState) clearAll() {
	if s == nil {
		return
	}
	s.mu.Lock()
	clear(s.entries)
	s.mu.Unlock()
}

func (s *openAIStreamDegradationState) trimOldestLocked() {
	target := scheduler.OpenAIStreamDegradationMaxEntries - scheduler.OpenAIStreamDegradationTrimBatch
	for len(s.entries) > target {
		var oldestID int64
		var oldest time.Time
		for accountID, entry := range s.entries {
			if oldestID == 0 || entry.lastTouchedAt.Before(oldest) {
				oldestID = accountID
				oldest = entry.lastTouchedAt
			}
		}
		if oldestID == 0 {
			return
		}
		delete(s.entries, oldestID)
	}
}

func openAIStreamDegradationSnapshot(entry openAIStreamDegradationEntry) gatewayprotocol.OpenAIStreamDegradationSnapshot {
	return gatewayprotocol.OpenAIStreamDegradationSnapshot{
		Degraded:            entry.level > 0,
		Level:               entry.level,
		ConsecutiveTimeouts: entry.consecutiveTimeouts,
		DegradedSince:       entry.degradedSince,
		LastTimeoutAt:       entry.lastTimeoutAt,
		NextProbeAt:         entry.nextProbeAt,
	}
}

func (s *OpenAIGatewayService) getOpenAIStreamDegradationState() *openAIStreamDegradationState {
	if s == nil {
		return nil
	}
	s.openaiStreamDegradationOnce.Do(func() {
		if s.openaiStreamDegradation == nil {
			s.openaiStreamDegradation = newOpenAIStreamDegradationState()
		}
	})
	return s.openaiStreamDegradation
}

func (s *OpenAIGatewayService) isOpenAIStreamDegradationEnabled() bool {
	if s == nil || s.settingService == nil || gatewaySettings(s.settingService).IsStreamResponseHeaderTimeoutDegradationEnabled() {
		if s != nil {
			s.openaiStreamDegradationOff.Store(false)
		}
		return true
	}
	if s.openaiStreamDegradationOff.CompareAndSwap(false, true) {
		if state := s.getOpenAIStreamDegradationState(); state != nil {
			state.clearAll()
		}
	}
	return false
}

func (s *OpenAIGatewayService) recordOpenAIStreamResponseHeaderTimeout(accountID int64, now time.Time) gatewayprotocol.OpenAIStreamDegradationSnapshot {
	if !s.isOpenAIStreamDegradationEnabled() {
		return gatewayprotocol.OpenAIStreamDegradationSnapshot{}
	}
	state := s.getOpenAIStreamDegradationState()
	if state == nil {
		return gatewayprotocol.OpenAIStreamDegradationSnapshot{}
	}
	return state.recordTimeout(accountID, now)
}

// SnapshotOpenAIStreamDegradation exposes runtime health to the admin account
// response without widening AccountRuntimeBlocker or persisting transient state.
func (s *OpenAIGatewayService) SnapshotOpenAIStreamDegradation(accountID int64) (gatewayprotocol.OpenAIStreamDegradationSnapshot, bool) {
	if !s.isOpenAIStreamDegradationEnabled() {
		return gatewayprotocol.OpenAIStreamDegradationSnapshot{}, false
	}
	state := s.getOpenAIStreamDegradationState()
	if state == nil {
		return gatewayprotocol.OpenAIStreamDegradationSnapshot{}, false
	}
	snapshot, degraded, _ := state.snapshot(accountID, time.Now())
	return snapshot, degraded
}

func (s *OpenAIGatewayService) OpenAIStreamCandidateTier(accountID int64, now time.Time) (int, bool) {
	if !s.isOpenAIStreamDegradationEnabled() {
		return scheduler.OpenAIStreamCandidateTierHealthy, false
	}
	state := s.getOpenAIStreamDegradationState()
	if state == nil {
		return scheduler.OpenAIStreamCandidateTierHealthy, false
	}
	_, degraded, probeDue := state.snapshot(accountID, now)
	if !degraded {
		return scheduler.OpenAIStreamCandidateTierHealthy, false
	}
	if probeDue {
		return scheduler.OpenAIStreamCandidateTierProbe, true
	}
	return scheduler.OpenAIStreamCandidateTierDegraded, true
}

func (s *OpenAIGatewayService) ClaimOpenAIStreamRecoveryProbe(accountID int64, now time.Time) bool {
	if !s.isOpenAIStreamDegradationEnabled() {
		return false
	}
	state := s.getOpenAIStreamDegradationState()
	if state == nil {
		return false
	}
	seconds := appsettings.DefaultStreamResponseHeaderTimeoutSeconds
	if s.settingService != nil {
		seconds = gatewaySettings(s.settingService).GetStreamResponseHeaderTimeoutSeconds()
	}
	lease := time.Duration(seconds)*time.Second + scheduler.OpenAIStreamProbeLeasePadding
	return state.claimProbe(accountID, now, lease)
}

func (s *OpenAIGatewayService) releaseOpenAIStreamRecoveryProbe(accountID int64) {
	if state := s.getOpenAIStreamDegradationState(); state != nil {
		state.releaseProbe(accountID)
	}
}

func (s *OpenAIGatewayService) clearOpenAIStreamDegradation(accountID int64) {
	if state := s.getOpenAIStreamDegradationState(); state != nil {
		state.clear(accountID)
	}
}

func (s *OpenAIGatewayService) hasHealthyOpenAIStreamAccount(ctx context.Context, accounts []*domain.Account) bool {
	if !accounttransport.IsOpenAIStreamScheduling(ctx) {
		return false
	}
	now := time.Now()
	for _, account := range accounts {
		if account == nil {
			continue
		}
		_, degraded := s.OpenAIStreamCandidateTier(account.ID, now)
		if !degraded {
			return true
		}
	}
	return false
}

func (s *OpenAIGatewayService) sortOpenAIStreamAccounts(ctx context.Context, accounts []*domain.Account) {
	if !accounttransport.IsOpenAIStreamScheduling(ctx) || len(accounts) < 2 {
		return
	}
	now := time.Now()
	sort.SliceStable(accounts, func(i, j int) bool {
		left, _ := s.OpenAIStreamCandidateTier(accounts[i].ID, now)
		right, _ := s.OpenAIStreamCandidateTier(accounts[j].ID, now)
		return left < right
	})
}

func (s *OpenAIGatewayService) tryAcquireOpenAIStreamAwareAccountSlot(ctx context.Context, account *domain.Account, hasHealthy bool) (*scheduler.AcquireResult, error) {
	if account == nil {
		return nil, nil
	}
	result, err := s.TryAcquireAccountSlot(ctx, account.ID, account.Concurrency)
	if err != nil || result == nil || !result.Acquired || !accounttransport.IsOpenAIStreamScheduling(ctx) {
		return result, err
	}
	tier, degraded := s.OpenAIStreamCandidateTier(account.ID, time.Now())
	if degraded && hasHealthy {
		if tier != scheduler.OpenAIStreamCandidateTierProbe || !s.ClaimOpenAIStreamRecoveryProbe(account.ID, time.Now()) {
			if result.ReleaseFunc != nil {
				result.ReleaseFunc()
			}
			return nil, nil
		}
	}
	return result, nil
}

func (s *OpenAIGatewayService) shouldSkipOpenAIStreamWait(ctx context.Context, accountID int64, hasHealthy bool) bool {
	if !hasHealthy || !accounttransport.IsOpenAIStreamScheduling(ctx) {
		return false
	}
	_, degraded := s.OpenAIStreamCandidateTier(accountID, time.Now())
	return degraded
}
