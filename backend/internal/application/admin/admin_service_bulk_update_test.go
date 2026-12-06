//go:build unit

package admin

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/accounts"
	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/pagination"
	"github.com/stretchr/testify/require"
)

type accountRepoStubForBulkUpdate struct {
	accountRepoStub
	bulkUpdateErr       error
	bulkUpdateIDs       []int64
	bulkUpdate          domain.AccountBulkUpdate
	bindGroupErrByID    map[int64]error
	bindGroupsCalls     []int64
	bindGroupsByAccount map[int64][]int64
	createAccount       *domain.Account
	createID            int64
	createErr           error
	updatedAccounts     []*domain.Account
	updateErr           error
	getByIDsAccounts    []*domain.Account
	getByIDsErr         error
	getByIDsCalled      bool
	getByIDsIDs         []int64
	getByIDAccounts     map[int64]*domain.Account
	getByIDErrByID      map[int64]error
	getByIDCalled       []int64
	listByGroupData     map[int64][]domain.Account
	listByGroupErr      map[int64]error
	listData            []domain.Account
	listResult          *pagination.PaginationResult
	listErr             error
	listCalled          bool
	lastListParams      pagination.PaginationParams
	lastListFilters     struct {
		platform    string
		accountType string
		status      string
		search      string
		groupID     int64
		privacyMode string
	}
}

type accountRepoStubForBulkUpdateOAuthQuota struct {
	*accountRepoStubForBulkUpdate
	filteredCalls int
	filter        string
}

func (s *accountRepoStubForBulkUpdateOAuthQuota) ListWithOAuthQuotaFilter(
	_ context.Context,
	params pagination.PaginationParams,
	platform, accountType, status, search string,
	groupID int64,
	privacyMode, filter string,
) ([]domain.Account, *pagination.PaginationResult, error) {
	s.filteredCalls++
	s.filter = filter
	return s.ListWithFilters(context.Background(), params, platform, accountType, status, search, groupID, privacyMode)
}

func (s *accountRepoStubForBulkUpdate) BulkUpdate(_ context.Context, ids []int64, updates domain.AccountBulkUpdate) (int64, error) {
	s.bulkUpdateIDs = append([]int64{}, ids...)
	s.bulkUpdate = updates
	if s.bulkUpdateErr != nil {
		return 0, s.bulkUpdateErr
	}
	return int64(len(ids)), nil
}

func TestAdminServiceBulkUpdateAccountsPreservesLoadFactorClearIntent(t *testing.T) {
	repo := &accountRepoStubForBulkUpdate{}
	svc := &adminServiceImpl{accountRepo: repo}
	zero := 0

	result, err := svc.BulkUpdateAccounts(context.Background(), &gatewaycore.BulkUpdateAccountsInput{
		AccountIDs: []int64{1},
		LoadFactor: &zero,
	})

	require.NoError(t, err)
	require.Equal(t, 1, result.Success)
	require.NotNil(t, repo.bulkUpdate.LoadFactor)
	require.Zero(t, *repo.bulkUpdate.LoadFactor)
}

func TestAdminServiceBulkUpdateAccountsCarriesTLSFingerprintExtra(t *testing.T) {
	repo := &accountRepoStubForBulkUpdate{}
	svc := &adminServiceImpl{accountRepo: repo}

	result, err := svc.BulkUpdateAccounts(context.Background(), &gatewaycore.BulkUpdateAccountsInput{
		AccountIDs: []int64{11, 12, 13},
		Extra: map[string]any{
			"enable_tls_fingerprint":     true,
			"tls_fingerprint_profile_id": int64(7),
		},
	})

	require.NoError(t, err)
	require.Equal(t, 3, result.Success)
	require.Equal(t, []int64{11, 12, 13}, repo.bulkUpdateIDs)
	require.Equal(t, true, repo.bulkUpdate.Extra["enable_tls_fingerprint"])
	require.Equal(t, int64(7), repo.bulkUpdate.Extra["tls_fingerprint_profile_id"])
}

