package repository

import (
	"fmt"
	"runtime/metrics"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/service"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/tlsfingerprint"
)

// Includes normalization, lookup, in-flight accounting and release. Only
// transport construction is measured, with no external network calls.
func BenchmarkHTTPUpstreamAcquire(b *testing.B) {
	for _, capacity := range []int{100, 1000, 5000} {
		for _, kind := range []string{"hit", "rotate", "parallel99", "parallelHit", "parallelRotate", "tlsHit", "tlsRotate"} {
			if capacity < 5000 && kind != "hit" && kind != "rotate" {
				continue
			}
			b.Run(fmt.Sprintf("%d/%s", capacity, kind), func(b *testing.B) {
				svc, ok := NewHTTPUpstream(&config.Config{Gateway: config.GatewayConfig{
					MaxUpstreamClients: capacity, ClientIdleTTLSeconds: 900, ConnectionPoolIsolation: config.ConnectionPoolIsolationAccountProxy,
				}}, nil).(*httpUpstreamService)
				if !ok {
					b.Fatal("expected *httpUpstreamService")
				}
				tls := strings.HasPrefix(kind, "tls")
				profile := &tlsfingerprint.Profile{Name: "test"}
				acquire := func(id int64) {
					var entry *upstreamClientEntry
					var err error
					if tls {
						entry, err = svc.getClientEntryWithTLS("", id, 1, profile, service.HTTPUpstreamProfileDefault, true, true)
					} else {
						entry, err = svc.acquireClient("", id, 1)
					}
					if err != nil {
						b.Error(err)
						return
					}
					svc.releaseClient(entry)
				}
				for id := 1; id <= capacity; id++ {
					acquire(int64(id))
				}
				b.ReportAllocs()
				b.ResetTimer()
				if !strings.HasPrefix(kind, "parallel") {
					id := int64(capacity)
					for range b.N {
						if kind == "rotate" || kind == "tlsRotate" {
							id++
						}
						acquire(id)
					}
					return
				}
				var sequence atomic.Int64
				var mu sync.Mutex
				var samples []int64
				before := poolMutexWait()
				b.RunParallel(func(pb *testing.PB) {
					var elapsed []int64
					for pb.Next() {
						seq := sequence.Add(1)
						id := int64(capacity)
						if kind == "parallelRotate" || (kind == "parallel99" && seq%100 == 0) {
							id += seq
						}
						if seq%17 == 0 {
							started := time.Now()
							acquire(id)
							elapsed = append(elapsed, time.Since(started).Nanoseconds())
						} else {
							acquire(id)
						}
					}
					mu.Lock()
					samples = append(samples, elapsed...)
					mu.Unlock()
				})
				b.StopTimer()
				b.ReportMetric((poolMutexWait()-before)*1e9/float64(b.N), "mutex-ns/op")
				if len(samples) > 0 {
					slices.Sort(samples)
					b.ReportMetric(float64(samples[(len(samples)-1)*99/100]), "p99-ns")
				}
			})
		}
	}
}

func poolMutexWait() float64 {
	samples := []metrics.Sample{{Name: "/sync/mutex/wait/total:seconds"}}
	metrics.Read(samples)
	return samples[0].Value.Float64()
}

// Keep every transport leased. Misses must fail without scanning or disturbing
// the active streams. This also runs unchanged against the pre-index baseline.
func BenchmarkHTTPUpstreamAllBusy(b *testing.B) {
	for _, capacity := range []int{100, 1000, 5000} {
		b.Run(fmt.Sprint(capacity), func(b *testing.B) {
			svc, ok := NewHTTPUpstream(&config.Config{Gateway: config.GatewayConfig{
				MaxUpstreamClients: capacity, ConnectionPoolIsolation: config.ConnectionPoolIsolationAccountProxy,
			}}, nil).(*httpUpstreamService)
			if !ok {
				b.Fatal("expected *httpUpstreamService")
			}
			for id := 1; id <= capacity; id++ {
				if _, err := svc.acquireClient("", int64(id), 1); err != nil {
					b.Fatal(err)
				}
			}
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				if _, err := svc.acquireClient("", int64(capacity+1), 1); err != errUpstreamClientLimitReached {
					b.Fatalf("unexpected saturated-pool result: %v", err)
				}
			}
		})
	}
}
