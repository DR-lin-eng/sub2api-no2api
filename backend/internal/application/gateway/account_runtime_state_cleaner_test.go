package gateway

import (
	"testing"
	"time"

	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
)

func TestDeleteAccountRuntimeStatePurgesAllOwnedState(t *testing.T) {
	const accountID int64 = 77
	stats := appscheduler.NewOpenAIAccountRuntimeStats()
	stats.LoadOrCreate(accountID)
	s := &OpenAIGatewayService{openaiAccountStats: stats, codexSnapshotThrottle: NewAccountWriteThrottle(time.Minute)}
	s.openaiWSFallbackUntil.Store(accountID, time.Now().Add(time.Minute))
	s.openaiAccountRuntimeBlockUntil.Store(accountID, time.Now().Add(time.Minute))
	s.openaiCompatSessionResponses.Store("77\x001\x00session", OpenAICompatSessionResponseBinding{ExpiresAt: time.Now().Add(time.Minute)})
	s.openaiCompatAnthropicDigestSessions.Store("77|1|digest", OpenAICompatAnthropicDigestBinding{ExpiresAt: time.Now().Add(time.Minute)})
	now := time.Now()
	s.codexSnapshotThrottle.Allow(accountID, now)
	s.DeleteAccountRuntimeState(accountID)
	if stats.Size() != 0 {
		t.Fatal("scheduler stats retained deleted account")
	}
	if _, ok := s.openaiWSFallbackUntil.Load(accountID); ok {
		t.Fatal("WS fallback retained deleted account")
	}
	if _, ok := s.openaiAccountRuntimeBlockUntil.Load(accountID); ok {
		t.Fatal("runtime block retained deleted account")
	}
	if s.openaiCompatSessionResponses.Len() != 0 || s.openaiCompatAnthropicDigestSessions.Len() != 0 {
		t.Fatal("compatibility sessions retained deleted account")
	}
	if !s.codexSnapshotThrottle.Allow(accountID, now) {
		t.Fatal("snapshot throttle retained deleted account")
	}
}
