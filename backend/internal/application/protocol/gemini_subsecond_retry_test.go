//go:build unit

package protocol

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestGeminiSubsecondRetryHintRoundsUp(t *testing.T) {
	for _, message := range []string{"Please retry in 500ms."} {
		before := time.Now().Unix()
		reset := ParseGeminiSubsecondRetryResetTime([]byte(`{"error":{"message":"` + message + `"}}`))
		require.NotNil(t, reset)
		require.GreaterOrEqual(t, *reset, before+1)
		require.LessOrEqual(t, *reset, time.Now().Unix()+1)
	}
	retry := ParseGeminiRateLimitResetTime([]byte(`{"error":{"message":"Please retry in 0.5s."}}`))
	require.NotNil(t, retry)
	require.Nil(t, ParseGeminiSubsecondRetryResetTime([]byte(`{"error":{"message":"retry now"}}`)))
}
