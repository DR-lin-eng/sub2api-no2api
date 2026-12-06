//go:build unit

package gateway

import (
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/stretchr/testify/require"
)

func TestShuffleWithinSortGroups_SingleElement(t *testing.T) {
	accounts := []AccountWithLoad{
		{account: &domain.Account{ID: 1, Priority: 1}, loadInfo: &domain.AccountLoadInfo{LoadRate: 10}},
	}
	ShuffleWithinSortGroups(accounts)
	require.Equal(t, int64(1), accounts[0].account.ID)
}

func TestShuffleWithinSortGroups_DifferentGroups_OrderPreserved(t *testing.T) {
	now := time.Now()
	earlier := now.Add(-1 * time.Hour)

	accounts := []AccountWithLoad{
		{account: &domain.Account{ID: 1, Priority: 1, LastUsedAt: &earlier}, loadInfo: &domain.AccountLoadInfo{LoadRate: 10}},
		{account: &domain.Account{ID: 2, Priority: 1, LastUsedAt: &now}, loadInfo: &domain.AccountLoadInfo{LoadRate: 20}},
		{account: &domain.Account{ID: 3, Priority: 2, LastUsedAt: &earlier}, loadInfo: &domain.AccountLoadInfo{LoadRate: 10}},
	}

	// 每个元素都属于不同组（Priority 或 LoadRate 或 LastUsedAt 不同），顺序不变
	for i := 0; i < 20; i++ {
		cpy := make([]AccountWithLoad, len(accounts))
		copy(cpy, accounts)
		ShuffleWithinSortGroups(cpy)
		require.Equal(t, int64(1), cpy[0].account.ID)
		require.Equal(t, int64(2), cpy[1].account.ID)
		require.Equal(t, int64(3), cpy[2].account.ID)
	}
}

func TestShuffleWithinSortGroups_SameGroup_Shuffled(t *testing.T) {
	now := time.Now()
	// 同一秒的时间戳视为同一组
	sameSecond := time.Unix(now.Unix(), 0)
	sameSecond2 := time.Unix(now.Unix(), 500_000_000) // 同一秒但不同纳秒

	accounts := []AccountWithLoad{
		{account: &domain.Account{ID: 1, Priority: 1, LastUsedAt: &sameSecond}, loadInfo: &domain.AccountLoadInfo{LoadRate: 10}},
		{account: &domain.Account{ID: 2, Priority: 1, LastUsedAt: &sameSecond2}, loadInfo: &domain.AccountLoadInfo{LoadRate: 10}},
		{account: &domain.Account{ID: 3, Priority: 1, LastUsedAt: &sameSecond}, loadInfo: &domain.AccountLoadInfo{LoadRate: 10}},
	}

	// 多次执行，验证所有 ID 都出现在第一个位置（说明确实被打乱了）
	seen := map[int64]bool{}
	for i := 0; i < 100; i++ {
		cpy := make([]AccountWithLoad, len(accounts))
		copy(cpy, accounts)
		ShuffleWithinSortGroups(cpy)
		seen[cpy[0].account.ID] = true
		// 无论怎么打乱，所有 ID 都应在候选中
		ids := map[int64]bool{}
		for _, a := range cpy {
			ids[a.account.ID] = true
		}
		require.True(t, ids[1] && ids[2] && ids[3])
	}
	// 至少 2 个不同的 ID 出现在首位（随机性验证）
	require.GreaterOrEqual(t, len(seen), 2, "shuffle should produce different orderings")
}

func TestShuffleWithinSortGroups_NilLastUsedAt_SameGroup(t *testing.T) {
	accounts := []AccountWithLoad{
		{account: &domain.Account{ID: 1, Priority: 1, LastUsedAt: nil}, loadInfo: &domain.AccountLoadInfo{LoadRate: 0}},
		{account: &domain.Account{ID: 2, Priority: 1, LastUsedAt: nil}, loadInfo: &domain.AccountLoadInfo{LoadRate: 0}},
		{account: &domain.Account{ID: 3, Priority: 1, LastUsedAt: nil}, loadInfo: &domain.AccountLoadInfo{LoadRate: 0}},
	}

	seen := map[int64]bool{}
	for i := 0; i < 100; i++ {
		cpy := make([]AccountWithLoad, len(accounts))
		copy(cpy, accounts)
		ShuffleWithinSortGroups(cpy)
		seen[cpy[0].account.ID] = true
	}
	require.GreaterOrEqual(t, len(seen), 2, "nil LastUsedAt accounts should be shuffled")
}

