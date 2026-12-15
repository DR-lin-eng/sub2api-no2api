package gateway

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/accounttransport"
	clientidentity "github.com/DR-lin-eng/sub2api-no2api/internal/application/clientidentity"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	openaiupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/openai"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

var errOpenAIWorkspaceRoutingUnavailable = errors.New("openai workspace routing unavailable")

var errOpenAIWorkspaceRoutingDiscoveryDenied = errors.New("workspace discovery access denied")

type openAIWorkspaceRouting struct {
	chatGPTAccountID       string
	backendOrigin          string
	accountRoutingOverride string
}

type cachedOpenAIWorkspaceRouting struct {
	tokenDigest      [sha256.Size]byte
	chatGPTAccountID string
	routing          openAIWorkspaceRouting
	expiresAt        time.Time
}

type openAIWorkspaceRoutingWireEntry struct {
	ID                     string                             `json:"id"`
	AccountID              string                             `json:"account_id"`
	WorkspaceBackendOrigin *string                            `json:"workspace_backend_origin"`
	AccountRoutingOverride *string                            `json:"account_routing_override"`
	Account                *openAIWorkspaceRoutingWireAccount `json:"account"`
}

type openAIWorkspaceRoutingWireAccount struct {
	AccountID              string  `json:"account_id"`
	WorkspaceBackendOrigin *string `json:"workspace_backend_origin"`
	AccountRoutingOverride *string `json:"account_routing_override"`
}

func (s *OpenAIGatewayService) enableOpenAIWorkspaceRouting() {
	if s != nil {
		s.openAIWorkspaceRoutingEnabled = true
	}
}

func (s *OpenAIGatewayService) resolveOpenAIWorkspaceRouting(
	ctx context.Context,
	account *domain.Account,
	accessToken string,
) (*openAIWorkspaceRouting, error) {
	if s == nil || !s.openAIWorkspaceRoutingEnabled || account == nil || !account.IsOpenAIOAuth() || account.IsOpenAIAgentIdentity() || account.IsOpenAIPersonalAccessToken() {
		return nil, nil
	}
	// OAuth custom/global relays do not expose the first-party WHAM discovery
	// contract. Never send the account bearer to the discovery endpoint for a
	// relay; the relay's configured route remains authoritative.
	if _, official, err := s.openAIOAuthCodexTargetURLWithContext(ctx, account); err != nil {
		return nil, fmt.Errorf("%w: resolve OAuth target", errOpenAIWorkspaceRoutingUnavailable)
	} else if !official {
		return nil, nil
	}
	// Workspace discovery is an account-authenticated request. Keep the bearer
	// token on the verified first-party ChatGPT origin; custom/global relays are
	// deliberately left on their existing route until an explicit trusted
	// discovery contract exists for that relay.
	if s.httpUpstream == nil {
		return nil, fmt.Errorf("%w: HTTP upstream is not configured", errOpenAIWorkspaceRoutingUnavailable)
	}

	credentialAccount, err := gatewayprotocol.ResolveCredentialAccount(ctx, s.accountRepo, account)
	if stopped := checkOpenAIDispatch(ctx); stopped != nil {
		return nil, stopped
	}
	if err != nil {
		return nil, fmt.Errorf("%w: resolve credential account", errOpenAIWorkspaceRoutingUnavailable)
	}
	if credentialAccount == nil {
		return nil, fmt.Errorf("%w: credential account is missing", errOpenAIWorkspaceRoutingUnavailable)
	}
	// Desktop environment/workspace requests re-check both account and user
	// ownership before rebuilding routing headers. Do the same at discovery time
	// so a rotated token cannot keep a durable connection or workspace route
	// attached to the previous principal.
	if err := openaiupstream.ValidateOpenAIOAuthRequestPrincipal(credentialAccount, accessToken); err != nil {
		return nil, err
	}
	chatGPTAccountID, accountChanged := openaiupstream.OpenAIWorkspaceRoutingAccountID(credentialAccount, accessToken)
	if accountChanged {
		return nil, fmt.Errorf("%w: token account changed", errOpenAIWorkspaceRoutingUnavailable)
	}
	if chatGPTAccountID == "" {
		return nil, nil
	}
	accessToken = strings.TrimSpace(accessToken)
	if accessToken == "" {
		return nil, fmt.Errorf("%w: access token is missing", errOpenAIWorkspaceRoutingUnavailable)
	}

	tokenDigest := sha256.Sum256([]byte(accessToken))
	if cached, ok := s.loadOpenAIWorkspaceRouting(credentialAccount.ID, tokenDigest, chatGPTAccountID); ok {
		return &cached, nil
	}

	flightKey := fmt.Sprintf("%d:%x:%s", credentialAccount.ID, tokenDigest, chatGPTAccountID)
	value, err := shareOpenAIPreparation(ctx, &s.openAIWorkspaceRoutingSF, flightKey, func() (any, error) {
		if cached, ok := s.loadOpenAIWorkspaceRouting(credentialAccount.ID, tokenDigest, chatGPTAccountID); ok {
			return cached, nil
		}
		routing, discoverErr := s.discoverOpenAIWorkspaceRouting(
			ctx,
			account,
			credentialAccount,
			accessToken,
			chatGPTAccountID,
		)
		if stopped := checkOpenAIDispatch(ctx); stopped != nil {
			return nil, stopped
		}
		var expiresAt time.Time
		if errors.Is(discoverErr, errOpenAIWorkspaceRoutingDiscoveryDenied) {
			// A Codex bearer can be accepted by Responses while WHAM discovery
			// denies access. Let the model endpoint validate authentication rather
			// than turning this auxiliary 401/403 into a synthetic model 502.
			// Keep the default official route, selected principal and redirect
			// protection; retry discovery shortly, or immediately on token change.
			routing = openAIWorkspaceRouting{
				chatGPTAccountID:       chatGPTAccountID,
				backendOrigin:          "NO_CONSTRAINT",
				accountRoutingOverride: "NO_CONSTRAINT",
			}
			expiresAt = time.Now().Add(gatewayprotocol.OpenAIWorkspaceRoutingDeniedTTL)
			slog.Info("openai workspace routing discovery denied; using default Codex route",
				"account_id", account.ID,
				"credential_account_id", credentialAccount.ID,
				"retry_after_seconds", gatewayprotocol.OpenAIWorkspaceRoutingDeniedTTL.Seconds(),
			)
		} else if discoverErr != nil {
			return nil, discoverErr
		}
		s.openAIWorkspaceRoutingCache.Store(credentialAccount.ID, cachedOpenAIWorkspaceRouting{
			tokenDigest:      tokenDigest,
			chatGPTAccountID: chatGPTAccountID,
			routing:          routing,
			expiresAt:        expiresAt,
		})
		return routing, nil
	})
	if IsOpenAIDispatchStopped(err) {
		return nil, err
	}
	if err != nil {
		slog.Warn("openai workspace routing discovery failed",
			"account_id", account.ID,
			"credential_account_id", credentialAccount.ID,
			"error", err,
		)
		return nil, err
	}
	routing, ok := value.(openAIWorkspaceRouting)
	if !ok {
		return nil, fmt.Errorf("%w: invalid discovery result", errOpenAIWorkspaceRoutingUnavailable)
	}
	return &routing, nil
}

