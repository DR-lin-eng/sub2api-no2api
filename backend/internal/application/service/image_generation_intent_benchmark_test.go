package service

import (
	"strings"
	"testing"

	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
)

var imageGenerationIntentBenchmarkResult bool

func BenchmarkIsImageGenerationIntent(b *testing.B) {
	largeInput := strings.Repeat("x", 1<<20)
	benchmarks := []struct {
		name string
		body []byte
		want bool
	}{
		{
			name: "1MiBInputNoImage",
			body: []byte(`{"model":"gpt-5.5","tools":[],"input":"` + largeInput + `","tool_choice":"auto"}`),
			want: false,
		},
		{
			name: "1MiBInputLeadingImageTool",
			body: []byte(`{"model":"gpt-5.5","tools":[{"type":"image_generation"}],"input":"` + largeInput + `"}`),
			want: true,
		},
		{
			name: "1MiBInputTrailingToolChoice",
			body: []byte(`{"model":"gpt-5.5","tools":[],"input":"` + largeInput + `","tool_choice":{"type":"image_generation"}}`),
			want: true,
		},
		{
			name: "Invalid1MiBJSON",
			body: []byte(`{"model":"gpt-5.5","input":"` + largeInput),
			want: false,
		},
		{
			name: "DuplicateKeysFirstWins",
			body: []byte(`{"model":"gpt-5.5","model":"gpt-image-2","tools":[],"tools":[{"type":"image_generation"}],"input":"` + largeInput + `","tool_choice":"auto","tool_choice":{"type":"image_generation"}}`),
			want: false,
		},
	}

	for _, benchmark := range benchmarks {
		b.Run(benchmark.name, func(b *testing.B) {
			if got := gatewaycore.IsImageGenerationIntent("/v1/responses", "gpt-5.5", benchmark.body); got != benchmark.want {
				b.Fatalf("IsImageGenerationIntent() = %v, want %v", got, benchmark.want)
			}
			b.ReportAllocs()
			b.SetBytes(int64(len(benchmark.body)))
			b.ResetTimer()
			var result bool
			for i := 0; i < b.N; i++ {
				result = gatewaycore.IsImageGenerationIntent("/v1/responses", "gpt-5.5", benchmark.body)
			}
			imageGenerationIntentBenchmarkResult = result
		})
	}
}

func BenchmarkIsExplicitImageGenerationIntentLargeBody(b *testing.B) {
	body := []byte(`{"model":"gpt-5.5","tools":[{"type":"namespace","name":"image_gen"}],"input":"` + strings.Repeat("x", 1<<20) + `","tool_choice":"auto"}`)
	if gatewaycore.IsExplicitImageGenerationIntent("/v1/responses", "gpt-5.5", body) {
		b.Fatal("passive namespace must not be explicit image intent")
	}
	b.ReportAllocs()
	b.SetBytes(int64(len(body)))
	b.ResetTimer()
	for range b.N {
		imageGenerationIntentBenchmarkResult = gatewaycore.IsExplicitImageGenerationIntent("/v1/responses", "gpt-5.5", body)
	}
}
