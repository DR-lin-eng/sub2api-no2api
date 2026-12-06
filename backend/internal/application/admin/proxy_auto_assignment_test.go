package admin

import (
	"context"
	"errors"
	"testing"
	"time"

	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	"github.com/stretchr/testify/require"
)

type proxyAutoAssignmentSettingRepo struct {
	values map[string]string
}

func (r *proxyAutoAssignmentSettingRepo) Get(context.Context, string) (*domain.Setting, error) {
	return nil, domain.ErrSettingNotFound
}

func (r *proxyAutoAssignmentSettingRepo) GetValue(_ context.Context, key string) (string, error) {
	value, ok := r.values[key]
	if !ok {
		return "", domain.ErrSettingNotFound
	}
	return value, nil
}

func (r *proxyAutoAssignmentSettingRepo) Set(_ context.Context, key, value string) error {
	if r.values == nil {
		r.values = make(map[string]string)
	}
	r.values[key] = value
	return nil
}

func (r *proxyAutoAssignmentSettingRepo) GetMultiple(context.Context, []string) (map[string]string, error) {
	return map[string]string{}, nil
}

func (r *proxyAutoAssignmentSettingRepo) SetMultiple(ctx context.Context, values map[string]string) error {
	for key, value := range values {
		if err := r.Set(ctx, key, value); err != nil {
			return err
		}
	}
	return nil
}

func (r *proxyAutoAssignmentSettingRepo) GetAll(context.Context) (map[string]string, error) {
	result := make(map[string]string, len(r.values))
	for key, value := range r.values {
		result[key] = value
	}
	return result, nil
}

func (r *proxyAutoAssignmentSettingRepo) Delete(_ context.Context, key string) error {
	delete(r.values, key)
	return nil
}

type proxyAutoAssignmentAdminRepo struct {
	ports.ProxyRepository
	selectedID   int64
	selectErr    error
	rebalanceErr error
	rebalances   int
}

func (r *proxyAutoAssignmentAdminRepo) SelectLeastLoadedActiveProxy(context.Context, time.Time) (*int64, error) {
	if r.selectErr != nil {
		return nil, r.selectErr
	}
	id := r.selectedID
	return &id, nil
}

func (r *proxyAutoAssignmentAdminRepo) RebalanceActiveProxyAccounts(context.Context, time.Time) (int64, error) {
	r.rebalances++
	if r.rebalanceErr != nil {
		return 0, r.rebalanceErr
	}
	return 4, nil
}

func TestUpdateProxyAutoAssignmentSettingsEnablesAndRebalances(t *testing.T) {
	settingRepo := &proxyAutoAssignmentSettingRepo{}
	settingsService := appsettings.NewSettingService(settingRepo, &config.Config{})
	proxyRepo := &proxyAutoAssignmentAdminRepo{selectedID: 42}
	svc := &adminServiceImpl{settingService: nilcontract.Normalize[AdminSettings](settingsService), proxyRepo: proxyRepo}
	wanted := &appsettings.ProxyAutoAssignmentSettings{
		Enabled:                    true,
		HealthCheckEnabled:         true,
		HealthCheckIntervalMinutes: 5,
		FailureThreshold:           2,
	}

	got, err := svc.UpdateProxyAutoAssignmentSettings(context.Background(), wanted)
	require.NoError(t, err)
	require.Equal(t, wanted, got)
	require.Equal(t, 1, proxyRepo.rebalances)
	persisted, err := settingsService.GetProxyAutoAssignmentSettings(context.Background())
	require.NoError(t, err)
	require.True(t, persisted.Enabled)
}

func TestUpdateProxyAutoAssignmentSettingsRollsBackOnRebalanceFailure(t *testing.T) {
	settingRepo := &proxyAutoAssignmentSettingRepo{}
	settingsService := appsettings.NewSettingService(settingRepo, &config.Config{})
	proxyRepo := &proxyAutoAssignmentAdminRepo{selectedID: 42, rebalanceErr: errors.New("rebalance failed")}
	svc := &adminServiceImpl{settingService: nilcontract.Normalize[AdminSettings](settingsService), proxyRepo: proxyRepo}

	_, err := svc.UpdateProxyAutoAssignmentSettings(context.Background(), &appsettings.ProxyAutoAssignmentSettings{
		Enabled:                    true,
		HealthCheckEnabled:         true,
		HealthCheckIntervalMinutes: 5,
		FailureThreshold:           2,
	})
	require.ErrorContains(t, err, "rebalance failed")
	persisted, loadErr := settingsService.GetProxyAutoAssignmentSettings(context.Background())
	require.NoError(t, loadErr)
	require.False(t, persisted.Enabled)
}

