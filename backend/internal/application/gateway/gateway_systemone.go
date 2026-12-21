package gateway

import (
	"context"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"strings"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/accounttransport"
	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/typesafe"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/sjson"
)

// SystemOneRequest carries the already validated public name and the same
// pricing inputs as the usage record. The native body is never parsed twice.
type SystemOneRequest struct {
	Model       string
	APIKey      *domain.APIKey
	UsageFields appbilling.ChannelUsageFields
}

type SystemOnePricingError struct{ Model string }

func (e *SystemOnePricingError) Error() string {
	return fmt.Sprintf("model %q has no pricing configured and cannot be billed. Configure base, group or channel pricing or adjust the account model list", e.Model)
}

// SystemOnePricing freezes the admitted price for the asynchronous settlement.
type SystemOnePricing struct {
	model    string
	resolved *domain.ResolvedPricing
}

func (s *GatewayService) systemOnePrice(ctx context.Context, req SystemOneRequest, account *domain.Account, outbound string) (*SystemOnePricing, error) {
	primary := req.Model
	if account.IsOllamaCloud() || req.UsageFields.BillingModelSource == domain.BillingModelSourceUpstream {
		primary = outbound
	}
	preferred := ""
	switch req.UsageFields.BillingModelSource {
	case domain.BillingModelSourceChannelMapped:
		preferred = req.UsageFields.ChannelMappedModel
	case domain.BillingModelSourceRequested:
		preferred = req.UsageFields.OriginalModel
	}
	candidates := [...]string{preferred, primary, outbound, req.Model}
	for i, name := range candidates {
		if name == "" || duplicateBillingFallback(candidates[:i], name) {
			continue
		}
		resolved := s.resolveBillingPricing(ctx, req.APIKey, name)
		configured := isExplicitAdminPricing(resolved) && appbilling.ResolvedConfiguredPriceHasValue(resolved)
		if resolved == nil || (resolved.Mode != "" && resolved.Mode != domain.BillingModeToken && resolved.Mode != domain.BillingModePerRequest) {
			continue
		}
		// Public aliases on composite routes cannot override concrete rates
		// just by resembling a model family. Multiplier-only cards need a base.
		if !configured {
			if req.APIKey != nil && req.APIKey.Group != nil && req.APIKey.Group.Platform == domain.PlatformComposite && name != primary && name != outbound {
				continue
			}
			if s.billingService == nil || !s.billingService.HasIdentifiedTokenPricing(name) || resolved.BasePricing == nil {
				continue
			}
		}
		return &SystemOnePricing{model: name, resolved: resolved}, nil
	}
	return nil, &SystemOnePricingError{Model: primary}
}

type SystemOneForwardResult struct {
	Pricing *SystemOnePricing
	domain.ForwardResult
	StatusCode  int
	Body        []byte
	ContentType string
}

type SystemOneUpstreamError struct {
	StatusCode int
}

const SystemOneCredentialRejectedReason domain.GatewayFailureReason = "systemone_api_key_rejected"

// TypeSafeCredentialRejectedReason preserves the legacy service alias.
const TypeSafeCredentialRejectedReason = SystemOneCredentialRejectedReason

func (e *SystemOneUpstreamError) Error() string {
	return fmt.Sprintf("system one upstream rejected request with status %d", e.StatusCode)
}

func (s *GatewayService) ForwardSystemOne(ctx context.Context, c *gin.Context, account *domain.Account, body []byte, input SystemOneRequest) (*SystemOneForwardResult, error) {
	started := time.Now()
	if !account.IsSystemOneCapable() || !account.IsModelSupported(input.Model) {
		return nil, errors.New("invalid system one account or model")
	}
	key := account.GetSystemOneAPIKey()
	if key == "" {
		return nil, errors.New("system one api key is missing")
	}
	baseURL, err := s.ValidateUpstreamBaseURL(account.GetSystemOneBaseURL())
	if err != nil {
		return nil, err
	}
	mappedModel := strings.TrimSpace(account.GetMappedModel(input.Model))
	if mappedModel == "" {
		return nil, errors.New("empty system one model mapping")
	}
	pricing, err := s.systemOnePrice(ctx, input, account, mappedModel)
	if err != nil {
		return nil, err
	}
	if mappedModel != input.Model {
		body, err = sjson.SetBytes(body, "model", mappedModel)
		if err != nil {
			return nil, fmt.Errorf("apply System One account model mapping: %w", err)
		}
	}
	req, err := typesafe.NewSystemOneRequest(ctx, baseURL, key, body)
	if err != nil {
		return nil, err
	}
	account.ApplyHeaderOverridesWithContext(ctx, req.Header)
	upstreamURL := req.URL.Scheme + "://" + req.URL.Host + req.URL.Path
	proxyURL := ""
	if account.ProxyID != nil && account.Proxy != nil {
		proxyURL = account.Proxy.URL()
	}
	resp, err := accounttransport.DoAccountHTTPUpstream(s.httpUpstream, req, proxyURL, account)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		ops.AppendOpsUpstreamError(c, domain.OpsUpstreamErrorEvent{Platform: account.Platform, AccountID: account.ID, AccountName: account.Name, UpstreamURL: upstreamURL, Kind: "transport_error", Message: "System One transport unavailable"})
		return nil, &domain.UpstreamFailoverError{StatusCode: http.StatusBadGateway, ResponseBody: []byte(`{"error":{"message":"System One transport unavailable"}}`), Scope: domain.GatewayFailureScopeAccount}
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return nil, s.handleSystemOneErrorResponse(ctx, c, account, resp, upstreamURL, input.Model)
	}

	decoded, err := typesafe.DecodeSystemOneResponse(resp.Body)
	if err != nil {
		// The upstream accepted (and may have charged) this request but the
		// gateway cannot relay it; keep an ops trail for reconciliation.
		ops.InternalSetOpsUpstreamError(c, resp.StatusCode, err.Error(), "")
		ops.AppendOpsUpstreamError(c, domain.OpsUpstreamErrorEvent{
			Passthrough:        true,
			Platform:           account.Platform,
			AccountID:          account.ID,
			AccountName:        account.Name,
			UpstreamStatusCode: resp.StatusCode,
			UpstreamRequestID:  resp.Header.Get("x-request-id"),
			UpstreamURL:        upstreamURL,
			Kind:               "response_error",
			Message:            err.Error(),
		})
		return nil, err
	}
	return &SystemOneForwardResult{Pricing: pricing,
		ForwardResult: domain.ForwardResult{
			RequestID:             resp.Header.Get("x-request-id"),
			Usage:                 domain.ClaudeUsage{InputTokens: decoded.Usage.InputTokens, OutputTokens: decoded.Usage.OutputTokens},
			Model:                 input.Model,
			UpstreamModel:         mappedModel,
			UpstreamResponseModel: decoded.Model,
			Duration:              time.Since(started),
		},
		StatusCode:  resp.StatusCode,
		Body:        decoded.Body,
		ContentType: systemOneResponseContentType(resp.Header.Get("Content-Type")),
	}, nil
}