func (s *OpenAIGatewayService) loadOpenAIWorkspaceRouting(
	accountID int64,
	tokenDigest [sha256.Size]byte,
	chatGPTAccountID string,
) (openAIWorkspaceRouting, bool) {
	if s == nil {
		return openAIWorkspaceRouting{}, false
	}
	value, ok := s.openAIWorkspaceRoutingCache.Load(accountID)
	if !ok {
		return openAIWorkspaceRouting{}, false
	}
	cached, ok := value.(cachedOpenAIWorkspaceRouting)
	if !ok || cached.tokenDigest != tokenDigest || cached.chatGPTAccountID != chatGPTAccountID ||
		(!cached.expiresAt.IsZero() && !time.Now().Before(cached.expiresAt)) {
		return openAIWorkspaceRouting{}, false
	}
	return cached.routing, true
}

func (s *OpenAIGatewayService) discoverOpenAIWorkspaceRouting(
	ctx context.Context,
	routeAccount *domain.Account,
	credentialAccount *domain.Account,
	accessToken string,
	chatGPTAccountID string,
) (openAIWorkspaceRouting, error) {
	discoveryCtx, cancel := context.WithTimeout(ctx, gatewayprotocol.OpenAIWorkspaceRoutingTimeout)
	defer cancel()
	discoveryCtx = accounttransport.WithHTTPUpstreamRedirectsDisabled(
		accounttransport.WithHTTPUpstreamProfile(discoveryCtx, accounttransport.HTTPUpstreamProfileOpenAI),
	)
	req, err := http.NewRequestWithContext(discoveryCtx, http.MethodGet, gatewayprotocol.OpenAIWorkspaceRoutingDiscoveryURL, nil)
	if err != nil {
		return openAIWorkspaceRouting{}, fmt.Errorf("%w: build discovery request", errOpenAIWorkspaceRoutingUnavailable)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Cache-Control", gatewayprotocol.OpenAIWorkspaceRoutingCacheControl)
	req.Header.Set("Authorization", "Bearer "+accessToken)
	SetOpenAIChatGPTAccountHeaders(req.Header, credentialAccount)
	identity := clientidentity.ResolveCodexOutboundIdentity(s.codexIdentityOverrideUA(credentialAccount))
	req.Header.Set("User-Agent", identity.UserAgent)
	req.Header.Set("originator", identity.Originator)
	req.Header.Set("version", identity.Version)

	proxyURL := ""
	if routeAccount.ProxyID != nil && routeAccount.Proxy != nil {
		proxyURL = routeAccount.Proxy.URL()
	}
	resp, err := s.doAccountHTTPUpstream(req, proxyURL, routeAccount)
	if err != nil {
		if IsOpenAIDispatchStopped(err) || isOpenAIOAuthPrincipalChangedError(err) {
			return openAIWorkspaceRouting{}, err
		}
		return openAIWorkspaceRouting{}, fmt.Errorf("%w: discovery request failed", errOpenAIWorkspaceRoutingUnavailable)
	}
	if resp == nil {
		return openAIWorkspaceRouting{}, fmt.Errorf("%w: empty discovery response", errOpenAIWorkspaceRoutingUnavailable)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, gatewayprotocol.OpenAIWorkspaceRoutingBodyLimit+1))
	if err != nil {
		return openAIWorkspaceRouting{}, fmt.Errorf("%w: read discovery response", errOpenAIWorkspaceRoutingUnavailable)
	}
	if len(body) > gatewayprotocol.OpenAIWorkspaceRoutingBodyLimit {
		return openAIWorkspaceRouting{}, fmt.Errorf("%w: discovery response is too large", errOpenAIWorkspaceRoutingUnavailable)
	}
	if denied := openAIWorkspaceIPFailure(credentialAccount, resp.StatusCode, resp.Header, body); denied != nil {
		return openAIWorkspaceRouting{}, denied
	}
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return openAIWorkspaceRouting{}, fmt.Errorf("%w: %w (HTTP %d)", errOpenAIWorkspaceRoutingUnavailable, errOpenAIWorkspaceRoutingDiscoveryDenied, resp.StatusCode)
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return openAIWorkspaceRouting{}, fmt.Errorf("%w: discovery returned HTTP %d", errOpenAIWorkspaceRoutingUnavailable, resp.StatusCode)
	}
	routing, err := parseOpenAIWorkspaceRoutingResponse(body, chatGPTAccountID)
	if err != nil {
		return openAIWorkspaceRouting{}, fmt.Errorf("%w: %v", errOpenAIWorkspaceRoutingUnavailable, err)
	}
	routing.chatGPTAccountID = chatGPTAccountID
	return routing, nil
}

