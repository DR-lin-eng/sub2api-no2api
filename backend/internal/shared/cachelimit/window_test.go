package cachelimit

import (
	"fmt"
	"sync"
	"testing"
	"time"

	gocache "github.com/patrickmn/go-cache"
	"github.com/stretchr/testify/require"
)

func TestBoundedTTLAdmission(t *testing.T) {
	c := gocache.New(time.Minute, 0)
	w := new(Window)
	var workers sync.WaitGroup
	for id := range 16 {
		workers.Go(func() {
			for n := range 512 {
				w.Set(c, 256, fmt.Sprintf("%d:%d", id, n), n, time.Minute)
			}
		})
	}
	workers.Wait()
	require.Equal(t, 256, c.ItemCount())
	w.Set(c, 256, "new", 1, time.Millisecond)
	require.Equal(t, 256, c.ItemCount())
	require.Eventually(t, func() bool { _, ok := c.Get("new"); return !ok }, time.Second, time.Millisecond)
	w.Set(c, 256, "new", 2, time.Minute)
	value, ok := c.Get("new")
	require.True(t, ok)
	require.Equal(t, 2, value)
}

func BenchmarkCacheAdmissionAtCapacity(b *testing.B) {
	for _, limit := range []int{4096, 8192} {
		b.Run(fmt.Sprintf("entries=%d", limit), func(b *testing.B) {
			c := gocache.New(time.Minute, 0)
			var w Window
			for n := range limit {
				w.Set(c, limit, fmt.Sprint(n), n, time.Minute)
			}
			b.ResetTimer()
			for n := range b.N {
				w.Set(c, limit, fmt.Sprint(n+limit), n, time.Minute)
			}
			b.StopTimer()
			b.ReportMetric(float64(c.ItemCount()), "entries")
		})
	}
}
