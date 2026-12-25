package vertex

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/httpclient"
	"github.com/golang-jwt/jwt/v5"
)

var (
	VertexLocationPattern                = regexp.MustCompile(`^[a-z0-9-]+$`)
	vertexAnthropicDatedModelIDPattern   = regexp.MustCompile(`^(.+)-([0-9]{8})$`)
	vertexAnthropicAlreadyDatedIDPattern = regexp.MustCompile(`^.+@[0-9]{8}$`)
)

type VertexTokenResponse struct {
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type"`
	ExpiresIn   int64  `json:"expires_in"`
	Error       string `json:"error"`
	ErrorDesc   string `json:"error_description"`
}

func VertexServiceAccountCacheKey(account *domain.Account, key *domain.VertexServiceAccountKey) string {
	fingerprint := ""
	if key != nil {
		sum := sha256.Sum256([]byte(key.ClientEmail + "\x00" + key.PrivateKeyID))
		fingerprint = hex.EncodeToString(sum[:8])
	}
	if fingerprint == "" && account != nil {
		fingerprint = fmt.Sprintf("account:%d", account.ID)
	}
	return "vertex:service_account:" + fingerprint
}

// getVertexServiceAccountAccessToken obtains an access token for a Vertex service account,
// using the shared cache and distributed lock to avoid redundant exchanges.
func GetVertexServiceAccountAccessToken(ctx context.Context, cache ports.GeminiTokenCache, account *domain.Account) (string, error) {
	key, err := domain.ParseVertexServiceAccountKey(account)
	if err != nil {
		return "", err
	}
	cacheKey := VertexServiceAccountCacheKey(account, key)

	if cache != nil {
		if token, err := cache.GetAccessToken(ctx, cacheKey); err == nil && strings.TrimSpace(token) != "" {
			return token, nil
		}
	}

	locked := false
	if cache != nil {
		var lockErr error
		locked, lockErr = cache.AcquireRefreshLock(ctx, cacheKey, 30*time.Second)
		if lockErr == nil && locked {
			defer func() { _ = cache.ReleaseRefreshLock(ctx, cacheKey) }()
		} else if lockErr != nil {
			slog.Warn("vertex_service_account_token_lock_failed", "account_id", account.ID, "error", lockErr)
		} else {
			time.Sleep(domain.VertexLockWaitTime)
			if token, err := cache.GetAccessToken(ctx, cacheKey); err == nil && strings.TrimSpace(token) != "" {
				return token, nil
			}
		}
	}

	accessToken, ttl, err := ExchangeVertexServiceAccountToken(ctx, key, VertexServiceAccountProxyURL(account))
	if err != nil {
		return "", err
	}
	if cache != nil {
		_ = cache.SetAccessToken(ctx, cacheKey, accessToken, ttl)
	}
	return accessToken, nil
}

func VertexServiceAccountProxyURL(account *domain.Account) string {
	if account == nil || account.ProxyID == nil || account.Proxy == nil {
		return ""
	}
	return account.Proxy.URL()
}

func NewVertexServiceAccountHTTPClient(proxyURL string) (*http.Client, error) {
	return NewVertexServiceAccountHTTPClientForContext(context.Background(), proxyURL)

}

func NewVertexServiceAccountHTTPClientForContext(ctx context.Context, proxyURL string) (*http.Client, error) {
	return httpclient.GetClientForContext(ctx, httpclient.Options{
		ProxyURL: strings.TrimSpace(proxyURL),
		Timeout:  15 * time.Second,
	})
}

func ExchangeVertexServiceAccountToken(ctx context.Context, key *domain.VertexServiceAccountKey, proxyURL string) (string, time.Duration, error) {
	now := time.Now()
	claims := jwt.MapClaims{
		"iss":   key.ClientEmail,
		"scope": domain.VertexCloudPlatformScope,
		"aud":   key.TokenURI,
		"iat":   now.Unix(),
		"exp":   now.Add(time.Hour).Unix(),
	}
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	if strings.TrimSpace(key.PrivateKeyID) != "" {
		token.Header["kid"] = key.PrivateKeyID
	}
	privateKey, err := jwt.ParseRSAPrivateKeyFromPEM([]byte(key.PrivateKey))
	if err != nil {
		return "", 0, fmt.Errorf("parse service account private key: %w", err)
	}
	assertion, err := token.SignedString(privateKey)
	if err != nil {
		return "", 0, fmt.Errorf("sign service account assertion: %w", err)
	}

	values := url.Values{}
	values.Set("grant_type", "urn:ietf:params:oauth:grant-type:jwt-bearer")
	values.Set("assertion", assertion)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, key.TokenURI, strings.NewReader(values.Encode()))
	if err != nil {
		return "", 0, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	client, err := NewVertexServiceAccountHTTPClientForContext(ctx, proxyURL)
	if err != nil {
		return "", 0, fmt.Errorf("configure service account token proxy: %w", err)
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", 0, fmt.Errorf("service account token request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var parsed VertexTokenResponse
	_ = json.Unmarshal(body, &parsed)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := strings.TrimSpace(parsed.ErrorDesc)
		if msg == "" {
			msg = strings.TrimSpace(parsed.Error)
		}
		if msg == "" {
			msg = string(bytes.TrimSpace(body))
		}
		return "", 0, &VertexTokenRequestError{
			StatusCode:  resp.StatusCode,
			Code:        strings.TrimSpace(parsed.Error),
			Description: strings.TrimSpace(parsed.ErrorDesc),
			Message:     msg,
		}
	}
	if strings.TrimSpace(parsed.AccessToken) == "" {
		return "", 0, errors.New("service account token response missing access_token")
	}
	ttl := time.Duration(parsed.ExpiresIn) * time.Second
	if ttl <= 0 {
		ttl = time.Hour
	}
	if ttl > domain.VertexServiceAccountCacheSkew {
		ttl -= domain.VertexServiceAccountCacheSkew
	}
	return parsed.AccessToken, ttl, nil
}