func TestNormalizeBulkCPACredentialsPreservesPasswordAndFollowsBaseURL(t *testing.T) {
	account := &domain.Account{
		Type: domain.AccountTypeAPIKey,
		Credentials: map[string]any{
			"base_url":                                         "https://cpa.example.com/v1",
			scheduler.CPAManagementURLCredentialKey:            "https://old-management.example.com",
			scheduler.CPAManagementKeyCredentialKey:            "stored-password",
			scheduler.CPAConcurrencyPerCredentialCredentialKey: 2,
		},
	}

	patch, deleted, err := normalizeBulkCPACredentials(account, map[string]any{
		scheduler.CPAModeCredentialKey:                       true,
		scheduler.CPAManagementURLCredentialKey:              nil,
		scheduler.CPAConcurrencyPerCredentialCredentialKey:   10,
		scheduler.CPAExcludeAbnormalCredentialsCredentialKey: false,
	})

	require.NoError(t, err)
	require.Equal(t, true, patch[scheduler.CPAModeCredentialKey])
	require.Equal(t, 10, patch[scheduler.CPAConcurrencyPerCredentialCredentialKey])
	require.Equal(t, false, patch[scheduler.CPAExcludeAbnormalCredentialsCredentialKey])
	require.NotContains(t, patch, scheduler.CPAManagementKeyCredentialKey)
	require.Equal(t, []string{scheduler.CPAManagementURLCredentialKey}, deleted)
}

func TestNormalizeBulkCPACredentialsUpdatesAbnormalPolicyIndependently(t *testing.T) {
	account := &domain.Account{Type: domain.AccountTypeAPIKey, Credentials: map[string]any{
		"base_url":                                         "https://cpa.example.com/v1",
		scheduler.CPAModeCredentialKey:                     true,
		scheduler.CPAManagementKeyCredentialKey:            "stored-password",
		scheduler.CPAConcurrencyPerCredentialCredentialKey: 10,
	}}

	patch, deleted, err := normalizeBulkCPACredentials(account, map[string]any{
		scheduler.CPAExcludeAbnormalCredentialsCredentialKey: true,
	})

	require.NoError(t, err)
	require.Equal(t, true, patch[scheduler.CPAModeCredentialKey])
	require.Equal(t, true, patch[scheduler.CPAExcludeAbnormalCredentialsCredentialKey])
	require.Equal(t, 10, patch[scheduler.CPAConcurrencyPerCredentialCredentialKey])
	require.NotContains(t, patch, scheduler.CPAManagementKeyCredentialKey)
	require.Equal(t, []string{scheduler.CPAManagementURLCredentialKey}, deleted)
}

func TestAdminServiceBulkUpdateAccountsUpdatesCPAAbnormalPolicyIndependently(t *testing.T) {
	repo := &accountRepoStubForBulkUpdate{getByIDsAccounts: []*domain.Account{{
		ID:   1,
		Type: domain.AccountTypeAPIKey,
		Credentials: map[string]any{
			"base_url":                                         "https://cpa.example.com/v1",
			scheduler.CPAModeCredentialKey:                     true,
			scheduler.CPAManagementKeyCredentialKey:            "stored-password",
			scheduler.CPAConcurrencyPerCredentialCredentialKey: 10,
		},
	}}}
	svc := &adminServiceImpl{accountRepo: repo}

	result, err := svc.BulkUpdateAccounts(context.Background(), &gatewaycore.BulkUpdateAccountsInput{
		AccountIDs: []int64{1},
		Credentials: map[string]any{
			scheduler.CPAExcludeAbnormalCredentialsCredentialKey: true,
		},
	})

	require.NoError(t, err)
	require.Equal(t, 1, result.Success)
	require.Equal(t, []int64{1}, repo.bulkUpdateIDs)
	require.Equal(t, true, repo.bulkUpdate.Credentials[scheduler.CPAExcludeAbnormalCredentialsCredentialKey])
}

func TestNormalizeBulkCPACredentialsDisableDeletesCPAFields(t *testing.T) {
	account := &domain.Account{Type: domain.AccountTypeAPIKey, Credentials: map[string]any{
		"api_key":                                            "sk-existing",
		scheduler.CPAModeCredentialKey:                       true,
		scheduler.CPAManagementURLCredentialKey:              "https://cpa.example.com",
		scheduler.CPAManagementKeyCredentialKey:              "stored-password",
		scheduler.CPAConcurrencyPerCredentialCredentialKey:   10,
		scheduler.CPAExcludeAbnormalCredentialsCredentialKey: true,
	}}

	patch, deleted, err := normalizeBulkCPACredentials(account, map[string]any{scheduler.CPAModeCredentialKey: false})

	require.NoError(t, err)
	require.Empty(t, patch)
	require.ElementsMatch(t, []string{
		scheduler.CPAModeCredentialKey,
		scheduler.CPAManagementURLCredentialKey,
		scheduler.CPAManagementKeyCredentialKey,
		scheduler.CPAConcurrencyPerCredentialCredentialKey,
		scheduler.CPAExcludeAbnormalCredentialsCredentialKey,
	}, deleted)
}

