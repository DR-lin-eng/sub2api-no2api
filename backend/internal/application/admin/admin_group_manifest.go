package admin

import (
	"context"
	"net/http"
	"slices"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
)

// Validate an ordered pin set in one bounded lookup. Group membership is
// checked again on discovery because accounts can be unbound after this edit.
func (s *adminServiceImpl) normalizePinnedManifest(ctx context.Context, platform string, groupID int64, in *domain.GroupCodexModelsManifestConfig, copied []int64) (*domain.GroupCodexModelsManifestConfig, error) {
	if in == nil || platform != domain.PlatformOpenAI {
		return nil, nil
	}
	invalid := func() error {
		return infraerrors.New(http.StatusBadRequest, "INVALID_CODEX_MODELS_MANIFEST_CONFIG", "Select up to ten active OpenAI accounts belonging to this group")
	}
	out := &domain.GroupCodexModelsManifestConfig{Enabled: in.Enabled, FallbackToScheduler: in.FallbackToScheduler}
	for _, id := range in.AccountIDs {
		if id <= 0 || slices.Contains(out.AccountIDs, id) {
			continue
		}
		if len(out.AccountIDs) >= domain.MaxManifestAccounts {
			return nil, invalid()
		}
		out.AccountIDs = append(out.AccountIDs, id)
	}
	if !out.Enabled {
		if len(out.AccountIDs) == 0 && !out.FallbackToScheduler {
			return nil, nil
		}
		return out, nil
	}
	if len(out.AccountIDs) == 0 || s.accountRepo == nil {
		return nil, invalid()
	}
	accounts, err := s.accountRepo.GetByIDs(ctx, out.AccountIDs)
	if err != nil {
		return nil, err
	}
	for _, id := range out.AccountIDs {
		if !slices.ContainsFunc(accounts, func(a *domain.Account) bool {
			if a == nil || a.ID != id || !a.IsOpenAI() || !a.IsActive() {
				return false
			}
			if groupID == 0 {
				return slices.Contains(copied, id)
			}
			return a.MatchesSchedulingGroup(&groupID)
		}) {
			return nil, invalid()
		}
	}
	return out, nil
}
