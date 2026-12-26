package accounts

import (
	context "context"
	json "encoding/json"
	fmt "fmt"
	io "io"
	http "net/http"
	sort "sort"
	strings "strings"

	accounttransport "github.com/DR-lin-eng/sub2api-no2api/internal/application/accounttransport"
	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	antigravityupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/antigravity"
	grokupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/grok"
	openaiupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/openai"
	domain "github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	modelcatalog "github.com/DR-lin-eng/sub2api-no2api/internal/modules/modelcatalog"
	claude "github.com/DR-lin-eng/sub2api-no2api/internal/shared/claude"
	geminicli "github.com/DR-lin-eng/sub2api-no2api/internal/shared/geminicli"
)

type openAIModelsManifestFetcher interface {
	FetchCodexModelsManifest(context.Context, *domain.Account, string, string) (*gatewaycore.CodexModelsManifest, error)
}

const (
	// UpstreamModelSyncErrorConfiguration means the account or server configuration cannot perform the sync.
	UpstreamModelSyncErrorConfiguration openaiupstream.UpstreamModelSyncErrorKind = "configuration"
	// UpstreamModelSyncErrorUnsupported means the account format is intentionally unsupported for live model sync.
	UpstreamModelSyncErrorUnsupported openaiupstream.UpstreamModelSyncErrorKind = "unsupported"
	// UpstreamModelSyncErrorUpstream means the configured upstream failed or returned an unusable response.
	UpstreamModelSyncErrorUpstream openaiupstream.UpstreamModelSyncErrorKind = "upstream"
)

func newUpstreamModelSyncConfigError(message string, err error) error {
	return &openaiupstream.UpstreamModelSyncError{Kind: UpstreamModelSyncErrorConfiguration, Message: message, Err: err}
}

func newUpstreamModelSyncUnsupportedError(message string, err error) error {
	return &openaiupstream.UpstreamModelSyncError{Kind: UpstreamModelSyncErrorUnsupported, Message: message, Err: err}
}

func newUpstreamModelSyncUpstreamError(message string, err error) error {
	return &openaiupstream.UpstreamModelSyncError{Kind: UpstreamModelSyncErrorUpstream, Message: message, Err: err}
}

