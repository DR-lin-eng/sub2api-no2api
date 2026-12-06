//go:build unit

package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"testing"
	"time"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/stretchr/testify/require"
)

type syncStartupRemote struct {
	PricingRemoteClient
	body             []byte
	started, release chan struct{}
}

func (r *syncStartupRemote) FetchHashText(ctx context.Context, _ string) (string, error) {
	close(r.started)
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case <-r.release:
	}
	sum := sha256.Sum256(r.body)
	return hex.EncodeToString(sum[:]), nil
}

func (r *syncStartupRemote) FetchPricingJSON(context.Context, string) ([]byte, error) {
	return r.body, nil
}

func TestSyncPricingStartupUsesLocalCardAndJoinsRemoteWorker(t *testing.T) {
	remote := &syncStartupRemote{body: []byte(`{"fixture":{"input_cost_per_token":0.000001,"output_cost_per_token":0.000002}}`), started: make(chan struct{}), release: make(chan struct{})}
	cfg := &config.Config{Pricing: config.PricingConfig{DataDir: t.TempDir(), RemoteURL: "https://fixture.invalid/pricing.json", HashURL: "https://fixture.invalid/pricing.sha256"}}
	svc := appbilling.NewPricingService(cfg, remote)
	require.NoError(t, os.WriteFile(svc.GetPricingFilePath(), remote.body, 0600))
	initialized := make(chan error, 1)
	go func() { initialized <- svc.Initialize() }()
	released := false
	defer func() {
		if !released {
			close(remote.release)
		}
		svc.Stop()
	}()
	select {
	case err := <-initialized:
		require.NoError(t, err)
	case <-time.After(time.Second):
		t.Fatal("local pricing startup waited for remote hash")
	}
	select {
	case <-remote.started:
	case <-time.After(time.Second):
		t.Fatal("startup hash was not scheduled")
	}
	require.NotNil(t, svc.GetModelPricing("fixture"))
	close(remote.release)
	released = true
}

func TestSyncConservativeSSEFastPath(t *testing.T) {
	require.False(t, gatewaycore.SseEventNeedsJSONParse("content_block_delta", []byte(`{"type":"content_block_delta","delta":{"type":"text_delta","text":"x"}}`), false, false))
	for _, raw := range []string{`{"type":"content_block_delta","us\u0061ge":{"output_tokens":3}}`, `{"type":"error","error":{"type":"overloaded_error"}}`, `{"type":"content_block_delta","usage":{"output_tokens":3}}`} {
		require.True(t, gatewaycore.SseEventNeedsJSONParse("content_block_delta", []byte(raw), false, false), raw)
	}
}

func TestSyncPerTurnBetaKeepsControlMessage(t *testing.T) {
	body := []byte(`{"messages":[{"role":"system","content":[],"output_config":{"effort":"high"}},{"role":"user","content":"hello"}],"output_config":{"effort":"low"}}`)
	preserved, changed := gatewayprotocol.StripAnthropicMessageOutputConfigUnlessBeta(body, "per-turn-control-2026-07-01")
	require.False(t, changed)
	require.Equal(t, body, preserved)
	_, changed = gatewayprotocol.StripAnthropicMessageOutputConfigUnlessBeta(body, "")
	require.True(t, changed)
}
