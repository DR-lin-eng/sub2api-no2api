package gemini

import (
	"github.com/stretchr/testify/require"
	"strings"
	"testing"
)

func TestGeminiModelsQueryPreservesOpaqueCursorAndOnlyAllowedFields(t *testing.T) {
	q, err := ParseGeminiListModelsQuery("50", "cursor+/= &key=secret")
	require.NoError(t, err)
	values, err := q.toURLValues()
	require.NoError(t, err)
	require.Equal(t, "50", values.Get("pageSize"))
	require.Equal(t, "cursor+/= &key=secret", values.Get("pageToken"))
	require.Len(t, values, 2)
	require.Empty(t, values.Get("key"))
	for _, tc := range [][2]string{{"-1", ""}, {"abc", ""}, {"1", "bad\n"}, {"0", strings.Repeat("x", 4097)}} {
		_, err = ParseGeminiListModelsQuery(tc[0], tc[1])
		require.Error(t, err)
	}
}
