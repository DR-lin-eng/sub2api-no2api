package ops

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestOpsServiceRecordErrorBatch_SanitizesAndBatches(t *testing.T) {
	t.Parallel()

	var captured []*domain.OpsInsertErrorLogInput
	repo := &opsRepoMock{
		BatchInsertErrorLogsFn: func(ctx context.Context, inputs []*domain.OpsInsertErrorLogInput) (int64, error) {
			captured = append(captured, inputs...)
			return int64(len(inputs)), nil
		},
	}
	svc := NewOpsServiceCore(repo, nil, nil, nil, nil, nil, nil)

	msg := " upstream failed: https://example.com?access_token=secret-value "
	detail := `{"authorization":"Bearer secret-token"}`
	entries := []*domain.OpsInsertErrorLogInput{
		{
			ErrorBody:            `{"error":"bad","access_token":"secret"}`,
			UpstreamStatusCode:   IntPtr(-10),
			UpstreamErrorMessage: testutil.StrPtr(msg),
			UpstreamErrorDetail:  testutil.StrPtr(detail),
			UpstreamErrors: []*domain.OpsUpstreamErrorEvent{
				{
					AccountID:          -2,
					UpstreamStatusCode: 429,
					Message:            " token leaked ",
					Detail:             `{"refresh_token":"secret"}`,
				},
			},
		},
		{
			ErrorPhase: "upstream",
			ErrorType:  "upstream_error",
			CreatedAt:  time.Now().UTC(),
		},
	}

	require.NoError(t, svc.RecordErrorBatch(context.Background(), entries))
	require.Len(t, captured, 2)

	first := captured[0]
	require.Equal(t, "internal", first.ErrorPhase)
	require.Equal(t, "api_error", first.ErrorType)
	require.Nil(t, first.UpstreamStatusCode)
	require.NotNil(t, first.UpstreamErrorMessage)
	require.NotContains(t, *first.UpstreamErrorMessage, "secret-value")
	require.Contains(t, *first.UpstreamErrorMessage, "access_token=***")
	require.NotNil(t, first.UpstreamErrorDetail)
	require.NotContains(t, *first.UpstreamErrorDetail, "secret-token")
	require.NotContains(t, first.ErrorBody, "secret")
	require.Nil(t, first.UpstreamErrors)
	require.NotNil(t, first.UpstreamErrorsJSON)
	require.NotContains(t, *first.UpstreamErrorsJSON, "secret")
	require.Contains(t, *first.UpstreamErrorsJSON, "[REDACTED]")

	second := captured[1]
	require.Equal(t, "upstream", second.ErrorPhase)
	require.Equal(t, "upstream_error", second.ErrorType)
	require.False(t, second.CreatedAt.IsZero())
}

func TestOpsServiceRecordErrorBatch_DoesNotFallbackToSingleInsertsWhenBatchFails(t *testing.T) {
	t.Parallel()

	var (
		batchCalls  int
		singleCalls int
	)
	repo := &opsRepoMock{
		BatchInsertErrorLogsFn: func(ctx context.Context, inputs []*domain.OpsInsertErrorLogInput) (int64, error) {
			batchCalls++
			return 0, errors.New("batch failed")
		},
		InsertErrorLogFn: func(ctx context.Context, input *domain.OpsInsertErrorLogInput) (int64, error) {
			singleCalls++
			return int64(singleCalls), nil
		},
	}
	svc := NewOpsServiceCore(repo, nil, nil, nil, nil, nil, nil)

	err := svc.RecordErrorBatch(context.Background(), []*domain.OpsInsertErrorLogInput{
		{ErrorMessage: "first"},
		{ErrorMessage: "second"},
	})
	require.Error(t, err)
	require.Equal(t, 1, batchCalls)
	require.Zero(t, singleCalls)
}

