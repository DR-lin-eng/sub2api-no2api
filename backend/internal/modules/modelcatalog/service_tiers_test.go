package modelcatalog

import (
	"encoding/json"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestServiceTiersIntersectByID(t *testing.T) {
	first := json.RawMessage(`[{"id":"priority","name":"Fast","description":"first"},{"id":"ultrafast","name":"Ultra"}]`)
	second := json.RawMessage(`[{"id":"priority","name":"Priority"}]`)
	got, declared := IntersectServiceTiers([]json.RawMessage{first, second})
	require.True(t, declared)
	require.JSONEq(t, `[{"id":"priority","name":"Fast","description":"first"}]`, string(got))
	for _, raw := range []json.RawMessage{nil, json.RawMessage(`[]`), json.RawMessage(`null`), json.RawMessage(`{}`), json.RawMessage(`[{"name":"missing id"}]`)} {
		got, declared = IntersectServiceTiers([]json.RawMessage{first, raw})
		require.True(t, declared)
		require.JSONEq(t, `[]`, string(got))
	}
	normalized := Normalize(Descriptor{"service_tiers": first}, "model")
	require.JSONEq(t, string(first), string(normalized["service_tiers"]))
}
