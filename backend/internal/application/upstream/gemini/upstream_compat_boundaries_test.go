//go:build unit

package gemini

import (
	"context"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/stretchr/testify/require"
)

type vertexCapacityRepo struct {
	ports.AccountRepository
	resets []time.Time
}

func (r *vertexCapacityRepo) SetRateLimited(_ context.Context, _ int64, at time.Time) error {
	r.resets = append(r.resets, at)
	return nil
}

func TestVertexSharedCapacityDoesNotCoolAccount(t *testing.T) {
	shared := []byte(`{"error":{"code":429,"status":"RESOURCE_EXHAUSTED","message":"Resource exhausted. Please try again later."}}`)
	for _, tt := range []struct {
		name   string
		body   []byte
		shared bool
	}{
		{"shared", shared, true},
		{"array", []byte(`[{"error":{"status":"RESOURCE_EXHAUSTED","message":"Resource exhausted. Please try again later."}}]`), true},
		{"quota", []byte(`{"error":{"status":"RESOURCE_EXHAUSTED","message":"Resource exhausted. quota exceeded; try again later"}}`), false},
		{"details", []byte(`{"error":{"status":"RESOURCE_EXHAUSTED","message":"Resource exhausted. Please try again later.","details":[{"@type":"type.googleapis.com/google.rpc.RetryInfo","retryDelay":"60s"}]}}`), false},
		{"malformed", []byte(`not-json`), false},
	} {
		t.Run(tt.name, func(t *testing.T) { require.Equal(t, tt.shared, isVertexSharedCapacity429(tt.body)) })
	}
	repo := &vertexCapacityRepo{}
	svc := &GeminiMessagesCompatService{accountRepo: repo}
	account := &domain.Account{ID: 8060, Platform: domain.PlatformGemini, Type: domain.AccountTypeServiceAccount}
	svc.handleGeminiUpstreamError(context.Background(), account, 429, nil, shared)
	require.Empty(t, repo.resets)
	svc.handleGeminiUpstreamError(context.Background(), account, 429, nil, []byte(`{"error":{"status":"RESOURCE_EXHAUSTED","message":"project quota exhausted"}}`))
	require.Len(t, repo.resets, 1)
	require.InDelta(t, 60, time.Until(repo.resets[0]).Seconds(), 2)
}
