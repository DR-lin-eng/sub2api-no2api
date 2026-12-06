//go:build unit

package gateway

import (
	"context"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/stretchr/testify/require"
)

type sessionLeaseCacheFake struct {
	ports.SessionLimitCache
	mu       sync.Mutex
	members  map[string]bool
	leases   map[string]string
	released []string
	plain    int
}

func newSessionLeaseCacheFake() *sessionLeaseCacheFake {
	return &sessionLeaseCacheFake{members: map[string]bool{}, leases: map[string]string{}}
}

func (f *sessionLeaseCacheFake) RegisterSession(_ context.Context, accountID int64, session string, _ int, _ time.Duration) (bool, error) {
	session = sessionLeaseFakeKey(accountID, session)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.plain++
	f.members[session] = true
	delete(f.leases, session)
	return true, nil
}

func (f *sessionLeaseCacheFake) RegisterSessionLease(_ context.Context, accountID int64, session string, _ int, _ time.Duration, token string) (bool, bool, error) {
	session = sessionLeaseFakeKey(accountID, session)
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.members[session] {
		delete(f.leases, session)
		return true, false, nil
	}
	f.members[session] = true
	f.leases[session] = token
	return true, true, nil
}

func (f *sessionLeaseCacheFake) ReleaseSessionLease(_ context.Context, accountID int64, session, token string) (bool, error) {
	session = sessionLeaseFakeKey(accountID, session)
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.leases[session] != token {
		return false, nil
	}
	delete(f.leases, session)
	delete(f.members, session)
	f.released = append(f.released, session)
	return true, nil
}

func sessionLeaseFakeKey(accountID int64, session string) string {
	return strconv.FormatInt(accountID, 10) + ":" + session
}

func sessionLeaseTestAccount(id int64) *domain.Account {
	return &domain.Account{ID: id, Platform: domain.PlatformAnthropic, Type: domain.AccountTypeOAuth, Extra: map[string]any{"max_sessions": 2}}
}

func TestSessionSlotLeaseDisabledByDefaultUsesPlainRegistration(t *testing.T) {
	cache := newSessionLeaseCacheFake()
	svc := &GatewayService{sessionLimitCache: cache, cfg: &config.Config{}}
	leases := NewSessionSlotLeases()
	ctx := WithSessionSlotLeases(context.Background(), leases)

	require.False(t, svc.SessionLimitReleaseOnFailureEnabled())
	require.True(t, svc.checkAndRegisterSession(ctx, sessionLeaseTestAccount(1), "s1"))
	require.Equal(t, 1, cache.plain)
	svc.ReleaseAllSessionSlotLeases(leases)
	require.Empty(t, cache.released)
	require.True(t, cache.members["1:s1"])
}

func TestSessionSlotLeaseReleasesOnlyCreatedRegistrations(t *testing.T) {
	cache := newSessionLeaseCacheFake()
	cfg := &config.Config{}
	cfg.Gateway.SessionLimitReleaseOnFailure = true
	svc := &GatewayService{sessionLimitCache: cache, cfg: cfg}

	first := NewSessionSlotLeases()
	require.True(t, svc.checkAndRegisterSession(WithSessionSlotLeases(context.Background(), first), sessionLeaseTestAccount(1), "s1"))
	second := NewSessionSlotLeases()
	require.True(t, svc.checkAndRegisterSession(WithSessionSlotLeases(context.Background(), second), sessionLeaseTestAccount(1), "s1"))

	svc.ReleaseAllSessionSlotLeases(second)
	svc.ReleaseAllSessionSlotLeases(first)
	require.Empty(t, cache.released, "concurrent registration revoked the creator lease")
	require.True(t, cache.members["1:s1"])

	failing := NewSessionSlotLeases()
	ctx := WithSessionSlotLeases(context.Background(), failing)
	require.True(t, svc.checkAndRegisterSession(ctx, sessionLeaseTestAccount(2), "s2"))
	require.True(t, svc.checkAndRegisterSession(ctx, sessionLeaseTestAccount(3), "s2"))
	svc.ReleaseSessionSlotLease(failing, 2)
	require.Equal(t, []string{"2:s2"}, cache.released)
	svc.ReleaseAllSessionSlotLeases(failing)
	require.Len(t, cache.released, 2)

	served := NewSessionSlotLeases()
	require.True(t, svc.checkAndRegisterSession(WithSessionSlotLeases(context.Background(), served), sessionLeaseTestAccount(4), "s4"))
	served.Forget()
	svc.ReleaseAllSessionSlotLeases(served)
	require.Len(t, cache.released, 2)
	require.True(t, cache.members["4:s4"])
}

func TestSessionSlotLeaseNilSafe(t *testing.T) {
	var leases *SessionSlotLeases
	leases.Forget()
	svc := &GatewayService{}
	svc.ReleaseSessionSlotLease(nil, 1)
	svc.ReleaseAllSessionSlotLeases(nil)
	require.False(t, svc.SessionLimitReleaseOnFailureEnabled())
}
