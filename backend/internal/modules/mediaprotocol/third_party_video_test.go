package mediaprotocol

import (
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestThirdPartyVideoPathsAndID(t *testing.T) {
	d, err := Select("third_party_video")
	require.NoError(t, err)
	for _, base := range []string{"https://video.example/relay/", "https://video.example/relay/v1/"} {
		create, err := d.URL(base, VideoGenerate, "")
		require.NoError(t, err)
		require.Equal(t, "https://video.example/relay/v1/videos", create)
		for _, op := range []Operation{VideoStatus, VideoContent} {
			got, err := d.URL(base, op, "job_3-1")
			require.NoError(t, err)
			require.Equal(t, create+"/job_3-1", got)
		}
	}
	for _, base := range []string{"", "file:///tmp/test", "https://a:b@up.example", "https://up.example/v1?k=secret"} {
		_, err := d.URL(base, VideoGenerate, "")
		require.Error(t, err)
	}
	for _, op := range []Operation{ImageGenerate, ImageEdit, VideoEdit, VideoExtend, VideoCancel} {
		_, err := d.URL("https://video.example", op, "job")
		require.ErrorIs(t, err, ErrUnsupported)
	}
	for _, id := range []string{"../x", "a?id=x", "job#1", ""} {
		_, err := d.URL("https://video.example", VideoContent, id)
		require.Error(t, err)
	}
	id, err := PublicTaskID(d, 77, "job_3-1")
	require.NoError(t, err)
	found, raw := Lookup(77, id)
	require.Equal(t, d, found)
	require.Equal(t, "job_3-1", raw)
	other, _ := Lookup(78, id)
	require.Nil(t, other)
}

func TestThirdPartyVideoEncode(t *testing.T) {
	for _, tc := range []struct {
		model              string
		duration           int
		seconds, mySeconds string
	}{
		{"channel/model-v2", 8, "8", ""},
		{"channel/model-15s-gzip", 12, "12", ""},
		{"model15s-gz-5splus", 9, "9", ""},
		{"channel/model 15s gz", 15, "15", ""},
		{"channel/seedance2.5-30s", 24, "24", ""},
	} {
		payload := map[string]any{
			"model": tc.model, "duration": tc.duration, "prompt": "pond", "resolution": "720p",
			"aspect_ratio": "9:16", "stream": true, "images": []any{"https://ref.example/1.png"},
			"videos": []any{"https://ref.example/in.mp4"}, "audios": []any{"https://ref.example/2.mp3"},
		}
		body, err := (thirdPartyVideo{}).Encode(VideoGenerate, payload)
		require.NoError(t, err)
		got := gjson.ParseBytes(body)
		for key, want := range map[string]string{"model": tc.model, "prompt": "pond", "aspect_ratio": "9:16", "resolution": "720p",
			"seconds": tc.seconds, "mySeconds": tc.mySeconds, "reference_image_urls.0": "https://ref.example/1.png",
			"reference_videos.0": "https://ref.example/in.mp4", "reference_audios.0": "https://ref.example/2.mp3"} {
			require.Equal(t, want, got.Get(key).String(), key)
		}
		require.Equal(t, gjson.String, got.Get("seconds").Type)
		require.Equal(t, tc.mySeconds != "", got.Get("mySeconds").Exists())
		for _, name := range []string{"stream", "duration", "size", "persist", "bypass_face_check", "images", "videos", "audios"} {
			require.False(t, got.Get(name).Exists(), name)
		}
	}
}

func TestThirdPartyVideoNormalizesBeforePricing(t *testing.T) {
	norm, err := NormalizeVideoInput([]byte(`{"model":"public","prompt":"cloud","mySeconds":"12","seconds":"1","size":"1280x720","reference_image_urls":["https://ref.example/x"],"reference_videos":["https://ref.example/y"],"audio_urls":["https://ref.example/z"]}`))
	require.NoError(t, err)
	for path, want := range map[string]string{"duration": "12", "resolution": "720p", "aspect_ratio": "16:9", "images.0": "https://ref.example/x", "videos.0": "https://ref.example/y", "audios.0": "https://ref.example/z"} {
		require.Equal(t, want, gjson.GetBytes(norm, path).String())
	}
	priced, err := PricedVideoInput(norm, "channel/seedance2.5-gz-25s-720p")
	require.NoError(t, err)
	require.Equal(t, int64(25), gjson.GetBytes(priced, "duration").Int())
	require.Equal(t, "public", gjson.GetBytes(priced, "model").Str)
	_, err = PricedVideoInput(norm, "vendor-1080p")
	require.ErrorIs(t, err, ErrUnsupported)
	for _, body := range []string{
		`{"seconds":"5","mySeconds":"3"}`, `{"duration":1,"seconds":"15"}`, `{"duration":1.5}`,
		`{"images":["data:image/png;base64,abc"]}`, `{"audio":"http://localhost/private"}`, `{"videos":["ftp://ref.example/vid"]}`,
	} {
		_, err := NormalizeVideoInput([]byte(body))
		require.ErrorIs(t, err, ErrUnsupported, body)
	}
}

func TestThirdPartyVideoRejectsUnsupportedInput(t *testing.T) {
	for _, change := range []map[string]any{
		{"model": "model-5s"}, {"model": "model-5s-gz"}, {"model": "model-2img", "images": []any{"https://cdn.example/first.png"}},
		{"model": "m-nv", "video": "https://cdn.example/in.mp4"}, {"model": "hailuo", "duration": 4}, {"model": "seedance", "duration": 16},
		{"duration": 31}, {"duration": 1.5}, {"prompt": ""}, {"callback_url": "https://callback.example"},
		{"client_request_id": 34}, {"bypass_face_check": true}, {"persist": true}, {"size": "1920x1080"},
		{"reference_image_urls": []any{"https://user:pass@cdn.example/x"}}, {"stream": "true"}, {"aspect_ratio": "bad"},
	} {
		payload := map[string]any{"model": "model", "prompt": "a", "duration": 8, "resolution": "720p"}
		for key, value := range change {
			payload[key] = value
		}
		_, err := (thirdPartyVideo{}).Encode(VideoGenerate, payload)
		require.ErrorIs(t, err, ErrUnsupported, change)
	}
}

func TestThirdPartyVideoDecodeTask(t *testing.T) {
	d := thirdPartyVideo{}
	for _, body := range []string{
		`{"id":"ts1","task_id":"ignored","status":"completed","url":"https://private.example/out"}`,
		`{"task_id":"ts1"}`, `{"id":"","task_id":"ts1"}`,
	} {
		task, err := d.DecodeTask(VideoGenerate, []byte(body), "")
		require.NoError(t, err)
		require.Equal(t, Task{ID: "ts1", Status: "queued"}, task)
	}
	for _, tc := range []struct {
		body, status, url string
		seconds           int
	}{
		{`{"id":"ts1","status":"queued"}`, "queued", "", 0},
		{`{"status":"processing"}`, "in_progress", "", 0},
		{`{"status":"running"}`, "in_progress", "", 0},
		{`{"status":"completed","url":null,"progress":100}`, "in_progress", "", 0},
		{`{"status":"succeeded","video_url":" ","url":"https://cdn.example/2","seconds":"5"}`, "completed", "https://cdn.example/2", 5},
		{`{"status":"completed","video_url":"https://cdn.example/1","url":"https://cdn.example/2","seconds":"1"}`, "completed", "https://cdn.example/1", 0},
		{`{"status":"succeeded","result_url":"https://cdn.example/3","mySeconds":"11","seconds":"1"}`, "completed", "https://cdn.example/3", 11},
		{`{"status":"completed","metadata":{"url":"https://cdn.example/4"}}`, "completed", "https://cdn.example/4", 0},
		{`{"status":"failed","error":{"message":"https://secret.example/"}}`, "failed", "", 0},
		{`{"status":"error"}`, "failed", "", 0},
		{`{"status":"cancelled"}`, "failed", "", 0},
		{`{"status":"unknown"}`, "in_progress", "", 0},
	} {
		task, err := d.DecodeTask(VideoStatus, []byte(tc.body), "ts1")
		require.NoError(t, err)
		require.Equal(t, "ts1", task.ID)
		require.Equal(t, tc.status, task.Status)
		require.Equal(t, tc.url, task.Artifact)
		require.Equal(t, tc.seconds, task.Seconds)
		require.NotContains(t, task.Error, "secret")
	}
	for _, body := range []string{`{"id":"different"}`, `{"task_type":"image"}`, "invalid"} {
		_, err := d.DecodeTask(VideoStatus, []byte(body), "ts1")
		require.Error(t, err)
	}
}

func TestThirdPartyVideoSeedancePriceIdentityAndUsage(t *testing.T) {
	const release = "doubao-seedance-2-6-261215"
	const other = "dreamina-seedance-2-0-fast-260128"
	require.Equal(t, release, ThirdPartySeedancePriceModel(release, "vendor/opaque-8s"))
	require.Equal(t, other, ThirdPartySeedancePriceModel(release, other))
	require.Equal(t, other, ThirdPartySeedancePriceModel("alias", other))
	require.Empty(t, ThirdPartySeedancePriceModel("seedance-like", "vendor/seedance-15s"))
	require.Empty(t, ThirdPartySeedancePriceModel(release+"-unlisted", ""))
	body, err := PricedVideoInput([]byte(`{"model":"clip","duration":24}`), release)
	require.NoError(t, err)
	require.Equal(t, "720p", gjson.GetBytes(body, "resolution").Str)
	_, err = PricedVideoInput([]byte(`{"model":"clip","resolution":"4k"}`), release)
	require.ErrorIs(t, err, ErrUnsupported)
	for raw, want := range map[string]int{"12345": 12345, "-1": 0, "0": 0, "1.25": 0, "null": 0, "true": 0, "999999999999999999999": 0} {
		task, err := (thirdPartyVideo{}).DecodeTask(VideoStatus, []byte(`{"status":"completed","url":"https://example.org/clip.mp4","usage":{"completion_tokens":`+raw+`}}`), "job")
		require.NoError(t, err)
		require.Equal(t, want, task.CompletionTokens, raw)
	}
}

func TestThirdPartySeedanceProviderAliases(t *testing.T) {
	for _, tc := range []struct{ public, mapped, want string }{
		{"seedance-2.0-15s", "yb-seedance-2.0-15s", "doubao-seedance-2-0-260128"},
		{"alias", "mg-seedance-2.0-720p", "doubao-seedance-2-0-260128"},
		{"seedance-2.0-fast", "yb-seedance-2.0-fast-15s", "doubao-seedance-2-0-fast-260128"},
		{"alias", "cm-seedance2.0特价fast-720p-gz-15s", "doubao-seedance-2-0-fast-260128"},
		{"alias", "ov-seedance2.5 720p-flash-30s", "doubao-seedance-2-5-flash-261115"},
		{"alias", "特价V2seedance-2.5-1080p-30s", "doubao-seedance-2-5-260628"},
		{"alias", "ov-seedance-2.5-720p-nv-sr", "doubao-seedance-2-5-260628"},
		{"alias", "yb2-seedance2.6-30s", "doubao-seedance-2-6-261215"},
		{"alias", "vendor/seedance-2.0-mini-480p", "doubao-seedance-2-0-mini-260615"},
		{" SEEDANCE-2.0-15S ", "opaque", "doubao-seedance-2-0-260128"},
		{"doubao-seedance-2-6-261215", "yb-seedance-2.0-15s", "doubao-seedance-2-0-260128"},
	} {
		require.Equal(t, tc.want, ThirdPartySeedancePriceModel(tc.public, tc.mapped), tc.mapped)
	}
	for _, model := range []string{
		"seedance", "seedance-3.0", "seedance-2.6-flash", "seedance-2.0-turbo", "seedance-2.0-pro",
		"seedance-2.0-30s", "seedance-2.0-fast-1080p", "seedance-2.5-720p-480p",
		"seedance-2.0-fast-mini", "seedance-2.0-15s-8s", "seedance-2.0-future", "notseedance-2.0",
		"seedance-2.5-4k", "seedance-2.0-720p-720p", "seedance-2.0-261299", "other-seedance-2-0",
	} {
		require.Empty(t, ThirdPartySeedancePriceModel(model, model), model)
	}
	rules := ThirdPartyVideoModelRules("seedance-2.0-15s", "yb-seedance-2.0-15s")
	require.Equal(t, "doubao-seedance-2-0-260128", rules.SeedanceModel)
	seconds, tier, err := rules.Settings(6, "720p")
	require.NoError(t, err)
	require.Equal(t, 6, seconds)
	require.Equal(t, "720p", tier)
	encoded, err := (thirdPartyVideo{}).Encode(VideoGenerate, map[string]any{
		"model": "yb-seedance-2.0-15s", "prompt": "clouds", "duration": 6, "resolution": "720p", "aspect_ratio": "16:9",
	})
	require.NoError(t, err)
	require.Equal(t, "yb-seedance-2.0-15s", gjson.GetBytes(encoded, "model").Str)
	require.Equal(t, "6", gjson.GetBytes(encoded, "seconds").Str)
	require.False(t, gjson.GetBytes(encoded, "mySeconds").Exists())
	require.Equal(t, "720p", gjson.GetBytes(encoded, "resolution").Str)
	rules = ThirdPartyVideoModelRules("seedance-2.6-30s", "yb2-seedance2.6-30s")
	require.Equal(t, 30, rules.MaxSeconds)
}

func TestThirdPartyVideoDocumentedResolutionAndDurationContract(t *testing.T) {
	for _, model := range []string{"yb-seedance-2.0-15s", "provider/movie-24s-gz-720p", "plain-model"} {
		duration := 6
		if strings.Contains(model, "24s-gz") {
			duration = 24
		}
		body, err := (thirdPartyVideo{}).Encode(VideoGenerate, map[string]any{
			"model": model, "prompt": "quiet mountain", "duration": duration, "resolution": "720p", "aspect_ratio": "16:9",
		})
		require.NoError(t, err)
		require.Equal(t, "720p", gjson.GetBytes(body, "resolution").Str)
		require.Equal(t, strconv.Itoa(duration), gjson.GetBytes(body, "seconds").Str)
		require.False(t, gjson.GetBytes(body, "mySeconds").Exists())
		require.False(t, gjson.GetBytes(body, "size").Exists())
	}
	for _, resolution := range []string{"unsupported"} {
		_, err := (thirdPartyVideo{}).Encode(VideoGenerate, map[string]any{
			"model": "plain-model", "prompt": "quiet mountain", "duration": 6, "resolution": resolution,
		})
		require.ErrorIs(t, err, ErrUnsupported)
	}
}

func TestThirdPartyVideoAdmissionLimits(t *testing.T) {
	input := []byte("{\"model\":\"public\",\"duration\":45,\"videos\":[\"https://cdn.example/ref.mp4\"]}")
	_, err := PricedVideoInput(input, "opaque")
	require.ErrorIs(t, err, ErrUnsupported)
	rules := ParseThirdPartyVideoRules("opaque")
	require.True(t, rules.CanExtendDuration())
	rules.MaxSeconds = 45
	priced, err := rules.PricedInput(input)
	require.NoError(t, err)
	require.Equal(t, int64(45), gjson.GetBytes(priced, "duration").Int())
	for _, id := range []string{"model-15s", "yb-seedance-2.6", "hailuo", "vendor-12s-gz"} {
		require.False(t, ParseThirdPartyVideoRules(id).CanExtendDuration())
	}
	_, err = PricedVideoInput(input, "vendor/opaque-nv")
	require.ErrorContains(t, err, "does not accept reference videos")
	_, err = PricedVideoInput(input, "vendor/opaque-2img")
	require.ErrorContains(t, err, "at least 2")
	_, err = (thirdPartyVideo{}).Encode(VideoGenerate, map[string]any{"model": "opaque", "prompt": strings.Repeat("中", 18001), "duration": 8})
	require.ErrorContains(t, err, "prompt")
}
