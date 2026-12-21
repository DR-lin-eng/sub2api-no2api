package accounts

import (
	"context"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/clientidentity"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/stretchr/testify/require"
)

type priorUsageIdentity struct {
	ports.IdentityCache
	fp *domain.Fingerprint
}

func (v priorUsageIdentity) GetFingerprint(context.Context, int64) (*domain.Fingerprint, error) {
	return v.fp, nil
}

type usageAgentCapture struct {
	ClaudeUsageFetcher
	agent string
}

func (v *usageAgentCapture) FetchUsageWithOptions(_ context.Context, options *ClaudeUsageFetchOptions) (*ClaudeUsageResponse, error) {
	v.agent = options.Fingerprint.UserAgent
	return &ClaudeUsageResponse{}, nil
}
func TestUsageQueryDoesNotBorrowClientIdentity(t *testing.T) {
	fp := &domain.Fingerprint{UserAgent: "claude-cli/2.9.0 (external, claude-desktop-3p)"}
	capture := &usageAgentCapture{}
	svc := AccountUsageService{identityCache: priorUsageIdentity{fp: fp}, usageFetcher: capture}
	_, err := svc.fetchOAuthUsageRaw(t.Context(), &domain.Account{Platform: domain.PlatformAnthropic, Type: domain.AccountTypeOAuth, Credentials: map[string]any{"access_token": "test-only"}})
	require.NoError(t, err)
	require.Equal(t, clientidentity.GatewayUserAgent, capture.agent)
	require.Contains(t, fp.UserAgent, "claude-desktop-3p")
}
