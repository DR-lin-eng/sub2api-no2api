package openaiws

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

var benchmarkOpenAIWSLargePrefixSink bool

func BenchmarkOpenAIWSLargeRequestRawItemsPrefixReject(b *testing.B) {
	prefix := []json.RawMessage{json.RawMessage(`"hello"`)}
	items := []json.RawMessage{json.RawMessage(`{"content":"` + strings.Repeat("x", 16<<20) + `"}`)}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		benchmarkOpenAIWSLargePrefixSink = openAIWSRawItemsHasPrefix(items, prefix)
	}
}

func TestOpenAIWSRawItemsHasPrefixRejectsDifferentJSONKinds(t *testing.T) {
	require.False(t, openAIWSRawItemsHasPrefix(
		[]json.RawMessage{json.RawMessage(`{"content":"hello"}`)},
		[]json.RawMessage{json.RawMessage(`"hello"`)},
	))
	require.True(t, openAIWSRawItemsHasPrefix(
		[]json.RawMessage{json.RawMessage(` { "b": 2, "a": 1 } `)},
		[]json.RawMessage{json.RawMessage(`{"a":1,"b":2}`)},
	))
}
