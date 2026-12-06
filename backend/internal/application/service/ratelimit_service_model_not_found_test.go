//go:build unit

package service

import (
	"context"
	"net/http"
	"testing"

	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestRateLimitService_CodexPlanGatedImageModelKeepsCooldownOnImagesEndpoint(t *testing.T) {
	repo := &testutil.ModelNotFoundAccountRepoStub{}
	svc := appscheduler.NewRateLimitService(repo, nil, nil, nil, nil)
	handled := svc.HandleUpstreamError(
		gatewaycore.WithOpenAIImagesEndpoint(context.Background()), testutil.OpenAICodexPlanGatedOAuthAccount(),
		http.StatusBadRequest, http.Header{},
		[]byte(`{"detail":"The 'gpt-image-2' model is not supported when using Codex with a ChatGPT account."}`), "gpt-image-2",
	)
	require.True(t, handled)
	require.Len(t, repo.ModelRateLimitCalls, 1)
	require.Equal(t, domain.UpstreamCodexPlanGatedModelReason, repo.ModelRateLimitCalls[0].Reason)
}
