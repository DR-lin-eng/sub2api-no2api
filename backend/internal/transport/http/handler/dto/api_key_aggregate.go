package dto

import (
	"sort"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/service"
)

// AggregateManagedMediaStudioKeys merges all per-group managed Media Studio API keys
// belonging to a user into a single display row so the API Keys page shows one unified
// Web quota / usage summary instead of one row per group.
func AggregateManagedMediaStudioKeys(keys []service.APIKey, acceptLanguage string) *APIKey {
	if len(keys) == 0 {
		return nil
	}

	sorted := append([]service.APIKey(nil), keys...)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].ID < sorted[j].ID
	})

	primary := APIKeyFromService(&sorted[0])
	primary.Key = ""
	primary.IsManaged = true
	primary.Name = service.MediaStudioAPIKeyName

	keyIDs := make([]int64, 0, len(sorted))
	seenGroups := make(map[int64]struct{}, len(sorted))
	groups := make([]Group, 0, len(sorted))

	primary.CurrentConcurrency = 0
	primary.QuotaUsed = 0
	primary.Usage5h = 0
	primary.Usage1d = 0
	primary.Usage7d = 0
	hasActive := false

	for i := range sorted {
		item := &sorted[i]
		keyIDs = append(keyIDs, item.ID)
		primary.CurrentConcurrency += item.CurrentConcurrency
		primary.QuotaUsed += item.QuotaUsed
		primary.Usage5h += item.EffectiveUsage5h()
		primary.Usage1d += item.EffectiveUsage1d()
		primary.Usage7d += item.EffectiveUsage7d()

		if item.Status == service.StatusActive {
			hasActive = true
		}
		if item.CreatedAt.Before(primary.CreatedAt) {
			primary.CreatedAt = item.CreatedAt
		}
		if item.UpdatedAt.After(primary.UpdatedAt) {
			primary.UpdatedAt = item.UpdatedAt
		}
		if item.LastUsedAt != nil && (primary.LastUsedAt == nil || item.LastUsedAt.After(*primary.LastUsedAt)) {
			t := *item.LastUsedAt
			primary.LastUsedAt = &t
			if item.LastUsedIP != nil {
				ip := *item.LastUsedIP
				primary.LastUsedIP = &ip
			}
		}
		if item.Group != nil {
			if _, exists := seenGroups[item.Group.ID]; !exists {
				seenGroups[item.Group.ID] = struct{}{}
				if g := GroupFromServiceShallow(item.Group); g != nil {
					groups = append(groups, *g)
				}
			}
		}
	}

	if hasActive {
		primary.Status = service.StatusActive
	}
	sort.Slice(groups, func(i, j int) bool {
		if groups[i].Name != groups[j].Name {
			return groups[i].Name < groups[j].Name
		}
		return groups[i].ID < groups[j].ID
	})

	primary.AggregatedKeyIDs = keyIDs
	if len(groups) > 0 {
		primary.AggregatedGroups = groups
	}
	return primary.Localized(acceptLanguage)
}
