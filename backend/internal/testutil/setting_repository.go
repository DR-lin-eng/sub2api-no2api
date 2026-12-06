package testutil

import (
	"context"
	"sync"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

type SettingRepositoryStub struct {
	mu   sync.Mutex
	Data map[string]string `json:"-" yaml:"-"`
}

func NewSettingRepositoryStub() *SettingRepositoryStub {
	return &SettingRepositoryStub{Data: make(map[string]string)}
}

func (m *SettingRepositoryStub) Get(_ context.Context, key string) (*domain.Setting, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	v, ok := m.Data[key]
	if !ok {
		return nil, domain.ErrSettingNotFound
	}
	return &domain.Setting{Key: key, Value: v}, nil
}

func (m *SettingRepositoryStub) GetValue(_ context.Context, key string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	v, ok := m.Data[key]
	if !ok {
		return "", nil
	}
	return v, nil
}

func (m *SettingRepositoryStub) Set(_ context.Context, key, value string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.Data[key] = value
	return nil
}

func (m *SettingRepositoryStub) GetMultiple(_ context.Context, keys []string) (map[string]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	result := make(map[string]string)
	for _, k := range keys {
		if v, ok := m.Data[k]; ok {
			result[k] = v
		}
	}
	return result, nil
}

func (m *SettingRepositoryStub) SetMultiple(_ context.Context, settings map[string]string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for k, v := range settings {
		m.Data[k] = v
	}
	return nil
}

func (m *SettingRepositoryStub) GetAll(_ context.Context) (map[string]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	result := make(map[string]string, len(m.Data))
	for k, v := range m.Data {
		result[k] = v
	}
	return result, nil
}

func (m *SettingRepositoryStub) Delete(_ context.Context, key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.Data, key)
	return nil
}