func TestOpsServiceRecordErrorPersistsExplicitAccountAuthStatusZero(t *testing.T) {
	t.Parallel()

	var captured *domain.OpsInsertErrorLogInput
	repo := &opsRepoMock{
		InsertErrorLogFn: func(_ context.Context, input *domain.OpsInsertErrorLogInput) (int64, error) {
			captured = input
			return 1, nil
		},
	}
	svc := NewOpsServiceCore(repo, nil, nil, nil, nil, nil, nil)
	staleStatus := 403
	staleMessage := "stale inference message"
	staleDetail := "stale inference detail"

	err := svc.RecordError(context.Background(), &domain.OpsInsertErrorLogInput{
		ErrorPhase:           "upstream",
		ErrorType:            "upstream_error",
		ErrorOwner:           "provider",
		ErrorSource:          "upstream_http",
		UpstreamStatusCode:   &staleStatus,
		UpstreamErrorMessage: &staleMessage,
		UpstreamErrorDetail:  &staleDetail,
		UpstreamErrors: []*domain.OpsUpstreamErrorEvent{
			{Stage: string(domain.GatewayFailureStageInference), UpstreamStatusCode: 403, Message: staleMessage, Detail: staleDetail},
			{
				Stage: string(domain.GatewayFailureStageAccountAuth), Scope: string(domain.GatewayFailureScopeAccount),
				Reason: string(domain.GrokCredentialReasonRevoked), Message: "Grok OAuth credentials require account action",
			},
		},
	})

	require.NoError(t, err)
	require.NotNil(t, captured)
	require.Equal(t, "account_auth", captured.ErrorPhase)
	require.Equal(t, "provider", captured.ErrorOwner)
	require.Equal(t, "gateway", captured.ErrorSource)
	require.NotNil(t, captured.UpstreamStatusCode)
	require.Zero(t, *captured.UpstreamStatusCode)
	require.NotNil(t, captured.UpstreamErrorMessage)
	require.Equal(t, "Grok OAuth credentials require account action", *captured.UpstreamErrorMessage)
	require.Nil(t, captured.UpstreamErrorDetail)
	require.Nil(t, captured.UpstreamErrors)
	require.NotNil(t, captured.UpstreamErrorsJSON)
	require.Contains(t, *captured.UpstreamErrorsJSON, `"upstream_status_code":403`)
	require.Contains(t, *captured.UpstreamErrorsJSON, `"stage":"account_auth"`)
}

func TestOpsServiceRecordErrorDropsBusinessLimited429AtPersistenceBoundary(t *testing.T) {
	t.Parallel()

	insertCalls := 0
	repo := &opsRepoMock{
		InsertErrorLogFn: func(context.Context, *domain.OpsInsertErrorLogInput) (int64, error) {
			insertCalls++
			return 1, nil
		},
	}
	svc := NewOpsServiceCore(repo, nil, nil, nil, nil, nil, nil)
	cfg := appsettings.DefaultOpsAdvancedSettings()
	cfg.RecordBusinessLimited429 = false
	svc.storeAdvancedSettingsSnapshot(cfg)

	err := svc.RecordError(context.Background(), &domain.OpsInsertErrorLogInput{
		StatusCode:        429,
		IsBusinessLimited: true,
		ErrorType:         "rate_limit_error",
		ErrorPhase:        "request",
	})
	require.NoError(t, err)
	require.Zero(t, insertCalls)
}

func TestOpsServiceRecordErrorBatchDropsLocalBusiness429AndRetainsUpstream429(t *testing.T) {
	t.Parallel()

	var captured []*domain.OpsInsertErrorLogInput
	repo := &opsRepoMock{
		InsertErrorLogFn: func(_ context.Context, input *domain.OpsInsertErrorLogInput) (int64, error) {
			captured = append(captured, input)
			return 1, nil
		},
		BatchInsertErrorLogsFn: func(_ context.Context, inputs []*domain.OpsInsertErrorLogInput) (int64, error) {
			captured = append(captured, inputs...)
			return int64(len(inputs)), nil
		},
	}
	svc := NewOpsServiceCore(repo, nil, nil, nil, nil, nil, nil)
	cfg := appsettings.DefaultOpsAdvancedSettings()
	cfg.RecordBusinessLimited429 = false
	svc.storeAdvancedSettingsSnapshot(cfg)
	upstreamStatus := http.StatusTooManyRequests

	err := svc.RecordErrorBatch(context.Background(), []*domain.OpsInsertErrorLogInput{
		{
			StatusCode:        http.StatusTooManyRequests,
			IsBusinessLimited: true,
			ErrorType:         "rate_limit_error",
			ErrorPhase:        "concurrency",
		},
		{
			StatusCode:         http.StatusTooManyRequests,
			IsBusinessLimited:  false,
			ErrorType:          "rate_limit_error",
			ErrorPhase:         "upstream",
			UpstreamStatusCode: &upstreamStatus,
		},
	})

	require.NoError(t, err)
	require.Len(t, captured, 1)
	require.False(t, captured[0].IsBusinessLimited)
	require.NotNil(t, captured[0].UpstreamStatusCode)
	require.Equal(t, http.StatusTooManyRequests, *captured[0].UpstreamStatusCode)
}
