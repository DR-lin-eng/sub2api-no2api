package service

import (
	"context"
	"sync"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

type inspectionSettingRepoStub struct {
	values map[string]string
	mu     sync.Mutex
}

func (s *inspectionSettingRepoStub) Get(context.Context, string) (*Setting, error) {
	return nil, domain.ErrSettingNotFound
}

func (s *inspectionSettingRepoStub) GetValue(_ context.Context, key string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	value, ok := s.values[key]
	if !ok {
		return "", domain.ErrSettingNotFound
	}
	return value, nil
}

func (s *inspectionSettingRepoStub) Set(_ context.Context, key, value string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.values[key] = value
	return nil
}

func (s *inspectionSettingRepoStub) GetMultiple(context.Context, []string) (map[string]string, error) {
	return map[string]string{}, nil
}

func (s *inspectionSettingRepoStub) SetMultiple(_ context.Context, values map[string]string) error {
	for key, value := range values {
		s.values[key] = value
	}
	return nil
}

func (s *inspectionSettingRepoStub) GetAll(context.Context) (map[string]string, error) {
	return s.values, nil
}

func (s *inspectionSettingRepoStub) Delete(_ context.Context, key string) error {
	delete(s.values, key)
	return nil
}
