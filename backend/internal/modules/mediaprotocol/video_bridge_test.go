package mediaprotocol

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestVideoBridgeArkToVideos(t *testing.T) {
	const model = "doubao-seedance-2-6-261215"
	body := []byte(`{"model":"movie","prompt":"pan\nright","ratio":"9:16","resolution":"720p","duration":24,
		"content":[{"type":"text","text":"pan"},{"type":"image_url","role":"reference_image","image_url":{"url":"https://ref.example/a"}},
		{"type":"text","text":"right"},{"type":"video_url","role":"reference_video","video_url":{"url":"https://ref.example/b"}},
		{"type":"audio_url","role":"reference_audio","audio_url":{"url":"https://ref.example/c"}}]}`)
	input, err := ArkToVideoInput(body, model)
	require.NoError(t, err)
	require.JSONEq(t, `{"model":"movie","prompt":"pan\nright","aspect_ratio":"9:16","resolution":"720p","duration":24,
		"images":["https://ref.example/a"],"videos":["https://ref.example/b"],"audios":["https://ref.example/c"]}`, string(input))
	priced, err := PricedVideoInput(input, model)
	require.NoError(t, err)
	fields := arkNativeFields(t, string(priced))
	fields["model"] = model
	wire, err := (thirdPartyVideo{}).Encode(VideoGenerate, fields)
	require.NoError(t, err)
	require.JSONEq(t, `{"model":"doubao-seedance-2-6-261215","prompt":"pan\nright","aspect_ratio":"9:16","resolution":"720p","seconds":"24",
		"reference_image_urls":["https://ref.example/a"],"reference_videos":["https://ref.example/b"],"reference_audios":["https://ref.example/c"]}`, string(wire))

	first, err := ArkToVideoInput([]byte(`{"model":"movie","prompt":"p","content":[{"type":"text","text":"p"},
		{"type":"image_url","role":"first_frame","image_url":{"url":"https://ref.example/first"}}]}`), "vendor-10s-gz-720p")
	require.NoError(t, err)
	priced, err = PricedVideoInput(first, "vendor-10s-gz-720p")
	require.NoError(t, err)
	require.Equal(t, int64(10), gjson.GetBytes(priced, "duration").Int())
	require.Equal(t, "https://ref.example/first", gjson.GetBytes(priced, "images.0").Str)
}

func TestVideoBridgeRejectsUnrepresentableArkInput(t *testing.T) {
	const base = `{"model":"movie","prompt":"p","content":[{"type":"text","text":"p"}]`
	for _, extra := range []string{
		`,"duration":-1`, `,"duration":7`, `,"resolution":42`, `,"ratio":"adaptive"`,
		`,"seed":12`, `,"return_last_frame":true`, `,"generate_audio":false`,
		`,"watermark":false`, `,"camera_fixed":true`, `,"output_format":"mov"`,
		`,"prompt":"unmoderated"`, `,"callback_url":"https://ref.example/"`,
	} {
		_, err := ArkToVideoInput([]byte(base+extra+"}"), "vendor-10s-gz")
		require.ErrorIs(t, err, ErrUnsupported, extra)
	}
	for _, media := range []string{
		`{"type":"image_url","role":"first_frame","image_url":{"url":"https://ref.example/a"}},
		{"type":"image_url","role":"last_frame","image_url":{"url":"https://ref.example/b"}}`,
		`{"type":"image_url","image_url":{"url":"data:image/png;base64,YQ=="}}`,
		`{"type":"video_url","role":"reference_video","video_url":{"url":"https://localhost/v"}}`,
		`{"type":"audio_url","role":"reference_audio","audio_url":{"url":"data:audio/wav;base64,YQ=="}}`,
	} {
		_, err := ArkToVideoInput([]byte(strings.TrimSuffix(base, "]")+","+media+"]}"), "vendor")
		require.ErrorIs(t, err, ErrUnsupported, media)
	}
	_, err := ArkToVideoInput(make([]byte, (2<<20)+1), "vendor")
	require.ErrorIs(t, err, ErrUnsupported)
}

