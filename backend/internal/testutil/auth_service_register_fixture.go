package testutil

import (
	"context"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

type SettingRepoStub struct {
	Values map[string]string `json:"-" yaml:"-"`
	err    error
}

func (s *SettingRepoStub) Get(ctx context.Context, key string) (*domain.Setting, error) {
	panic("unexpected Get call")
}

func (s *SettingRepoStub) GetValue(ctx context.Context, key string) (string, error) {
	if s.err != nil {
		return "", s.err
	}
	if v, ok := s.Values[key]; ok {
		return v, nil
	}
	return "", domain.ErrSettingNotFound
}

func (s *SettingRepoStub) Set(ctx context.Context, key, value string) error {
	panic("unexpected Set call")
}

func (s *SettingRepoStub) GetMultiple(ctx context.Context, keys []string) (map[string]string, error) {
	if s.err != nil {
		return nil, s.err
	}
	result := make(map[string]string, len(keys))
	for _, key := range keys {
		if v, ok := s.Values[key]; ok {
			result[key] = v
		}
	}
	return result, nil
}

func (s *SettingRepoStub) SetMultiple(ctx context.Context, settings map[string]string) error {
	panic("unexpected SetMultiple call")
}

func (s *SettingRepoStub) GetAll(ctx context.Context) (map[string]string, error) {
	panic("unexpected GetAll call")
}

func (s *SettingRepoStub) Delete(ctx context.Context, key string) error {
	panic("unexpected Delete call")
}

type DefaultSubscriptionAssignerStub struct {
	Calls []domain.AssignSubscriptionInput `json:"-" yaml:"-"`
	err   error
}

type UserPlatformQuotaRepoStub struct {
	BulkInsertCalls [][]domain.UserPlatformQuotaRecord `json:"-" yaml:"-"`
	BulkInsertErr   error                              `json:"-" yaml:"-"`
}

func (s *UserPlatformQuotaRepoStub) BulkInsertInitial(_ context.Context, records []domain.UserPlatformQuotaRecord) error {
	cloned := make([]domain.UserPlatformQuotaRecord, len(records))
	copy(cloned, records)
	s.BulkInsertCalls = append(s.BulkInsertCalls, cloned)
	return s.BulkInsertErr
}

func (s *UserPlatformQuotaRepoStub) GetByUserPlatform(context.Context, int64, string) (*domain.UserPlatformQuotaRecord, error) {
	panic("unexpected GetByUserPlatform call")
}

func (s *UserPlatformQuotaRepoStub) ListByUser(context.Context, int64) ([]domain.UserPlatformQuotaRecord, error) {
	panic("unexpected ListByUser call")
}

func (s *UserPlatformQuotaRepoStub) IncrementUsageWithReset(context.Context, int64, string, float64, time.Time) error {
	panic("unexpected IncrementUsageWithReset call")
}

func (s *UserPlatformQuotaRepoStub) UpsertForUser(context.Context, int64, []domain.UserPlatformQuotaRecord) error {
	panic("unexpected UpsertForUser call")
}

func (s *UserPlatformQuotaRepoStub) ResetExpiredWindow(context.Context, int64, string, string, time.Time) error {
	panic("unexpected ResetExpiredWindow call")
}

func (s *UserPlatformQuotaRepoStub) BatchSnapshotUsage(_ context.Context, _ []domain.UserPlatformQuotaSnapshot, _ time.Time) error {
	return nil
}

func (s *DefaultSubscriptionAssignerStub) AssignOrExtendSubscription(_ context.Context, input *domain.AssignSubscriptionInput) (*domain.UserSubscription, bool, error) {
	if input != nil {
		s.Calls = append(s.Calls, *input)
	}
	if s.err != nil {
		return nil, false, s.err
	}
	return &domain.UserSubscription{UserID: input.UserID, GroupID: input.GroupID}, false, nil
}