// FetchUpstreamSupportedModels fetches the live model list from the account's upstream API format.
func (s *AccountTestService) fetchUpstreamSupportedModels(ctx context.Context, account *domain.Account) ([]string, error) {
	if s == nil {
		return nil, newUpstreamModelSyncConfigError("Account test service is not configured", nil)
	}
	if account == nil {
		return nil, newUpstreamModelSyncConfigError("Account is required", nil)
	}

	if account.Platform == domain.PlatformAntigravity && account.Type != domain.AccountTypeAPIKey {
		return s.fetchAntigravityOAuthUpstreamModels(ctx, account)
	}
	if account.IsOpenAIOAuth() {
		return s.fetchOpenAIOAuthUpstreamModels(ctx, account)
	}

	if s.httpUpstream == nil {
		return nil, newUpstreamModelSyncConfigError("Upstream HTTP client is not configured", nil)
	}

	req, err := s.buildUpstreamModelsRequest(ctx, account)
	if err != nil {
		return nil, err
	}

	if account.IsGrok() {
		if capture, _ := ctx.Value(modelCatalogCaptureKey{}).(*modelCatalogCapture); capture != nil {
			capture.scope = grokupstream.GrokModelsScope(account, req.URL.String())
		}
	}
	proxyURL := upstreamModelsProxyURL(account)
	models := []string{}
	seenCursors := map[string]bool{}
	totalBytes := 0
	for page := 0; page < 8; page++ {
		resp, err := s.doUpstreamModelsRequest(req, proxyURL, account)
		if err != nil {
			return nil, newUpstreamModelSyncUpstreamError("Failed to request upstream model list", err)
		}
		bodyLimit := min(gatewayprotocol.ResolveModelsListReadLimit(s.cfg), int64(modelcatalog.MaxBodyBytes-totalBytes))
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, bodyLimit+1))
		_ = resp.Body.Close()
		if readErr != nil {
			return nil, newUpstreamModelSyncUpstreamError("Failed to read upstream model list", readErr)
		}
		if int64(len(body)) > bodyLimit {
			return nil, newUpstreamModelSyncUpstreamError("Upstream model list response is too large", nil)
		}
		totalBytes += len(body)
		if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
			return nil, newUpstreamModelSyncUpstreamError(fmt.Sprintf("Upstream model list request failed with HTTP %d", resp.StatusCode), nil)
		}
		extractModels := extractUpstreamModelIDs
		if account.IsGrok() {
			extractModels = extractGrokUpstreamModelIDs
		} else if account.IsMultimodal() {
			extractModels = extractMultimodalUpstreamModelIDs
		}
		ids, err := extractModels(body)
		if err != nil {
			return nil, newUpstreamModelSyncUpstreamError("Upstream model list response was not valid JSON", err)
		}
		if err := captureUpstreamModelCatalog(ctx, body, ids); err != nil {
			return nil, err
		}
		models = append(models, ids...)
		if len(models) > modelcatalog.MaxModels {
			return nil, newUpstreamModelSyncUpstreamError("Upstream model list exceeds model limit", nil)
		}
		var pagination struct {
			HasMore       bool   `json:"has_more"`
			LastID        string `json:"last_id"`
			NextPageToken string `json:"nextPageToken"`
		}
		_ = json.Unmarshal(body, &pagination)
		key, cursor := "pageToken", pagination.NextPageToken
		if pagination.HasMore {
			key, cursor = "after_id", pagination.LastID
			if cursor == "" {
				return nil, newUpstreamModelSyncUpstreamError("Upstream model list pagination is incomplete", nil)
			}
		}
		if cursor == "" {
			if len(models) == 0 {
				return nil, newUpstreamModelSyncUpstreamError("Upstream returned no supported models", nil)
			}
			if account.Platform == domain.PlatformCline {
				return s.appendClineRecommendedModels(req, account, models, modelcatalog.MaxBodyBytes-totalBytes), nil
			}
			return gatewayprotocol.DedupeAndSortModelIDs(models), nil
		}
		if seenCursors[key+cursor] {
			return nil, newUpstreamModelSyncUpstreamError("Upstream model list pagination repeated", nil)
		}
		seenCursors[key+cursor] = true
		query := req.URL.Query()
		query.Set(key, cursor)
		req.URL.RawQuery = query.Encode()
	}
	return nil, newUpstreamModelSyncUpstreamError("Upstream model list exceeds pagination limit", nil)
}

func (s *AccountTestService) fetchOpenAIOAuthUpstreamModels(ctx context.Context, account *domain.Account) ([]string, error) {
	if s.openAIModelsManifest == nil {
		return nil, newUpstreamModelSyncConfigError("OpenAI models manifest service is not configured", nil)
	}

	manifest, err := s.openAIModelsManifest.FetchCodexModelsManifest(ctx, account, "", "")
	if err != nil {
		return nil, newUpstreamModelSyncUpstreamError("Failed to request OpenAI models manifest", err)
	}
	if manifest == nil || manifest.NotModified {
		return nil, newUpstreamModelSyncUpstreamError("OpenAI models manifest response was unusable", nil)
	}

	var envelope struct {
		Models []struct {
			Slug string `json:"slug"`
		} `json:"models"`
	}
	if err := json.Unmarshal(manifest.Body, &envelope); err != nil {
		return nil, newUpstreamModelSyncUpstreamError("OpenAI models manifest response was not valid JSON", err)
	}

	seen := make(map[string]struct{}, len(envelope.Models))
	models := make([]string, 0, len(envelope.Models))
	for _, model := range envelope.Models {
		slug := strings.TrimSpace(model.Slug)
		if slug == "" {
			continue
		}
		if _, exists := seen[slug]; exists {
			continue
		}
		seen[slug] = struct{}{}
		models = append(models, slug)
	}
	if len(models) == 0 {
		return nil, newUpstreamModelSyncUpstreamError("OpenAI models manifest returned no supported models", nil)
	}
	if err := captureUpstreamModelCatalog(ctx, manifest.Body, models); err != nil {
		return nil, err
	}
	sort.Strings(models)
	return models, nil
}

