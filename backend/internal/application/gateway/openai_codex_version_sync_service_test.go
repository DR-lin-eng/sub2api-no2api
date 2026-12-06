//go:build unit

package gateway

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

func newCodexVersionSettingRepo() *codexVersionSettingRepo {
	return &codexVersionSettingRepo{settings: make(map[string]*domain.Setting)}
}

type codexVersionSettingRepo struct {
	mu       sync.Mutex
	settings map[string]*domain.Setting
	setCalls int
}

func (r *codexVersionSettingRepo) SetMultiple(ctx context.Context, settings map[string]string) error {
	for key, value := range settings {
		if err := r.Set(ctx, key, value); err != nil {
			return err
		}
	}
	return nil
}

func (r *codexVersionSettingRepo) Set(_ context.Context, key, value string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.setCalls++
	r.settings[key] = &domain.Setting{Key: key, Value: value, UpdatedAt: time.Now()}
	return nil
}

func (r *codexVersionSettingRepo) GetValue(ctx context.Context, key string) (string, error) {
	setting, err := r.Get(ctx, key)
	if err != nil {
		if errors.Is(err, domain.ErrSettingNotFound) {
			return "", nil
		}
		return "", err
	}
	return setting.Value, nil
}

func (r *codexVersionSettingRepo) Get(_ context.Context, key string) (*domain.Setting, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	setting, ok := r.settings[key]
	if !ok {
		return nil, domain.ErrSettingNotFound
	}
	copy := *setting
	return &copy, nil
}

func (r *codexVersionSettingRepo) GetMultiple(_ context.Context, keys []string) (map[string]string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	values := make(map[string]string, len(keys))
	for _, key := range keys {
		if setting := r.settings[key]; setting != nil {
			values[key] = setting.Value
		}
	}
	return values, nil
}

func (r *codexVersionSettingRepo) GetAll(_ context.Context) (map[string]string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	values := make(map[string]string, len(r.settings))
	for key, setting := range r.settings {
		values[key] = setting.Value
	}
	return values, nil
}

func (r *codexVersionSettingRepo) Delete(_ context.Context, key string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.settings, key)
	return nil
}
