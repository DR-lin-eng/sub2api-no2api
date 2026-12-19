package gateway

import (
	"strings"
	"testing"
)

func BenchmarkGatewayHistoryRewrites(b *testing.B) {
	message := `{"role":"assistant","content":[{"type":"tool_use","id":"tool.illegal:1","cache_control":{"type":"ephemeral","ttl":"20m","scope":"global"}}]}`
	body := []byte(`{"messages":[` + strings.Repeat(message+",", 299) + message + `]}`)
	for _, tc := range []struct {
		name string
		run  func([]byte) []byte
	}{
		{"bedrock_ids", sanitizeBedrockToolUseIDs},
		{"bedrock_cache", func(p []byte) []byte { return sanitizeBedrockCacheControl(p, "claude-3-5-sonnet") }},
		{"strip", stripMessageCacheControl},
		{"limit", enforceCacheControlBlockLimit},
		{"ttl", func(p []byte) []byte { return forceEphemeralCacheControlTTL(p, "1h") }},
	} {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				_ = tc.run(body)
			}
		})
	}
}
