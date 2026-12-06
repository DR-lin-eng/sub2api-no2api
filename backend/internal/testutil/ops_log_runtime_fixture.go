package testutil

import (
	"context"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

type RuntimeSettingRepoStub struct {
	Values           map[string]string                `json:"-" yaml:"-"`
	Deleted          map[string]bool                  `json:"-" yaml:"-"`
	SetCalls         int                              `json:"-" yaml:"-"`
	GetValueCalls    int                              `json:"-" yaml:"-"`
	GetMultipleCalls int                              `json:"-" yaml:"-"`
	GetValueFn       func(key string) (string, error) `json:"-" yaml:"-"`
	SetFn            func(key, value string) error    `json:"-" yaml:"-"`
	DeleteFn         func(key string) error           `json:"-" yaml:"-"`
}

func NewRuntimeSettingRepoStub() *RuntimeSettingRepoStub {
	return &RuntimeSettingRepoStub{
		Values:  map[string]string{},
		Deleted: map[string]bool{},
	}
}

func (s *RuntimeSettingRepoStub) Get(ctx context.Context, key string) (*domain.Setting, error) {
	value, err := s.GetValue(ctx, key)
	if err != nil {
		return nil, err
	}
	return &domain.Setting{Key: key, Value: value}, nil
}

func (s *RuntimeSettingRepoStub) GetValue(_ context.Context, key string) (string, error) {
	s.GetValueCalls++
	if s.GetValueFn != nil {
		return s.GetValueFn(key)
	}
	value, ok := s.Values[key]
	if !ok {
		return "", domain.ErrSettingNotFound
	}
	return value, nil
}

func (s *RuntimeSettingRepoStub) Set(_ context.Context, key, value string) error {
	if s.SetFn != nil {
		if err := s.SetFn(key, value); err != nil {
			return err
		}
	}
	s.Values[key] = value
	s.SetCalls++
	return nil
}

func (s *RuntimeSettingRepoStub) GetMultiple(_ context.Context, keys []string) (map[string]string, error) {
	s.GetMultipleCalls++
	out := make(map[string]string, len(keys))
	for _, key := range keys {
		if value, ok := s.Values[key]; ok {
			out[key] = value
		}
	}
	return out, nil
}

func (s *RuntimeSettingRepoStub) SetMultiple(_ context.Context, settings map[string]string) error {
	for key, value := range settings {
		s.Values[key] = value
	}
	return nil
}

func (s *RuntimeSettingRepoStub) GetAll(_ context.Context) (map[string]string, error) {
	out := make(map[string]string, len(s.Values))
	for key, value := range s.Values {
		out[key] = value
	}
	return out, nil
}

func (s *RuntimeSettingRepoStub) Delete(_ context.Context, key string) error {
	if s.DeleteFn != nil {
		if err := s.DeleteFn(key); err != nil {
			return err
		}
	}
	if _, ok := s.Values[key]; !ok {
		return domain.ErrSettingNotFound
	}
	delete(s.Values, key)
	s.Deleted[key] = true
	return nil
}