func BuildVertexGeminiURL(projectID, location, model, action string, stream bool) (string, error) {
	projectID = strings.TrimSpace(projectID)
	location = strings.TrimSpace(location)
	model = strings.TrimSpace(model)
	action = strings.TrimSpace(action)
	if projectID == "" {
		return "", errors.New("vertex project_id is required")
	}
	if location == "" {
		location = domain.VertexDefaultLocation
	}
	if !VertexLocationPattern.MatchString(location) {
		return "", fmt.Errorf("invalid vertex location: %s", location)
	}
	if model == "" {
		return "", errors.New("vertex model is required")
	}
	switch action {
	case "generateContent", "streamGenerateContent", "countTokens":
	default:
		return "", fmt.Errorf("unsupported vertex gemini action: %s", action)
	}
	host := domain.VertexAPIHost(location)
	u := fmt.Sprintf(
		"https://%s/v1/projects/%s/locations/%s/publishers/google/models/%s:%s",
		host,
		url.PathEscape(projectID),
		url.PathEscape(location),
		url.PathEscape(model),
		action,
	)
	if stream {
		u += "?alt=sse"
	}
	return u, nil
}

func BuildVertexAnthropicURL(projectID, location, model string, stream bool) (string, error) {
	projectID = strings.TrimSpace(projectID)
	location = strings.TrimSpace(location)
	model = strings.TrimSpace(model)
	if projectID == "" {
		return "", errors.New("vertex project_id is required")
	}
	if location == "" {
		location = domain.VertexDefaultLocation
	}
	if !VertexLocationPattern.MatchString(location) {
		return "", fmt.Errorf("invalid vertex location: %s", location)
	}
	if model == "" {
		return "", errors.New("vertex model is required")
	}
	action := "rawPredict"
	if stream {
		action = "streamRawPredict"
	}
	host := domain.VertexAPIHost(location)
	escapedModel := strings.ReplaceAll(url.PathEscape(model), "%40", "@")
	return fmt.Sprintf(
		"https://%s/v1/projects/%s/locations/%s/publishers/anthropic/models/%s:%s",
		host,
		url.PathEscape(projectID),
		url.PathEscape(location),
		escapedModel,
		action,
	), nil
}

func NormalizeVertexAnthropicModelID(model string) string {
	model = strings.TrimSpace(model)
	if model == "" || vertexAnthropicAlreadyDatedIDPattern.MatchString(model) {
		return model
	}
	if m := vertexAnthropicDatedModelIDPattern.FindStringSubmatch(model); len(m) == 3 {
		return m[1] + "@" + m[2]
	}
	return model
}

func BuildVertexAnthropicRequestBody(body []byte) ([]byte, error) {
	var payload map[string]any
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	if err := decoder.Decode(&payload); err != nil {
		return nil, fmt.Errorf("parse anthropic vertex request body: %w", err)
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return nil, fmt.Errorf("parse anthropic vertex request body: expected one JSON document")
	}
	delete(payload, "model")
	payload["anthropic_version"] = domain.VertexAnthropicVersion
	return json.Marshal(payload)
}

// vertexTokenRequestError 是 token 端点对换取 SA access token 请求返回的非 2xx 响应。
type VertexTokenRequestError struct {
	StatusCode  int
	Code        string // 响应的 error 字段，如 invalid_grant
	Description string // 响应的 error_description 字段
	Message     string
}

func (e *VertexTokenRequestError) Error() string {
	return fmt.Sprintf("service account token request returned %d: %s", e.StatusCode, e.Message)
}

// vertexServiceAccountNotFoundError 识别 SA 已不存在：token 端点返回
// 400 {"error":"invalid_grant","error_description":"Invalid grant: account not found"}。
// 该凭据再也换不到 token，账号需要人工更换凭据。
func VertexServiceAccountNotFoundError(err error) (*VertexTokenRequestError, bool) {
	var tokenErr *VertexTokenRequestError
	if !errors.As(err, &tokenErr) {
		return nil, false
	}
	if tokenErr.StatusCode != http.StatusBadRequest || tokenErr.Code != "invalid_grant" ||
		!strings.Contains(strings.ToLower(tokenErr.Description), "account not found") {
		return nil, false
	}
	return tokenErr, true
}