type proxyAutoAssignmentAccountRepo struct {
	ports.AccountRepository
	created  *domain.Account
	existing *domain.Account
}

func (r *proxyAutoAssignmentAccountRepo) Create(_ context.Context, account *domain.Account) error {
	clone := *account
	clone.ID = 99
	r.created = &clone
	account.ID = clone.ID
	return nil
}

func (r *proxyAutoAssignmentAccountRepo) GetByID(_ context.Context, id int64) (*domain.Account, error) {
	if r.existing == nil || r.existing.ID != id {
		return nil, domain.ErrAccountNotFound
	}
	clone := *r.existing
	return &clone, nil
}

func (r *proxyAutoAssignmentAccountRepo) Update(_ context.Context, account *domain.Account) error {
	clone := *account
	r.existing = &clone
	return nil
}

func (r *proxyAutoAssignmentAccountRepo) ListShadowsByParent(context.Context, int64) ([]*domain.Account, error) {
	return []*domain.Account{}, nil
}

func TestCreateAccountForcesLeastLoadedProxy(t *testing.T) {
	settingRepo := &proxyAutoAssignmentSettingRepo{}
	settingsService := appsettings.NewSettingService(settingRepo, &config.Config{})
	require.NoError(t, settingsService.SetProxyAutoAssignmentSettings(context.Background(), &appsettings.ProxyAutoAssignmentSettings{
		Enabled:                    true,
		HealthCheckEnabled:         false,
		HealthCheckIntervalMinutes: 15,
		FailureThreshold:           3,
	}))
	proxyRepo := &proxyAutoAssignmentAdminRepo{selectedID: 42}
	accountRepo := &proxyAutoAssignmentAccountRepo{}
	svc := &adminServiceImpl{
		settingService: nilcontract.Normalize[AdminSettings](settingsService),
		proxyRepo:      proxyRepo,
		accountRepo:    accountRepo,
	}
	manualProxyID := int64(7)

	created, err := svc.CreateAccount(context.Background(), &CreateAccountInput{
		Name:                  "forced-account",
		Platform:              domain.PlatformAnthropic,
		Type:                  domain.AccountTypeAPIKey,
		Credentials:           map[string]any{"api_key": "test-key"},
		Extra:                 map[string]any{},
		ProxyID:               &manualProxyID,
		Concurrency:           1,
		Priority:              50,
		SkipDefaultGroupBind:  true,
		SkipMixedChannelCheck: true,
	})
	require.NoError(t, err)
	require.NotNil(t, created.ProxyID)
	require.EqualValues(t, 42, *created.ProxyID)
	require.NotNil(t, accountRepo.created.ProxyID)
	require.EqualValues(t, 42, *accountRepo.created.ProxyID)
}

func TestUpdateAccountIgnoresManualProxyWhileAutoAssignmentEnabled(t *testing.T) {
	settingRepo := &proxyAutoAssignmentSettingRepo{}
	settingsService := appsettings.NewSettingService(settingRepo, &config.Config{})
	require.NoError(t, settingsService.SetProxyAutoAssignmentSettings(context.Background(), &appsettings.ProxyAutoAssignmentSettings{
		Enabled:                    true,
		HealthCheckEnabled:         false,
		HealthCheckIntervalMinutes: 15,
		FailureThreshold:           3,
	}))
	currentProxyID := int64(42)
	accountRepo := &proxyAutoAssignmentAccountRepo{existing: &domain.Account{
		ID:          99,
		Name:        "existing",
		Platform:    domain.PlatformAnthropic,
		Type:        domain.AccountTypeAPIKey,
		Credentials: map[string]any{"api_key": "test-key"},
		Extra:       map[string]any{},
		ProxyID:     &currentProxyID,
		Status:      domain.StatusActive,
		Schedulable: true,
	}}
	svc := &adminServiceImpl{
		settingService: nilcontract.Normalize[AdminSettings](settingsService),
		proxyRepo:      &proxyAutoAssignmentAdminRepo{selectedID: 7},
		accountRepo:    accountRepo,
	}
	manualProxyID := int64(7)

	updated, err := svc.UpdateAccount(context.Background(), 99, &UpdateAccountInput{
		Name:    "updated",
		ProxyID: &manualProxyID,
	})
	require.NoError(t, err)
	require.NotNil(t, updated.ProxyID)
	require.EqualValues(t, 42, *updated.ProxyID)
	require.NotNil(t, accountRepo.existing.ProxyID)
	require.EqualValues(t, 42, *accountRepo.existing.ProxyID)
}
