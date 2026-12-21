//go:build unit

package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/subscription"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	middleware "github.com/DR-lin-eng/sub2api-no2api/internal/transport/http/server/middleware"
	"github.com/gin-gonic/gin"
)

type progressBenchmarkRepo struct {
	ports.UserSubscriptionRepository
	rows    []domain.UserSubscription
	lookups int
}

func (r *progressBenchmarkRepo) ListActiveByUserID(context.Context, int64) ([]domain.UserSubscription, error) {
	return append([]domain.UserSubscription(nil), r.rows...), nil
}

func (r *progressBenchmarkRepo) GetByID(_ context.Context, id int64) (*domain.UserSubscription, error) {
	r.lookups++
	return &r.rows[id-1], nil
}

func BenchmarkSubscriptionProgressList(b *testing.B) {
	repo := &progressBenchmarkRepo{}
	start := time.Now()
	limit := 100.0
	group := &domain.Group{ID: 8, Name: "example", WeeklyLimitUSD: &limit}
	for i := 1; i <= 64; i++ {
		repo.rows = append(repo.rows, domain.UserSubscription{ID: int64(i), UserID: 7, GroupID: 8, Group: group, Status: domain.SubscriptionStatusActive, StartsAt: start, ExpiresAt: start.Add(30 * 24 * time.Hour), WeeklyWindowStart: &start, WeeklyUsageUSD: 10})
	}
	svc := subscription.NewSubscriptionService(nil, repo, nil, nil, nil)
	b.Cleanup(svc.Stop)
	handler := NewSubscriptionHandler(svc)
	gin.SetMode(gin.TestMode)
	b.ReportAllocs()
	for b.Loop() {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/subscriptions/progress", nil)
		c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 7})
		handler.GetProgress(c)
		if w.Code != 200 || w.Body.Len() < 1000 {
			b.Fatal(w.Code)
		}
	}
	b.ReportMetric(float64(repo.lookups)/float64(b.N), "reads/op")
}
