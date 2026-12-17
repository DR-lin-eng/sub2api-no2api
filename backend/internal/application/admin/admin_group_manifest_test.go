package admin

import (
	"context"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/stretchr/testify/require"
)

type groupPinMembers struct{ ports.AccountRepository }

func (groupPinMembers) GetByIDs(context.Context, []int64) ([]*domain.Account, error) {
	return []*domain.Account{{ID: 1, Platform: domain.PlatformOpenAI, Status: domain.StatusActive, GroupIDs: []int64{3}}, {ID: 2, Platform: domain.PlatformOpenAI, Status: domain.StatusActive, GroupIDs: []int64{3}}}, nil
}
func TestPinnedManifestValidation(t *testing.T) {
	s := &adminServiceImpl{accountRepo: groupPinMembers{}}
	cfg := &domain.GroupCodexModelsManifestConfig{Enabled: true, AccountIDs: []int64{2, 1, 2}}
	pins, err := s.normalizePinnedManifest(t.Context(), domain.PlatformOpenAI, 3, cfg, nil)
	require.NoError(t, err)
	require.Equal(t, []int64{2, 1}, pins.AccountIDs)
	_, err = s.normalizePinnedManifest(t.Context(), domain.PlatformOpenAI, 4, cfg, nil)
	require.Error(t, err)
	cfg.AccountIDs = []int64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11}
	_, err = s.normalizePinnedManifest(t.Context(), domain.PlatformOpenAI, 3, cfg, nil)
	require.Error(t, err)
	cfg.AccountIDs = nil
	_, err = s.normalizePinnedManifest(t.Context(), domain.PlatformOpenAI, 3, cfg, nil)
	require.Error(t, err)
}
