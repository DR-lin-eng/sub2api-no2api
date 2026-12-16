package usecase

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestGenerateRechargeCodeIsOpaqueAndUnpredictable(t *testing.T) {
	first, err := generateRechargeCode()
	require.NoError(t, err)
	second, err := generateRechargeCode()
	require.NoError(t, err)
	require.NotEqual(t, first, second)
	require.True(t, strings.HasPrefix(first, "PAY-"))
	require.Len(t, first, len("PAY-")+26)
	require.LessOrEqual(t, len(first), 32)
	require.NotContains(t, first, "1-")
}
