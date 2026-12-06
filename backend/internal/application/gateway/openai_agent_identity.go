package gateway

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	openaiws "github.com/DR-lin-eng/sub2api-no2api/internal/application/openaiws"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	openaiupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/openai"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/upstreamerror"
)

// OpenAIAgentIdentityUnavailableClientMessage is intentionally generic: the
// underlying failure can contain account or proxy details that must stay in
// administrator-only state and logs.
const OpenAIAgentIdentityUnavailableClientMessage = "OpenAI Agent Identity authentication is unavailable"

type agentIdentityTaskRecoveredError struct{}

func (e *agentIdentityTaskRecoveredError) Error() string {
	return "agent identity task recovered"
}

// ValidateOpenAIAgentIdentityPrivateKey validates the stored PKCS#8 Ed25519
// form without returning or logging the key material.
func ValidateOpenAIAgentIdentityPrivateKey(encoded string) error {
	account := &domain.Account{Credentials: map[string]any{"agent_private_key": encoded}}
	_, err := openaiupstream.AgentIdentityPrivateKey(account)
	return err
}

func (s *OpenAIGatewayService) EnsureAgentIdentityTask(ctx context.Context, account *domain.Account, expectedTaskID string) error {
	if s == nil {
		return errors.New("openai gateway service is nil")
	}
	return openaiupstream.EnsureAgentIdentityTaskForAccount(ctx, s.accountRepo, s, &s.agentIdentityTaskMu, account, expectedTaskID, s.cfg)
}

type agentIdentityTaskRecoveryContextKey struct{}

func MarkAgentIdentityTaskRecoveryTried(ctx context.Context) context.Context {
	return context.WithValue(ctx, agentIdentityTaskRecoveryContextKey{}, true)
}

func AgentIdentityTaskRecoveryWasTried(ctx context.Context) bool {
	tried, _ := ctx.Value(agentIdentityTaskRecoveryContextKey{}).(bool)
	return tried
}

func isAgentIdentityTaskInvalidWSDialError(err *openaiws.OpenAIWSDialError) bool {
	return err != nil && openaiupstream.IsAgentIdentityTaskInvalidHTTPResponse(err.StatusCode, err.ResponseBody)
}

func (s *OpenAIGatewayService) buildOpenAIAuthenticationHeaders(ctx context.Context, account *domain.Account, token string) (http.Header, error) {
	if account == nil {
		return nil, errors.New("account is nil")
	}
	credAccount := account
	if account.IsShadow() {
		resolved, err := gatewayprotocol.ResolveCredentialAccount(ctx, s.accountRepo, account)
		if err != nil {
			return nil, err
		}
		credAccount = resolved
	}
	headers := make(http.Header)
	if credAccount != nil && credAccount.IsOpenAIAgentIdentity() {
		agentHeaders, err := BuildAgentIdentityAuthenticationHeaders(ctx, s.accountRepo, s, &s.agentIdentityTaskMu, credAccount, s.cfg)
		if err != nil {
			return nil, s.handleOpenAIAgentIdentityAuthenticationFailure(ctx, account, credAccount, err)
		}
		return agentHeaders, nil
	}
	if err := openaiupstream.ValidateOpenAIOAuthRequestPrincipal(credAccount, token); err != nil {
		return nil, err
	}
	headers.Set("Authorization", "Bearer "+token)
	return headers, nil
}

func BuildAgentIdentityAuthenticationHeaders(ctx context.Context, repo ports.AccountRepository, wsInvalidator ports.AgentIdentityWSConnectionInvalidator, taskMu *sync.Mutex, account *domain.Account, cfg *config.Config) (http.Header, error) {
	if account == nil || !account.IsOpenAIAgentIdentity() {
		return nil, errors.New("agent identity account is required")
	}
	if err := openaiupstream.EnsureAgentIdentityTaskForAccount(ctx, repo, wsInvalidator, taskMu, account, "", cfg); err != nil {
		return nil, err
	}
	key, err := openaiupstream.AgentIdentityKeyFromAccount(account)
	if err != nil {
		return nil, err
	}
	assertion, err := openaiupstream.BuildAgentAssertion(key, time.Now())
	if err != nil {
		return nil, err
	}
	headers := make(http.Header)
	headers.Set("Authorization", assertion)
	return headers, nil
}

func (s *OpenAIGatewayService) refreshOpenAIAgentIdentityHeaders(ctx context.Context, account *domain.Account, headers http.Header) (http.Header, error) {
	if account == nil {
		return openaiws.CloneHeader(headers), nil
	}
	credAccount := account
	if account.IsShadow() {
		resolved, err := gatewayprotocol.ResolveCredentialAccount(ctx, s.accountRepo, account)
		if err != nil {
			return nil, err
		}
		credAccount = resolved
	}
	if !credAccount.IsOpenAIAgentIdentity() {
		return openaiws.CloneHeader(headers), nil
	}
	refreshed := openaiws.CloneHeader(headers)
	if refreshed == nil {
		refreshed = make(http.Header)
	}
	authHeaders, err := BuildAgentIdentityAuthenticationHeaders(ctx, s.accountRepo, s, &s.agentIdentityTaskMu, credAccount, s.cfg)
	if err != nil {
		return nil, s.handleOpenAIAgentIdentityAuthenticationFailure(ctx, account, credAccount, err)
	}
	refreshed.Set("Authorization", authHeaders.Get("Authorization"))
	return refreshed, nil
}

