package openaivideo

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/tidwall/gjson"
)

func TestProbeVideoToolAndUnknownToolClassification(t *testing.T) {
	t.Run("stateless single-RTT tools/list positive, negative, pagination, and UserAgent header", func(t *testing.T) {
		tr := &fakeTransport{handle: func(req recordedRequest, index int) *http.Response {
			if req.URL != mcpURL || req.Method != http.MethodPost {
				t.Fatalf("unexpected request: %s %s", req.Method, req.URL)
			}
			if req.Header.Get("User-Agent") != "codex_cli_rs/0.179.0" {
				t.Fatalf("User-Agent = %q, want codex_cli_rs/0.179.0", req.Header.Get("User-Agent"))
			}
			if req.Header.Get("MCP-Protocol-Version") != mcpProtocolVersion {
				t.Fatalf("MCP-Protocol-Version = %q, want %s", req.Header.Get("MCP-Protocol-Version"), mcpProtocolVersion)
			}
			if index == 0 {
				return response(http.StatusOK, "application/json", `{"jsonrpc":"2.0","id":100,"result":{"tools":[{"name":"automations.peek"}],"nextCursor":"page-2"}}`)
			}
			if gjson.Get(req.Body, "params.cursor").String() != "page-2" {
				t.Fatalf("missing cursor on second page: %s", req.Body)
			}
			return response(http.StatusOK, "application/json", `{"jsonrpc":"2.0","id":101,"result":{"tools":[{"name":"video_understanding.video_view"}]}}`)
		}}
		r := newRemote(tr)
		r.UserAgent = "codex_cli_rs/0.179.0"
		ok, err := r.ProbeVideoTool(t.Context())
		if err != nil || !ok {
			t.Fatalf("ProbeVideoTool() = (%v, %v), want (true, nil)", ok, err)
		}
		if len(tr.all()) != 2 {
			t.Fatalf("requests = %d, want 2 paginated tools/list calls", len(tr.all()))
		}

		trMissing := &fakeTransport{handle: func(_ recordedRequest, _ int) *http.Response {
			return response(http.StatusOK, "application/json", `{"jsonrpc":"2.0","id":100,"result":{"tools":[{"name":"automations.peek"}]}}`)
		}}
		okMissing, errMissing := newRemote(trMissing).ProbeVideoTool(t.Context())
		if errMissing != nil || okMissing {
			t.Fatalf("ProbeVideoTool(missing) = (%v, %v), want (false, nil)", okMissing, errMissing)
		}
		if len(trMissing.all()) != 1 {
			t.Fatalf("requests = %d, want 1 stateless tools/list call", len(trMissing.all()))
		}
	})

	t.Run("falls back to stateful initialize handshake and cleans up session", func(t *testing.T) {
		var sawDelete bool
		tr := &fakeTransport{handle: func(req recordedRequest, index int) *http.Response {
			if req.Method == http.MethodDelete {
				sawDelete = true
				return response(http.StatusNoContent, "", "")
			}
			method := gjson.Get(req.Body, "method").String()
			switch {
			case index == 0 && method == "tools/list":
				return response(http.StatusBadRequest, "application/json", `{"error":"session required"}`)
			case method == "initialize":
				return response(http.StatusOK, "application/json", `{"jsonrpc":"2.0","id":0,"result":{"protocolVersion":"2025-06-18"}}`, "Mcp-Session-Id", "sess-probe")
			case method == "notifications/initialized":
				return response(http.StatusNoContent, "", "")
			case method == "tools/list":
				return response(http.StatusOK, "application/json", `{"jsonrpc":"2.0","id":100,"result":{"tools":[{"name":"video_understanding.video_view"}]}}`)
			default:
				t.Fatalf("unexpected request #%d: method=%s body=%s", index, method, req.Body)
				return nil
			}
		}}
		ok, err := newRemote(tr).ProbeVideoTool(t.Context())
		if err != nil || !ok || !sawDelete {
			t.Fatalf("ProbeVideoTool(fallback) = (%v, %v), sawDelete=%v", ok, err, sawDelete)
		}
	})

	t.Run("probe 429 is normalized to pre-upload status error for failover", func(t *testing.T) {
		tr := &fakeTransport{handle: func(_ recordedRequest, _ int) *http.Response {
			return response(http.StatusTooManyRequests, "application/json", `{"error":"rate_limited"}`)
		}}
		_, err := newRemote(tr).ProbeVideoTool(t.Context())
		statusErr, ok := errors.AsType[UpstreamStatusError](err)
		if !ok || !statusErr.BeforeUpload() || statusErr.StatusCode() != http.StatusTooManyRequests {
			t.Fatalf("ProbeVideoTool(429) = %#v, want BeforeUpload 429", err)
		}
	})

	t.Run("View classifies -32001 Unknown tool as account-neutral ErrVideoToolUnsupported", func(t *testing.T) {
		tr := &fakeTransport{handle: mcpHandler(t, func() *http.Response {
			return response(http.StatusOK, "text/event-stream", "event: message\ndata: "+`{"jsonrpc":"2.0","id":1,"error":{"code":-32001,"message":"Unknown tool","data":{"name":"video_understanding.video_view"}}}`+"\n\n")
		})}
		_, err := newRemote(tr).View(t.Context(), "sediment://file_abc", 0, 1, 1)
		if !errors.Is(err, ErrVideoToolUnsupported) {
			t.Fatalf("View(-32001) = %v, want ErrVideoToolUnsupported", err)
		}
		if !IsAccountNeutralError(err) || !errors.Is(VideoFailure(t.Context(), err), ErrVideoToolUnsupported) {
			t.Fatalf("ErrVideoToolUnsupported must be account-neutral and preserved by VideoFailure")
		}

		// A generic MCP internal error (-32603) must NOT be misclassified as ErrVideoToolUnsupported.
		trInternal := &fakeTransport{handle: mcpHandler(t, func() *http.Response {
			return response(http.StatusOK, "application/json", `{"jsonrpc":"2.0","id":1,"error":{"code":-32603,"message":"Internal error"}}`)
		})}
		_, errInternal := newRemote(trInternal).View(t.Context(), "sediment://file_abc", 0, 1, 1)
		if errInternal == nil || errors.Is(errInternal, ErrVideoToolUnsupported) {
			t.Fatalf("View(-32603) = %v, want non-ErrVideoToolUnsupported error", errInternal)
		}
	})

	t.Run("handles >1 MiB tools/list workspace catalogs with WorkingLease accounting and does not double-retry 403 or 502", func(t *testing.T) {
		largeDesc := strings.Repeat("x", 1500*1024) // ~1.5 MiB > old 1 MiB maxJSONResponseBytes
		largePayload := `{"jsonrpc":"2.0","id":100,"result":{"tools":[{"name":"slack.search","description":"` + largeDesc + `"},{"name":"video_understanding.video_view"}]}}`

		store := NewStore()
		lease := store.NewWorkingLease()
		ctx := WithWorkingLease(t.Context(), lease)

		trLarge := &fakeTransport{handle: func(_ recordedRequest, _ int) *http.Response {
			return response(http.StatusOK, "application/json", largePayload)
		}}
		supported, err := newRemote(trLarge).ProbeVideoTool(ctx)
		if err != nil || !supported {
			t.Fatalf("ProbeVideoTool(1.5 MiB) = (%v, %v), want (true, nil)", supported, err)
		}
		if used := store.WorkingUsed(); used != 0 {
			t.Fatalf("WorkingUsed after ProbeVideoTool = %d, want 0", used)
		}

		// Tight WorkingLease must reject oversized tools/list without falling back to a second initialize call.
		store.maxWorking = 256 << 10
		trTight := &fakeTransport{handle: func(_ recordedRequest, _ int) *http.Response {
			return response(http.StatusOK, "application/json", largePayload)
		}}
		if _, errTight := newRemote(trTight).ProbeVideoTool(ctx); !errors.As(errTight, new(MemoryLimitError)) {
			t.Fatalf("ProbeVideoTool(tight working budget) = %#v, want MemoryLimitError", errTight)
		}
		if len(trTight.all()) != 1 {
			t.Fatalf("tight working budget made %d requests, want 1", len(trTight.all()))
		}
		if used := store.WorkingUsed(); used != 0 {
			t.Fatalf("WorkingUsed after rejected ProbeVideoTool = %d, want 0", used)
		}
		lease.ReleaseAll()

		for _, code := range []int{http.StatusForbidden, http.StatusBadGateway} {
			trStatus := &fakeTransport{handle: func(_ recordedRequest, _ int) *http.Response {
				return response(code, "application/json", `{"error":"blocked"}`)
			}}
			if _, errStatus := newRemote(trStatus).ProbeVideoTool(t.Context()); errStatus == nil {
				t.Fatalf("ProbeVideoTool(%d) = nil, want error", code)
			}
			if len(trStatus.all()) != 1 {
				t.Fatalf("ProbeVideoTool(%d) made %d requests, want 1 (no initialize retry)", code, len(trStatus.all()))
			}
		}
	})
}

