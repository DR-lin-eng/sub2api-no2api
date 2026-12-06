//go:build unit

package protocol

import (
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
