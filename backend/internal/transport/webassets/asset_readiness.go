//go:build embed

package web

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/httpclient"
)

// Only the two built-in origins and the bounded deployment allowlist can
// reach this cache. Prefixes are derived from the embedded build, never Host.
type assetReadiness struct {
	mu      sync.Mutex
	sources map[string]*assetCheck
	probe   func(context.Context, string, string) bool
}

type assetCheck struct {
	checking bool
	usable   bool
	next     time.Time
}

// Never block HTML on a remote request. During the first check use local
// assets. Allow a previously verified build during the next bounded check.
func (a *assetReadiness) ready(prefix, id string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.sources == nil {
		a.sources = make(map[string]*assetCheck)
	}
	state := a.sources[prefix]
	if state == nil {
		state = &assetCheck{}
		a.sources[prefix] = state
	}
	if !state.checking && !time.Now().Before(state.next) {
		state.checking = true
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			success := a.probe(ctx, prefix, id)
			ttl := 30 * time.Second
			if success {
				ttl = 5 * time.Minute
			}
			a.mu.Lock()
			state.usable = success
			state.checking = false
			state.next = time.Now().Add(ttl)
			a.mu.Unlock()
		}()
	}
	return state.usable
}

func verifyAssetBuild(ctx context.Context, prefix, id string) bool {
	client, err := httpclient.GetClient(httpclient.Options{ValidateResolvedIP: true, MaxConnsPerHost: 2, Timeout: 5 * time.Second})
	if err != nil {
		return false
	}
	// Use only the validated transport: no redirects, proxy, or shared cookie jar.
	return checkAssetMarker(ctx, client.Transport, prefix, id)
}

func checkAssetMarker(ctx context.Context, rt http.RoundTripper, prefix, id string) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, prefix+"ready.txt", nil)
	if err != nil {
		return false
	}
	resp, err := rt.RoundTrip(req)
	if err != nil {
		return false
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK || len(resp.Header.Values("Access-Control-Allow-Origin")) != 1 || resp.Header.Get("Access-Control-Allow-Origin") != "*" {
		return false
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 128))
	return err == nil && len(data) < 128 && strings.TrimSpace(string(data)) == id
}
