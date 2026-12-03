//go:build unit

package service

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
)

// The upstream #9166 tests use Vertex API-key accounts. This repository only
// supports Vertex service accounts, so the helpers build a service account
// whose access token is served from a static cache.

const geminiVertexAPIKeyTestResponse = `{"candidates":[{"content":{"parts":[{"text":"hello"}],"role":"model"},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":10,"candidatesTokenCount":5,"totalTokenCount":15}}`

type geminiVertexStaticTokenCache struct{}

func (geminiVertexStaticTokenCache) GetAccessToken(context.Context, string) (string, error) {
	return "ya29.vertex-test-token", nil
}
func (geminiVertexStaticTokenCache) SetAccessToken(context.Context, string, string, time.Duration) error {
	return nil
}
func (geminiVertexStaticTokenCache) DeleteAccessToken(context.Context, string) error { return nil }
func (geminiVertexStaticTokenCache) AcquireRefreshLock(context.Context, string, time.Duration) (bool, error) {
	return true, nil
}
func (geminiVertexStaticTokenCache) ReleaseRefreshLock(context.Context, string) error { return nil }

var (
	geminiVertexTestServiceAccountOnce sync.Once
	geminiVertexTestServiceAccountJSON string
)

func geminiVertexTestServiceAccount() string {
	geminiVertexTestServiceAccountOnce.Do(func() {
		privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
		if err != nil {
			panic(err)
		}
		pemBytes := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(privateKey)})
		raw, err := json.Marshal(map[string]string{
			"type":           "service_account",
			"project_id":     "vertex-test-project",
			"private_key_id": "kid-vertex-test",
			"private_key":    string(pemBytes),
			"client_email":   "svc@vertex-test-project.iam.gserviceaccount.com",
		})
		if err != nil {
			panic(err)
		}
		geminiVertexTestServiceAccountJSON = string(raw)
	})
	return geminiVertexTestServiceAccountJSON
}

func newGeminiVertexAPIKeyTestService() (*GeminiMessagesCompatService, *geminiCompatHTTPUpstreamStub) {
	httpStub := &geminiCompatHTTPUpstreamStub{
		response: &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/json"}, "X-Request-Id": []string{"vertex-req-1"}},
			Body:       io.NopCloser(strings.NewReader(geminiVertexAPIKeyTestResponse)),
		},
	}
	return &GeminiMessagesCompatService{
		httpUpstream:  httpStub,
		tokenProvider: NewGeminiTokenProvider(nil, geminiVertexStaticTokenCache{}, nil),
		cfg:           &config.Config{},
	}, httpStub
}

func geminiVertexAPIKeyTestAccount(projectID string) *Account {
	if projectID == "" {
		projectID = "vertex-test-project"
	}
	return &Account{
		ID:       811,
		Platform: PlatformGemini,
		Type:     AccountTypeServiceAccount,
		Credentials: map[string]any{
			"service_account_json": geminiVertexTestServiceAccount(),
			"project_id":           projectID,
			"location":             "us-central1",
		},
		Concurrency: 1,
	}
}