// IsSystemOneRequestErrorStatus reports upstream statuses that describe the
// caller's own payload (malformed, unprocessable, or too large).
func IsSystemOneRequestErrorStatus(status int) bool {
	switch status {
	case http.StatusBadRequest, http.StatusRequestEntityTooLarge, http.StatusUnprocessableEntity:
		return true
	default:
		return false
	}
}

// handleSystemOneErrorResponse applies the shared account error policy to a
// non-2xx System One response. 400/413/422 describe the caller's own payload, so
// they never touch account state (a tenant must not be able to disable an
// account with bad input) and are not retried elsewhere. Every other status
// goes through the account error policy (custom error codes, temporary
// unschedulable rules, pool mode) and fails over when the status is retryable
// or the policy took the account out of rotation.
func (s *GatewayService) handleSystemOneErrorResponse(ctx context.Context, c *gin.Context, account *domain.Account, resp *http.Response, upstreamURL, requestedModel string) error {
	_, _ = s.readUpstreamErrorBody(resp)
	upstreamMsg := fmt.Sprintf("System One upstream returned HTTP %d", resp.StatusCode)
	policyBody := []byte(fmt.Sprintf(`{"error":{"message":"%s"}}`, upstreamMsg))
	ops.InternalSetOpsUpstreamError(c, resp.StatusCode, upstreamMsg, "")
	event := domain.OpsUpstreamErrorEvent{
		Passthrough:        true,
		Platform:           account.Platform,
		AccountID:          account.ID,
		AccountName:        account.Name,
		UpstreamStatusCode: resp.StatusCode,
		UpstreamRequestID:  resp.Header.Get("x-request-id"),
		UpstreamURL:        upstreamURL,
		Kind:               "http_error",
		Message:            upstreamMsg,
	}

	if IsSystemOneRequestErrorStatus(resp.StatusCode) {
		ops.AppendOpsUpstreamError(c, event)
		return &SystemOneUpstreamError{StatusCode: resp.StatusCode}
	}

	shouldDisable := false
	if s.rateLimitService != nil {
		shouldDisable = s.rateLimitService.HandleUpstreamError(ctx, account, resp.StatusCode, resp.Header, policyBody, requestedModel)
	}
	if !shouldDisable && !s.shouldFailoverUpstreamError(resp.StatusCode) {
		ops.AppendOpsUpstreamError(c, event)
		return &SystemOneUpstreamError{StatusCode: resp.StatusCode}
	}

	event.Kind = "failover"
	ops.AppendOpsUpstreamError(c, event)
	failoverErr := &domain.UpstreamFailoverError{
		StatusCode:             resp.StatusCode,
		ResponseBody:           policyBody,
		ResponseHeaders:        resp.Header.Clone(),
		RetryableOnSameAccount: !shouldDisable && account.IsPoolMode() && account.IsPoolModeRetryableStatus(resp.StatusCode),
	}
	if resp.StatusCode == http.StatusUnauthorized {
		failoverErr.Stage = domain.GatewayFailureStageAccountAuth
		failoverErr.Scope = domain.GatewayFailureScopeAccount
		failoverErr.Reason = SystemOneCredentialRejectedReason
		failoverErr.NextAccountAction = domain.NextAccountRetry
	}
	return failoverErr
}

// systemOneResponseContentType keeps the upstream JSON media type (and its
// charset) but never relays a non-JSON type for a body already validated as
// JSON, so the gateway origin cannot be made to serve it as HTML.
func systemOneResponseContentType(raw string) string {
	mediaType, _, err := mime.ParseMediaType(strings.TrimSpace(raw))
	if err != nil {
		return "application/json"
	}
	if mediaType == "application/json" || (strings.HasPrefix(mediaType, "application/") && strings.HasSuffix(mediaType, "+json")) {
		return strings.TrimSpace(raw)
	}
	return "application/json"
}
