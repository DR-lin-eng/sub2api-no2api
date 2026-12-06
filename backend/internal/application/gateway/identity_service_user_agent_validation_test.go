package gateway

import (
	"context"

	domain "github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

type stubIdentityCache struct {
	fingerprint *domain.Fingerprint
	setCalls    int
	lastSet     *domain.Fingerprint
}

func (s *stubIdentityCache) SetMaskedSessionID(_ context.Context, _ int64, _ string) error {
	return nil
}

func (s *stubIdentityCache) SetFingerprint(_ context.Context, _ int64, fp *domain.Fingerprint) error {
	s.setCalls++
	clone := *fp
	s.lastSet = &clone
	s.fingerprint = &clone
	return nil
}

func (s *stubIdentityCache) GetMaskedSessionID(_ context.Context, _ int64) (string, error) {
	return "", nil
}

func (s *stubIdentityCache) GetFingerprint(_ context.Context, _ int64) (*domain.Fingerprint, error) {
	if s.fingerprint == nil {
		return nil, nil
	}
	clone := *s.fingerprint
	return &clone, nil
}