func TestAdminServiceBulkUpdateAccountsWithCPAPartialFailures(t *testing.T) {
	repo := &accountRepoStubForBulkUpdate{getByIDsAccounts: []*domain.Account{
		{ID: 1, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{
			"base_url":                              "https://one.example.com/v1",
			scheduler.CPAManagementKeyCredentialKey: "stored-password",
		}},
		{ID: 2, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{
			"base_url": "https://two.example.com/v1",
		}},
		{ID: 3, Type: domain.AccountTypeOAuth, Credentials: map[string]any{
			"base_url":                              "https://three.example.com/v1",
			scheduler.CPAManagementKeyCredentialKey: "stored-password",
		}},
	}}
	svc := &adminServiceImpl{accountRepo: repo}

	result, err := svc.BulkUpdateAccounts(context.Background(), &gatewaycore.BulkUpdateAccountsInput{
		AccountIDs: []int64{1, 2, 3},
		Credentials: map[string]any{
			scheduler.CPAModeCredentialKey:                       true,
			scheduler.CPAManagementURLCredentialKey:              nil,
			scheduler.CPAConcurrencyPerCredentialCredentialKey:   10,
			scheduler.CPAExcludeAbnormalCredentialsCredentialKey: false,
		},
	})

	require.NoError(t, err)
	require.Equal(t, 1, result.Success)
	require.Equal(t, 2, result.Failed)
	require.Equal(t, []int64{1}, result.SuccessIDs)
	require.ElementsMatch(t, []int64{2, 3}, result.FailedIDs)
	require.Equal(t, []int64{1}, repo.bulkUpdateIDs)
	require.NotContains(t, repo.bulkUpdate.Credentials, scheduler.CPAManagementKeyCredentialKey)
	require.Equal(t, false, repo.bulkUpdate.Credentials[scheduler.CPAExcludeAbnormalCredentialsCredentialKey])
	require.Equal(t, []string{scheduler.CPAManagementURLCredentialKey}, repo.bulkUpdate.CredentialKeysToDelete)
	require.Contains(t, result.Results[1].Error, "cpa_management_key is required")
	require.Contains(t, result.Results[2].Error, "only supported for API-key accounts")
}

func (s *accountRepoStubForBulkUpdate) Create(_ context.Context, account *domain.Account) error {
	s.createAccount = account
	if s.createID > 0 {
		account.ID = s.createID
	}
	return s.createErr
}

func (s *accountRepoStubForBulkUpdate) Update(_ context.Context, account *domain.Account) error {
	s.updatedAccounts = append(s.updatedAccounts, account)
	return s.updateErr
}

func (s *accountRepoStubForBulkUpdate) BindGroups(_ context.Context, accountID int64, groupIDs []int64) error {
	s.bindGroupsCalls = append(s.bindGroupsCalls, accountID)
	if s.bindGroupsByAccount == nil {
		s.bindGroupsByAccount = make(map[int64][]int64)
	}
	s.bindGroupsByAccount[accountID] = append([]int64{}, groupIDs...)
	if err, ok := s.bindGroupErrByID[accountID]; ok {
		return err
	}
	return nil
}

func (s *accountRepoStubForBulkUpdate) GetByIDs(_ context.Context, ids []int64) ([]*domain.Account, error) {
	s.getByIDsCalled = true
	s.getByIDsIDs = append([]int64{}, ids...)
	if s.getByIDsErr != nil {
		return nil, s.getByIDsErr
	}
	return s.getByIDsAccounts, nil
}

func (s *accountRepoStubForBulkUpdate) GetByID(_ context.Context, id int64) (*domain.Account, error) {
	s.getByIDCalled = append(s.getByIDCalled, id)
	if err, ok := s.getByIDErrByID[id]; ok {
		return nil, err
	}
	if account, ok := s.getByIDAccounts[id]; ok {
		return account, nil
	}
	return nil, errors.New("account not found")
}

func (s *accountRepoStubForBulkUpdate) ListByGroup(_ context.Context, groupID int64) ([]domain.Account, error) {
	if err, ok := s.listByGroupErr[groupID]; ok {
		return nil, err
	}
	if rows, ok := s.listByGroupData[groupID]; ok {
		return rows, nil
	}
	return nil, nil
}

