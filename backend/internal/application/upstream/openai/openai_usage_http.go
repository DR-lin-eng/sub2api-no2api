package openai

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/accounttransport"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	platformegress "github.com/DR-lin-eng/sub2api-no2api/internal/platform/egress"
	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
)

const openAIUsageBaseURL = "https://chatgpt.com/backend-api"

type usageExpectedOwnerKey struct{}

func validateUsageOwner(ctx context.Context, current *domain.Account) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	expected, _ := ctx.Value(usageExpectedOwnerKey{}).(*domain.Account)
	if expected == nil {
		return nil
	}
	if ValidateOpenAIOAuthRefreshPrincipal(expected, current) != nil ||
		!strings.EqualFold(quotaWorkspaceID(expected), quotaWorkspaceID(current)) ||
		strings.TrimSpace(expected.GetChatGPTUserID()) != strings.TrimSpace(current.GetChatGPTUserID()) {
		return infraerrors.Conflict("OPENAI_USAGE_ACCOUNT_CHANGED", "OpenAI usage account changed during the query")
	}
	return nil
}

func quotaWorkspaceID(account *domain.Account) string {
	if id := strings.TrimSpace(account.GetChatGPTAccountID()); id != "" {
		return id
	}
	// Legacy quota-only imports persisted the organization id.
	return strings.TrimSpace(account.GetOpenAIOrganizationID())
}

// These read-only usage resources use the same credentials, proxy, IPv6 route
// and TLS policy as quota queries. Never accept an upstream URL from the UI.
func (s *OpenAIQuotaService) usageHTTP(ctx context.Context, accountID int64, method, path string, query url.Values, body any) (int, http.Header, []byte, error) {
	var route platformegress.Route
	token, principal, proxyURL, fedRAMP, err := s.prepareUpstreamCall(ctx, accountID, &route)
	if err != nil {
		return 0, nil, nil, err
	}
	headers, _, err := s.buildCodexQuotaHeaders(ctx, accountID, token, principal, fedRAMP)
	if err != nil {
		return 0, nil, nil, err
	}
	headers["OAI-App-Brand"] = "codex"
	headers["x-openai-codex-pricing-chooser"] = "1"
	headers["x-openai-codex-usage-categories"] = "1"
	if strings.Contains(path, "monthly-usage") {
		headers["Cache-Control"], headers["Pragma"] = "no-store", "no-cache"
	}
	if path == "/codex/notification/subscriptions" {
		headers["X-OpenAI-Codex-Initial-Snapshot"] = "usage"
	}
	target := openAIUsageBaseURL + path
	if len(query) > 0 {
		target += "?" + query.Encode()
	}
	var payload []byte
	if body != nil {
		payload, err = json.Marshal(body)
		if err != nil {
			return 0, nil, nil, err
		}
	}
	if appsettings.CLevelTransportSimulationEnabledForPresence(s.settingsAvailable) && s.httpUpstream != nil {
		account, err := s.quotaCredentialAccount(ctx, accountID)
		if err != nil {
			return 0, nil, nil, err
		}
		return s.doCodexQuotaHTTP(ctx, account, method, target, headers, payload)
	}
	callCtx, cancel := context.WithTimeout(accounttransport.WithEgressRouteContext(ctx, route, s.cfg), openaiQuotaUpstreamTimeout)
	defer cancel()
	client, err := s.privacyClientFactory(callCtx, proxyURL)
	if err != nil {
		return 0, nil, nil, fmt.Errorf("usage transport unavailable")
	}
	request := client.R().SetContext(callCtx).SetHeaders(headers)
	if body != nil {
		request.SetBodyJsonBytes(payload)
	}
	if err := callCtx.Err(); err != nil {
		return 0, nil, nil, err
	}
	resp, err := request.Send(method, target)
	if err != nil {
		// Discovery replies and WS errors can contain signed URLs. Do not expose
		// raw transport errors, upstream response bodies or URLs to the browser.
		return 0, nil, nil, fmt.Errorf("usage request failed")
	}
	if int64(len(resp.Bytes())) > openAICodexAuxiliaryBodyLimit {
		return 0, nil, nil, fmt.Errorf("usage response exceeds the size limit")
	}
	return resp.StatusCode, resp.Header.Clone(), resp.Bytes(), nil
}
