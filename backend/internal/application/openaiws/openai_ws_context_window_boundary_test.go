//go:build unit

package openaiws

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestNormalizeOpenAIWSContextWindowBoundary(t *testing.T) {
	t.Parallel()
	normalize := func(payload []byte, previous string) ([]byte, openAIWSContextWindowBoundary, error) {
		return NormalizeOpenAIWSContextWindowBoundary(payload, OpenAIWSPayloadCodexWindowID(payload), previous)
	}

	t.Run("same_window_keeps_previous_response_id", func(t *testing.T) {
		payload := []byte(`{"type":"response.create","previous_response_id":"resp_old","client_metadata":{"x-codex-window-id":"window-a"}}`)
		updated, boundary, err := normalize(payload, "window-a")
		require.NoError(t, err)
		require.False(t, boundary.Changed)
		require.Equal(t, "window-a", boundary.WindowID)
		require.Equal(t, "resp_old", gjson.GetBytes(updated, "previous_response_id").String())
	})

	t.Run("new_window_drops_previous_response_id", func(t *testing.T) {
		payload := []byte(`{"type":"response.create","previous_response_id":"resp_old","client_metadata":{"x-codex-window-id":"window-b"}}`)
		updated, boundary, err := normalize(payload, "window-a")
		require.NoError(t, err)
		require.True(t, boundary.Changed)
		require.True(t, boundary.PreviousResponseIDRemoved)
		require.Equal(t, "window-b", boundary.WindowID)
		require.False(t, gjson.GetBytes(updated, "previous_response_id").Exists())
	})

	t.Run("new_window_without_previous_response_id_still_marks_boundary", func(t *testing.T) {
		payload := []byte(`{"type":"response.create","client_metadata":{"x-codex-window-id":"window-b"}}`)
		updated, boundary, err := normalize(payload, "window-a")
		require.NoError(t, err)
		require.True(t, boundary.Changed)
		require.False(t, boundary.PreviousResponseIDRemoved)
		require.Equal(t, string(payload), string(updated))
	})

	t.Run("embedded_turn_metadata_is_fallback", func(t *testing.T) {
		payload := []byte(`{"type":"response.create","previous_response_id":"resp_old","client_metadata":{"x-codex-turn-metadata":"{\"window_id\":\"window-b\"}"}}`)
		updated, boundary, err := normalize(payload, "window-a")
		require.NoError(t, err)
		require.True(t, boundary.Changed)
		require.True(t, boundary.PreviousResponseIDRemoved)
		require.Equal(t, "window-b", boundary.WindowID)
		require.False(t, gjson.GetBytes(updated, "previous_response_id").Exists())
	})

	t.Run("first_turn_or_missing_window_is_not_a_boundary", func(t *testing.T) {
		payload := []byte(`{"type":"response.create","previous_response_id":"resp_old","client_metadata":{"x-codex-window-id":"window-b"}}`)
		_, boundary, err := normalize(payload, "")
		require.NoError(t, err)
		require.False(t, boundary.Changed)
		_, boundary, err = normalize([]byte(`{"type":"response.create","previous_response_id":"resp_old"}`), "window-a")
		require.NoError(t, err)
		require.False(t, boundary.Changed)
	})
}