func TestShuffleWithinSortGroups_MixedGroups(t *testing.T) {
	now := time.Now()
	earlier := now.Add(-1 * time.Hour)
	sameAsNow := time.Unix(now.Unix(), 0)

	// 组1: Priority=1, LoadRate=10, LastUsedAt=earlier (ID 1)  — 单元素组
	// 组2: Priority=1, LoadRate=20, LastUsedAt=now (ID 2, 3)   — 双元素组
	// 组3: Priority=2, LoadRate=10, LastUsedAt=earlier (ID 4)  — 单元素组
	accounts := []AccountWithLoad{
		{account: &domain.Account{ID: 1, Priority: 1, LastUsedAt: &earlier}, loadInfo: &domain.AccountLoadInfo{LoadRate: 10}},
		{account: &domain.Account{ID: 2, Priority: 1, LastUsedAt: &now}, loadInfo: &domain.AccountLoadInfo{LoadRate: 20}},
		{account: &domain.Account{ID: 3, Priority: 1, LastUsedAt: &sameAsNow}, loadInfo: &domain.AccountLoadInfo{LoadRate: 20}},
		{account: &domain.Account{ID: 4, Priority: 2, LastUsedAt: &earlier}, loadInfo: &domain.AccountLoadInfo{LoadRate: 10}},
	}

	for i := 0; i < 20; i++ {
		cpy := make([]AccountWithLoad, len(accounts))
		copy(cpy, accounts)
		ShuffleWithinSortGroups(cpy)

		// 组间顺序不变
		require.Equal(t, int64(1), cpy[0].account.ID, "group 1 position fixed")
		require.Equal(t, int64(4), cpy[3].account.ID, "group 3 position fixed")

		// 组2 内部可以打乱，但仍在位置 1 和 2
		mid := map[int64]bool{cpy[1].account.ID: true, cpy[2].account.ID: true}
		require.True(t, mid[2] && mid[3], "group 2 elements should stay in positions 1-2")
	}
}

func TestSameAccountWithLoadGroup(t *testing.T) {
	now := time.Now()
	sameSecond := time.Unix(now.Unix(), 0)

	t.Run("same group", func(t *testing.T) {
		a := AccountWithLoad{account: &domain.Account{Priority: 1, LastUsedAt: &now}, loadInfo: &domain.AccountLoadInfo{LoadRate: 10}}
		b := AccountWithLoad{account: &domain.Account{Priority: 1, LastUsedAt: &sameSecond}, loadInfo: &domain.AccountLoadInfo{LoadRate: 10}}
		require.True(t, sameAccountWithLoadGroup(a, b))
	})

	t.Run("different priority", func(t *testing.T) {
		a := AccountWithLoad{account: &domain.Account{Priority: 1, LastUsedAt: &now}, loadInfo: &domain.AccountLoadInfo{LoadRate: 10}}
		b := AccountWithLoad{account: &domain.Account{Priority: 2, LastUsedAt: &now}, loadInfo: &domain.AccountLoadInfo{LoadRate: 10}}
		require.False(t, sameAccountWithLoadGroup(a, b))
	})

	t.Run("different load rate", func(t *testing.T) {
		a := AccountWithLoad{account: &domain.Account{Priority: 1, LastUsedAt: &now}, loadInfo: &domain.AccountLoadInfo{LoadRate: 10}}
		b := AccountWithLoad{account: &domain.Account{Priority: 1, LastUsedAt: &now}, loadInfo: &domain.AccountLoadInfo{LoadRate: 20}}
		require.False(t, sameAccountWithLoadGroup(a, b))
	})

	t.Run("different last used at", func(t *testing.T) {
		later := now.Add(1 * time.Second)
		a := AccountWithLoad{account: &domain.Account{Priority: 1, LastUsedAt: &now}, loadInfo: &domain.AccountLoadInfo{LoadRate: 10}}
		b := AccountWithLoad{account: &domain.Account{Priority: 1, LastUsedAt: &later}, loadInfo: &domain.AccountLoadInfo{LoadRate: 10}}
		require.False(t, sameAccountWithLoadGroup(a, b))
	})

	t.Run("both nil LastUsedAt", func(t *testing.T) {
		a := AccountWithLoad{account: &domain.Account{Priority: 1, LastUsedAt: nil}, loadInfo: &domain.AccountLoadInfo{LoadRate: 0}}
		b := AccountWithLoad{account: &domain.Account{Priority: 1, LastUsedAt: nil}, loadInfo: &domain.AccountLoadInfo{LoadRate: 0}}
		require.True(t, sameAccountWithLoadGroup(a, b))
	})
}
