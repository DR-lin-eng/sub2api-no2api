package gateway

import (
	"context"
	"strings"
	"sync"
	"testing"

	openaiws "github.com/DR-lin-eng/sub2api-no2api/internal/application/openaiws"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	"github.com/stretchr/testify/require"
)

func TestCodexSimulationRequestKeepsStartingSnapshotAndDBOffRestoresNoOp(t *testing.T) {
	repo := newCodexSimulationSettingRepo()
	settingsService := appsettings.NewSettingService(repo, &config.Config{})
	ctx := context.Background()
	_, err := settingsService.SetCodexSimulationSettings(ctx, &appsettings.CodexSimulationSettings{
		FullSimulationEnabled: true,
		ContinuationMode:      "enforce",
		StateTTLSeconds:       120,
	})
	require.NoError(t, err)

	gateway := &OpenAIGatewayService{
		cfg:                &config.Config{},
		settingService:     nilcontract.Normalize[GatewaySettingsReader](settingsService),
		openaiWSStateStore: openaiws.NewOpenAIWSStateStore(nil),
	}
	body := []byte(`{"model":"gpt-5.4","input":"hello"}`)
	account := openAIFingerprintAccount(71, map[string]any{domain.CodexFingerprintModeExtraKey: "full"})
	account.Credentials = map[string]any{"chatgpt_account_id": "snapshot-principal"}
	c := newCodexSimulationTestContext("/v1/responses")
	c.Request.Header.Set("thread-id", "snapshot-thread")
	gateway.PrepareCodexSimulationRequest(c, 1, nil, body)
	request, ok := codexSimulationRequestStateFromGin(c)
	require.True(t, ok)
	startingSecret := request.settings.IdentitySecret

	_, err = settingsService.SetCodexSimulationSettings(ctx, &appsettings.CodexSimulationSettings{
		FullSimulationEnabled: false,
		ContinuationMode:      "off",
		StateTTLSeconds:       300,
	})
	require.NoError(t, err)
	_, err = gateway.PrepareCodexSimulationAttempt(ctx, c, account, body)
	require.NoError(t, err)
	attempt, ok := codexSimulationAttemptFromGin(c)
	require.True(t, ok)
	require.NotNil(t, attempt.fingerprint)
	require.Equal(t, startingSecret, attempt.request.settings.IdentitySecret)
	require.Equal(t, 120, attempt.request.settings.StateTTLSeconds)

	newRequest := newCodexSimulationTestContext("/v1/responses")
	gateway.PrepareCodexSimulationRequest(newRequest, 1, nil, body)
	_, ok = codexSimulationRequestStateFromGin(newRequest)
	require.False(t, ok)
	unchanged, err := gateway.PrepareCodexSimulationAttempt(ctx, newRequest, account, body)
	require.NoError(t, err)
	require.Equal(t, body, unchanged)
	_, ok = codexSimulationAttemptFromGin(newRequest)
	require.False(t, ok)
}

func TestCodexSimulationRejectsExistingContinuationAfterSecretRotation(t *testing.T) {
	repo := newCodexSimulationSettingRepo()
	settingsService := appsettings.NewSettingService(repo, &config.Config{})
	ctx := context.Background()
	_, err := settingsService.SetCodexSimulationSettings(ctx, &appsettings.CodexSimulationSettings{
		FullSimulationEnabled: true,
		ContinuationMode:      "enforce",
		StateTTLSeconds:       120,
		IdentitySecret:        strings.Repeat("a", 32),
	})
	require.NoError(t, err)

	gateway := &OpenAIGatewayService{
		cfg:                &config.Config{},
		settingService:     nilcontract.Normalize[GatewaySettingsReader](settingsService),
		openaiWSStateStore: openaiws.NewOpenAIWSStateStore(nil),
	}
	account := openAIFingerprintAccount(72, map[string]any{domain.CodexFingerprintModeExtraKey: "full"})
	account.Credentials = map[string]any{"chatgpt_account_id": "epoch-principal"}
	body := []byte(`{"model":"gpt-5.4","input":"hello"}`)
	c := newCodexSimulationTestContext("/v1/responses")
	gateway.PrepareCodexSimulationRequest(c, 1, nil, body)
	_, err = gateway.prepareCodexSimulationAttemptForTurn(ctx, c, account, body, 1)
	require.NoError(t, err)

	_, err = settingsService.SetCodexSimulationSettings(ctx, &appsettings.CodexSimulationSettings{
		FullSimulationEnabled: true,
		ContinuationMode:      "enforce",
		StateTTLSeconds:       120,
		IdentitySecret:        strings.Repeat("b", 32),
	})
	require.NoError(t, err)
	_, err = gateway.prepareCodexSimulationAttemptForTurn(ctx, c, account, body, 2)
	var terminalErr *CodexContinuationTerminalError
	require.ErrorAs(t, err, &terminalErr)
	require.Contains(t, terminalErr.Message, "settings changed")
}

func newCodexSimulationSettingRepo() *codexSimulationSettingRepo {
	return &codexSimulationSettingRepo{values: make(map[string]string)}
}

type codexSimulationSettingRepo struct {
	mu     sync.Mutex
	values map[string]string
	gets   int
}

func (r *codexSimulationSettingRepo) SetMultiple(ctx context.Context, values map[string]string) error {
	for key, value := range values {
		if err := r.Set(ctx, key, value); err != nil {
			return err
		}
	}
	return nil
}

func (r *codexSimulationSettingRepo) Set(_ context.Context, key, value string) error {
	r.mu.Lock()
	r.values[key] = value
	r.mu.Unlock()
	return nil
}

func (r *codexSimulationSettingRepo) GetValue(_ context.Context, key string) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.gets++
	value, ok := r.values[key]
	if !ok {
		return "", domain.ErrSettingNotFound
	}
	return value, nil
}

func (r *codexSimulationSettingRepo) GetMultiple(ctx context.Context, keys []string) (map[string]string, error) {
	result := make(map[string]string, len(keys))
	for _, key := range keys {
		if value, err := r.GetValue(ctx, key); err == nil {
			result[key] = value
		}
	}
	return result, nil
}

func (r *codexSimulationSettingRepo) GetAll(_ context.Context) (map[string]string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	result := make(map[string]string, len(r.values))
	for key, value := range r.values {
		result[key] = value
	}
	return result, nil
}

func (r *codexSimulationSettingRepo) Get(_ context.Context, key string) (*domain.Setting, error) {
	value, err := r.GetValue(context.Background(), key)
	if err != nil {
		return nil, err
	}
	return &domain.Setting{Key: key, Value: value}, nil
}

func (r *codexSimulationSettingRepo) Delete(_ context.Context, key string) error {
	r.mu.Lock()
	delete(r.values, key)
	r.mu.Unlock()
	return nil
}
