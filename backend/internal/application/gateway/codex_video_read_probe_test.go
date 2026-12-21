package gateway

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/openaivideo"
	"github.com/stretchr/testify/require"
)

func TestVideoToolCacheScopeExpiryAndCapacity(t *testing.T) {
	svc := new(OpenAIGatewayService)
	account := &domain.Account{ID: 42, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, Credentials: map[string]any{"plan_type": "Self_Serve-Business", "chatgpt_account_id": "ws-1"}}
	key, ok := videoToolIdentity(account)
	require.True(t, ok)
	require.True(t, key.needsProbe())
	now := time.Now()
	svc.videoTools.store(key, 0, false, now)
	require.True(t, svc.videoToolUnavailable(account))
	slim := *account
	slim.Credentials = map[string]any{"plan_type": "self serve business"}
	slim.Extra = map[string]any{domain.CodexVirtualClientKeyExtraKey: "chatgpt:ws-1"}
	require.True(t, svc.videoToolUnavailable(&slim))
	account.Credentials["chatgpt_account_id"] = "ws-2"
	require.False(t, svc.videoToolUnavailable(account))
	account.Credentials["chatgpt_account_id"] = "ws-1"
	for _, name := range []string{"", "Plus", "ChatGPT Plus", "Pro", "CHATGPT_PRO", "pro-max"} {
		account.Credentials["plan_type"] = name
		k, _ := videoToolIdentity(account)
		require.False(t, k.needsProbe())
		require.False(t, svc.videoToolUnavailable(account))
	}
	_, hit, _ := svc.videoTools.lookup(key, now.Add(15*time.Minute))
	require.False(t, hit)
	svc.videoTools.store(key, 0, true, now)
	supported, hit, _ := svc.videoTools.lookup(key, now.Add(29*time.Minute))
	require.True(t, supported && hit)
	_, hit, _ = svc.videoTools.lookup(key, now.Add(30*time.Minute))
	require.False(t, hit)
	for i := range videoToolCacheSize {
		svc.videoTools.store(videoToolKey{accountID: int64(i + 1)}, 0, true, now)
	}
	require.Len(t, svc.videoTools.entries, videoToolCacheSize)
	require.NotContains(t, svc.videoTools.entries, key)
	require.Contains(t, svc.videoTools.entries, videoToolKey{accountID: 1})
	svc.InvalidateVideoOptInCache()
	svc.videoTools.store(key, 0, false, now)
	require.Empty(t, svc.videoTools.entries)
}

func TestVideoToolProbeSharedRequestCancellationAndInvalidation(t *testing.T) {
	svc := new(OpenAIGatewayService)
	key := videoToolKey{accountID: 34, principal: "ws", plan: "free"}
	started, release := make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	remote := openaivideo.Remote{Token: "fixture", Do: func(r *http.Request) (*http.Response, error) {
		body := `{"jsonrpc":"2.0","id":100,"result":{"tools":[{"name":"video_understanding.video_view"}]}}`
		if calls.Add(1) == 1 {
			close(started)
			select {
			case <-r.Context().Done():
				return nil, r.Context().Err()
			case <-release:
			}
			body = `{"jsonrpc":"2.0","id":100,"result":{"tools":[]}}`
		}
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(body))}, nil
	}}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() { _, _, err := svc.probeVideoTool(ctx, key, remote); done <- err }()
	<-started
	cancel()
	require.ErrorIs(t, <-done, context.Canceled)
	svc.InvalidateVideoOptInCache()
	var wait sync.WaitGroup
	for range 16 {
		wait.Go(func() {
			supported, _, err := svc.probeVideoTool(t.Context(), key, remote)
			if !supported || err != nil {
				t.Errorf("probe result = %t, %v", supported, err)
			}
		})
	}
	wait.Wait()
	close(release)
	require.Eventually(t, func() bool { return len(svc.videoTools.slots) == 0 }, time.Second, time.Millisecond)
	require.Equal(t, int32(2), calls.Load())
	supported, found, _ := svc.videoTools.lookup(key, time.Now())
	require.True(t, found && supported)
	require.Zero(t, svc.VideoStore().WorkingUsed())
}

func TestVideoToolProbeErrorsDoNotPoisonCache(t *testing.T) {
	svc := new(OpenAIGatewayService)
	remote := openaivideo.Remote{Token: "fixture", Do: func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 502, Body: io.NopCloser(strings.NewReader(""))}, nil
	}}
	key := videoToolKey{accountID: 1, plan: "team"}
	_, _, err := svc.probeVideoTool(t.Context(), key, remote)
	require.Error(t, err)
	_, found, _ := svc.videoTools.lookup(key, time.Now())
	require.False(t, found)
}

func BenchmarkVideoToolCacheHit(b *testing.B) {
	svc := new(OpenAIGatewayService)
	key := videoToolKey{accountID: 1, principal: "ws", plan: "team"}
	svc.videoTools.store(key, 0, true, time.Now())
	b.ReportAllocs()
	for b.Loop() {
		ok, _, err := svc.probeVideoTool(b.Context(), key, openaivideo.Remote{})
		if !ok || err != nil {
			b.Fatal(err)
		}
	}
}
