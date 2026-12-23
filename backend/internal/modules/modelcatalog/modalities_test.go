package modelcatalog

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNormalizeMIMEInputModalities(t *testing.T) {
	for _, tc := range []struct{ raw, want string }{
		{`["TEXT/plain","image/png","image/jpeg"," Audio/wav ","text"]`, `["text","image","audio"]`},
		{`[]`, `[]`},
		{`["text","video"]`, `["text","video"]`},
	} {
		out := Normalize(Descriptor{"input_modalities": json.RawMessage(tc.raw)}, "alias")
		require.JSONEq(t, tc.want, string(out["input_modalities"]))
	}
}
