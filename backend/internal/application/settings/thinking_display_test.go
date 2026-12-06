package settings

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	domain "github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

type thinkingDisplaySettingRepo struct {
	value    atomic.Value // string
	getCalls atomic.Int64
	failRead atomic.Bool
}

func newThinkingDisplaySettingRepo(value string) *thinkingDisplaySettingRepo {
	repo := &thinkingDisplaySettingRepo{}
	repo.value.Store(value)
	return repo
}

func (r *thinkingDisplaySettingRepo) Get(context.Context, string) (*domain.Setting, error) {
	panic("unexpected Get call")
}

func (r *thinkingDisplaySettingRepo) GetValue(context.Context, string) (string, error) {
	r.getCalls.Add(1)
	if r.failRead.Load() {
		return "", errors.New("forced thinking display setting read failure")
	}
	value, ok := r.value.Load().(string)
	if !ok {
		return "", errors.New("thinking display test setting is not a string")
	}
	return value, nil
}

func (r *thinkingDisplaySettingRepo) Set(_ context.Context, _ string, value string) error {
	r.value.Store(value)
	return nil
}

func (r *thinkingDisplaySettingRepo) GetMultiple(context.Context, []string) (map[string]string, error) {
	panic("unexpected GetMultiple call")
}

func (r *thinkingDisplaySettingRepo) SetMultiple(context.Context, map[string]string) error {
	panic("unexpected SetMultiple call")
}

func (r *thinkingDisplaySettingRepo) GetAll(context.Context) (map[string]string, error) {
	panic("unexpected GetAll call")
}

func (r *thinkingDisplaySettingRepo) Delete(context.Context, string) error {
	panic("unexpected Delete call")
}

func TestGetThinkingDisplayModeCachesAndPublishes(t *testing.T) {
	repo := newThinkingDisplaySettingRepo(`{"enabled":true,"thinking_display_mode":"force"}`)
	svc := NewSettingService(repo, nil)
	ctx := context.Background()

	if got := svc.GetThinkingDisplayMode(ctx); got != ThinkingDisplayModeForce {
		t.Fatalf("initial mode = %q, want %q", got, ThinkingDisplayModeForce)
	}
	for i := 0; i < 100; i++ {
		if got := svc.GetThinkingDisplayMode(ctx); got != ThinkingDisplayModeForce {
			t.Fatalf("cached mode = %q, want %q", got, ThinkingDisplayModeForce)
		}
	}
	if calls := repo.getCalls.Load(); calls != 1 {
		t.Fatalf("cached reads queried repository %d times, want 1", calls)
	}

	if err := svc.SetRectifierSettings(ctx, &RectifierSettings{
		Enabled:             true,
		ThinkingDisplayMode: ThinkingDisplayModeOff,
	}); err != nil {
		t.Fatalf("SetRectifierSettings() error = %v", err)
	}
	if got := svc.GetThinkingDisplayMode(ctx); got != ThinkingDisplayModeOff {
		t.Fatalf("published mode = %q, want %q", got, ThinkingDisplayModeOff)
	}
	if calls := repo.getCalls.Load(); calls != 1 {
		t.Fatalf("published cache unexpectedly queried repository %d times", calls)
	}

	repo.value.Store(`{"enabled":true,"thinking_display_mode":"display_only"}`)
	svc.thinkingDisplayModeLoaded.Store(time.Now().Add(-2 * ThinkingDisplayModeRefreshInterval).UnixNano())
	if got := svc.GetThinkingDisplayMode(ctx); got != ThinkingDisplayModeDisplayOnly {
		t.Fatalf("refreshed mode = %q, want %q", got, ThinkingDisplayModeDisplayOnly)
	}
	if calls := repo.getCalls.Load(); calls != 2 {
		t.Fatalf("refresh queried repository %d times, want 2", calls)
	}

	repo.value.Store(`{"enabled":true,"thinking_display_mode":"force"}`)
	svc.thinkingDisplayModeLoaded.Store(time.Now().Add(-2 * ThinkingDisplayModeRefreshInterval).UnixNano())
	if got := svc.GetThinkingDisplayMode(ctx); got != ThinkingDisplayModeForce {
		t.Fatalf("mode before read failure = %q, want %q", got, ThinkingDisplayModeForce)
	}
	repo.failRead.Store(true)
	svc.thinkingDisplayModeLoaded.Store(time.Now().Add(-2 * ThinkingDisplayModeRefreshInterval).UnixNano())
	if got := svc.GetThinkingDisplayMode(ctx); got != ThinkingDisplayModeDisplayOnly {
		t.Fatalf("mode after read failure = %q, want safe fallback %q", got, ThinkingDisplayModeDisplayOnly)
	}
}

func BenchmarkGetThinkingDisplayModeCached(b *testing.B) {
	repo := newThinkingDisplaySettingRepo(`{"enabled":true,"thinking_display_mode":"display_only"}`)
	svc := NewSettingService(repo, nil)
	ctx := context.Background()
	if got := svc.GetThinkingDisplayMode(ctx); got != ThinkingDisplayModeDisplayOnly {
		b.Fatalf("initial mode = %q", got)
	}
	repo.getCalls.Store(0)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = svc.GetThinkingDisplayMode(ctx)
	}
	b.StopTimer()
	if calls := repo.getCalls.Load(); calls != 0 {
		b.Fatalf("cached benchmark queried repository %d times", calls)
	}
}
