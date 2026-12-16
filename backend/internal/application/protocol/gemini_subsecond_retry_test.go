//go:build unit

package protocol

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestGeminiSubsecondRetryHintRoundsUp(t *testing.T) {
	body := []byte(`{"error":{"message":"Please retry in 500ms."}}`)
	reset := parseGeminiSubsecondRetryResetTimeAt(body, time.Unix(100, 900_000_000))
	require.NotNil(t, reset)
	require.EqualValues(t, 102, *reset)
	retry := ParseGeminiRateLimitResetTime([]byte(`{"error":{"message":"Please retry in 0.5s."}}`))
	require.NotNil(t, retry)
	require.Nil(t, ParseGeminiSubsecondRetryResetTime([]byte(`{"error":{"message":"retry now"}}`)))
}
