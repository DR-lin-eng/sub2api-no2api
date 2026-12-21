package repository

import (
	"context"
	"strconv"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// During a rolling upgrade an older writer can still publish slim accounts
// without allowed_models. Recover only ambiguous records from the paired
// full cache, then re-project them. Never write back over a concurrent edit.
func (c *schedulerCache) restoreLegacySystemOneMetadata(ctx context.Context, ids []string, accounts []domain.Account) (bool, error) {
	var positions []int
	for i := range accounts {
		a := &accounts[i]
		if !a.IsSystemOneCapable() {
			continue
		}
		if _, projected := a.Extra[domain.OllamaCloudAllowedModelsExtraKey]; !projected && !a.HasExplicitModelMapping() {
			positions = append(positions, i)
		}
	}
	for len(positions) > 0 {
		n := min(len(positions), max(1, c.mgetChunkSize))
		keys := make([]string, n)
		for j, index := range positions[:n] {
			keys[j] = schedulerAccountKey(ids[index])
		}
		values, err := c.rdb.MGet(ctx, keys...).Result()
		if err != nil {
			return false, err
		}
		if len(values) != n {
			return false, nil
		}
		for j, index := range positions[:n] {
			if values[j] == nil {
				return false, nil
			}
			full, err := decodeCachedAccount(values[j])
			if err != nil {
				return false, err
			}
			if full.ID != accounts[index].ID || strconv.FormatInt(full.ID, 10) != ids[index] || full.Platform != accounts[index].Platform || full.Type != accounts[index].Type {
				return false, nil
			}
			accounts[index] = buildSchedulerMetadataAccount(*full)
		}
		positions = positions[n:]
	}
	return true, nil
}