func TestVideoBridgeVideosToArk(t *testing.T) {
	const model = "doubao-seedance-2-6-261215"
	body, err := NormalizeVideoInput([]byte(`{"model":"movie","prompt":"pan","seconds":"1","mySeconds":"24",
		"size":"720x1280","reference_image_urls":["https://ref.example/a"],"reference_videos":["https://ref.example/b"],
		"reference_audios":["https://ref.example/c"],"stream":true}`))
	require.NoError(t, err)
	input, err := VideoInputToArk(body, false)
	require.NoError(t, err)
	fields := arkNativeFields(t, string(input))
	require.Equal(t, "movie", fields["model"])
	fields["model"] = model
	wire, err := (ark{}).Encode(VideoGenerate, fields)
	require.NoError(t, err)
	require.JSONEq(t, `{"model":"doubao-seedance-2-6-261215","duration":24,"resolution":"720p","ratio":"9:16",
		"content":[{"type":"text","text":"pan"},{"type":"image_url","role":"reference_image","image_url":{"url":"https://ref.example/a"}},
		{"type":"video_url","role":"reference_video","video_url":{"url":"https://ref.example/b"}},
		{"type":"audio_url","role":"reference_audio","audio_url":{"url":"https://ref.example/c"}}]}`, string(wire))
	for _, first := range []bool{false, true} {
		input, err = VideoInputToArk([]byte(`{"model":"doubao-seedance-2-6-261215","prompt":"p","images":["https://ref.example/a"]}`), first)
		require.NoError(t, err)
		wire, err = (ark{}).Encode(VideoGenerate, arkNativeFields(t, string(input)))
		require.NoError(t, err)
		if first {
			require.Equal(t, "first_frame", gjson.GetBytes(wire, "content.1.role").Str)
			require.Equal(t, "adaptive", gjson.GetBytes(wire, "ratio").Str)
		} else {
			require.Equal(t, "reference_image", gjson.GetBytes(wire, "content.1.role").Str)
			require.Equal(t, "16:9", gjson.GetBytes(wire, "ratio").Str)
		}
	}
}

func TestVideoBridgeRejectsUnrepresentableVideosInput(t *testing.T) {
	for _, extra := range []string{
		`"size":"1280x720","resolution":"1080p"`, `"size":"1280x720","aspect_ratio":"9:16"`,
		`"client_request_id":"request"`, `"quality":"high"`, `"content":[]`, `"seed":7`, `"resolution":"2k"`,
		`"aspect_ratio":"no"`, `"model":"other"`, `"images":["https://ref.example/a"],"first_frame":"https://ref.example/b"`,
	} {
		body, err := NormalizeVideoInput([]byte(`{"model":"movie","prompt":"p",` + extra + "}"))
		if err == nil {
			_, err = VideoInputToArk(body, strings.Contains(extra, "first_frame"))
		}
		require.ErrorIs(t, err, ErrUnsupported, extra)
	}
}

func TestVideoBridgeProxyContractSurvivesTaskLookup(t *testing.T) {
	for _, d := range []Driver{ark{}, thirdPartyVideo{}, ArkForVideos()} {
		raw := strings.Repeat("a", 200)
		id, err := PublicTaskID(d, 99, raw)
		require.NoError(t, err)
		require.LessOrEqual(t, len(id), 255)
		recovered, taskID := Lookup(99, id)
		require.Equal(t, d, recovered)
		require.Equal(t, raw, taskID)
		require.Equal(t, d != (ark{}), ProxiesVideo(recovered))
		other, _ := Lookup(100, id)
		require.Nil(t, other)
	}
	id, err := PublicTaskID(ArkForVideos(), 99, "task")
	require.NoError(t, err)
	other, _ := Lookup(99, strings.Replace(id, "ark_videos", "ark", 1))
	require.Nil(t, other)
	_, err = Select(arkVideosTag)
	require.Error(t, err)
}