func (s *accountRepoStubForBulkUpdate) ListAllWithFilters(context.Context, string, string, string, string, int64, string) ([]domain.Account, error) {
	return nil, nil
}

func (s *accountRepoStubForBulkUpdate) ListWithFilters(_ context.Context, params pagination.PaginationParams, platform, accountType, status, search string, groupID int64, privacyMode string) ([]domain.Account, *pagination.PaginationResult, error) {
	s.listCalled = true
	s.lastListParams = params
	s.lastListFilters.platform = platform
	s.lastListFilters.accountType = accountType
	s.lastListFilters.status = status
	s.lastListFilters.search = search
	s.lastListFilters.groupID = groupID
	s.lastListFilters.privacyMode = privacyMode
	if s.listErr != nil {
		return nil, nil, s.listErr
	}
	if s.listResult != nil {
		return s.listData, s.listResult, nil
	}
	return s.listData, &pagination.PaginationResult{Total: int64(len(s.listData))}, nil
}

// TestAdminService_BulkUpdateAccounts_AllSuccessIDs 验证批量更新成功时返回 success_ids/failed_ids。
func TestAdminService_BulkUpdateAccounts_AllSuccessIDs(t *testing.T) {
	repo := &accountRepoStubForBulkUpdate{}
	svc := &adminServiceImpl{accountRepo: repo}

	schedulable := true
	input := &gatewaycore.BulkUpdateAccountsInput{
		AccountIDs:  []int64{1, 2, 3},
		Schedulable: &schedulable,
	}

	result, err := svc.BulkUpdateAccounts(context.Background(), input)
	require.NoError(t, err)
	require.Equal(t, 3, result.Success)
	require.Equal(t, 0, result.Failed)
	require.ElementsMatch(t, []int64{1, 2, 3}, result.SuccessIDs)
	require.Empty(t, result.FailedIDs)
	require.Len(t, result.Results, 3)
}

// TestAdminService_BulkUpdateAccounts_PartialFailureIDs 验证部分失败时 success_ids/failed_ids 正确。
func TestAdminService_BulkUpdateAccounts_PartialFailureIDs(t *testing.T) {
	repo := &accountRepoStubForBulkUpdate{
		bindGroupErrByID: map[int64]error{
			2: errors.New("bind failed"),
		},
	}
	svc := &adminServiceImpl{
		accountRepo: repo,
		groupRepo:   &groupRepoStubForAdmin{getByID: &domain.Group{ID: 10, Name: "g10"}},
	}

	groupIDs := []int64{10}
	schedulable := false
	input := &gatewaycore.BulkUpdateAccountsInput{
		AccountIDs:            []int64{1, 2, 3},
		GroupIDs:              &groupIDs,
		Schedulable:           &schedulable,
		SkipMixedChannelCheck: true,
	}

	result, err := svc.BulkUpdateAccounts(context.Background(), input)
	require.NoError(t, err)
	require.Equal(t, 2, result.Success)
	require.Equal(t, 1, result.Failed)
	require.ElementsMatch(t, []int64{1, 3}, result.SuccessIDs)
	require.ElementsMatch(t, []int64{2}, result.FailedIDs)
	require.Len(t, result.Results, 3)
}

func TestAdminService_BulkUpdateAccounts_NilGroupRepoReturnsError(t *testing.T) {
	repo := &accountRepoStubForBulkUpdate{}
	svc := &adminServiceImpl{accountRepo: repo}

	groupIDs := []int64{10}
	input := &gatewaycore.BulkUpdateAccountsInput{
		AccountIDs: []int64{1},
		GroupIDs:   &groupIDs,
	}

	result, err := svc.BulkUpdateAccounts(context.Background(), input)
	require.Nil(t, result)
	require.Error(t, err)
	require.Contains(t, err.Error(), "group repository not configured")
}

