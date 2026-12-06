package openaiws

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/stretchr/testify/require"
)

func TestPrepareOpenAIWSImagePayloadCompressesInlinePNG(t *testing.T) {
	imageURL := openAIWSCompressionPNG(t, 1024, 1024, false)
	body := []byte(`{"type":"response.create","model":"gpt-5.6-sol","input":[{"type":"message","role":"user","content":[{"type":"input_image","image_url":"` + imageURL + `"}]}]}`)
	cfg := openAIWSCompressionConfig()
	prepared, result := PrepareOpenAIWSImagePayload(body, cfg, true, 0)
	require.True(t, result.Changed)
	require.Less(t, len(prepared), len(body))
	require.Equal(t, "data:image/jpeg;base64", gjsonGetPrefix(prepared))
}

func TestPrepareOpenAIWSImagePayloadSkipsSmallRequest(t *testing.T) {
	body := []byte(`{"input":[{"type":"input_text","text":"small"}]}`)
	cfg := openAIWSCompressionConfig()
	cfg.MinRequestBytes = 1024
	prepared, result := PrepareOpenAIWSImagePayload(body, cfg, true, 0)
	require.False(t, result.Changed)
	require.Equal(t, body, prepared)
}

func TestPrepareOpenAIWSImagePayloadPreservesAlphaWhenConfigured(t *testing.T) {
	imageURL := openAIWSCompressionPNG(t, 256, 256, true)
	body := []byte(`{"input":[{"content":[{"type":"input_image","image_url":"` + imageURL + `"}]}]}`)
	cfg := openAIWSCompressionConfig()
	cfg.PreserveAlpha = true
	prepared, result := PrepareOpenAIWSImagePayload(body, cfg, true, 0)
	require.False(t, result.Changed)
	require.Equal(t, body, prepared)
}

func TestPrepareOpenAIWSImagePayloadHandlesStringifiedToolOutput(t *testing.T) {
	imageURL := openAIWSCompressionPNG(t, 512, 512, false)
	nested := `[{"type":"input_image","image_url":"` + imageURL + `"}]`
	body := []byte(`{"input":[{"type":"function_call_output","call_id":"call_1","output":` + mustJSONQuoted(nested) + `}]}`)
	cfg := openAIWSCompressionConfig()
	prepared, result := PrepareOpenAIWSImagePayload(body, cfg, true, 0)
	require.True(t, result.Changed)
	require.NotEqual(t, string(body), string(prepared))
	require.Contains(t, string(prepared), `data:image/jpeg;base64`)
}

func BenchmarkPrepareOpenAIWSImagePayload(b *testing.B) {
	imageURL := openAIWSCompressionPNG(b, 1024, 1024, false)
	body := []byte(`{"type":"response.create","model":"gpt-5.6-sol","input":[{"type":"message","role":"user","content":[{"type":"input_image","image_url":"` + imageURL + `"}]}]}`)
	cfg := openAIWSCompressionConfig()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = PrepareOpenAIWSImagePayload(body, cfg, true, 0)
	}
}

func mustJSONQuoted(value string) string {
	encoded, _ := json.Marshal(value)
	return string(encoded)
}

func gjsonGetPrefix(body []byte) string {
	needle := []byte(`"image_url":"`)
	index := bytes.Index(body, needle)
	if index < 0 {
		return ""
	}
	start := index + len(needle)
	end := bytes.IndexByte(body[start:], '"')
	if end < 0 {
		return ""
	}
	value := string(body[start : start+end])
	return strings.Split(value, ",")[0]
}

type openAIWSCompressionTestingT interface {
	Helper()
	Errorf(format string, args ...any)
	FailNow()
}

func openAIWSCompressionPNG(t openAIWSCompressionTestingT, width, height int, transparent bool) string {
	t.Helper()
	src := image.NewNRGBA(image.Rect(0, 0, width, height))
	seed := uint32(0x9e3779b9)
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			seed = seed*1664525 + 1013904223
			alpha := uint8(255)
			if transparent && (x+y)%3 == 0 {
				alpha = 96
			}
			src.SetNRGBA(x, y, color.NRGBA{R: uint8(seed >> 24), G: uint8(seed >> 16), B: uint8(seed >> 8), A: alpha})
		}
	}
	var encoded bytes.Buffer
	require.NoError(t, png.Encode(&encoded, src))
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(encoded.Bytes())
}

func openAIWSCompressionConfig() config.OpenAIWSImageCompressionConfig {
	return config.OpenAIWSImageCompressionConfig{
		Enabled:                  true,
		Mode:                     "adaptive",
		TargetRequestBytes:       128 * 1024,
		MinRequestBytes:          1,
		MinImageBytes:            1,
		MaxEdgePixels:            512,
		MaxDecodedPixelsPerImage: 4 * 1024 * 1024,
		MaxTotalDecodedPixels:    8 * 1024 * 1024,
		MaxImagesPerRequest:      16,
		MaxTotalEncodeMS:         5000,
		QualityLadder:            []int{85, 78, 70},
	}
}
