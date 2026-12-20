package openaiws

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/rasp"
	coderws "github.com/coder/websocket"
	"github.com/stretchr/testify/require"
)

func TestRASPWebSocketHandshakeAndFrames(t *testing.T) {
	old := rasp.Current()
	t.Cleanup(func() { rasp.Install(old) })
	var reached atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reached.Add(1)
		conn, err := coderws.Accept(w, r, nil)
		if err != nil {
			t.Error(err)
			return
		}
		defer func() { _ = conn.CloseNow() }()
		kind, body, err := conn.Read(r.Context())
		if err == nil {
			err = conn.Write(r.Context(), kind, body)
		}
		if err != nil {
			t.Error(err)
		}
	}))
	defer server.Close()
	target := "ws" + strings.TrimPrefix(server.URL, "http") + "/v1/responses"
	for _, tc := range []struct {
		mode    rasp.Mode
		private bool
	}{
		{rasp.Block, false}, {rasp.Audit, false}, {rasp.Block, true}, {rasp.Off, false},
	} {
		rasp.Install(rasp.New(tc.mode, tc.private))
		ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
		defer cancel()
		client, _, _, err := NewDefaultOpenAIWSClientDialer().Dial(ctx, target, nil, "")
		if tc.mode == rasp.Block && !tc.private {
			require.ErrorIs(t, err, rasp.ErrBlocked)
			require.Zero(t, reached.Load())
			continue
		}
		require.NoError(t, err)
		const text = "SELECT 1; SELECT 2 and http://localhost in a prompt"
		require.NoError(t, client.WriteJSON(ctx, map[string]string{"input": text}))
		frame, err := client.ReadMessage(ctx)
		require.NoError(t, err)
		require.JSONEq(t, `{"input":"`+text+`"}`, string(frame))
		_ = client.Close()
	}
	require.EqualValues(t, 3, reached.Load())
}
