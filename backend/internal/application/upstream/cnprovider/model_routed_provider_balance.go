package cnprovider

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/accounttransport"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	grokupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/grok"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
	"github.com/tidwall/gjson"
)

// Read-only credit balance probes for the model-routed Command Code and Cline
// platforms. They only refresh the admin balance snapshot; scheduling, wallet
// cooldowns and billing are unchanged. Keys of custom relays are never sent
// to the official account endpoints.
//
// Command Code (USD credits):
//
//	GET https://api.commandcode.ai/alpha/whoami                -> {org:{id}|null}
//	GET https://api.commandcode.ai/alpha/billing/credits[?orgId] -> {credits:{monthlyCredits,purchasedCredits,freeCredits}}
//
// Cline (USD credits, reported in micro-credits inside {success,data}):
//
//	GET https://api.cline.bot/api/v1/users/me            -> {data:{id}}
//	GET https://api.cline.bot/api/v1/users/{id}/balance  -> {data:{balance}}
const (
	commandCodeAccountAPIBase = "https://api.commandcode.ai"
	clineAccountAPIBase       = "https://api.cline.bot"
)

var errModelRoutedBalanceInvalid = errors.New("invalid balance response")

type modelRoutedBalanceHTTPError struct {
	status int
	body   string
}

func (e *modelRoutedBalanceHTTPError) Error() string {
	return fmt.Sprintf("HTTP %d: %s", e.status, e.body)
}

// modelRoutedBalanceSupported reports whether the account can query its
// official credit balance.
func modelRoutedBalanceSupported(account *domain.Account) bool {
	if account == nil || account.Type != domain.AccountTypeAPIKey {
		return false
	}
	switch account.Platform {
	case domain.PlatformCommandCode:
		return modelRoutedOfficialHost(account.GetOpenAIBaseURL(), "api.commandcode.ai")
	case domain.PlatformCline:
		return modelRoutedOfficialHost(account.GetOpenAIBaseURL(), "api.cline.bot")
	default:
		return false
	}
}

func modelRoutedOfficialHost(raw, host string) bool {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	return err == nil && strings.EqualFold(parsed.Scheme, "https") && strings.EqualFold(parsed.Hostname(), host)
}

