//go:build unit

package accounts

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAntigravityConnectionTestModel(t *testing.T) {
	t.Parallel()

	require.Equal(t, defaultAntigravityTestModel, antigravityConnectionTestModel(""))
	require.Equal(t, "gemini-3.1-pro-preview", antigravityConnectionTestModel("gemini-3.1-pro-preview"))
	require.Equal(t, defaultAntigravityTestModel, antigravityConnectionTestModel("  "))
}
