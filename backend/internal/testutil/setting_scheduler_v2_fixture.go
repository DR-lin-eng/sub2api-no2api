package testutil

import (
	"context"
	"sync"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

type SchedulerV2SettingRepo struct {
	mu     sync.RWMutex
	Values map[string]string `json:"-" yaml:"-"`
}

func (r *SchedulerV2SettingRepo) GetValue(_ context.Context, key string) (string, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	value, ok := r.Values[key]
	if !ok {
		return "", domain.ErrSettingNotFound
	}
	return value, nil
}

func (r *SchedulerV2SettingRepo) Get(_ context.Context, key string) (*domain.Setting, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	value, ok := r.Values[key]
	if !ok {
		return nil, domain.ErrSettingNotFound
	}
	return &domain.Setting{Key: key, Value: value}, nil
}

func (r *SchedulerV2SettingRepo) Set(_ context.Context, key, value string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.Values[key] = value
	return nil
}

func (r *SchedulerV2SettingRepo) GetMultiple(_ context.Context, keys []string) (map[string]string, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	result := make(map[string]string)
	for _, key := range keys {
		if value, ok := r.Values[key]; ok {
			result[key] = value
		}
	}
	return result, nil
}

func (r *SchedulerV2SettingRepo) SetMultiple(_ context.Context, values map[string]string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	for key, value := range values {
		r.Values[key] = value
	}
	return nil
}

func (r *SchedulerV2SettingRepo) GetAll(context.Context) (map[string]string, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	result := make(map[string]string, len(r.Values))
	for key, value := range r.Values {
		result[key] = value
	}
	return result, nil
}

func (r *SchedulerV2SettingRepo) Delete(_ context.Context, key string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	delete(r.Values, key)
	return nil
}
