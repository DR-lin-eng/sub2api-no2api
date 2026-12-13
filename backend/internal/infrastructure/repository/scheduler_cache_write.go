package repository

import (
	"context"
	"log/slog"
	"strconv"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

const maxSchedulerAccountWriteBytes = 1 << 20

// writeAccounts is retained for candidate-index rebuilds, which need the
// cacheable account metadata to calculate candidate scores. Snapshot-only
// callers use writeAccountIDs to avoid materializing this slice.
func (c *schedulerCache) writeAccounts(ctx context.Context, accounts []domain.Account) ([]domain.Account, error) {
	cacheableAccounts, _, err := c.writeAccountPayloads(ctx, accounts, false)
	return cacheableAccounts, err
}

func (c *schedulerCache) writeAccountIDs(ctx context.Context, accounts []domain.Account) ([]int64, error) {
	_, accountIDs, err := c.writeAccountPayloads(ctx, accounts, true)
	return accountIDs, err
}

func (c *schedulerCache) writeAccountPayloads(ctx context.Context, accounts []domain.Account, collectIDs bool) ([]domain.Account, []int64, error) {
	if len(accounts) == 0 {
		return nil, nil, nil
	}

	var cacheableAccounts []domain.Account
	var accountIDs []int64
	if collectIDs {
		accountIDs = make([]int64, 0, len(accounts))
	} else {
		cacheableAccounts = make([]domain.Account, 0, len(accounts))
	}
	chunkSize := max(1, min(c.writeChunkSize, len(accounts)))
	values := make([]any, 0, 4*chunkSize)
	pendingBytes := 0
	flush := func() error {
		if len(values) == 0 {
			return nil
		}
		// Write full and projected records together. Redis can replace the
		// values without reading them back or running a per-key script.
		if err := c.rdb.MSet(ctx, values...).Err(); err != nil {
			return err
		}
		clear(values)
		values = values[:0]
		pendingBytes = 0
		return nil
	}

	for _, account := range accounts {
		fullPayload, metaPayload, err := marshalSchedulerCacheAccount(account)
		if err != nil {
			slog.Warn("scheduler cache skips account with unencodable payload",
				"account_id", account.ID,
				"error", err,
			)
			continue
		}

		payloadBytes := len(fullPayload) + len(metaPayload)
		if len(values) >= 4*chunkSize || pendingBytes+payloadBytes > maxSchedulerAccountWriteBytes {
			if err := flush(); err != nil {
				return nil, nil, err
			}
		}
		id := strconv.FormatInt(account.ID, 10)
		values = append(values, schedulerAccountKey(id), fullPayload, schedulerAccountMetaKey(id), metaPayload)
		pendingBytes += payloadBytes
		// Do not touch the hot LastUsedAt side key here: a lagging snapshot
		// rebuild must not overwrite a newer scheduler update.
		if collectIDs {
			accountIDs = append(accountIDs, account.ID)
		} else {
			cacheableAccounts = append(cacheableAccounts, account)
		}
	}

	if err := flush(); err != nil {
		return nil, nil, err
	}
	return cacheableAccounts, accountIDs, nil
}
