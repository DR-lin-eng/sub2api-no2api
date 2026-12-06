//go:build unit

package service

import (
	"bytes"
	"context"
	"testing"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	approuting "github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
)

func BenchmarkUpstreamSync20260909(b *testing.B) {
	b.Run("channel_cache_hit", func(b *testing.B) {
		svc := approuting.NewChannelService(&mockChannelRepository{}, nil, nil, nil)
		ctx := context.Background()
		if _, err := svc.LoadCache(ctx); err != nil {
			b.Fatal(err)
		}
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			if _, err := svc.LoadCache(ctx); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("grok_without_field_256KiB", func(b *testing.B) {
		body := append([]byte(`{"messages":[{"role":"user","content":"`), bytes.Repeat([]byte("x"), 256<<10)...)
		body = append(body, []byte(`"}]}`)...)
		b.ReportAllocs()
		b.SetBytes(int64(len(body)))
		b.ResetTimer()
		for b.Loop() {
			if _, err := gatewayprotocol.SanitizeGrokResponsesUnsupportedFields(body); err != nil {
				b.Fatal(err)
			}
		}
	})
}