func (s *OpenAIGatewayService) recoverAgentIdentityTask(ctx context.Context, account *domain.Account, expectedTaskID string) error {
	credAccount := account
	if account != nil && account.IsShadow() {
		resolved, err := gatewayprotocol.ResolveCredentialAccount(ctx, s.accountRepo, account)
		if err != nil {
			return err
		}
		credAccount = resolved
		if resolved != nil && strings.TrimSpace(expectedTaskID) == "" {
			expectedTaskID = strings.TrimSpace(resolved.GetCredential("task_id"))
		}
	}
	err := s.EnsureAgentIdentityTask(ctx, account, expectedTaskID)
	if err == nil || credAccount == nil || !credAccount.IsOpenAIAgentIdentity() {
		return err
	}
	return s.handleOpenAIAgentIdentityAuthenticationFailure(ctx, account, credAccount, err)
}

func newOpenAIAgentIdentityAuthenticationFailoverError() *domain.UpstreamFailoverError {
	return &domain.UpstreamFailoverError{
		StatusCode:        http.StatusServiceUnavailable,
		Stage:             domain.GatewayFailureStageAccountAuth,
		Scope:             domain.GatewayFailureScopeAccount,
		Reason:            domain.OpenAIAgentIdentityAuthFailureReason,
		NextAccountAction: domain.NextAccountRetry,
		ClientStatusCode:  http.StatusServiceUnavailable,
		ClientMessage:     OpenAIAgentIdentityUnavailableClientMessage,
	}
}

func (s *OpenAIGatewayService) handleOpenAIAgentIdentityAuthenticationFailure(
	ctx context.Context,
	selectedAccount *domain.Account,
	credentialAccount *domain.Account,
	cause error,
) error {
	if cause == nil {
		return nil
	}
	// A caller cancellation is request-scoped and says nothing about credential
	// health. Preserve it instead of quarantining a usable account.
	if ctx != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
	}
	if errors.Is(cause, context.Canceled) {
		return cause
	}

	detail := upstreamerror.SanitizeUpstreamErrorMessage(strings.TrimSpace(cause.Error()))
	if detail == "" {
		detail = "unknown Agent Identity authentication failure"
	}
	detail = ops.TruncateString(detail, 512)
	s.quarantineOpenAIAgentIdentityAccount(ctx, selectedAccount, credentialAccount, "Agent Identity authentication failed: "+detail)
	return newOpenAIAgentIdentityAuthenticationFailoverError()
}

func (s *OpenAIGatewayService) quarantineOpenAIAgentIdentityAccount(
	ctx context.Context,
	selectedAccount *domain.Account,
	credentialAccount *domain.Account,
	reason string,
) {
	if s == nil || credentialAccount == nil || !credentialAccount.IsOpenAIAgentIdentity() {
		return
	}

	// Block both the selected shadow (if any) and the credential owner so the
	// scheduler fast path cannot reselect either while the durable status update
	// propagates through repository and scheduler caches.
	if selectedAccount != nil {
		s.BlockAccountScheduling(selectedAccount, time.Time{}, "agent_identity_auth_error")
	}
	if selectedAccount == nil || selectedAccount.ID != credentialAccount.ID {
		s.BlockAccountScheduling(credentialAccount, time.Time{}, "agent_identity_auth_error")
	}

	if err := openaiupstream.SetOpenAIAgentIdentityAccountError(ctx, s.accountRepo, s, credentialAccount, reason); err != nil {
		slog.Warn("agent_identity_set_error_failed", "account_id", credentialAccount.ID, "error", err)
		return
	}
	slog.Warn("agent_identity_account_disabled", "account_id", credentialAccount.ID, "error", credentialAccount.ErrorMessage)
}

func (s *OpenAIGatewayService) disableOpenAIAgentIdentityOnForbidden(
	ctx context.Context,
	account *domain.Account,
	responseBody []byte,
) bool {
	if s == nil || account == nil {
		return false
	}
	stateCtx, cancel := gatewayprotocol.OpenAIAccountStateContext(ctx)
	defer cancel()
	credentialAccount := account
	if account.IsShadow() {
		resolved, err := gatewayprotocol.ResolveCredentialAccount(stateCtx, s.accountRepo, account)
		if err != nil || resolved == nil {
			return false
		}
		credentialAccount = resolved
	}
	if !credentialAccount.IsOpenAIAgentIdentity() {
		return false
	}
	message := appscheduler.BuildForbiddenErrorMessage(
		"Agent Identity access forbidden (403):",
		strings.TrimSpace(upstreamerror.InternalExtractUpstreamErrorMessage(responseBody)),
		responseBody,
		"credentials require account action",
	)
	s.quarantineOpenAIAgentIdentityAccount(stateCtx, account, credentialAccount, message)
	return true
}

func (s *OpenAIGatewayService) isAgentIdentityAccount(ctx context.Context, account *domain.Account) bool {
	if account == nil {
		return false
	}
	credAccount := account
	if account.IsShadow() {
		resolved, err := gatewayprotocol.ResolveCredentialAccount(ctx, s.accountRepo, account)
		if err != nil {
			return false
		}
		credAccount = resolved
	}
	return credAccount != nil && credAccount.IsOpenAIAgentIdentity()
}

func (s *OpenAIGatewayService) redactAgentIdentitySensitiveBody(ctx context.Context, account *domain.Account, body []byte) []byte {
	if !s.isAgentIdentityAccount(ctx, account) {
		return body
	}
	return openaiupstream.RedactAgentIdentitySensitiveBodyForAccount(ctx, s.accountRepo, account, body)
}
