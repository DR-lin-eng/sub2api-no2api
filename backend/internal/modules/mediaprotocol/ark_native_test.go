package mediaprotocol

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func arkNativeFields(t *testing.T, raw string) map[string]any {
	t.Helper()
	var fields map[string]any
	require.NoError(t, json.Unmarshal([]byte(raw), &fields))
	return fields
}

func TestArkNativeVideoTaskValidation(t *testing.T) {
	fields := arkNativeFields(t, `{"model":"my-video","content":[{"type":"text","text":"waves"},
		{"type":"image_url","image_url":{"url":"https://ref.example/a.jpg"},"role":"first_frame"},
		{"type":"image_url","image_url":{"url":"https://ref.example/b.jpg"},"role":"last_frame"},
		{"type":"text","text":"slow"}],"duration":5,"resolution":"720p","ratio":"16:9","generate_audio":true,"seed":7}`)
	prompt, err := ValidateArkNativeVideoTask(fields)
	require.NoError(t, err)
	require.Equal(t, "waves\nslow", prompt)

	for name, raw := range map[string]string{
		"callback":          `{"model":"m","content":[{"type":"text","text":"x"}],"callback_url":"https://hook.example"}`,
		"service tier":      `{"model":"m","content":[{"type":"text","text":"x"}],"service_tier":"flex"}`,
		"frames":            `{"model":"m","content":[{"type":"text","text":"x"}],"frames":121}`,
		"text command":      `{"model":"m","content":[{"type":"text","text":"x --dur 12"}]}`,
		"no text":           `{"model":"m","content":[{"type":"image_url","image_url":{"url":"https://ref.example/a.jpg"}}]}`,
		"empty content":     `{"model":"m","content":[]}`,
		"no model":          `{"content":[{"type":"text","text":"x"}]}`,
		"bad role":          `{"model":"m","content":[{"type":"text","text":"x"},{"type":"image_url","image_url":{"url":"https://ref.example/a.jpg"},"role":"mask"}]}`,
		"private scheme":    `{"model":"m","content":[{"type":"text","text":"x"},{"type":"image_url","image_url":{"url":"file:///etc/passwd"}}]}`,
		"http video":        `{"model":"m","content":[{"type":"text","text":"x"},{"type":"video_url","video_url":{"url":"http://ref.example/a.mp4"},"role":"reference_video"}]}`,
		"extra item field":  `{"model":"m","content":[{"type":"text","text":"x","extra":1}]}`,
		"wrong field type":  `{"model":"m","content":[{"type":"text","text":"x"}],"generate_audio":"yes"}`,
		"string duration":   `{"model":"m","content":[{"type":"text","text":"x"}],"duration":"5"}`,
		"unknown item type": `{"model":"m","content":[{"type":"text","text":"x"},{"type":"draft_task"}]}`,
	} {
		_, err := ValidateArkNativeVideoTask(arkNativeFields(t, raw))
		require.ErrorIs(t, err, ErrUnsupported, name)
	}
}

func TestArkNativeVideoEncodeKeepsContentAndRequiresModeratedPrompt(t *testing.T) {
	fields := arkNativeFields(t, `{"model":"seedance-up","prompt":"waves","content":[{"type":"text","text":"waves"},
		{"type":"video_url","video_url":{"url":"https://ref.example/a.mp4"},"role":"reference_video"}],"duration":5,"resolution":"720p","watermark":false}`)
	body, err := ark{}.Encode(VideoGenerate, fields)
	require.NoError(t, err)
	var out map[string]any
	require.NoError(t, json.Unmarshal(body, &out))
	require.Equal(t, "seedance-up", out["model"])
	require.NotContains(t, out, "prompt")
	require.Len(t, out["content"], 2)
	require.Equal(t, false, out["watermark"])

	fields["prompt"] = "something else"
	_, err = ark{}.Encode(VideoGenerate, fields)
	require.ErrorIs(t, err, ErrUnsupported)
	delete(fields, "prompt")
	_, err = ark{}.Encode(VideoGenerate, fields)
	require.ErrorIs(t, err, ErrUnsupported)
}
