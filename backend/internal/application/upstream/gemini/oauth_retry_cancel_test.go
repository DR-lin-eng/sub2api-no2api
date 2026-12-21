//go:build unit

package gemini

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/geminicli"
	"github.com/stretchr/testify/require"
)

func TestGeminiOAuthService_RefreshToken_StopsOnContextCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	calls := 0
	client := &mockGeminiOAuthClient{
		refreshTokenFunc: func(context.Context, string, string, string) (*geminicli.TokenResponse, error) {
			calls++
			cancel()
			return nil, errors.New("temporary network error")
		},
	}
	svc := NewGeminiOAuthService(nil, client, nil, nil, &config.Config{})
	t.Cleanup(svc.Stop)

	started := time.Now()
	_, err := svc.RefreshToken(ctx, "code_assist", "rt", "")
	elapsed := time.Since(started)

	require.Error(t, err)
	require.ErrorIs(t, err, context.Canceled)
	require.Equal(t, 1, calls, "a canceled refresh must not issue another upstream call")
	require.Less(t, elapsed, 2*time.Second, "a canceled refresh must not sit through the 1s+2s+4s retry backoff")
}

func TestGeminiOAuthService_RefreshToken_PreservesRetryBackoff(t *testing.T) {
	calls := 0
	client := &mockGeminiOAuthClient{
		refreshTokenFunc: func(context.Context, string, string, string) (*geminicli.TokenResponse, error) {
			calls++
			if calls == 1 {
				return nil, errors.New("temporary network error")
			}
			return &geminicli.TokenResponse{AccessToken: "recovered", ExpiresIn: 3600}, nil
		},
	}
	svc := NewGeminiOAuthService(nil, client, nil, nil, &config.Config{})
	t.Cleanup(svc.Stop)

	started := time.Now()
	info, err := svc.RefreshToken(context.Background(), "code_assist", "rt", "")
	elapsed := time.Since(started)

	require.NoError(t, err)
	require.Equal(t, "recovered", info.AccessToken)
	require.Equal(t, 2, calls)
	require.GreaterOrEqual(t, elapsed, 900*time.Millisecond, "the first retry must keep its ~1s backoff")

}

func TestGeminiOAuthService_FetchProjectID_StopsOnboardingOnContextCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	onboardCalls := 0
	codeAssist := &mockGeminiCodeAssistClient{
		loadCodeAssistFunc: func(context.Context, string, string, *geminicli.LoadCodeAssistRequest) (*geminicli.LoadCodeAssistResponse, error) {
			return &geminicli.LoadCodeAssistResponse{}, nil
		},
		onboardUserFunc: func(context.Context, string, string, *geminicli.OnboardUserRequest) (*geminicli.OnboardUserResponse, error) {
			onboardCalls++
			cancel()
			return &geminicli.OnboardUserResponse{Done: false}, nil
		},
	}
	svc := NewGeminiOAuthService(nil, nil, codeAssist, nil, &config.Config{})
	t.Cleanup(svc.Stop)

	started := time.Now()
	_, _, err := svc.fetchProjectID(ctx, "access-token", "")
	elapsed := time.Since(started)

	require.Error(t, err)
	require.ErrorIs(t, err, context.Canceled)
	require.Equal(t, 1, onboardCalls, "a canceled onboarding wait must not issue another upstream call")
	require.Less(t, elapsed, 2*time.Second, "a canceled onboarding wait must not sit through the 2s polling sleeps")
}
