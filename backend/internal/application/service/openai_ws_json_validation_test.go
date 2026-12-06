package service

import (
	"encoding/json"
	"testing"

	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	"github.com/stretchr/testify/require"
)

func FuzzOpenAIWSJSONValidation(f *testing.F) {
	for _, seed := range []string{`{"type":"response.created"}`, `{"type":"a"}{"type":"b"}`, `{"type":"x"}bad`, ``, `null`, `[]`, "0  \f", "\v0", "\u00a0{}\u2003"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		if len(raw) > 64<<10 {
			return
		}
		body := []byte(raw)
		wantDocs, wantRepaired := gatewaycore.SplitOpenAIConcatenatedJSONDocuments(body)
		wantValid := wantRepaired || json.Valid(body)
		documents, repaired, valid := gatewaycore.PrepareOpenAIWSJSONDocuments(body)
		require.Equal(t, wantRepaired, repaired)
		require.Equal(t, wantDocs, documents)
		require.Equal(t, wantValid, valid)
	})
}
