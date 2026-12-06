package testutil

import (
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

func WritePricingFile(t *testing.T, path, body string) {
	t.Helper()
	require.NoError(t, os.WriteFile(path, []byte(body), 0o644))
}
