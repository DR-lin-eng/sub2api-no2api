package service

import (
	"bytes"
	"encoding/json"
	"testing"

	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
)

func FuzzThinkingBlocksNeedFiltering(f *testing.F) {
	f.Add([]byte(`{"thinking":{"type":"enabled"},"messages":[{"role":"assistant","content":[{"type":"thinking","thinking":"t","signature":"sig"}]}]}`), false)
	f.Add([]byte(`{"thinking":{"type":"adaptive"},"messages":[{"role":"assistant","content":[{"type":"redacted_thinking","data":"d"},{"thinking":1}]}]}`), true)
	f.Add([]byte(`{"messages":[{"role":"user","role":"assistant","content":[{"type":"thinking","signature":"","signature":"s"}]}]}`), true)
	f.Fuzz(func(t *testing.T, body []byte, alwaysThinking bool) {
		original := append([]byte(nil), body...)
		decoded := gatewaycore.FilterThinkingBlocksDecoded(original, alwaysThinking)
		needs, decided := gatewaycore.ThinkingBlocksNeedFiltering(body, alwaysThinking)
		if !bytes.Equal(gatewaycore.FilterThinkingBlocksInternal(body, alwaysThinking), decoded) {
			t.Fatalf("filter output differs from decoding path for %q", body)
		}
		if decided && json.Valid(original) && needs == bytes.Equal(decoded, original) {
			t.Fatalf("precheck needs=%v disagrees with decoding path for %q", needs, body)
		}
	})
}
