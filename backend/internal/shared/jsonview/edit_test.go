package jsonview

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestApplyValidatesOriginalRanges(t *testing.T) {
	body := []byte(`{"a":1,"b":2}`)
	root := ParseRaw(body)
	a, ok := NewEdit(root.Get("a"), "111")
	require.True(t, ok)
	b, ok := NewEdit(root.Get("b"), "22")
	require.True(t, ok)
	_, ok = NewEdit(root, "null")
	require.False(t, ok)
	got, ok := Apply(body, []Edit{b, a})
	require.True(t, ok)
	require.Equal(t, `{"a":111,"b":22}`, string(got))
	require.Equal(t, `{"a":1,"b":2}`, string(body))
	_, ok = Apply(body, []Edit{a, a})
	require.False(t, ok)
	_, ok = Apply([]byte(`{"a":3,"b":4}`), []Edit{a})
	require.False(t, ok)
}
