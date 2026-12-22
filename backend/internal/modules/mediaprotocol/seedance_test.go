package mediaprotocol

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestSeedanceRegionalCatalogAndTaskPaths(t *testing.T) {
	for _, region := range []struct{ base, prefix string }{
		{"https://ark.cn-beijing.volces.com", "doubao-"},
		{"https://ark.ap-southeast.bytepluses.com", "dreamina-"},
	} {
		models := SeedanceModels(region.base + "/api/v3")
		require.Len(t, models, 6)
		require.Contains(t, models, region.prefix+"seedance-2-6-261215")
		require.Contains(t, models, region.prefix+"seedance-2-5-flash-261115")
		require.Contains(t, models, region.prefix+"seedance-2-0-fast-260128")
		for _, model := range models {
			require.True(t, strings.HasPrefix(model, region.prefix+"seedance-"))
		}
		for _, suffix := range []string{"", "/", "/api/v3/"} {
			for _, op := range []Operation{VideoGenerate, VideoStatus, VideoContent, VideoCancel} {
				u, err := ark{}.URL(region.base+suffix, op, "cgt-demo")
				require.NoError(t, err)
				want := region.base + "/api/v3/contents/generations/tasks"
				if op != VideoGenerate {
					want += "/cgt-demo"
				}
				require.Equal(t, want, u)
			}
		}
	}
	require.Empty(t, SeedanceModels("https://ark.cn-beijing.volces.com.example/api/v3"))
	for _, base := range []string{"http://ark.cn-beijing.volces.com", "https://ark.ap-southeast.bytepluses.com/v1", "https://user@example.org", "https://example.org/?key=bad"} {
		_, err := ark{}.URL(base, VideoGenerate, "")
		require.Error(t, err)
	}
}

func TestSeedanceCompatibleContent(t *testing.T) {
	for _, tc := range []struct{ name, fields, roles, ratio string }{
		{"text", "", "text", "9:16"},
		{"first and last", `,"images":["https://ref.example/1","https://ref.example/2"]`, "text,first_frame,last_frame", "adaptive"},
		{"explicit reference", `,"reference_images":["https://ref.example/1"]`, "text,reference_image", "9:16"},
		{"many images", `,"images":["https://ref.example/1","https://ref.example/2","https://ref.example/3"]`, "text,reference_image,reference_image,reference_image", "9:16"},
		{"multimodal", `,"images":["data:image/png;base64,YQ=="],"videos":["https://ref.example/demo.mp4"],"audios":["data:audio/mpeg;base64,YQ==","https://ref.example/music.wav"]`, "text,reference_image,reference_video,reference_audio,reference_audio", "9:16"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fields := arkNativeFields(t, `{"model":"dreamina-seedance-2-6-261215","prompt":"waves","aspect_ratio":"9:16","duration":7,"resolution":"720p","stream":true,"seed":2147483647,"watermark":false,"generate_audio":false,"output_format":"mp4"`+tc.fields+`}`)
			buf, err := ark{}.Encode(VideoGenerate, fields)
			require.NoError(t, err)
			result := gjson.ParseBytes(buf)
			require.Equal(t, tc.ratio, result.Get("ratio").Str)
			require.Equal(t, "waves", result.Get("content.0.text").Str)
			require.Equal(t, int64(2147483647), result.Get("seed").Int())
			for _, key := range []string{"prompt", "images", "videos", "audios", "stream", "aspect_ratio"} {
				require.False(t, result.Get(key).Exists(), key)
			}
			for _, key := range []string{"generate_audio", "watermark"} {
				require.Equal(t, gjson.False, result.Get(key).Type)
			}
			var roles []string
			for _, item := range result.Get("content").Array() {
				if item.Get("type").Str == "text" {
					roles = append(roles, "text")
					continue
				}
				roles = append(roles, item.Get("role").Str)
				require.NotEmpty(t, item.Get(item.Get("type").Str+".url").Str)
			}
			require.Equal(t, tc.roles, strings.Join(roles, ","))
			if tc.name == "multimodal" {
				require.Equal(t, "data:audio/mp3;base64,YQ==", result.Get("content.3.audio_url.url").Str)
			}
		})
	}
}

func TestSeedanceMappedReferenceLimits(t *testing.T) {
	fields := arkNativeFields(t, `{"model":"model-alias","prompt":"waves","audios":["data:audio/wav;base64,YQ=="]}`)
	fields["model"] = "doubao-seedance-2-0-260128"
	_, err := ark{}.Encode(VideoGenerate, fields)
	require.ErrorIs(t, err, ErrUnsupported)
	fields["images"] = []string{"https://ref.example/frame.jpg"}
	_, err = ark{}.Encode(VideoGenerate, fields)
	require.NoError(t, err)
	for _, tc := range []struct {
		model string
		limit int
	}{
		{"dreamina-seedance-2-0-260128", 9},
		{"doubao-seedance-2-5-flash-261115", 10},
		{"doubao-seedance-2-6-261215", 30},
	} {
		fields["model"] = tc.model
		images := make([]string, tc.limit+1)
		for i := range images {
			images[i] = "https://ref.example/frame.jpg"
		}
		fields["images"] = images[:tc.limit]
		_, err = ark{}.Encode(VideoGenerate, fields)
		require.NoError(t, err)
		fields["images"] = images
		_, err = ark{}.Encode(VideoGenerate, fields)
		require.ErrorIs(t, err, ErrUnsupported)
	}
}

func TestSeedanceRejectsUnsupportedAndUnpricedInputs(t *testing.T) {
	for name, field := range map[string]string{
		"embedded override":      `"prompt":"waves --dur 30"`,
		"callback":               `"callback_url":"https://ref.example/callback"`,
		"tier":                   `"service_tier":"flex"`,
		"inline video":           `"videos":["data:video/mp4;base64,YQ=="]`,
		"bad reference":          `"videos":[1]`,
		"insecure audio":         `"audios":["http://ref.example/foo.wav"]`,
		"corrupt audio":          `"audios":["data:audio/wav;base64,!!!"]`,
		"asset":                  `"images":["asset://other-users-file"]`,
		"bad ratio":              `"aspect_ratio":false`,
		"conflicting ratio":      `"ratio":"1:1","aspect_ratio":"1:1"`,
		"stream":                 `"stream":"yes"`,
		"unsafe format":          `"output_format":"gif"`,
		"fractional seed":        `"seed":2.25`,
		"seed overflow":          `"seed":2147483648`,
		"unsupported resolution": `"resolution":"480p"`,
		"too short":              `"duration":3`,
		"unbounded duration":     `"duration":31`,
	} {
		t.Run(name, func(t *testing.T) {
			fields := arkNativeFields(t, `{"model":"doubao-seedance-2-6-261215","prompt":"waves",`+field+`}`)
			_, err := ark{}.Encode(VideoGenerate, fields)
			require.ErrorIs(t, err, ErrUnsupported)
		})
	}
	for _, raw := range []string{
		`{"type":"image_url","role":"last_frame","image_url":{"url":"https://ref.example/a.jpg"}}`,
		`{"type":"image_url","image_url":{"url":"https://ref.example/a.jpg","extra":true}}`,
		`{"type":"image_url","image_url":{"url":"https://ref.example/a.jpg"}},{"type":"audio_url","audio_url":{"url":"https://ref.example/a.wav"},"role":"reference_audio"}`,
	} {
		fields := arkNativeFields(t, `{"model":"m","content":[{"type":"text","text":"waves"},`+raw+`]}`)
		_, err := ValidateArkNativeVideoTask(fields)
		require.ErrorIs(t, err, ErrUnsupported)
	}
}
