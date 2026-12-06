package scheduler

import (
	"fmt"
	"sort"
	"testing"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
)

func buildOpenAISchedulerBenchmarkCandidates(size int) []gatewayprotocol.OpenAIAccountCandidateScore {
	if size <= 0 {
		return nil
	}
	candidates := make([]gatewayprotocol.OpenAIAccountCandidateScore, 0, size)
	for i := 0; i < size; i++ {
		accountID := int64(10_000 + i)
		candidates = append(candidates, gatewayprotocol.OpenAIAccountCandidateScore{
			Account: &domain.Account{
				ID:       accountID,
				Priority: i % 7,
			},
			LoadInfo: &domain.AccountLoadInfo{
				AccountID:    accountID,
				LoadRate:     (i * 17) % 100,
				WaitingCount: (i * 11) % 13,
			},
			Score:     float64((i*29)%1000) / 100,
			ErrorRate: float64((i * 5) % 100 / 100),
			Ttft:      float64(30 + (i*3)%500),
			HasTTFT:   i%3 != 0,
		})
	}
	return candidates
}

func selectTopKOpenAICandidatesBySortBenchmark(candidates []gatewayprotocol.OpenAIAccountCandidateScore, topK int) []gatewayprotocol.OpenAIAccountCandidateScore {
	if len(candidates) == 0 {
		return nil
	}
	if topK <= 0 {
		topK = 1
	}
	ranked := append([]gatewayprotocol.OpenAIAccountCandidateScore(nil), candidates...)
	sort.Slice(ranked, func(i, j int) bool {
		return IsOpenAIAccountCandidateBetter(ranked[i], ranked[j])
	})
	if topK > len(ranked) {
		topK = len(ranked)
	}
	return ranked[:topK]
}

func BenchmarkOpenAIAccountSchedulerSelectTopK(b *testing.B) {
	cases := []struct {
		name string
		size int
		topK int
	}{
		{name: "n_16_k_3", size: 16, topK: 3},
		{name: "n_64_k_3", size: 64, topK: 3},
		{name: "n_256_k_5", size: 256, topK: 5},
	}

	for _, tc := range cases {
		candidates := buildOpenAISchedulerBenchmarkCandidates(tc.size)
		b.Run(tc.name+"/bounded_topk", func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				result := SelectTopKOpenAICandidates(candidates, tc.topK)
				if len(result) == 0 {
					b.Fatal("unexpected empty result")
				}
			}
		})
		b.Run(tc.name+"/full_sort", func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				result := selectTopKOpenAICandidatesBySortBenchmark(candidates, tc.topK)
				if len(result) == 0 {
					b.Fatal("unexpected empty result")
				}
			}
		})
	}
}

func buildOpenAIChannelSchedulerBenchmarkCandidates(size, channels int) []gatewayprotocol.OpenAIAccountCandidateScore {
	if size <= 0 || channels <= 0 {
		return nil
	}
	candidates := buildOpenAISchedulerBenchmarkCandidates(size)
	for i := range candidates {
		candidates[i].Account.Type = domain.AccountTypeAPIKey
		candidates[i].Account.Platform = domain.PlatformOpenAI
		candidates[i].Account.Concurrency = 32
		candidates[i].Account.Credentials = map[string]any{
			"base_url": fmt.Sprintf("https://relay-%02d.example.com:443/v1/", i%channels),
		}
		candidates[i].LoadInfo.CurrentConcurrency = i % 16
	}
	return candidates
}

func prepareOpenAIChannelSchedulerBenchmarkCandidates(dst, src []gatewayprotocol.OpenAIAccountCandidateScore) {
	copy(dst, src)
	for i := range dst {
		dst[i].ChannelKey = OpenAIUpstreamChannelKey(dst[i].Account)
	}
}

func benchmarkOpenAIChannelAwareSelection(b *testing.B, candidates []gatewayprotocol.OpenAIAccountCandidateScore, topK int) {
	b.Helper()
	req := domain.OpenAIAccountScheduleRequest{
		GroupID:     testutil.Int64PtrForTest(42),
		SessionHash: "channel-aware-benchmark",
	}
	ranked := SelectTopKOpenAICandidatesByChannel(candidates, topK)
	if len(ranked) == 0 {
		b.Fatal("unexpected empty result")
	}
	order := BuildOpenAIWeightedSelectionOrder(ranked, req)
	if len(order) != len(ranked) {
		b.Fatalf("unexpected selection order length: got %d want %d", len(order), len(ranked))
	}
}

func BenchmarkOpenAIAccountSchedulerChannelAwareSelection(b *testing.B) {
	cases := []struct {
		name     string
		size     int
		channels int
		topK     int
	}{
		{name: "n_64_channels_8_k_3", size: 64, channels: 8, topK: 3},
		{name: "n_256_channels_32_k_5", size: 256, channels: 32, topK: 5},
	}

	for _, tc := range cases {
		candidates := buildOpenAIChannelSchedulerBenchmarkCandidates(tc.size, tc.channels)
		b.Run(tc.name+"/serial", func(b *testing.B) {
			b.ReportAllocs()
			prepared := make([]gatewayprotocol.OpenAIAccountCandidateScore, len(candidates))
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				prepareOpenAIChannelSchedulerBenchmarkCandidates(prepared, candidates)
				benchmarkOpenAIChannelAwareSelection(b, prepared, tc.topK)
			}
		})
		b.Run(tc.name+"/parallel", func(b *testing.B) {
			b.ReportAllocs()
			b.RunParallel(func(pb *testing.PB) {
				prepared := make([]gatewayprotocol.OpenAIAccountCandidateScore, len(candidates))
				for pb.Next() {
					prepareOpenAIChannelSchedulerBenchmarkCandidates(prepared, candidates)
					benchmarkOpenAIChannelAwareSelection(b, prepared, tc.topK)
				}
			})
		})
	}
}
