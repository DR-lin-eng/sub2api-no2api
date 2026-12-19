package openai

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain/adminaccess"
	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/upstreamerror"
)

// RefreshUsage is the explicit administrator refresh, with the same usage
// details as the quota card. Background queries and scoped keys stay read-only.
func (s *OpenAIQuotaService) RefreshUsage(ctx context.Context, accountID int64) (*gatewayprotocol.OpenAIQuotaUsage, error) {
	return s.queryUsage(ctx, accountID, true, true, adminaccess.PolicyFromContext(ctx) == nil)
}

func (s *OpenAIQuotaService) quotaQueryError(ctx context.Context, refresh bool, owner *domain.Account, token string, status int, headers http.Header, body []byte) error {
	err := gatewayprotocol.OpenAIAuthenticatedError(gatewayprotocol.MapUpstreamStatus(status), "OPENAI_QUOTA_UPSTREAM_ERROR", "quota query failed", status, headers, body)
	if refresh && status == http.StatusUnauthorized && !owner.IsOpenAIAgentIdentity() && quotaTokenRevoked(body) {
		return s.quotaTokenRevokedError(ctx, owner, token, err)
	}
	return err
}

// A generic 401 can mean the access token only needs refreshing. Classify the
// full response before truncating it for display, and never persist the body.
func quotaTokenRevoked(body []byte) bool {
	switch gatewayprotocol.ExtractUpstreamErrorCode(body) {
	case "token_revoked", "token_invalidated":
		return true
	case "":
		return strings.HasPrefix(strings.ToLower(strings.TrimSpace(upstreamerror.InternalExtractUpstreamErrorMessage(body))), "encountered invalidated oauth token")
	default:
		return false
	}
}

type openAIQuotaAuthErrorRepository interface {
	SetOpenAIOAuthErrorIfCredentialsUnchanged(ctx context.Context, id int64, credentials map[string]any, proxyID *int64, message string) (bool, error)
}

func (s *OpenAIQuotaService) quotaTokenRevokedError(ctx context.Context, owner *domain.Account, accessToken string, upstreamErr *infraerrors.ApplicationError) error {
	const message = "Token revoked (401): OpenAI OAuth authorization is invalid. Please reauthorize this account."
	upstreamErr.Message = message
	// The token cache may already be stale. Also check the credential snapshot
	// atomically on write, in case the account changed during the network call.
	if owner == nil || !owner.IsOpenAIOAuth() || owner.Status != domain.StatusActive ||
		accessToken == "" || owner.GetOpenAIAccessToken() != accessToken {
		return upstreamErr
	}
	repo, ok := s.accountRepo.(openAIQuotaAuthErrorRepository)
	if !ok {
		slog.Warn("openai_quota_conditional_error_update_unavailable", "account_id", owner.ID)
		return upstreamErr
	}
	ctx, cancel := gatewayprotocol.OpenAIAccountStateContext(ctx)
	defer cancel()
	applied, err := repo.SetOpenAIOAuthErrorIfCredentialsUnchanged(ctx, owner.ID, owner.Credentials, owner.ProxyID, message)
	if err != nil {
		slog.Warn("openai_quota_set_error_failed", "account_id", owner.ID, "error", err)
		return upstreamErr
	}
	if !applied {
		return upstreamErr
	}
	s.tokenProvider.blockAccountScheduling(owner, "token_revoked")
	s.tokenProvider.evictAccessToken(ctx, owner)
	upstreamErr.Metadata["account_error_id"] = strconv.FormatInt(owner.ID, 10)
	return upstreamErr
}
