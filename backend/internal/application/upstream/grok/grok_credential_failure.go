package grok

import (
	"context"
	"errors"
	"strings"
	"time"

	tokenrefresh "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/refresh"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
	"github.com/gin-gonic/gin"
)

var ErrGrokCredentialStateUpdateFailed = errors.New("grok oauth account state update failed")

type GrokCredentialFailureClass struct {
	Scope     domain.GatewayFailureScope            `json:"-" yaml:"-"`
	Reason    domain.GatewayFailureReason           `json:"-" yaml:"-"`
	Action    domain.NextAccountAction              `json:"-" yaml:"-"`
	Permanent bool                                  `json:"-" yaml:"-"`
	Transient bool                                  `json:"-" yaml:"-"`
	Message   string                                `json:"-" yaml:"-"`
	Snapshot  *ports.GrokCredentialMutationSnapshot `json:"-" yaml:"-"`
}

func GrokCredentialAcquisitionContext(ctx context.Context, c *gin.Context) (context.Context, context.CancelFunc, bool) {
	if c == nil {
		return ctx, nil, false
	}
	deadline := time.Time{}
	if raw, ok := c.Get(domain.GrokCredentialFailoverDeadlineKey); ok {
		deadline, _ = raw.(time.Time)
	}
	if deadline.IsZero() {
		deadline = time.Now().Add(domain.GrokCredentialFailoverBudget)
		c.Set(domain.GrokCredentialFailoverDeadlineKey, deadline)
	}
	if !time.Now().Before(deadline) {
		return ctx, nil, true
	}
	acquireCtx, cancel := context.WithDeadline(ctx, deadline)
	return acquireCtx, cancel, false
}

