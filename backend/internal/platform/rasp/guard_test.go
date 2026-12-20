package rasp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/ctxkey"
	"github.com/stretchr/testify/require"
)

func TestGuardModesAndRedaction(t *testing.T) {
	var log bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&log, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	const marker = "never-emit-this-secret"
	ctx := context.WithValue(t.Context(), ctxkey.RequestID, marker)
	for _, mode := range []Mode{Off, Audit, Block} {
		log.Reset()
		g := New(mode, false)
		require.Equal(t, mode, g.Snapshot().Mode)
		err := g.CheckSQL(ctx, "SELECT '"+marker+"'; SELECT 2")
		if mode == Block {
			require.ErrorIs(t, err, ErrBlocked)
			require.NotContains(t, err.Error(), marker)
		} else {
			require.NoError(t, err)
		}
		if mode == Off {
			require.Empty(t, g.Snapshot().Rules)
			require.Empty(t, log.String())
			continue
		}
		require.NotContains(t, log.String(), marker)
		require.NotContains(t, log.String(), "SELECT")
		var event map[string]any
		require.NoError(t, json.Unmarshal(log.Bytes(), &event))
		require.Equal(t, "rasp_event", event["msg"])
		require.Equal(t, "sql.multiple_statements", event["rule"])
		require.Equal(t, map[Mode]string{Audit: "observe", Block: "block"}[mode], event["action"])
		require.Equal(t, requestRef(ctx), event["request_ref"])
		require.Len(t, requestRef(ctx), 16)
		snapshot, err := json.Marshal(g.Snapshot())
		require.NoError(t, err)
		require.NotContains(t, string(snapshot), marker)
		require.NotContains(t, string(snapshot), requestRef(ctx))
	}
	require.Empty(t, requestRef(context.WithValue(ctx, ctxkey.RequestID, strings.Repeat("x", 200))))
}

func TestGuardConcurrentCountersAndThrottle(t *testing.T) {
	var log bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&log, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	g := New(Block, false)
	const workers = 16
	const iterations = 1000
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for i := range iterations {
				if !errors.Is(g.CheckSQL(t.Context(), "SELECT 1; SELECT 2"), ErrBlocked) {
					t.Error("throttling must never suppress enforcement")
					return
				}
				if i%100 == 0 {
					_ = g.Snapshot()
				}
			}
		})
	}
	wg.Wait()
	require.EqualValues(t, workers*iterations, g.rules[sqlMultiple].hits.Load())
	require.Positive(t, g.rules[sqlMultiple].last.Load())
	require.GreaterOrEqual(t, bytes.Count(log.Bytes(), []byte("rasp_event")), 1)
	require.Less(t, bytes.Count(log.Bytes(), []byte("rasp_event")), workers*iterations)
}
