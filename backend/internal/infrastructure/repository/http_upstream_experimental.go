package repository

import (
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/accounttransport"
	platformegress "github.com/DR-lin-eng/sub2api-no2api/internal/platform/egress"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/rasp"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/codexsimulation"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/tlsfingerprint"
	req "github.com/imroc/req/v3"
	reqhttp2 "github.com/imroc/req/v3/http2"
)

func buildCodexExperimentalHTTP2Client(profile *tlsfingerprint.Profile, route platformegress.Route, parsedProxy *url.URL) *req.Client {
	if profile == nil || !profile.RandomizeExtensions || !codexsimulation.CodexExperimentalTransportEnabled() {
		return nil
	}
	// req/v3 owns an HTTP/2 transport that can consume a uTLS connection, unlike
	// net/http's TLSNextProto adapter. IPv6-pool routes still use the existing
	// custom dialer because req/v3 cannot inherit the account-bound dial context.
	if route.Mode == platformegress.ModeIPv6Pool {
		return nil
	}
	client := req.NewClient().
		SetCookieJar(chatgptCookieJar()).
		SetHTTP2SettingsFrame(
			reqhttp2.Setting{ID: reqhttp2.SettingInitialWindowSize, Val: codexExperimentalHTTP2InitialWindow},
			reqhttp2.Setting{ID: reqhttp2.SettingMaxHeaderListSize, Val: codexExperimentalHTTP2MaxHeaders},
		).
		SetHTTP2ConnectionFlow(codexExperimentalHTTP2ConnectionFlow).
		SetHTTP2ReadIdleTimeout(openAIHTTP2ReadIdleTimeout).
		SetHTTP2PingTimeout(openAIHTTP2PingTimeout).
		SetCommonHeaderOrder("host", "content-type", "authorization", "user-agent", "accept", "accept-encoding", "x-codex-routing-hint").
		SetCommonPseudoHeaderOder(":method", ":authority", ":scheme", ":path")
	configureCodexExperimentalTLSHandshake(client, profile)
	if route.Mode == platformegress.ModeExternalProxy && parsedProxy != nil {
		if parsedProxy.Scheme != "http" && parsedProxy.Scheme != "https" {
			return nil
		}
		client.SetProxyURL(parsedProxy.String())
	}
	if g := rasp.Current(); g != nil {
		protectReqDialer(client)
		proxy := client.GetTransport().Proxy
		client.GetTransport().WrapRoundTripFunc(func(rt http.RoundTripper) req.HttpRoundTripFunc {
			return g.WrapProxyTransport(rt, proxy).RoundTrip
		})
	}
	return client
}

func applyCodexExperimentalHeaderOrder(request *http.Request) {
	if request == nil {
		return
	}
	if request.Header == nil {
		request.Header = make(http.Header)
	}
	request.Header[req.HeaderOderKey] = []string{"host", "content-type", "authorization", "user-agent", "accept", "accept-encoding", "x-codex-routing-hint"}
	request.Header[req.PseudoHeaderOderKey] = []string{":method", ":authority", ":scheme", ":path"}
}

func experimentalHTTPClientForRequest(client *req.Client, request *http.Request) *http.Client {
	if client == nil {
		return nil
	}
	base := client.GetClient()
	if base == nil {
		return base
	}
	streamRequest := request != nil && accounttransport.HTTPUpstreamProfileFromContext(request.Context()) == accounttransport.HTTPUpstreamProfileOpenAIStream
	redirectsDisabled := request != nil && accounttransport.HTTPUpstreamRedirectsDisabled(request.Context())
	if !streamRequest && !redirectsDisabled {
		return base
	}

	// req/v3's default http.Client has a 120-second total Timeout. That value is
	// appropriate for short OAuth/token exchanges, but it also includes reading
	// an already-started SSE response body. The experimental Codex transport is
	// selected for model requests as well, so a long Responses stream would be
	// cancelled at exactly two minutes even while the upstream is still sending
	// a valid response. Streaming requests already have request-context,
	// response-header, first-output, and stream-interval guards; remove only the
	// client-wide deadline for that profile. Keep the finite req/v3 timeout for
	// non-streaming requests.
	clone := *base
	if redirectsDisabled {
		clone.CheckRedirect = func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		}
	}
	if streamRequest {
		clone.Timeout = 0
	}
	return &clone
}

func (s *httpUpstreamService) writeCodexExperimentalDiagnostic(req *http.Request, accountID int64, profile *tlsfingerprint.Profile) {
	if s == nil || !codexsimulation.CodexExperimentalTransportEnabled() || s.cfg == nil {
		return
	}
	now := time.Now().UTC()
	s.experimentalDiagMu.Lock()
	defer s.experimentalDiagMu.Unlock()
	if !s.experimentalDiagLast.IsZero() && now.Sub(s.experimentalDiagLast) < time.Minute {
		return
	}
	s.experimentalDiagLast = now
	dir := filepath.Join(strings.TrimSpace(s.cfg.Pricing.DataDir), "plugin-diag")
	if strings.TrimSpace(s.cfg.Pricing.DataDir) == "" || os.MkdirAll(dir, 0o700) != nil {
		return
	}
	path := filepath.Join(dir, "codex-persona.log")
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return
	}
	defer func() { _ = file.Close() }()
	routingHintSeen := req != nil && strings.TrimSpace(req.Header.Get("x-codex-routing-hint")) != ""
	persona := ""
	if req != nil {
		persona = strings.TrimSpace(req.Header.Get("user-agent"))
	}
	if persona == "" && profile != nil {
		persona = profile.Name
	}
	record := map[string]any{
		"ts":                now.Format(time.RFC3339Nano),
		"account_id":        accountID,
		"transport":         "req_v3_http2",
		"routing_hint_seen": routingHintSeen,
		"panic_recovery":    false,
		"persona":           persona,
	}
	raw, err := json.Marshal(record)
	if err != nil {
		return
	}
	_, _ = file.Write(append(raw, '\n'))
}