func ClassifyGrokCredentialFailure(account *domain.Account, err error) GrokCredentialFailureClass {
	stableReason := strings.ToLower(strings.TrimSpace(infraerrors.Reason(err)))
	message := ""
	if err != nil {
		message = strings.ToLower(err.Error())
	}
	contains := func(values ...string) bool {
		for _, value := range values {
			if strings.Contains(stableReason, value) || strings.Contains(message, value) {
				return true
			}
		}
		return false
	}
	var providerConfigErr *tokenrefresh.ProviderConfigurationRefreshError
	var containmentErr *tokenrefresh.ProviderCycleContainmentRefreshError

	switch {
	case errors.Is(err, ErrGrokOAuthRefreshTokenMissing), errors.Is(err, errGrokOAuthAccessTokenMissing), errors.Is(err, errGrokOAuthAccessTokenExpired):
		return GrokCredentialFailureClass{Scope: domain.GatewayFailureScopeAccount, Reason: domain.GrokCredentialReasonMissing, Action: domain.NextAccountRetry, Permanent: true, Message: "Grok OAuth credentials are missing or expired"}
	case contains("invalid_grant", "invalid_refresh_token", "token_expired", "refresh_token_reused", "refresh_token_invalidated", "app_session_terminated"):
		return GrokCredentialFailureClass{Scope: domain.GatewayFailureScopeAccount, Reason: domain.GrokCredentialReasonRevoked, Action: domain.NextAccountRetry, Permanent: true, Message: "Grok OAuth credentials require account action"}
	case contains("grok_oauth_entitlement_denied", "entitlement_denied", "access_denied", "subscription required", "no active grok subscription"):
		return GrokCredentialFailureClass{Scope: domain.GatewayFailureScopeAccount, Reason: domain.GrokCredentialReasonEntitlement, Action: domain.NextAccountRetry, Permanent: true, Message: "Grok OAuth entitlement requires account action"}
	case errors.Is(err, errGrokOAuthConfiguredProxyMiss), contains("grok_oauth_proxy_not_found"):
		return GrokCredentialFailureClass{Scope: domain.GatewayFailureScopeAccount, Reason: domain.GrokCredentialReasonProxyInvalid, Action: domain.NextAccountRetry, Permanent: true, Message: "Grok OAuth account proxy configuration is invalid"}
	case errors.Is(err, domain.ErrOAuthRefreshAccountRereadFailed):
		return GrokCredentialFailureClass{Scope: domain.GatewayFailureScopeProvider, Reason: domain.GrokCredentialReasonProviderDown, Action: domain.NextAccountStop, Message: "Grok OAuth account state is temporarily unavailable"}
	case errors.Is(err, domain.ErrOAuthRefreshCredentialPersist):
		return GrokCredentialFailureClass{Scope: domain.GatewayFailureScopeProvider, Reason: domain.GrokCredentialReasonProviderDown, Action: domain.NextAccountStop, Message: "Grok OAuth shared credential state is temporarily unavailable"}
	case errors.As(err, &containmentErr):
		return GrokCredentialFailureClass{Scope: domain.GatewayFailureScopeProvider, Reason: domain.GrokCredentialReasonProviderDown, Action: domain.NextAccountStop, Message: "Grok OAuth provider state is temporarily unavailable"}
	case errors.Is(err, domain.ErrOAuthRefreshAccountStateChanged):
		return GrokCredentialFailureClass{Scope: domain.GatewayFailureScopeAccount, Reason: domain.GrokCredentialReasonAccountChanged, Action: domain.NextAccountRetry, Message: "Grok OAuth account eligibility changed"}
	case errors.As(err, &providerConfigErr):
		return GrokCredentialFailureClass{Scope: domain.GatewayFailureScopeProvider, Reason: domain.GrokCredentialReasonProviderConfig, Action: domain.NextAccountStop, Message: "Grok OAuth provider configuration is unavailable"}
	case errors.Is(err, errGrokOAuthRefreshNotConfigured), contains("invalid_client", "unauthorized_client", "invalid_scope", "unknown scope", "grok oauth service is not configured", "grok_oauth_proxy_not_available"):
		return GrokCredentialFailureClass{Scope: domain.GatewayFailureScopeProvider, Reason: domain.GrokCredentialReasonProviderConfig, Action: domain.NextAccountStop, Message: "Grok OAuth provider configuration is unavailable"}
	case contains("grok_oauth_proxy_lookup_failed"),
		contains("grok_oauth_token_refresh_failed") && contains("status 403") && (account == nil || account.ProxyID == nil):
		return GrokCredentialFailureClass{Scope: domain.GatewayFailureScopeProvider, Reason: domain.GrokCredentialReasonProviderDown, Action: domain.NextAccountStop, Message: "Grok OAuth provider is temporarily unavailable"}
	case contains("grok_oauth_client_init_failed") && (account == nil || account.ProxyID == nil):
		return GrokCredentialFailureClass{Scope: domain.GatewayFailureScopeProvider, Reason: domain.GrokCredentialReasonProviderConfig, Action: domain.NextAccountStop, Message: "Grok OAuth provider configuration is unavailable"}
	case contains("grok_oauth_request_failed") && (account == nil || account.ProxyID == nil):
		return GrokCredentialFailureClass{Scope: domain.GatewayFailureScopeProvider, Reason: domain.GrokCredentialReasonProviderDown, Action: domain.NextAccountStop, Message: "Grok OAuth provider is temporarily unavailable"}
	case contains("status 429", "status 500", "status 502", "status 503", "status 504") && (account == nil || account.ProxyID == nil):
		return GrokCredentialFailureClass{Scope: domain.GatewayFailureScopeProvider, Reason: domain.GrokCredentialReasonProviderDown, Action: domain.NextAccountStop, Message: "Grok OAuth provider is temporarily unavailable"}
	default:
		return GrokCredentialFailureClass{Scope: domain.GatewayFailureScopeAccount, Reason: domain.GrokCredentialReasonRefreshTransient, Action: domain.NextAccountRetry, Transient: true, Message: "Grok OAuth credential refresh is temporarily unavailable"}
	}
}

var InternalGrokCredentialMutationSnapshot = domain.InternalGrokCredentialMutationSnapshot
var GrokCredentialProxyIDsEqual = domain.GrokCredentialProxyIDsEqual

var WithGrokCredentialFailureSnapshot = domain.WithGrokCredentialFailureSnapshot
var GrokCredentialFailureSnapshot = domain.GrokCredentialFailureSnapshot
