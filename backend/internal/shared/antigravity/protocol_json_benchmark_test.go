package antigravity

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/jsonx"
)

// Large Claude <-> Gemini fixtures for protocol JSON codec comparisons.

func BenchmarkProtocolClaudeToGeminiRequest(b *testing.B) {
	body := benchmarkClaudeRequestBody(b)
	b.SetBytes(int64(len(body)))
	b.ReportAllocs()
	for b.Loop() {
		var req ClaudeRequest
		if err := jsonx.Unmarshal(body, &req); err != nil {
			b.Fatal(err)
		}
		if _, err := TransformClaudeToGemini(&req, "bench-project", "gemini-3-pro"); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkProtocolGeminiToClaudeResponse(b *testing.B) {
	body := benchmarkGeminiResponseBody()
	b.SetBytes(int64(len(body)))
	b.ReportAllocs()
	for b.Loop() {
		if _, _, err := TransformGeminiToClaude(body, "claude-sonnet-4-5"); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkProtocolGeminiStreamToClaude(b *testing.B) {
	lines := benchmarkGeminiStreamLines()
	var size int64
	for _, line := range lines {
		size += int64(len(line))
	}
	b.SetBytes(size)
	b.ReportAllocs()
	for b.Loop() {
		p := NewStreamingProcessor("claude-sonnet-4-5")
		for _, line := range lines {
			p.ProcessLine(line)
		}
		p.Finish()
	}
}

func benchmarkText(i int) string {
	return strings.Repeat(fmt.Sprintf("第 %d 段：Gemini 协议转换需要保留 \"引号\"、反斜杠 \\ 和 emoji 🚀。", i), 8)
}

func benchmarkClaudeRequestBody(tb testing.TB) []byte {
	tb.Helper()
	messages := make([]map[string]any, 0, 48)
	for i := range 24 {
		messages = append(messages, map[string]any{
			"role": "user",
			"content": []map[string]any{
				{"type": "text", "text": benchmarkText(i)},
				{"type": "tool_result", "tool_use_id": fmt.Sprintf("toolu_%02d", i), "content": benchmarkText(i + 100)},
			},
		})
		messages = append(messages, map[string]any{
			"role": "assistant",
			"content": []map[string]any{
				{"type": "thinking", "thinking": benchmarkText(i + 200), "signature": strings.Repeat("c2lnbmF0dXJl", 16)},
				{"type": "text", "text": benchmarkText(i + 300)},
				{"type": "tool_use", "id": fmt.Sprintf("toolu_%02d", i+1), "name": "read_file", "input": map[string]any{"path": fmt.Sprintf("src/file_%d.go", i), "limit": 400}},
			},
		})
	}
	messages = append(messages, map[string]any{"role": "user", "content": benchmarkText(999)})
	tools := make([]map[string]any, 0, 16)
	for i := range 16 {
		tools = append(tools, map[string]any{
			"name":        fmt.Sprintf("tool_%d", i),
			"description": benchmarkText(i + 500),
			"input_schema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"path":  map[string]any{"type": "string", "description": "文件路径"},
					"limit": map[string]any{"type": "integer", "minimum": 1},
					"tags":  map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
				},
				"required": []string{"path"},
			},
		})
	}
	body, err := json.Marshal(map[string]any{
		"model":      "claude-sonnet-4-5",
		"max_tokens": 32000,
		"stream":     true,
		"system":     []map[string]any{{"type": "text", "text": benchmarkText(1000)}},
		"messages":   messages,
		"tools":      tools,
		"thinking":   map[string]any{"type": "enabled", "budget_tokens": 16000},
	})
	if err != nil {
		tb.Fatal(err)
	}
	return body
}

func benchmarkGeminiParts(i int) []map[string]any {
	return []map[string]any{
		{"thought": true, "text": benchmarkText(i), "thoughtSignature": strings.Repeat("c2ln", 24)},
		{"text": benchmarkText(i + 1)},
		{"functionCall": map[string]any{"name": "read_file", "args": map[string]any{"path": fmt.Sprintf("src/file_%d.go", i), "limit": 400}}},
	}
}

func benchmarkGeminiUsage() map[string]any {
	return map[string]any{"promptTokenCount": 120000, "cachedContentTokenCount": 64000, "candidatesTokenCount": 8000, "thoughtsTokenCount": 2400}
}

func benchmarkGeminiResponseBody() []byte {
	parts := make([]map[string]any, 0, 96)
	for i := range 32 {
		parts = append(parts, benchmarkGeminiParts(i)...)
	}
	body, _ := json.Marshal(map[string]any{"response": map[string]any{
		"candidates":    []map[string]any{{"content": map[string]any{"role": "model", "parts": parts}, "finishReason": "STOP"}},
		"usageMetadata": benchmarkGeminiUsage(),
		"responseId":    "resp_bench",
	}})
	return body
}

func benchmarkGeminiStreamLines() []string {
	lines := make([]string, 0, 97)
	for i := range 96 {
		parts := []map[string]any{{"text": benchmarkText(i)}}
		switch i % 3 {
		case 0:
			parts = []map[string]any{{"thought": true, "text": benchmarkText(i)}}
		case 2:
			parts = benchmarkGeminiParts(i)[2:]
		}
		body, _ := json.Marshal(map[string]any{"response": map[string]any{
			"candidates": []map[string]any{{"content": map[string]any{"role": "model", "parts": parts}}},
			"responseId": "resp_bench",
		}})
		lines = append(lines, "data: "+string(body))
	}
	final, _ := json.Marshal(map[string]any{"response": map[string]any{
		"candidates":    []map[string]any{{"content": map[string]any{"role": "model", "parts": []map[string]any{{"text": ""}}}, "finishReason": "STOP"}},
		"usageMetadata": benchmarkGeminiUsage(),
		"responseId":    "resp_bench",
	}})
	return append(lines, "data: "+string(final))
}
