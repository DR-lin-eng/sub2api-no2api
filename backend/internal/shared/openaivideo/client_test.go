package openaivideo

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestClientReadDoesNotStage(t *testing.T) {
	const tool = `"tools":[{"type":"video_read","execution":"client"}]`
	const reference = `{"role":"user","content":[{"type":"input_video_reference","execution":"client","video_id":"clip"}]}`
	body := []byte("{" + tool + `,"input":[` + reference + "]}")
	require.True(t, ClientRead(body))
	require.NoError(t, CheckClientInput(t.Context(), body, nil))
	require.False(t, ClientRead([]byte(requestBody)))
	require.False(t, ClientRead([]byte(`{"tools":[{"type":"function","name":"video_read"}]}`)))
	require.Error(t, CheckClientInput(t.Context(), []byte(strings.Replace(string(body), "video_id", "file_id", 1)), nil))
	frame := `{"timestamp_seconds":0,"image_url":"data:image/jpeg;base64,AA=="}`
	payload := func(n int) []byte {
		return []byte("{" + tool + `,"input":[{"type":"video_read_call_output","call_id":"call_1","execution":"client","output":{"frames":[` + strings.TrimSuffix(strings.Repeat(frame+",", n), ",") + `]}}]}`)
	}
	count := 0
	audit := func(_ context.Context, frames []string) error { count += len(frames); return nil }
	require.NoError(t, CheckClientInput(t.Context(), payload(2), audit))
	require.Equal(t, 2, count)
	require.Error(t, CheckClientInput(t.Context(), payload(65), audit))
	require.Equal(t, 2, count)
}

func BenchmarkVideoReadAdmission(b *testing.B) {
	for _, tc := range []struct{ name, body string }{
		{"ordinary", `{"input":"` + strings.Repeat("abc", 16384) + `"}`},
		{"metadata", `{"tools":[{"type":"video_read","execution":"client"}],"input":[{"role":"user","content":[{"type":"input_video_reference","execution":"client","video_id":"clip"}]}]}`},
		{"inline1MiB", `{"tools":[{"type":"video_read","execution":"client"}],"input":[{"type":"video_read_call_output","execution":"client","call_id":"c","output":{"frames":[{"timestamp_seconds":0,"image_url":"data:image/jpeg;base64,` + strings.Repeat("A", 1<<20) + `"}]}}]}`},
	} {
		body := []byte(tc.body)
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if MayContainVideoReference(body) && ClientRead(body) {
					if err := CheckClientInput(b.Context(), body, nil); err != nil {
						b.Fatal(err)
					}
				}
			}
		})
	}
}
