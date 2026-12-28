//go:build integration

package repository

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/accounts"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/idempotency"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type videoTestIntegrationAccounts struct {
	ports.AccountRepository
	account *domain.Account
}

func (r videoTestIntegrationAccounts) GetByID(_ context.Context, id int64) (*domain.Account, error) {
	if r.account.ID != id {
		return nil, domain.ErrAccountNotFound
	}
	return r.account, nil
}

type videoTestIntegrationGateway struct{ accounts.AccountTestGateway }

func (videoTestIntegrationGateway) AccountVideoTestPolicy(_ context.Context, _ *domain.Account, _ *domain.Group, model string) (string, map[string]any, error) {
	return model, nil, nil
}
func (videoTestIntegrationGateway) AccountVideoTestChannel(context.Context, int64, int64, bool) (int64, []string, error) {
	return 0, nil, nil
}
func (videoTestIntegrationGateway) ProxyAccountVideoTest(context.Context, *gin.Context, *domain.Account, string, string) error {
	return nil
}

type videoTestIntegrationHTTP struct {
	ports.HTTPUpstream
	posts atomic.Int32
}

func (p *videoTestIntegrationHTTP) Do(r *http.Request, _ string, _ int64, _ int) (*http.Response, error) {
	raw := `{"id":"sql-video-task","status":"completed","video_url":"https://cdn.example/result.mp4?secret=value"}`
	if r.Method == http.MethodPost {
		p.posts.Add(1)
		raw = `{"id":"sql-video-task"}`
	}
	return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(raw))}, nil
}

func TestAccountVideoTestReceiptSurvivesServiceRestart(t *testing.T) {
	client := testEntClient(t)
	repo := NewIdempotencyRepository(client, integrationDB)
	old := idempotency.DefaultIdempotencyCoordinator()
	t.Cleanup(func() { idempotency.SetDefaultIdempotencyCoordinator(old) })
	actor := time.Now().UnixNano()
	scope := fmt.Sprintf("account_video_test:%d:31", actor)
	t.Cleanup(func() {
		_, err := integrationDB.ExecContext(context.Background(), "DELETE FROM idempotency_records WHERE scope=$1", scope)
		require.NoError(t, err)
	})
	idempotency.SetDefaultIdempotencyCoordinator(idempotency.NewIdempotencyCoordinator(repo, idempotency.DefaultIdempotencyConfig()))
	account := &domain.Account{ID: 31, Platform: domain.PlatformMultimodal, Type: domain.AccountTypeAPIKey,
		Credentials: map[string]any{"api_key": "private-integration-key", "base_url": "https://provider.example", "media_protocol": "third_party_video",
			"model_mapping": map[string]any{"movie": "vendor-movie"}}}
	transport := &videoTestIntegrationHTTP{}
	makeService := func() *accounts.AccountTestService {
		s := accounts.NewAccountTestService(videoTestIntegrationAccounts{account: account}, nil, nil, nil, nil, transport, &config.Config{}, nil)
		s.ConfigureGatewayRuntime(videoTestIntegrationGateway{}, nil, nil)
		return s
	}
	first := makeService()
	id := uuid.NewString()
	request := accounts.VideoTestRequest{Model: "movie", Prompt: "private integration prompt", Duration: 4, Resolution: "720p", AspectRatio: "16:9", ConfirmCharge: true}
	receipt, err := first.SubmitAccountVideoTest(t.Context(), actor, 31, id, request)
	require.NoError(t, err)
	require.Equal(t, "queued", receipt.Status)
	require.Equal(t, int32(1), transport.posts.Load())
	stored, err := repo.GetByScopeAndKeyHash(t.Context(), scope, idempotency.HashIdempotencyKey(id))
	require.NoError(t, err)
	require.NotNil(t, stored)
	require.True(t, stored.ExpiresAt.After(time.Now().Add(6*24*time.Hour)))
	require.NotNil(t, stored.ResponseBody)
	for _, secret := range []string{"private-integration-key", "private integration prompt", "secret=value"} {
		require.NotContains(t, *stored.ResponseBody, secret)
	}
	// A new coordinator and service use the actual SQL receipt.
	idempotency.SetDefaultIdempotencyCoordinator(idempotency.NewIdempotencyCoordinator(NewIdempotencyRepository(client, integrationDB), idempotency.DefaultIdempotencyConfig()))
	second := makeService()
	replay, err := second.SubmitAccountVideoTest(t.Context(), actor, 31, id, request)
	require.NoError(t, err)
	require.True(t, replay.Replay)
	require.Equal(t, int32(1), transport.posts.Load())
	completed, err := second.GetAccountVideoTest(t.Context(), actor, 31, id)
	require.NoError(t, err)
	require.Equal(t, "completed", completed.Status)
	require.Equal(t, "sql-video-task", completed.ProviderTaskID)
	_, err = second.GetAccountVideoTest(t.Context(), actor+1, 31, id)
	require.Error(t, err)
	_, err = integrationDB.ExecContext(t.Context(), "UPDATE idempotency_records SET expires_at=NOW()-INTERVAL '1 second' WHERE scope=$1", scope)
	require.NoError(t, err)
	_, err = second.SubmitAccountVideoTest(t.Context(), actor, 31, id, request)
	require.Error(t, err)
	require.Equal(t, int32(1), transport.posts.Load(), "expired receipt cannot reclaim a paid generation")
}
