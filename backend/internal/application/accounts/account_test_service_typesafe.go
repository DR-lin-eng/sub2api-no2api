package accounts

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/accounttransport"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/typesafe"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/upstreamerror"
	"github.com/gin-gonic/gin"
	"sort"
)

const (
	typeSafeTestDefaultState    = "Sub2API connection test"
	typeSafeTestQuestionID      = "connection_test"
	typeSafeTestMaxPreviewBytes = 2000
)

// testSystemOneAccountConnection probes a decision model with a minimal native
// System One request. TypeSafe accounts never speak the Claude protocol, so
// they must not fall through to testClaudeAccountConnection (which would send
// the key to /v1/messages and could misclassify the account).
func (s *AccountTestService) testSystemOneAccountConnection(c *gin.Context, account *domain.Account, requested, prompt string) error {
	ctx := c.Request.Context()
	if account.Type != domain.AccountTypeAPIKey {
		return s.sendErrorAndEnd(c, fmt.Sprintf("Unsupported account type: %s", account.Type))
	}
	apiKey := account.GetSystemOneAPIKey()
	if apiKey == "" {
		return s.sendErrorAndEnd(c, "No API key available")
	}
	baseURL, err := s.validateUpstreamBaseURL(account.GetSystemOneBaseURL())
	if err != nil {
		return s.sendErrorAndEnd(c, fmt.Sprintf("Invalid base URL: %s", err.Error()))
	}

	state := strings.TrimSpace(prompt)
	if state == "" {
		state = typeSafeTestDefaultState
	}
	if requested == "" || !account.IsModelSupported(requested) {
		requested = typesafe.JevLatestModel
		if !account.IsModelSupported(requested) {
			names := account.SystemOnePublicModels()
			sort.Strings(names)
			if len(names) == 0 {
				return s.sendErrorAndEnd(c, "No System One model available")
			}
			requested = names[0]
		}
	}
	model := account.GetMappedModel(requested)
	payload, err := json.Marshal(map[string]any{
		"model": model,
		"state": state,
		"questions": map[string]any{
			typeSafeTestQuestionID: map[string]any{
				"type":         "noul",
				"instructions": "Is this text a connection test?",
			},
		},
	})
	if err != nil {
		return s.sendErrorAndEnd(c, "Failed to create test payload")
	}

	c.Writer.Header().Set("Content-Type", "text/event-stream")
	c.Writer.Header().Set("Cache-Control", "no-cache")
	c.Writer.Header().Set("Connection", "keep-alive")
	c.Writer.Header().Set("X-Accel-Buffering", "no")
	c.Writer.Flush()

	s.sendEvent(c, domain.TestEvent{Type: "test_start", Model: model})

	req, err := typesafe.NewSystemOneRequest(ctx, baseURL, apiKey, payload)
	if err != nil {
		return s.sendErrorAndEnd(c, "Failed to create request")
	}
	account.ApplyHeaderOverrides(req.Header)
	proxyURL := ""
	if account.ProxyID != nil && account.Proxy != nil {
		proxyURL = account.Proxy.URL()
	}
	resp, err := accounttransport.DoAccountHTTPUpstream(s.httpUpstream, req, proxyURL, account)
	if err != nil {
		return s.sendErrorAndEnd(c, fmt.Sprintf("Request failed: %s", upstreamerror.SanitizeUpstreamErrorMessage(err.Error())))
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
		errMsg := fmt.Sprintf("API returned %d: %s", resp.StatusCode, ops.TruncateString(string(body), typeSafeTestMaxPreviewBytes))
		// 401/403 表示 API Key 无效或被上游拒绝，标记为 error 状态。
		if (resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden) && s.accountRepo != nil {
			_ = s.accountRepo.SetError(ctx, account.ID, errMsg)
		}
		return s.sendErrorAndEnd(c, errMsg)
	}

	decoded, err := typesafe.DecodeSystemOneResponse(resp.Body)
	if err != nil {
		return s.sendErrorAndEnd(c, fmt.Sprintf("Invalid System One response: %s", err.Error()))
	}
	s.sendEvent(c, domain.TestEvent{Type: "content", Text: ops.TruncateString(string(decoded.Body), typeSafeTestMaxPreviewBytes)})
	s.sendEvent(c, domain.TestEvent{Type: "test_complete", Success: true})
	return nil
}