func (s *CNProviderBalanceService) modelRoutedBalanceGet(ctx context.Context, account *domain.Account, apiKey, proxyURL, target string) (gjson.Result, error) {
	validatedURL, err := CnValidateProbeURL(s.cfg, target)
	if err != nil {
		return gjson.Result{}, infraerrors.New(http.StatusForbidden, "CN_BALANCE_URL_REJECTED", err.Error())
	}
	callCtx, cancel := context.WithTimeout(ctx, cnBalanceUpstreamTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(callCtx, http.MethodGet, validatedURL, nil)
	if err != nil {
		return gjson.Result{}, infraerrors.Newf(http.StatusInternalServerError, "CN_BALANCE_REQUEST_BUILD_FAILED", "build request: %v", err)
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("Accept", "application/json")
	account.ApplyHeaderOverrides(req.Header)
	resp, err := accounttransport.DoAccountHTTPUpstreamWithConcurrency(s.httpUpstream, req, proxyURL, account, grokupstream.MaxInt(account.Concurrency, 1))
	if err != nil {
		return gjson.Result{}, infraerrors.Newf(http.StatusBadGateway, "CN_BALANCE_REQUEST_FAILED", "upstream request failed: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, cnBalanceMaxBodyBytes))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return gjson.Result{}, &modelRoutedBalanceHTTPError{status: resp.StatusCode, body: gatewayprotocol.Truncate(strings.TrimSpace(string(body)), 240)}
	}
	if !gjson.ValidBytes(body) {
		return gjson.Result{}, errModelRoutedBalanceInvalid
	}
	parsed := gjson.ParseBytes(body)
	if success := parsed.Get("success"); success.Exists() {
		if !success.Bool() {
			return gjson.Result{}, &modelRoutedBalanceHTTPError{status: resp.StatusCode, body: gatewayprotocol.Truncate(parsed.Get("error").String(), 240)}
		}
		return parsed.Get("data"), nil
	}
	return parsed, nil
}

func (s *CNProviderBalanceService) commandCodeCredits(ctx context.Context, account *domain.Account, apiKey, proxyURL string) (float64, error) {
	who, err := s.modelRoutedBalanceGet(ctx, account, apiKey, proxyURL, commandCodeAccountAPIBase+"/alpha/whoami")
	if err != nil {
		return 0, err
	}
	target := commandCodeAccountAPIBase + "/alpha/billing/credits"
	// Personal accounts reject an empty orgId; organization keys must query
	// the organization wallet rather than the member's personal one.
	if orgID := strings.TrimSpace(who.Get("org.id").String()); orgID != "" {
		target += "?" + url.Values{"orgId": {orgID}}.Encode()
	}
	data, err := s.modelRoutedBalanceGet(ctx, account, apiKey, proxyURL, target)
	if err != nil {
		return 0, err
	}
	credits := data.Get("credits")
	if !credits.IsObject() {
		return 0, fmt.Errorf("%w: credits missing", errModelRoutedBalanceInvalid)
	}
	total := 0.0
	for _, field := range []string{"monthlyCredits", "purchasedCredits", "freeCredits"} {
		if value, ok := cnParseF64(credits.Get(field).Value()); ok {
			total += value
		}
	}
	return math.Round(total*10000) / 10000, nil
}

func (s *CNProviderBalanceService) clineCredits(ctx context.Context, account *domain.Account, apiKey, proxyURL string) (float64, error) {
	me, err := s.modelRoutedBalanceGet(ctx, account, apiKey, proxyURL, clineAccountAPIBase+"/api/v1/users/me")
	if err != nil {
		return 0, err
	}
	userID := strings.TrimSpace(me.Get("id").String())
	if userID == "" {
		return 0, fmt.Errorf("%w: missing user id", errModelRoutedBalanceInvalid)
	}
	data, err := s.modelRoutedBalanceGet(ctx, account, apiKey, proxyURL, clineAccountAPIBase+"/api/v1/users/"+url.PathEscape(userID)+"/balance")
	if err != nil {
		return 0, err
	}
	micro, ok := cnParseF64(data.Get("balance").Value())
	if !ok {
		return 0, fmt.Errorf("%w: missing balance", errModelRoutedBalanceInvalid)
	}
	return math.Round(micro/100) / 10000, nil
}

func (s *CNProviderBalanceService) queryModelRoutedBalance(ctx context.Context, account *domain.Account) (*CNProviderBalanceResult, error) {
	if !modelRoutedBalanceSupported(account) {
		return nil, infraerrors.New(http.StatusBadRequest, "CN_BALANCE_NO_ENDPOINT", "account provider has no balance endpoint for its configured base url")
	}
	apiKey := strings.TrimSpace(account.GetCNAPIKey())
	if apiKey == "" {
		return nil, infraerrors.New(http.StatusBadRequest, "CN_BALANCE_NO_APIKEY", "account api_key is empty")
	}
	proxyURL := s.resolveProxyURL(ctx, account)
	now := time.Now().UTC()
	result := &CNProviderBalanceResult{Provider: account.Platform, FetchedAt: now.Unix(), Available: true}
	var usd float64
	var err error
	if account.Platform == domain.PlatformCommandCode {
		usd, err = s.commandCodeCredits(ctx, account, apiKey, proxyURL)
	} else {
		usd, err = s.clineCredits(ctx, account, apiKey, proxyURL)
	}
	var httpErr *modelRoutedBalanceHTTPError
	switch {
	case errors.As(err, &httpErr):
		result.StatusCode = httpErr.status
		if httpErr.status == http.StatusUnauthorized || httpErr.status == http.StatusForbidden {
			result.Error = fmt.Sprintf("Authentication failed (HTTP %d)", httpErr.status)
		} else {
			result.Error = fmt.Sprintf("API error (HTTP %d): %s", httpErr.status, httpErr.body)
		}
		return result, nil
	case errors.Is(err, errModelRoutedBalanceInvalid):
		result.StatusCode = http.StatusOK
		result.Error = "Invalid balance response: " + err.Error()
		return result, nil
	case err != nil:
		return nil, err
	}
	result.StatusCode = http.StatusOK
	result.Success = true
	result.Balance, result.Currency = usd, "USD"
	result.Balances = []CNProviderBalanceEntry{{Currency: "USD", Balance: usd}}
	updates := map[string]any{
		gatewayprotocol.CnExtraKey(account.Platform, cnBalanceExtraSuffixBalance):  usd,
		gatewayprotocol.CnExtraKey(account.Platform, cnBalanceExtraSuffixCurrency): "USD",
		gatewayprotocol.CnExtraKey(account.Platform, cnBalanceExtraSuffixUpdated):  now.Format(time.RFC3339),
		gatewayprotocol.CnExtraKey(account.Platform, cnBalanceExtraSuffixBalances): []any{map[string]any{"currency": "USD", "balance": usd}},
	}
	if err := s.accountRepo.UpdateExtra(ctx, account.ID, updates); err != nil {
		slog.Warn("cn_balance_persist_failed", "account_id", account.ID, "provider", account.Platform, "error", err)
	} else {
		result.Persisted = true
	}
	return result, nil
}
