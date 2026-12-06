//go:build unit

package routing

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestChannel_IsResponseModelExposed(t *testing.T) {
	var nilCh *domain.Channel
	require.False(t, nilCh.IsResponseModelExposed())
	require.False(t, (&domain.Channel{}).IsResponseModelExposed())
	require.False(t, (&domain.Channel{FeaturesConfig: map[string]any{"expose_response_model": false}}).IsResponseModelExposed())
	require.True(t, (&domain.Channel{FeaturesConfig: map[string]any{"expose_response_model": true}}).IsResponseModelExposed())

	svc := &ChannelService{}
	cache := NewEmptyChannelCache()
	cache.loadedAt = time.Now()
	cache.byID[1] = &domain.Channel{ID: 1, Status: domain.StatusActive, FeaturesConfig: map[string]any{"expose_response_model": true}}
	cache.byID[2] = &domain.Channel{ID: 2, Status: "inactive", FeaturesConfig: map[string]any{"expose_response_model": true}}
	cache.byID[3] = &domain.Channel{ID: 3, Status: domain.StatusActive, FeaturesConfig: map[string]any{"expose_response_model": false}}
	svc.cache.Store(cache)

	exposed := svc.ResponseModelExposedChannels(context.Background(), []int64{1, 2, 3, 999})
	require.Equal(t, map[int64]bool{1: true}, exposed)

	// Sanity check gin unused import guard in case future refactors move helpers
	_ = httptest.NewRecorder
	_ = http.StatusOK
	_ = gin.TestMode
}
