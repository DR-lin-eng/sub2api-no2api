package openai

import (
	"fmt"
	"sort"
	"testing"
	"time"
)

// Same earliest-expiry rule and input as the frozen upstream implementation.
func BenchmarkOpenAIAutoResetSelectionComparison(b *testing.B) {
	candidates := make([]openAIAutoResetCreditCandidate, 1000)
	for i := range candidates {
		candidates[i] = openAIAutoResetCreditCandidate{ID: fmt.Sprint(i), ExpiresAt: time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC).Add(time.Duration(1000-i) * time.Hour).Format(time.RFC3339)}
	}
	b.Run("upstream_sort", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			for _, c := range candidates {
				if _, err := time.Parse(time.RFC3339, c.ExpiresAt); err != nil {
					b.Fatal(err)
				}
			}
			sorted := append([]openAIAutoResetCreditCandidate(nil), candidates...)
			sort.SliceStable(sorted, func(i, j int) bool {
				left, _ := time.Parse(time.RFC3339, sorted[i].ExpiresAt)
				right, _ := time.Parse(time.RFC3339, sorted[j].ExpiresAt)
				return left.Before(right)
			})
			if sorted[0].ID != "999" {
				b.Fatal("wrong earliest credit")
			}
		}
	})
	b.Run("local_linear", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			got, err := selectOpenAIAutoResetCandidate(candidates, len(candidates), nil, "")
			if err != nil || got.ID != "999" {
				b.Fatal("wrong earliest credit", err)
			}
		}
	})
}
