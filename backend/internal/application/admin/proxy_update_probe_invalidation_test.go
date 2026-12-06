//go:build unit

package admin

import (
	"context"
	"testing"

	appproxy "github.com/DR-lin-eng/sub2api-no2api/internal/application/proxy"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

type updatingProxyRepoStub struct {
	*testutil.ProxyRepoStub
	proxy       *domain.Proxy
	updateCalls int
}

func (s *updatingProxyRepoStub) GetByID(context.Context, int64) (*domain.Proxy, error) {
	copy := *s.proxy
	return &copy, nil
}

func (s *updatingProxyRepoStub) Update(_ context.Context, proxy *domain.Proxy) error {
	s.updateCalls++
	copy := *proxy
	s.proxy = &copy
	return nil
}

func TestBothProxyUpdateServicesUseRepositoryUpdateBoundary(t *testing.T) {
	t.Run("ProxyService", func(t *testing.T) {
		repo := &updatingProxyRepoStub{
			ProxyRepoStub: &testutil.ProxyRepoStub{},
			proxy:         &domain.Proxy{ID: 9, Protocol: "http", Host: "old.example", Port: 8080, Status: domain.StatusActive},
		}
		svc := appproxy.NewProxyService(repo)
		host := "new.example"

		_, err := svc.Update(context.Background(), 9, domain.UpdateProxyRequest{Host: &host})

		require.NoError(t, err)
		require.Equal(t, 1, repo.updateCalls)
		require.Equal(t, host, repo.proxy.Host)
	})

	t.Run("adminService", func(t *testing.T) {
		repo := &updatingProxyRepoStub{
			ProxyRepoStub: &testutil.ProxyRepoStub{},
			proxy: &domain.Proxy{
				ID:             9,
				Protocol:       "http",
				Host:           "old.example",
				Port:           8080,
				Status:         domain.StatusActive,
				FallbackMode:   domain.FallbackModeNone,
				ExpiryWarnDays: 7,
			},
		}
		svc := &adminServiceImpl{proxyRepo: repo}

		warnDays := 7
		_, err := svc.UpdateProxy(context.Background(), 9, &UpdateProxyInput{
			Host:           "new.example",
			FallbackMode:   domain.FallbackModeNone,
			ExpiryWarnDays: &warnDays,
		})

		require.NoError(t, err)
		require.Equal(t, 1, repo.updateCalls)
		require.Equal(t, "new.example", repo.proxy.Host)
	})

	t.Run("adminService clears explicit empty credentials", func(t *testing.T) {
		repo := &updatingProxyRepoStub{
			ProxyRepoStub: &testutil.ProxyRepoStub{},
			proxy: &domain.Proxy{ID: 9, Protocol: "http", Host: "old.example", Port: 8080,
				Username: "old-user", Password: "old-pass", Status: domain.StatusActive, FallbackMode: domain.FallbackModeNone},
		}
		svc := &adminServiceImpl{proxyRepo: repo}
		empty := ""
		_, err := svc.UpdateProxy(context.Background(), 9, &UpdateProxyInput{Username: &empty, Password: &empty})
		require.NoError(t, err)
		require.Empty(t, repo.proxy.Username)
		require.Empty(t, repo.proxy.Password)
	})
}
