//go:build unit

package accounts

import (
	fmt "fmt"
	io "io"
	http "net/http"
	httptest "net/http/httptest"
	url "net/url"
	strings "strings"
	sync "sync"
	testing "testing"

	accounttransport "github.com/DR-lin-eng/sub2api-no2api/internal/application/accounttransport"
	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	domain "github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	config "github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	nilcontract "github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	tlsfingerprint "github.com/DR-lin-eng/sub2api-no2api/internal/shared/tlsfingerprint"
	require "github.com/stretchr/testify/require"
)

type chatGPTAppImageCall struct {
	host, path, method                string
	body                              []byte
	headers                           http.Header
	public, upload, redirectsDisabled bool
}

type chatGPTAppImageLocalUpstream struct {
	target *url.URL
	mu     sync.Mutex
	calls  []chatGPTAppImageCall
}

func (u *chatGPTAppImageLocalUpstream) imageCalls() []chatGPTAppImageCall {
	u.mu.Lock()
	defer u.mu.Unlock()
	var calls []chatGPTAppImageCall
	for _, call := range u.calls {
		if call.path != "/backend-api/sentinel/chat-requirements/prepare" {
			calls = append(calls, call)
		}
	}
	return calls
}

func (u *chatGPTAppImageLocalUpstream) Do(req *http.Request, _ string, _ int64, _ int) (*http.Response, error) {
	body, err := io.ReadAll(req.Body)
	if err != nil {
		return nil, err
	}
	u.mu.Lock()
	u.calls = append(u.calls, chatGPTAppImageCall{host: req.URL.Host, path: req.URL.Path, method: req.Method, body: body, headers: req.Header.Clone(), public: accounttransport.HTTPUpstreamPublicDestination(req.Context()), upload: accounttransport.HTTPUpstreamPublicUpload(req.Context()), redirectsDisabled: accounttransport.HTTPUpstreamRedirectsDisabled(req.Context())})
	u.mu.Unlock()
	clone := req.Clone(req.Context())
	copyURL := *req.URL
	clone.URL = &copyURL
	clone.URL.Scheme = u.target.Scheme
	clone.URL.Host = u.target.Host
	clone.Body = io.NopCloser(strings.NewReader(string(body)))
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return client.Do(clone)
}

func (u *chatGPTAppImageLocalUpstream) DoWithTLS(r *http.Request, p string, a int64, n int, _ *tlsfingerprint.Profile) (*http.Response, error) {
	return u.Do(r, p, a, n)
}

func newChatGPTAppImageTestService(t *testing.T, handler http.HandlerFunc) (*gatewaycore.OpenAIGatewayService, *chatGPTAppImageLocalUpstream) {
	return newChatGPTAppImageTestServiceWithPrepare(t, nil, handler)
}

func newChatGPTAppImageTestServiceWithPrepare(t *testing.T, prepare, handler http.HandlerFunc) (*gatewaycore.OpenAIGatewayService, *chatGPTAppImageLocalUpstream) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/backend-api/sentinel/chat-requirements/prepare" {
			if prepare != nil {
				prepare(w, r)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"token":"fixture-requirements-token"}`)
			return
		}
		handler(w, r)
	}))
	t.Cleanup(server.Close)
	target, err := url.Parse(server.URL)
	require.NoError(t, err)
	upstream := &chatGPTAppImageLocalUpstream{target: target}
	return newOpenAIGatewayForComposition(OpenAIGatewayCompositionFixture{cfg: &config.Config{}, httpUpstream: upstream}), upstream
}

func chatGPTAppImageTestAccount() *domain.Account {
	return &domain.Account{ID: 811, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, Credentials: map[string]any{"access_token": "fixture-bearer", "chatgpt_account_id": "fixture-account", "plan_type": "team"}}
}

func chatGPTAppImageStream(w http.ResponseWriter, encoded string) {
	w.Header().Set("Content-Type", "text/event-stream")
	fmt.Fprintf(w, "data: {\"conversation_id\":\"conv-fixture\",\"message\":{\"author\":{\"role\":\"assistant\"},\"metadata\":{\"model_slug\":\"selected-chat-model\"},\"output\":[{\"type\":\"image_generation_call\",\"id\":\"image-fixture\",\"status\":\"completed\",\"result\":%q}]}}\n\ndata: [DONE]\n\n", encoded)
}

func TestChatGPTAppImagesConfiguredAccountProbeFollowsProtocol(t *testing.T) {
	encoded := encodeOpenAIImageTestPNG(t, 3, 3)
	_, upstream := newChatGPTAppImageTestService(t, func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/backend-api/f/conversation", r.URL.Path)
		chatGPTAppImageStream(w, encoded)
	})
	probe := &AccountTestService{settingService: nilcontract.Normalize[AccountTestSettingsReader](&appsettings.SettingService{}), cfg: &config.Config{}, httpUpstream: upstream}
	c := newOpenAIImagesContext(t, []byte(`{}`))
	require.NoError(t, probe.testOpenAIImageOAuth(c, t.Context(), chatGPTAppImageTestAccount(), "gpt-image-2", "probe prompt"))
	require.Len(t, upstream.imageCalls(), 1)
}