func parseOpenAIWorkspaceRoutingResponse(body []byte, chatGPTAccountID string) (openAIWorkspaceRouting, error) {
	var envelope struct {
		Accounts json.RawMessage `json:"accounts"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return openAIWorkspaceRouting{}, errors.New("invalid accounts response")
	}
	if len(envelope.Accounts) == 0 || string(envelope.Accounts) == "null" {
		return openAIWorkspaceRouting{}, errors.New("accounts response is missing accounts")
	}

	entries := make([]openAIWorkspaceRoutingWireEntry, 0)
	if err := json.Unmarshal(envelope.Accounts, &entries); err != nil {
		var mapped map[string]json.RawMessage
		if mapErr := json.Unmarshal(envelope.Accounts, &mapped); mapErr != nil {
			return openAIWorkspaceRouting{}, errors.New("accounts response has invalid accounts")
		}
		for key, raw := range mapped {
			var entry openAIWorkspaceRoutingWireEntry
			if entryErr := json.Unmarshal(raw, &entry); entryErr != nil {
				continue
			}
			if strings.TrimSpace(entry.ID) == "" && strings.TrimSpace(entry.AccountID) == "" {
				entry.ID = key
			}
			entries = append(entries, entry)
		}
	}

	var selected *openAIWorkspaceRoutingWireEntry
	for index := range entries {
		entryID := openAIWorkspaceRoutingEntryID(entries[index])
		if entryID != chatGPTAccountID {
			continue
		}
		if selected != nil {
			return openAIWorkspaceRouting{}, errors.New("selected workspace is duplicated")
		}
		selected = &entries[index]
	}
	if selected == nil {
		return openAIWorkspaceRouting{}, errors.New("selected workspace is missing")
	}

	backendOrigin, override := openAIWorkspaceRoutingEntryValues(*selected)
	return validateOpenAIWorkspaceRouting(backendOrigin, override)
}

func openAIWorkspaceRoutingEntryID(entry openAIWorkspaceRoutingWireEntry) string {
	for _, candidate := range []string{entry.ID, entry.AccountID} {
		if value := strings.TrimSpace(candidate); value != "" {
			return value
		}
	}
	if entry.Account != nil {
		return strings.TrimSpace(entry.Account.AccountID)
	}
	return ""
}

func openAIWorkspaceRoutingEntryValues(entry openAIWorkspaceRoutingWireEntry) (string, string) {
	backendOrigin := entry.WorkspaceBackendOrigin
	override := entry.AccountRoutingOverride
	if entry.Account != nil {
		if backendOrigin == nil {
			backendOrigin = entry.Account.WorkspaceBackendOrigin
		}
		if override == nil {
			override = entry.Account.AccountRoutingOverride
		}
	}
	if backendOrigin == nil || override == nil {
		return "", ""
	}
	return *backendOrigin, *override
}

func validateOpenAIWorkspaceRouting(backendOrigin, override string) (openAIWorkspaceRouting, error) {
	if backendOrigin != strings.TrimSpace(backendOrigin) || override != strings.TrimSpace(override) {
		return openAIWorkspaceRouting{}, errors.New("workspace routing contains surrounding whitespace")
	}
	switch override {
	case "NO_CONSTRAINT", "us", "us_cr":
	default:
		return openAIWorkspaceRouting{}, errors.New("workspace routing override is invalid")
	}
	if backendOrigin == "NO_CONSTRAINT" {
		return openAIWorkspaceRouting{backendOrigin: backendOrigin, accountRoutingOverride: override}, nil
	}
	parsed, err := url.Parse(backendOrigin)
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" || parsed.User != nil ||
		(parsed.Path != "" && parsed.Path != "/") || parsed.RawQuery != "" || parsed.Fragment != "" {
		return openAIWorkspaceRouting{}, errors.New("workspace backend must be an HTTPS origin")
	}
	return openAIWorkspaceRouting{
		backendOrigin:          (&url.URL{Scheme: parsed.Scheme, Host: parsed.Host}).String(),
		accountRoutingOverride: override,
	}, nil
}

func applyOpenAIWorkspaceRoutingURL(rawURL string, routing *openAIWorkspaceRouting, replaceOrigin bool) (string, error) {
	if routing == nil || !replaceOrigin || routing.backendOrigin == "NO_CONSTRAINT" {
		return rawURL, nil
	}
	target, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return "", fmt.Errorf("invalid OpenAI target URL: %w", err)
	}
	backend, err := url.Parse(routing.backendOrigin)
	if err != nil {
		return "", fmt.Errorf("invalid workspace backend origin: %w", err)
	}
	target.Scheme = backend.Scheme
	target.Host = backend.Host
	target.User = nil
	return target.String(), nil
}

func isOfficialChatGPTCodexURL(rawURL string) bool {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	return err == nil && parsed != nil && strings.EqualFold(parsed.Hostname(), "chatgpt.com")
}

func applyOpenAIWorkspaceRoutingHeader(headers http.Header, routing *openAIWorkspaceRouting) {
	if headers == nil {
		return
	}
	deleteOpenAIHeaderEqualFold(headers, gatewayprotocol.OpenAIAccountRoutingOverrideHeader)
	if routing == nil {
		return
	}
	if routing.chatGPTAccountID != "" {
		headers.Set("chatgpt-account-id", routing.chatGPTAccountID)
	}
	switch routing.accountRoutingOverride {
	case "us", "us_cr":
		headers.Set(gatewayprotocol.OpenAIAccountRoutingOverrideHeader, routing.accountRoutingOverride)
	}
}

func withOpenAIWorkspaceRoutingRedirectPolicy(ctx context.Context, routing *openAIWorkspaceRouting) context.Context {
	if routing == nil {
		return ctx
	}
	return accounttransport.WithHTTPUpstreamRedirectsDisabled(ctx)
}

func newOpenAIWorkspaceRoutingFailoverError(err error) error {
	if IsOpenAIDispatchStopped(err) || isOpenAIOAuthPrincipalChangedError(err) {
		return err
	}
	var failure *domain.UpstreamFailoverError
	if errors.As(err, &failure) && failure.Reason == OpenAIWorkspaceIPDeniedReason {
		return failure
	}
	return &domain.UpstreamFailoverError{
		StatusCode:        http.StatusBadGateway,
		Scope:             domain.GatewayFailureScopeAccount,
		Reason:            gatewayprotocol.OpenAIWorkspaceRoutingFailureReason,
		NextAccountAction: domain.NextAccountRetry,
		ClientStatusCode:  http.StatusBadGateway,
		ClientMessage:     "OpenAI workspace routing is temporarily unavailable",
	}
}