// TestAdminService_BulkUpdateAccounts_MixedChannelPreCheckBlocksOnExistingConflict verifies
// that the global pre-check detects a conflict with existing group members and returns an
// error before any DB write is performed.
func TestAdminService_BulkUpdateAccounts_MixedChannelPreCheckBlocksOnExistingConflict(t *testing.T) {
	repo := &accountRepoStubForBulkUpdate{
		getByIDsAccounts: []*domain.Account{
			{ID: 1, Platform: domain.PlatformAntigravity},
		},
		// Group 10 already contains an Anthropic account.
		listByGroupData: map[int64][]domain.Account{
			10: {{ID: 99, Platform: domain.PlatformAnthropic}},
		},
	}
	svc := &adminServiceImpl{
		accountRepo: repo,
		groupRepo:   &groupRepoStubForAdmin{getByID: &domain.Group{ID: 10, Name: "target-group"}},
	}

	groupIDs := []int64{10}
	input := &gatewaycore.BulkUpdateAccountsInput{
		AccountIDs: []int64{1},
		GroupIDs:   &groupIDs,
	}

	result, err := svc.BulkUpdateAccounts(context.Background(), input)
	require.Nil(t, result)
	require.Error(t, err)
	require.Contains(t, err.Error(), "mixed channel")
	// No BindGroups should have been called since the check runs before any write.
	require.Empty(t, repo.bindGroupsCalls)
}

func TestAdminServiceBulkUpdateAccounts_ResolvesIDsFromFilters(t *testing.T) {
	repo := &accountRepoStubForBulkUpdate{
		listData: []domain.Account{
			{ID: 7},
			{ID: 11},
		},
		listResult: &pagination.PaginationResult{Total: 2},
	}
	svc := &adminServiceImpl{accountRepo: repo}

	schedulable := true
	input := &gatewaycore.BulkUpdateAccountsInput{
		Schedulable: &schedulable,
	}

	filtersField := reflect.ValueOf(input).Elem().FieldByName("Filters")
	require.True(t, filtersField.IsValid(), "BulkUpdateAccountsInput should expose Filters for filter-target bulk update")
	require.Equal(t, reflect.Ptr, filtersField.Kind(), "BulkUpdateAccountsInput.Filters should be a pointer field")

	filtersValue := reflect.New(filtersField.Type().Elem())
	filtersValue.Elem().FieldByName("Platform").SetString(domain.PlatformOpenAI)
	filtersValue.Elem().FieldByName("Type").SetString(domain.AccountTypeOAuth)
	filtersValue.Elem().FieldByName("Status").SetString(domain.StatusActive)
	filtersValue.Elem().FieldByName("Group").SetString("12")
	filtersValue.Elem().FieldByName("PrivacyMode").SetString(domain.PrivacyModeCFBlocked)
	filtersValue.Elem().FieldByName("Search").SetString("bulk-target")
	filtersField.Set(filtersValue)

	result, err := svc.BulkUpdateAccounts(context.Background(), input)
	require.NoError(t, err)
	require.True(t, repo.listCalled, "expected filter-target bulk update to resolve matching IDs via account list filters")
	require.Equal(t, domain.PlatformOpenAI, repo.lastListFilters.platform)
	require.Equal(t, domain.AccountTypeOAuth, repo.lastListFilters.accountType)
	require.Equal(t, domain.StatusActive, repo.lastListFilters.status)
	require.Equal(t, "bulk-target", repo.lastListFilters.search)
	require.Equal(t, int64(12), repo.lastListFilters.groupID)
	require.Equal(t, domain.PrivacyModeCFBlocked, repo.lastListFilters.privacyMode)
	require.Equal(t, []int64{7, 11}, repo.bulkUpdateIDs)
	require.Equal(t, 2, result.Success)
	require.Equal(t, 0, result.Failed)
	require.Equal(t, []int64{7, 11}, result.SuccessIDs)
}

func TestAdminServiceBulkUpdateAccountsResolvesOAuthQuotaFilter(t *testing.T) {
	repo := &accountRepoStubForBulkUpdateOAuthQuota{
		accountRepoStubForBulkUpdate: &accountRepoStubForBulkUpdate{
			listData:   []domain.Account{{ID: 17}},
			listResult: &pagination.PaginationResult{Total: 1},
		},
	}
	svc := &adminServiceImpl{accountRepo: repo}
	schedulable := true
	result, err := svc.BulkUpdateAccounts(context.Background(), &gatewaycore.BulkUpdateAccountsInput{
		Filters:     &gatewaycore.BulkUpdateAccountFilters{Platform: domain.PlatformOpenAI, OAuthQuota: accounts.AccountOAuthQuotaFilter7dExhausted},
		Schedulable: &schedulable,
	})

	require.NoError(t, err)
	require.Equal(t, 1, repo.filteredCalls)
	require.Equal(t, accounts.AccountOAuthQuotaFilter7dExhausted, repo.filter)
	require.Equal(t, []int64{17}, repo.bulkUpdateIDs)
	require.Equal(t, 1, result.Success)
}