func (s *AccountTestService) buildUpstreamModelsRequest(ctx context.Context, account *domain.Account) (*http.Request, error) {
	switch {
	case account.Platform == domain.PlatformAntigravity:
		return s.buildAntigravityAPIKeyModelsRequest(ctx, account)
	case account.IsGrok():
		return s.buildGrokUpstreamModelsRequest(ctx, account)
	case account.IsOpenAI() || account.IsMultiProtocolAPIKey():
		return s.buildOpenAIUpstreamModelsRequest(ctx, account)
	case account.IsGemini():
		return s.buildGeminiUpstreamModelsRequest(ctx, account)
	case account.IsAnthropic():
		return s.buildAnthropicUpstreamModelsRequest(ctx, account)
	case account.IsMultimodal():
		return s.buildMultimodalUpstreamModelsRequest(ctx, account)
	default:
		return nil, newUpstreamModelSyncUnsupportedError(
			fmt.Sprintf("Unsupported platform for upstream model sync: %s", account.Platform), nil,
		)
	}
}

func (s *AccountTestService) buildGrokUpstreamModelsRequest(ctx context.Context, account *domain.Account) (*http.Request, error) {
	if account == nil {
		return nil, newUpstreamModelSyncConfigError("Account is required", nil)
	}

	var (
		authToken         string
		normalizedBaseURL string
		isOAuth           = account.IsGrokOAuth()
	)
	switch account.Type {
	case domain.AccountTypeAPIKey:
		authToken = strings.TrimSpace(account.GetCredential("api_key"))
		if authToken == "" {
			return nil, newUpstreamModelSyncConfigError("No Grok API key is available", nil)
		}

		baseURL := strings.TrimSpace(account.GetCredential("base_url"))
		if baseURL == "" {
			baseURL = "https://api.x.ai"
		}
		validatedBaseURL, err := s.validateUpstreamBaseURL(baseURL)
		if err != nil {
			return nil, newUpstreamModelSyncConfigError("Invalid Grok base URL", err)
		}
		normalizedBaseURL = validatedBaseURL
	case domain.AccountTypeOAuth:
		if s.grokTokenProvider == nil {
			return nil, newUpstreamModelSyncConfigError("Grok token provider is not configured", nil)
		}
		accessToken, err := s.grokTokenProvider.GetAccessTokenForManualTest(ctx, account)
		if err != nil {
			return nil, newUpstreamModelSyncUpstreamError("Failed to get Grok access token", err)
		}
		authToken = strings.TrimSpace(accessToken)
		if authToken == "" {
			return nil, newUpstreamModelSyncConfigError("No Grok access token is available", nil)
		}

		validator, err := grokupstream.GrokBaseURLValidator(account, s.cfg)
		if err != nil {
			return nil, newUpstreamModelSyncConfigError("Invalid Grok base URL", err)
		}
		validatedBaseURL, err := validator(account.GetGrokBaseURL())
		if err != nil {
			return nil, newUpstreamModelSyncConfigError("Invalid Grok base URL", err)
		}
		normalizedBaseURL = validatedBaseURL
	default:
		return nil, newUpstreamModelSyncUnsupportedError(
			fmt.Sprintf("Unsupported Grok account type for upstream model sync: %s", account.Type), nil,
		)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, gatewayprotocol.BuildOpenAIModelsURL(normalizedBaseURL), nil)
	if err != nil {
		return nil, newUpstreamModelSyncConfigError("Invalid Grok model list URL", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+authToken)
	if isOAuth {
		// The shared HTTP transport adds the official CLI marker/version for the
		// exact proxy host. Keep the request builder aligned with the other Grok
		// probes and only forward account identity headers to that trusted host.
		grokupstream.ApplyGrokCLIHeaders(req.Header)
		if domain.IsGrokCLIProxyTarget(req.URL.String()) {
			if userID := strings.TrimSpace(account.GetCredential("sub")); userID != "" {
				req.Header.Set("X-UserID", userID)
			}
			if email := strings.TrimSpace(account.GetCredential("email")); email != "" {
				req.Header.Set("X-Email", email)
			}
		}
	}
	account.ApplyHeaderOverrides(req.Header)
	return req, nil
}

func (s *AccountTestService) buildAnthropicUpstreamModelsRequest(ctx context.Context, account *domain.Account) (*http.Request, error) {
	if account.IsBedrock() || account.Type == domain.AccountTypeServiceAccount {
		return nil, newUpstreamModelSyncUnsupportedError(
			fmt.Sprintf("Unsupported Anthropic account type for upstream model sync: %s", account.Type), nil,
		)
	}

	baseURL := "https://api.anthropic.com"
	authHeaderName := ""
	authHeaderValue := ""
	apiKeyAuthToken := ""
	betaHeader := ""

	if account.IsOAuth() {
		accessToken := strings.TrimSpace(account.GetCredential("access_token"))
		if accessToken == "" && s.claudeTokenProvider != nil {
			token, tokenErr := s.claudeTokenProvider.GetAccessToken(ctx, account)
			if tokenErr != nil {
				return nil, newUpstreamModelSyncUpstreamError("Failed to get Anthropic access token", tokenErr)
			}
			accessToken = strings.TrimSpace(token)
		}
		if accessToken == "" {
			return nil, newUpstreamModelSyncConfigError("No Anthropic access token is available", nil)
		}
		authHeaderName = "Authorization"
		authHeaderValue = "Bearer " + accessToken
		betaHeader = claude.DefaultBetaHeader
	} else if account.Type == domain.AccountTypeAPIKey {
		apiKey := strings.TrimSpace(account.GetCredential("api_key"))
		if apiKey == "" {
			return nil, newUpstreamModelSyncConfigError("No Anthropic API key is available", nil)
		}
		baseURL = account.GetBaseURL()
		if strings.TrimSpace(baseURL) == "" {
			baseURL = "https://api.anthropic.com"
		}
		apiKeyAuthToken = apiKey
		betaHeader = claude.APIKeyBetaHeader
	} else {
		return nil, newUpstreamModelSyncUnsupportedError(
			fmt.Sprintf("Unsupported Anthropic account type for upstream model sync: %s", account.Type), nil,
		)
	}

	normalizedBaseURL, err := s.validateUpstreamBaseURL(baseURL)
	if err != nil {
		return nil, newUpstreamModelSyncConfigError("Invalid Anthropic base URL", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, buildV1ModelsURL(normalizedBaseURL), nil)
	if err != nil {
		return nil, newUpstreamModelSyncConfigError("Invalid Anthropic model list URL", err)
	}
	for key, value := range claude.DefaultHeaders {
		req.Header.Set(key, value)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("anthropic-version", "2023-06-01")
	req.Header.Set("anthropic-beta", betaHeader)
	if authHeaderName != "" {
		req.Header.Set(authHeaderName, authHeaderValue)
	} else {
		gatewaycore.SetAnthropicAPIKeyAuthHeader(req.Header, account, apiKeyAuthToken)
	}
	// 账号级请求头覆写：模型列表探测与真实转发保持一致的最终头
	account.ApplyHeaderOverrides(req.Header)
	return req, nil
}

func (s *AccountTestService) buildAntigravityAPIKeyModelsRequest(ctx context.Context, account *domain.Account) (*http.Request, error) {
	if account.Type != domain.AccountTypeAPIKey {
		return nil, newUpstreamModelSyncUnsupportedError(
			fmt.Sprintf("Unsupported Antigravity account type for upstream model sync: %s", account.Type), nil,
		)
	}
	apiKey := strings.TrimSpace(account.GetCredential("api_key"))
	if apiKey == "" {
		return nil, newUpstreamModelSyncConfigError("No Antigravity API key is available", nil)
	}

	baseURL := strings.TrimRight(strings.TrimSpace(account.GetCredential("base_url")), "/")
	if baseURL == "" {
		return nil, newUpstreamModelSyncConfigError("Antigravity API-key base URL is required for upstream model sync", nil)
	}
	if !strings.HasSuffix(strings.ToLower(baseURL), "/antigravity") {
		return nil, newUpstreamModelSyncUnsupportedError(
			"Antigravity API-key upstream model sync requires a compatible gateway base URL ending in /antigravity; use Antigravity OAuth for official Cloud Code upstreams",
			nil,
		)
	}
	normalizedBaseURL, err := s.validateUpstreamBaseURL(baseURL)
	if err != nil {
		return nil, newUpstreamModelSyncConfigError("Invalid Antigravity base URL", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, buildV1ModelsURL(normalizedBaseURL), nil)
	if err != nil {
		return nil, newUpstreamModelSyncConfigError("Invalid Antigravity model list URL", err)
	}
	for key, value := range claude.DefaultHeaders {
		req.Header.Set(key, value)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("anthropic-version", "2023-06-01")
	req.Header.Set("anthropic-beta", claude.APIKeyBetaHeader)
	req.Header.Set("x-api-key", apiKey)
	return req, nil
}

func (s *AccountTestService) buildOpenAIUpstreamModelsRequest(ctx context.Context, account *domain.Account) (*http.Request, error) {
	if account.Type != domain.AccountTypeAPIKey {
		return nil, newUpstreamModelSyncUnsupportedError(
			fmt.Sprintf("Unsupported OpenAI account type for upstream model sync: %s", account.Type), nil,
		)
	}
	apiKey := strings.TrimSpace(account.GetOpenAIProtocolAPIKey())
	if apiKey == "" {
		return nil, newUpstreamModelSyncConfigError("No OpenAI API key is available", nil)
	}

	baseURL := account.GetOpenAIBaseURL()
	if strings.TrimSpace(baseURL) == "" {
		baseURL = "https://api.openai.com"
	}
	if account.Platform == domain.PlatformDeepseek {
		// DeepSeek accounts default to the Anthropic-format base; the model list is OpenAI-format.
		baseURL = strings.TrimSuffix(strings.TrimRight(strings.TrimSpace(baseURL), "/"), "/anthropic")
	}
	normalizedBaseURL, err := s.validateUpstreamBaseURL(baseURL)
	if err != nil {
		return nil, newUpstreamModelSyncConfigError("Invalid OpenAI base URL", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, gatewayprotocol.BuildOpenAIModelsURL(normalizedBaseURL), nil)
	if err != nil {
		return nil, newUpstreamModelSyncConfigError("Invalid OpenAI model list URL", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+apiKey)
	// 账号级请求头覆写：模型列表探测与真实转发保持一致的最终头
	account.ApplyHeaderOverrides(req.Header)
	return req, nil
}

// buildMultimodalUpstreamModelsRequest 复用多模态媒体直通链路的 OpenAI 风格
// /v1/models 约定：base_url + Bearer api_key。
func (s *AccountTestService) buildMultimodalUpstreamModelsRequest(ctx context.Context, account *domain.Account) (*http.Request, error) {
	if account.IsArkMediaAccount() {
		return nil, newUpstreamModelSyncUnsupportedError("Ark inference keys cannot list the provider catalog. Select Seedance models or configure endpoint mappings.", nil)
	}
	if account.Type != domain.AccountTypeAPIKey {
		return nil, newUpstreamModelSyncUnsupportedError(
			fmt.Sprintf("Unsupported multimodal account type for upstream model sync: %s", account.Type), nil,
		)
	}
	apiKey := strings.TrimSpace(account.GetOpenAIProtocolAPIKey())
	if apiKey == "" {
		return nil, newUpstreamModelSyncConfigError("No multimodal API key is available", nil)
	}

	baseURL := strings.TrimSpace(account.GetMultimodalBaseURL())
	if baseURL == "" {
		return nil, newUpstreamModelSyncConfigError("Multimodal account base URL is required", nil)
	}
	normalizedBaseURL, err := s.validateUpstreamBaseURL(baseURL)
	if err != nil {
		return nil, newUpstreamModelSyncConfigError("Invalid multimodal base URL", err)
	}

	if account.IsThirdPartyVideoProvider() {
		ctx = accounttransport.WithHTTPUpstreamRedirectsDisabled(ctx)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, gatewayprotocol.BuildOpenAIModelsURL(normalizedBaseURL), nil)
	if err != nil {
		return nil, newUpstreamModelSyncConfigError("Invalid multimodal model list URL", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+apiKey)
	// 账号级请求头覆写：模型列表探测与真实转发保持一致的最终头
	account.ApplyHeaderOverrides(req.Header)
	return req, nil
}

func (s *AccountTestService) buildGeminiUpstreamModelsRequest(ctx context.Context, account *domain.Account) (*http.Request, error) {
	baseURL := account.GetGeminiBaseURL(geminicli.AIStudioBaseURL)
	if strings.TrimSpace(baseURL) == "" {
		baseURL = geminicli.AIStudioBaseURL
	}
	normalizedBaseURL, err := s.validateUpstreamBaseURL(baseURL)
	if err != nil {
		return nil, newUpstreamModelSyncConfigError("Invalid Gemini base URL", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, buildGeminiModelsURL(normalizedBaseURL), nil)
	if err != nil {
		return nil, newUpstreamModelSyncConfigError("Invalid Gemini model list URL", err)
	}
	req.Header.Set("Accept", "application/json")

	switch account.Type {
	case domain.AccountTypeAPIKey:
		apiKey := strings.TrimSpace(account.GetCredential("api_key"))
		if apiKey == "" {
			return nil, newUpstreamModelSyncConfigError("No Gemini API key is available", nil)
		}
		req.Header.Set("x-goog-api-key", apiKey)
	case domain.AccountTypeOAuth:
		if strings.TrimSpace(account.GetCredential("project_id")) != "" {
			return nil, newUpstreamModelSyncUnsupportedError("Gemini Code Assist model listing is not supported by this sync button", nil)
		}
		if s.geminiTokenProvider == nil {
			return nil, newUpstreamModelSyncConfigError("Gemini token provider is not configured", nil)
		}
		accessToken, tokenErr := s.geminiTokenProvider.GetAccessToken(ctx, account)
		if tokenErr != nil {
			return nil, newUpstreamModelSyncUpstreamError("Failed to get Gemini access token", tokenErr)
		}
		accessToken = strings.TrimSpace(accessToken)
		if accessToken == "" {
			return nil, newUpstreamModelSyncConfigError("No Gemini access token is available", nil)
		}
		req.Header.Set("Authorization", "Bearer "+accessToken)
	default:
		return nil, newUpstreamModelSyncUnsupportedError(
			fmt.Sprintf("Unsupported Gemini account type for upstream model sync: %s", account.Type), nil,
		)
	}

	return req, nil
}

func (s *AccountTestService) fetchAntigravityOAuthUpstreamModels(ctx context.Context, account *domain.Account) ([]string, error) {
	if s.antigravityGatewayService == nil || !s.antigravityGatewayService.HasTokenProvider() {
		return nil, newUpstreamModelSyncConfigError("Antigravity token provider is not configured", nil)
	}

	accessToken, err := s.antigravityGatewayService.GetAccessTokenForAccount(ctx, account)
	if err != nil {
		return nil, newUpstreamModelSyncUpstreamError("Failed to get Antigravity access token", err)
	}
	accessToken = strings.TrimSpace(accessToken)
	if accessToken == "" {
		return nil, newUpstreamModelSyncConfigError("No Antigravity access token is available", nil)
	}

	proxyURL := upstreamModelsProxyURL(account)
	ctx = accounttransport.WithAccountEgressProxyContext(ctx, account, proxyURL, s.cfg)
	client, err := accounttransport.NewAntigravityClient(ctx, proxyURL)
	if err != nil {
		return nil, newUpstreamModelSyncConfigError("Failed to configure Antigravity client", err)
	}
	modelsResp, rawModels, err := client.FetchAvailableModelsFromURL(ctx, antigravityupstream.ResolveAntigravityForwardBaseURL(account), accessToken, strings.TrimSpace(account.GetCredential("project_id")), gatewayprotocol.ResolveModelsListReadLimit(s.cfg))
	if err != nil {
		return nil, newUpstreamModelSyncUpstreamError("Failed to fetch Antigravity available models", err)
	}
	if modelsResp == nil || len(modelsResp.Models) == 0 {
		return nil, newUpstreamModelSyncUpstreamError("Upstream returned no supported models", nil)
	}

	models := make([]string, 0, len(modelsResp.Models))
	for modelID := range modelsResp.Models {
		models = append(models, strings.TrimSpace(modelID))
	}
	rawBody, err := json.Marshal(rawModels)
	if err != nil {
		return nil, err
	}
	if err := captureUpstreamModelCatalog(ctx, rawBody, models); err != nil {
		return nil, err
	}
	return gatewayprotocol.DedupeAndSortModelIDs(models), nil
}

func (s *AccountTestService) doUpstreamModelsRequest(req *http.Request, proxyURL string, account *domain.Account) (*http.Response, error) {
	if s.tlsFPProfileService == nil {
		return accounttransport.DoAccountHTTPUpstreamWithTLS(s.httpUpstream, req, proxyURL, account, nil)
	}
	return accounttransport.DoAccountHTTPUpstreamWithTLS(s.httpUpstream, req, proxyURL, account, gatewaycore.ResolveGatewayTLSProfile(s.tlsFPProfileService, account))
}

func upstreamModelsProxyURL(account *domain.Account) string {
	if account != nil && account.ProxyID != nil && account.Proxy != nil {
		return account.Proxy.URL()
	}
	return ""
}

func buildV1ModelsURL(base string) string {
	normalized := strings.TrimRight(strings.TrimSpace(base), "/")
	if strings.HasSuffix(normalized, "/v1/models") {
		return normalized
	}
	if strings.HasSuffix(normalized, "/v1") {
		return normalized + "/models"
	}
	return normalized + "/v1/models"
}

func buildGeminiModelsURL(base string) string {
	normalized := strings.TrimRight(strings.TrimSpace(base), "/")
	if strings.HasSuffix(normalized, "/v1beta/models") {
		return normalized
	}
	if strings.HasSuffix(normalized, "/v1beta") {
		return normalized + "/models"
	}
	return normalized + "/v1beta/models"
}

func extractUpstreamModelIDs(body []byte) ([]string, error) {
	return extractUpstreamModelIDsWithSelector(body, upstreamModelEntryID)
}

func extractGrokUpstreamModelIDs(body []byte) ([]string, error) {
	return grokupstream.ParseGrokCatalogModelIDs(body)
}

func extractMultimodalUpstreamModelIDs(body []byte) ([]string, error) {
	var envelope map[string]json.RawMessage
	var entries []json.RawMessage
	if err := json.Unmarshal(body, &envelope); err != nil {
		if err := json.Unmarshal(body, &entries); err != nil {
			return nil, err
		}
	} else {
		if raw := envelope["error"]; len(raw) > 0 && strings.TrimSpace(string(raw)) != "null" {
			return nil, fmt.Errorf("upstream catalog error")
		}
		for _, key := range []string{"data", "models"} {
			if raw, ok := envelope[key]; ok {
				var page []json.RawMessage
				if err := json.Unmarshal(raw, &page); err != nil {
					return nil, err
				}
				entries = append(entries, page...)
			}
		}
	}
	if len(entries) == 0 || len(entries) > modelcatalog.MaxModels {
		return nil, fmt.Errorf("invalid multimodal catalog model count")
	}
	models := make([]string, 0, len(entries))
	for _, raw := range entries {
		var id string
		if json.Unmarshal(raw, &id) != nil {
			var entry domain.UpstreamModelEntry
			if err := json.Unmarshal(raw, &entry); err != nil {
				return nil, err
			}
			id = upstreamModelEntryID(entry)
			if id == "" {
				id = strings.TrimSpace(entry.Model)
			}
			if id == "" {
				id = strings.TrimSpace(entry.ModelID)
			}
			if id == "" {
				id = strings.TrimSpace(entry.ModelIDSnake)
			}
		}
		id = strings.TrimSpace(id)
		if !modelcatalog.ValidMediaID(id) {
			return nil, fmt.Errorf("invalid multimodal model ID")
		}
		models = append(models, id)
	}
	return gatewayprotocol.DedupeAndSortModelIDs(models), nil
}

func extractUpstreamModelIDsWithSelector(body []byte, selectID func(domain.UpstreamModelEntry) string) ([]string, error) {
	var response struct {
		Data   []domain.UpstreamModelEntry `json:"data"`
		Models []domain.UpstreamModelEntry `json:"models"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		var arrayResponse []domain.UpstreamModelEntry
		if arrayErr := json.Unmarshal(body, &arrayResponse); arrayErr != nil {
			return nil, fmt.Errorf("parse upstream model list: %w", err)
		}

		models := make([]string, 0, len(arrayResponse))
		for _, entry := range arrayResponse {
			models = append(models, selectID(entry))
		}
		return gatewayprotocol.DedupeAndSortModelIDs(models), nil
	}

	models := make([]string, 0, len(response.Data)+len(response.Models))
	for _, entry := range response.Data {
		models = append(models, selectID(entry))
	}
	for _, entry := range response.Models {
		models = append(models, selectID(entry))
	}

	if len(models) == 0 {
		var arrayResponse []domain.UpstreamModelEntry
		if err := json.Unmarshal(body, &arrayResponse); err == nil {
			for _, entry := range arrayResponse {
				models = append(models, selectID(entry))
			}
		}
	}

	return gatewayprotocol.DedupeAndSortModelIDs(models), nil
}

func upstreamModelEntryID(entry domain.UpstreamModelEntry) string {
	modelID := strings.TrimSpace(entry.ID)
	if modelID == "" {
		modelID = strings.TrimSpace(entry.Slug)
	}
	if modelID == "" {
		modelID = strings.TrimSpace(entry.Name)
	}
	return strings.TrimPrefix(modelID, "models/")
}
