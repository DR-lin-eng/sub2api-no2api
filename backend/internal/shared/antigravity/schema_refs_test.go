package antigravity

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCleanJSONSchemaStopsSelfReferentialRef(t *testing.T) {
	schema := map[string]any{
		"type": "object",
		"$defs": map[string]any{
			"Node": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"next": map[string]any{"$ref": "#/$defs/Node"},
				},
			},
		},
		"$ref": "#/$defs/Node",
	}

	require.NotPanics(t, func() { CleanJSONSchema(schema) })
	cleaned := CleanJSONSchema(schema)
	properties, ok := cleaned["properties"].(map[string]any)
	require.True(t, ok)
	next, ok := properties["next"].(map[string]any)
	require.True(t, ok)
	require.Empty(t, next)
}

func TestCleanJSONSchemaStopsMutuallyRecursiveRefs(t *testing.T) {
	schema := map[string]any{
		"$defs": map[string]any{
			"A": map[string]any{"type": "object", "properties": map[string]any{
				"b": map[string]any{"$ref": "#/$defs/B"},
			}},
			"B": map[string]any{"type": "object", "properties": map[string]any{
				"a": map[string]any{"$ref": "#/$defs/A"},
			}},
		},
		"$ref": "#/$defs/A",
	}

	require.NotPanics(t, func() { CleanJSONSchema(schema) })
	cleaned := CleanJSONSchema(schema)
	a, ok := cleaned["properties"].(map[string]any)
	require.True(t, ok)
	b, ok := a["b"].(map[string]any)
	require.True(t, ok)
	bProperties, ok := b["properties"].(map[string]any)
	require.True(t, ok)
	cycle, ok := bProperties["a"].(map[string]any)
	require.True(t, ok)
	require.Empty(t, cycle)
}
