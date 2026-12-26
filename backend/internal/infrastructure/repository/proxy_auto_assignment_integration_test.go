//go:build integration

package repository

import (
	"context"
	"errors"
	"testing"
	"time"

	dbent "github.com/DR-lin-eng/sub2api-no2api/ent"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/service"
	"github.com/stretchr/testify/require"
)

type proxyAutoAssignmentIntegrationFixture struct {
	ctx  context.Context
	tx   *dbent.Tx
	repo *proxyRepository
}

func newProxyAutoAssignmentIntegrationFixture(t *testing.T) *proxyAutoAssignmentIntegrationFixture {
	t.Helper()
	tx := testEntTx(t)
	return &proxyAutoAssignmentIntegrationFixture{
		ctx:  context.Background(),
		tx:   tx,
		repo: newProxyRepositoryWithSQL(tx.Client(), tx),
	}
}

func (f *proxyAutoAssignmentIntegrationFixture) createProxy(t *testing.T, name string) int64 {
	t.Helper()
	p := &service.Proxy{
		Name:           name,
		Protocol:       "http",
		Host:           "127.0.0.1",
		Port:           8000,
		Status:         service.StatusActive,
		FallbackMode:   service.FallbackModeNone,
		ExpiryWarnDays: 7,
	}
	require.NoError(t, f.repo.Create(f.ctx, p))
	return p.ID
}

func (f *proxyAutoAssignmentIntegrationFixture) createParentAccount(t *testing.T, name string, proxyID *int64) int64 {
	t.Helper()
	var id int64
	err := scanSingleRow(f.ctx, f.tx, `
		INSERT INTO accounts (name, platform, type, credentials, extra, status, proxy_id, created_at, updated_at)
		VALUES ($1, 'openai', 'oauth', '{}', '{}', 'active', $2, NOW(), NOW())
		RETURNING id
	`, []any{name, proxyID}, &id)
	require.NoError(t, err)
	return id
}

func (f *proxyAutoAssignmentIntegrationFixture) createShadow(t *testing.T, parentID int64, proxyID *int64) int64 {
	t.Helper()
	var id int64
	err := scanSingleRow(f.ctx, f.tx, `
		INSERT INTO accounts (
			name, platform, type, credentials, extra, status, proxy_id,
			parent_account_id, quota_dimension, created_at, updated_at
		)
		VALUES ($1, 'openai', 'oauth', '{}', '{}', 'active', $2, $3, 'spark', NOW(), NOW())
		RETURNING id
	`, []any{"shadow", proxyID, parentID}, &id)
	require.NoError(t, err)
	return id
}

func (f *proxyAutoAssignmentIntegrationFixture) disableExistingProxies(t *testing.T) {
	t.Helper()
	_, err := f.tx.ExecContext(f.ctx, `UPDATE proxies SET status = $1 WHERE deleted_at IS NULL`, service.ProxyStatusInactive)
	require.NoError(t, err)
}

func (f *proxyAutoAssignmentIntegrationFixture) countAccounts(t *testing.T) int64 {
	t.Helper()
	var count int64
	require.NoError(t, scanSingleRow(f.ctx, f.tx, `SELECT COUNT(*) FROM accounts WHERE deleted_at IS NULL`, nil, &count))
	return count
}

func (f *proxyAutoAssignmentIntegrationFixture) countParents(t *testing.T) int64 {
	t.Helper()
	var count int64
	require.NoError(t, scanSingleRow(f.ctx, f.tx, `
		SELECT COUNT(*) FROM accounts
		WHERE deleted_at IS NULL AND parent_account_id IS NULL
	`, nil, &count))
	return count
}

func TestProxyAutoAssignmentRebalancesParentsAndKeepsShadowsTogether(t *testing.T) {
	f := newProxyAutoAssignmentIntegrationFixture(t)
	f.disableExistingProxies(t)
	previousAccountCount := f.countAccounts(t)
	previousParentCount := f.countParents(t)
	proxyIDs := []int64{
		f.createProxy(t, "pool-a"),
		f.createProxy(t, "pool-b"),
		f.createProxy(t, "pool-c"),
	}
	parents := make([]int64, 0, 8)
	for i := 0; i < 8; i++ {
		parents = append(parents, f.createParentAccount(t, "parent-"+time.Now().Add(time.Duration(i)*time.Nanosecond).Format("150405.000000000"), nil))
	}
	// Parent slots continue after any fixture data already present in the
	// shared integration database. Pick a proxy different from parent[0]'s
	// expected slot so the shadow relationship necessarily needs rebalancing.
	wrongProxyID := proxyIDs[(int(previousParentCount)+1)%len(proxyIDs)]
	shadowID := f.createShadow(t, parents[0], &wrongProxyID)

	changed, err := f.repo.RebalanceActiveProxyAccounts(f.ctx, time.Now())
	require.NoError(t, err)
	require.EqualValues(t, previousAccountCount+9, changed)

	counts := make([]int64, 0, len(proxyIDs))
	for _, proxyID := range proxyIDs {
		var count int64
		require.NoError(t, scanSingleRow(f.ctx, f.tx, `
			SELECT COUNT(*) FROM accounts
			WHERE proxy_id = $1 AND parent_account_id IS NULL AND deleted_at IS NULL
		`, []any{proxyID}, &count))
		counts = append(counts, count)
	}
	totalParents := previousParentCount + int64(len(parents))
	require.Equal(t, totalParents, counts[0]+counts[1]+counts[2])
	require.LessOrEqual(t, max(counts[0], counts[1], counts[2])-min(counts[0], counts[1], counts[2]), int64(1))

	var parentProxyID, shadowProxyID int64
	require.NoError(t, scanSingleRow(f.ctx, f.tx, `SELECT proxy_id FROM accounts WHERE id = $1`, []any{parents[0]}, &parentProxyID))
	require.NoError(t, scanSingleRow(f.ctx, f.tx, `SELECT proxy_id FROM accounts WHERE id = $1`, []any{shadowID}, &shadowProxyID))
	require.Equal(t, parentProxyID, shadowProxyID)

	for i := range 4 {
		wantProxyID := proxyIDs[(int(totalParents)+i)%len(proxyIDs)]
		selected, err := f.repo.SelectLeastLoadedActiveProxy(f.ctx, time.Now())
		require.NoError(t, err)
		require.Equal(t, wantProxyID, *selected)
	}
}

