package apicompat

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestResponsesToChatCompletions_MultipartTextAndCitations(t *testing.T) {
	resp := ResponsesResponse{
		ID: "resp_parts", Status: "completed",
		Output: []ResponsesOutput{
			{Type: "message", Content: []ResponsesContentPart{
				{Type: "output_text", Text: "你好"},
				{Type: "refusal", Refusal: "一"},
				{Type: "output_text", Text: "🙂"},
			}},
			{Type: "message", Content: []ResponsesContentPart{
				{Type: "refusal", Refusal: "二"},
				{Type: "output_text", Text: "abc", Annotations: []ResponsesAnnotation{{
					Type: "url_citation", URL: "https://example.org/", StartIndex: 1, EndIndex: 3,
				}}},
			}},
		},
	}
	msg := ResponsesToChatCompletions(&resp, "model").Choices[0].Message
	require.JSONEq(t, `"你好🙂abc"`, string(msg.Content))
	require.Equal(t, "一二", msg.Refusal)
	require.Len(t, msg.Annotations, 1)
	require.Equal(t, &ChatURLCitation{URL: "https://example.org/", StartIndex: 4, EndIndex: 6}, msg.Annotations[0].URLCitation)
}

func BenchmarkResponsesToChatTextParts(b *testing.B) {
	for _, n := range []int{1, 32, 512} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			text := strings.Repeat("你好🙂", 8)
			parts := make([]ResponsesContentPart, n)
			for i := range parts {
				parts[i] = ResponsesContentPart{Type: "output_text", Text: text}
			}
			resp := ResponsesResponse{ID: "resp_test", Status: "completed", Output: []ResponsesOutput{{Type: "message", Content: parts}}}
			b.ReportAllocs()
			for b.Loop() {
				result := ResponsesToChatCompletions(&resp, "model")
				if len(result.Choices[0].Message.Content) != len(text)*n+2 {
					b.Fatal("unexpected content length")
				}
			}
		})
	}
}
