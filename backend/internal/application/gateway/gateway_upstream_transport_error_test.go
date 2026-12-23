package gateway

import (
	"context"
	"errors"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type gatewayTransportRepo struct {
	ports.AccountRepository
	until time.Time
}

func (r *gatewayTransportRepo) SetTempUnschedulable(_ context.Context, _ int64, until time.Time, _ string) error {
	r.until = until
	return nil
}

func TestAnthropicTransportFailoverUsesSharedCooldowns(t *testing.T) {
	for _, platform := range []string{domain.PlatformAnthropic, domain.PlatformGemini} {
		for _, tc := range []struct {
			message  string
			cooldown time.Duration
		}{
			{"dial tcp: connection refused", 30 * time.Second},
			{"proxy authentication required", 10 * time.Minute},
			{"unexpected EOF", 0},
		} {
			t.Run(platform+tc.message, func(t *testing.T) {
				repo := &gatewayTransportRepo{}
				svc := &GatewayService{accountRepo: repo}
				c, _ := gin.CreateTestContext(httptest.NewRecorder())
				start := time.Now()
				err := svc.handleUpstreamTransportError(context.Background(), c, &domain.Account{ID: 1, Platform: platform}, errors.New(tc.message), domain.OpsUpstreamErrorEvent{})
				var failover *domain.UpstreamFailoverError
				require.ErrorAs(t, err, &failover)
				require.False(t, c.Writer.Written())
				require.False(t, failover.RetryableOnSameAccount)
				if tc.cooldown == 0 {
					require.True(t, repo.until.IsZero())
				} else {
					require.WithinDuration(t, start.Add(tc.cooldown), repo.until, time.Second)
				}
			})
		}
	}
}

func TestAnthropicTransportCallerCancellationDoesNotCoolOrFailover(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	repo := &gatewayTransportRepo{}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	err := (&GatewayService{accountRepo: repo}).handleUpstreamTransportError(ctx, c, &domain.Account{ID: 1}, context.Canceled, domain.OpsUpstreamErrorEvent{})
	require.ErrorIs(t, err, context.Canceled)
	require.True(t, repo.until.IsZero())
	require.False(t, c.Writer.Written())
}