func TestProbeVideoToolIncompletePagesNotNegative(t *testing.T) {
	for _, cursor := range []string{"repeated", "distinct", "oversized"} {
		tr := &fakeTransport{handle: func(_ recordedRequest, i int) *http.Response {
			value := cursor
			if cursor == "distinct" {
				value = fmt.Sprint(i)
			}
			if cursor == "oversized" {
				value = strings.Repeat("x", maxToolsListCursorBytes+1)
			}
			return response(200, "application/json", fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"result":{"tools":[],"nextCursor":%q}}`, 100+i, value))
		}}
		ok, err := newRemote(tr).ProbeVideoTool(t.Context())
		if err == nil || errors.Is(err, ErrVideoToolUnsupported) || ok || len(tr.all()) > maxToolsListPages {
			t.Fatalf("%s: %v", cursor, err)
		}
	}
}

func BenchmarkVideoToolList(b *testing.B) {
	raw := []byte(`{"tools":[` + strings.Repeat(`{"name":"another","description":"`+strings.Repeat("x", 1024)+`"},`, 1500) + `{"name":"video_understanding.video_view"}]}`)
	b.Run("array", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if !gjson.ValidBytes(raw) {
				b.Fatal("malformed tools/list")
			}
			found := false
			for _, tool := range gjson.ParseBytes(raw).Get("tools").Array() {
				if tool.Get("name").Str == videoViewTool {
					found = true
					break
				}
			}
			if !found {
				b.Fatal("missing tool")
			}
		}
	})
	b.Run("scan", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			found, _, err := videoToolPage(raw)
			if !found || err != nil {
				b.Fatal(err)
			}
		}
	})
}
