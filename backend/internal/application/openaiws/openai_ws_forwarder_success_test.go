package openaiws

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLogOpenAIWSBindResponseAccountWarn(t *testing.T) {
	require.NotPanics(t, func() {
		LogOpenAIWSBindResponseAccountWarn(1, 2, "resp_ok", nil)
	})
	require.NotPanics(t, func() {
		LogOpenAIWSBindResponseAccountWarn(1, 2, "resp_err", errors.New("bind failed"))
	})
}

func TestOpenAIWSPayloadString_OnlyAcceptsStringValues(t *testing.T) {
	payload := map[string]any{
		"type":                 nil,
		"model":                123,
		"prompt_cache_key":     " cache-key ",
		"previous_response_id": []byte(" resp_1 "),
	}

	require.Equal(t, "", OpenAIWSPayloadString(payload, "type"))
	require.Equal(t, "", OpenAIWSPayloadString(payload, "model"))
	require.Equal(t, "cache-key", OpenAIWSPayloadString(payload, "prompt_cache_key"))
	require.Equal(t, "resp_1", OpenAIWSPayloadString(payload, "previous_response_id"))
}
