package gateway

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/stretchr/testify/require"
)

func TestWriteCanonicalSeedJSONMatchesNormalizeCompatSeedJSON(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		raw    string
		wantOK bool
	}{
		{"empty", "", true},
		{"plain_string", `"hello world"`, true},
		{"html_and_unicode_string", `"a<b&c>\u003c\u2028\u2029中文\n\t\"\\"`, true},
		{"numbers", `[0, -0, 1.0, 1e2, -3.5e-2, 42]`, true},
		{"literals", `[true, false, null]`, true},
		{"sorted_object", `{"z": 1, "a": {"d": true, "b": "val"}, "m": [3, 2, 1]}`, true},
		{"escaped_keys", `{"\u0062": 1, "a<b": 2, "a": 3}`, true},
		{"image_content_array", `[{"type":"input_text","text":"describe"},{"type":"input_image","image_url":"data:image/jpeg;base64,AAAA+/=="}]`, true},
		{"duplicate_keys_fallback", `{"a": 1, "a": 2}`, false},
		{"duplicate_key_bad_first_fallback", `{"a": 1.2.3, "a": 2}`, false},
		{"trailing_comma_fallback", `{"a": 1,}`, false},
		{"invalid_number_fallback", `[01]`, false},
		{"overflow_number_fallback", `[1e999]`, false},
		{"truncated_fallback", `{"a": "abc`, false},
		{"trailing_garbage_fallback", `{"a":1} extra`, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			ok := gatewayprotocol.WriteCanonicalSeedJSON(&buf, tc.raw)
			require.Equal(t, tc.wantOK, ok)
			if ok {
				want := gatewayprotocol.NormalizeCompatSeedJSONDecoded(json.RawMessage(tc.raw))
				require.Equal(t, want, gatewayprotocol.NormalizeCompatSeedJSON(json.RawMessage(tc.raw)))
				require.Equal(t, want, buf.String())
			}
		})
	}
}

func TestWriteCanonicalSeedJSONDeepObjectExceedsScanBudget(t *testing.T) {
	t.Parallel()

	// 深层嵌套对象包裹大字符串应及时触发重扫预算上限，避免平方级扫描放大。
	const depth = 128
	var b strings.Builder
	for i := 0; i < depth; i++ {
		_, _ = b.WriteString(`{"a":`)
	}
	_ = b.WriteByte('"')
	_, _ = b.WriteString(strings.Repeat("A", 128<<10))
	_ = b.WriteByte('"')
	for i := 0; i < depth; i++ {
		_ = b.WriteByte('}')
	}

	var out bytes.Buffer
	require.False(t, gatewayprotocol.WriteCanonicalSeedJSON(&out, b.String()))

	// 深层嵌套对象包裹大段空白同样触发预算上限。
	var ws strings.Builder
	for i := 0; i < depth; i++ {
		_, _ = ws.WriteString(`{"a":`)
	}
	_ = ws.WriteByte('1')
	_, _ = ws.WriteString(strings.Repeat(" ", 128<<10))
	for i := 0; i < depth; i++ {
		_ = ws.WriteByte('}')
	}
	out.Reset()
	require.False(t, gatewayprotocol.WriteCanonicalSeedJSON(&out, ws.String()))
}
