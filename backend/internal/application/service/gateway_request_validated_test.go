//go:build unit

package service

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParseGatewayRequestValidatedMatchesValidatedParse(t *testing.T) {
	bodies := []string{
		`{"model":"gpt-5.5","stream":true,"input":[{"role":"user","content":"hi"}],"metadata":{"user_id":"u"}}`,
		`{"model":"gpt-5.5","messages":[{"role":"user","content":"hi"}],"max_tokens":12,"stream":false}`,
		`{"metadata":"x","metadata":{"user_id":"second"},"model":"gpt-5.5"}`,
	}
	for _, protocol := range []string{"responses", "chat_completions"} {
		for _, body := range bodies {
			want, err := ParseGatewayRequest(NewRequestBodyRef([]byte(body)), protocol)
			require.NoError(t, err)
			got, err := ParseGatewayRequestValidated(NewRequestBodyRef([]byte(body)), protocol)
			require.NoError(t, err)
			require.Equal(t, want.Model, got.Model)
			require.Equal(t, want.Stream, got.Stream)
			require.Equal(t, want.MetadataUserID, got.MetadataUserID)
			require.Equal(t, want.MaxTokens, got.MaxTokens)
			require.Equal(t, want.inputRange, got.inputRange)
			require.Equal(t, want.messagesRange, got.messagesRange)
		}
	}
	_, err := ParseGatewayRequest(NewRequestBodyRef([]byte(`{"model":`)), "responses")
	require.Error(t, err)
}

func TestImageGenerationIntentValidatedMatchesValidatedVariant(t *testing.T) {
	bodies := []string{
		`{"model":"gpt-5.5","input":"draw"}`,
		`{"model":"gpt-5.5","tools":[{"type":"image_generation"}]}`,
		`{"model":"gpt-5.5","tools":[{"type":"namespace","name":"image_gen"}]}`,
		`{"model":"gpt-image-2","input":"x"}`,
		`{"model":"gpt-5.5","tool_choice":{"type":"image_generation"}}`,
		`{"model":"gpt-5.5","tools":[{"type":"\u0069mage_generation"}]}`,
	}
	for _, platform := range []string{PlatformOpenAI, PlatformGrok} {
		for _, body := range bodies {
			require.Equal(t,
				IsImageGenerationIntentForPlatform("/v1/responses", "gpt-5.5", []byte(body), platform),
				IsImageGenerationIntentForPlatformValidated("/v1/responses", "gpt-5.5", []byte(body), platform),
				"%s %s", platform, body)
		}
	}
}

func TestOpenAIToolSchemaRegexPrefilter(t *testing.T) {
	plain := []byte(`{"input":"use the pattern (a|b) here","tools":[{"parameters":{"type":"object","properties":{"id":{"type":"string","pattern":"^[a-z]+$"}}}}]}`)
	got, changed, err := sanitizeOpenAIResponsesToolSchemaPatterns(plain)
	require.NoError(t, err)
	require.False(t, changed)
	require.Equal(t, plain, got)
	require.False(t, openAIToolSchemaBodyMayContainUnsupportedRegex(plain))

	for _, body := range []string{
		`{"tools":[{"parameters":{"pattern":"(?=x)"}}]}`,
		`{"tools":[{"parameters":{"pattern":"\\p{L}"}}]}`,
		`{"tools":[{"parameters":{"pattern":"\u0028?=x)"}}]}`,
		`{"tools":[{"parameters":{"pattern":"(\u003f=x)"}}]}`,
		`{"tools":[{"parameters":{"pattern":"\u005cR"}}]}`,
	} {
		got, changed, err := sanitizeOpenAIResponsesToolSchemaPatterns([]byte(body))
		require.NoError(t, err)
		require.True(t, changed, body)
		require.Contains(t, string(got), `".*"`)
	}
}

var openAIToolSchemaPrefilterResult []byte

func BenchmarkOpenAIToolSchemaPatternsPlainPatterns(b *testing.B) {
	tools := strings.Repeat(`{"type":"function","name":"f","parameters":{"type":"object","properties":{"id":{"type":"string","pattern":"^[a-z0-9_-]+$"}}}},`, 200)
	body := []byte(`{"model":"gpt-5.5","input":"` + strings.Repeat("describe (a) pattern ", 40000) + `","tools":[` + strings.TrimSuffix(tools, ",") + `]}`)
	b.SetBytes(int64(len(body)))
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		openAIToolSchemaPrefilterResult, _, _ = sanitizeOpenAIResponsesToolSchemaPatterns(body)
	}
}