func TestAdminServiceBulkUpdateAccountsExcelBPSTriStateAndEligibility(t *testing.T) {
	eligible := &domain.Account{ID: 41, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, Extra: map[string]any{"openai_excel_bps": true}}
	for _, enabled := range []bool{false, true} {
		t.Run(map[bool]string{false: "disable legacy true", true: "enable"}[enabled], func(t *testing.T) {
			repo := &accountRepoStubForBulkUpdate{getByIDsAccounts: []*domain.Account{eligible}}
			svc := &adminServiceImpl{accountRepo: repo}
			result, err := svc.BulkUpdateAccounts(context.Background(), &gatewaycore.BulkUpdateAccountsInput{AccountIDs: []int64{41}, ExcelBPSEnabled: &enabled})
			require.NoError(t, err)
			require.Equal(t, 1, result.Success)
			require.True(t, repo.getByIDsCalled)
			require.Equal(t, &enabled, repo.bulkUpdate.ExcelBPSEnabled)
		})
	}
	for name, invalid := range map[string]*domain.Account{
		"api key": {ID: 42, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey},
		"shadow":  {ID: 42, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, ParentAccountID: func() *int64 { id := int64(41); return &id }()},
		"PAT":     {ID: 42, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, Credentials: map[string]any{"auth_mode": domain.OpenAIAuthModePersonalAccessToken}},
		"agent":   {ID: 42, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, Credentials: map[string]any{"auth_mode": domain.OpenAIAuthModeAgentIdentity}},
	} {
		t.Run(name, func(t *testing.T) {
			repo := &accountRepoStubForBulkUpdate{getByIDsAccounts: []*domain.Account{eligible, invalid}}
			svc := &adminServiceImpl{accountRepo: repo}
			enabled := false
			result, err := svc.BulkUpdateAccounts(context.Background(), &gatewaycore.BulkUpdateAccountsInput{AccountIDs: []int64{41, 42}, ExcelBPSEnabled: &enabled})
			require.Nil(t, result)
			require.ErrorContains(t, err, "account 42")
			require.Empty(t, repo.bulkUpdateIDs, "reject all targets before any write")
		})
	}
}

type accountRepoStubForBulkUpdateFeatureFilters struct {
	*accountRepoStubForBulkUpdate
	lastOAuthQuota string
	lastExcelBPS   string
}

func (s *accountRepoStubForBulkUpdateFeatureFilters) ListWithFeatureFilters(
	ctx context.Context, params pagination.PaginationParams,
	platform, accountType, status, search string, groupID int64, privacyMode, oauthQuota, excelBPS string,
) ([]domain.Account, *pagination.PaginationResult, error) {
	s.lastOAuthQuota = oauthQuota
	s.lastExcelBPS = excelBPS
	return s.ListWithFilters(ctx, params, platform, accountType, status, search, groupID, privacyMode)
}

func TestAdminServiceBulkUpdateAccountsResolvesCombinedBPSAndQuotaFilter(t *testing.T) {
	repo := &accountRepoStubForBulkUpdateFeatureFilters{accountRepoStubForBulkUpdate: &accountRepoStubForBulkUpdate{
		listData: []domain.Account{{ID: 41}}, listResult: &pagination.PaginationResult{Total: 1},
	}}
	svc := &adminServiceImpl{accountRepo: repo}
	schedulable := true
	result, err := svc.BulkUpdateAccounts(context.Background(), &gatewaycore.BulkUpdateAccountsInput{
		Filters:     &gatewaycore.BulkUpdateAccountFilters{Platform: domain.PlatformOpenAI, OAuthQuota: accounts.AccountOAuthQuotaFilter7dExhausted, ExcelBPS: accounts.AccountExcelBPSFilterDisabled},
		Schedulable: &schedulable,
	})
	require.NoError(t, err)
	require.Equal(t, 1, result.Success)
	require.Equal(t, accounts.AccountOAuthQuotaFilter7dExhausted, repo.lastOAuthQuota)
	require.Equal(t, accounts.AccountExcelBPSFilterDisabled, repo.lastExcelBPS)
	require.Equal(t, []int64{41}, repo.bulkUpdateIDs)
}