func TestProxyHealthThresholdDeactivatesAndMigrates(t *testing.T) {
	f := newProxyAutoAssignmentIntegrationFixture(t)
	f.disableExistingProxies(t)
	previousAccountCount := f.countAccounts(t)
	failedProxyID := f.createProxy(t, "failed")
	healthyProxyID := f.createProxy(t, "healthy")
	fixtureParents := make([]int64, 0, 4)
	for i := 0; i < 4; i++ {
		proxyID := failedProxyID
		if i == 3 {
			proxyID = healthyProxyID
		}
		fixtureParents = append(fixtureParents, f.createParentAccount(t, "health-parent-"+time.Now().Add(time.Duration(i)*time.Nanosecond).Format("150405.000000000"), &proxyID))
	}

	deactivated, err := f.repo.RecordProxyHealthCheck(f.ctx, failedProxyID, time.Now(), false, "probe_failed", 2)
	require.NoError(t, err)
	require.False(t, deactivated)
	first, err := f.repo.GetByID(f.ctx, failedProxyID)
	require.NoError(t, err)
	require.Equal(t, service.ProxyHealthDegraded, first.HealthStatus)
	require.Equal(t, 1, first.HealthConsecutiveFailures)
	require.Equal(t, service.StatusActive, first.Status)

	deactivated, err = f.repo.RecordProxyHealthCheck(f.ctx, failedProxyID, time.Now(), false, "probe_failed", 2)
	require.NoError(t, err)
	require.True(t, deactivated)
	second, err := f.repo.GetByID(f.ctx, failedProxyID)
	require.NoError(t, err)
	require.Equal(t, service.ProxyHealthUnhealthy, second.HealthStatus)
	require.Equal(t, service.ProxyStatusInactive, second.Status)

	changed, err := f.repo.RebalanceActiveProxyAccounts(f.ctx, time.Now())
	require.NoError(t, err)
	require.EqualValues(t, previousAccountCount+3, changed)
	var failedAssignments, healthyAssignments int64
	require.NoError(t, scanSingleRow(f.ctx, f.tx, `SELECT COUNT(*) FROM accounts WHERE proxy_id = $1 AND deleted_at IS NULL`, []any{failedProxyID}, &failedAssignments))
	require.NoError(t, scanSingleRow(f.ctx, f.tx, `SELECT COUNT(*) FROM accounts WHERE proxy_id = $1 AND deleted_at IS NULL`, []any{healthyProxyID}, &healthyAssignments))
	require.Zero(t, failedAssignments)
	require.EqualValues(t, previousAccountCount+4, healthyAssignments)
	for _, parentID := range fixtureParents {
		var assignedProxyID int64
		require.NoError(t, scanSingleRow(f.ctx, f.tx, `SELECT proxy_id FROM accounts WHERE id = $1`, []any{parentID}, &assignedProxyID))
		require.Equal(t, healthyProxyID, assignedProxyID)
	}
}

func TestProxyHealthSuccessResetsFailureState(t *testing.T) {
	f := newProxyAutoAssignmentIntegrationFixture(t)
	proxyID := f.createProxy(t, "recovering")
	deactivated, err := f.repo.RecordProxyHealthCheck(f.ctx, proxyID, time.Now(), false, "probe_failed", 3)
	require.NoError(t, err)
	require.False(t, deactivated)

	deactivated, err = f.repo.RecordProxyHealthCheck(f.ctx, proxyID, time.Now(), true, "", 3)
	require.NoError(t, err)
	require.False(t, deactivated)
	proxy, err := f.repo.GetByID(f.ctx, proxyID)
	require.NoError(t, err)
	require.Equal(t, service.ProxyHealthHealthy, proxy.HealthStatus)
	require.Zero(t, proxy.HealthConsecutiveFailures)
	require.Empty(t, proxy.LastHealthError)
	require.NotNil(t, proxy.LastHealthCheckAt)
}

func TestProxyAutoAssignmentRejectsEmptyPool(t *testing.T) {
	f := newProxyAutoAssignmentIntegrationFixture(t)
	_, err := f.repo.SelectLeastLoadedActiveProxy(f.ctx, time.Now())
	require.True(t, errors.Is(err, service.ErrProxyAutoAssignmentNoActiveProxy))
	_, err = f.repo.RebalanceActiveProxyAccounts(f.ctx, time.Now())
	require.True(t, errors.Is(err, service.ErrProxyAutoAssignmentNoActiveProxy))
}
