package gateway

import (
	"cmp"
	"iter"
	mathrand "math/rand"
	"slices"
	"sort"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// Move matches to the front of the request-owned slice. The tail must
// retain every other candidate for subsequent slot attempts.
func partitionLoadGroup(accounts []AccountWithLoad, match func(AccountWithLoad) bool) []AccountWithLoad {
	n := 0
	for i, item := range accounts {
		if match(item) {
			if n != i {
				accounts[n], accounts[i] = item, accounts[n]
			}
			n++
		}
	}
	return accounts[:n]
}

// filterByMinPriority 过滤出优先级最小的账号集合
func filterByMinPriority(accounts []AccountWithLoad) []AccountWithLoad {
	if len(accounts) == 0 {
		return accounts
	}
	minPriority := accounts[0].account.Priority
	for _, acc := range accounts[1:] {
		if acc.account.Priority < minPriority {
			minPriority = acc.account.Priority
		}
	}
	return partitionLoadGroup(accounts, func(acc AccountWithLoad) bool {
		return acc.account.Priority == minPriority
	})
}

// filterByMinLoadRate 过滤出负载率最低的账号集合
func filterByMinLoadRate(accounts []AccountWithLoad) []AccountWithLoad {
	if len(accounts) == 0 {
		return accounts
	}
	minLoadRate := accounts[0].loadInfo.LoadRate
	for _, acc := range accounts[1:] {
		if acc.loadInfo.LoadRate < minLoadRate {
			minLoadRate = acc.loadInfo.LoadRate
		}
	}
	return partitionLoadGroup(accounts, func(acc AccountWithLoad) bool {
		return acc.loadInfo.LoadRate == minLoadRate
	})
}

// filterBySoonestReset 过滤出「会话窗口最早重置」的账号集合（use-it-or-lose-it）。
// 仅保留拥有未来重置时间（SessionWindowEnd 在当前时间之后）且最早的账号；
// 窗口为空或已过期的账号视为无活跃窗口、优先级最低。
// 当所有账号都没有活跃窗口时，返回原集合（不改变后续 LRU 选择）。
func filterBySoonestReset(accounts []AccountWithLoad) []AccountWithLoad {
	if len(accounts) <= 1 {
		return accounts
	}
	now := time.Now()
	var minEnd *time.Time
	for _, acc := range accounts {
		end := acc.account.SessionWindowEnd
		if end == nil || !now.Before(*end) {
			continue
		}
		if minEnd == nil || end.Before(*minEnd) {
			minEnd = end
		}
	}
	if minEnd == nil {
		// 没有任何账号拥有活跃窗口，保持原集合
		return accounts
	}
	return partitionLoadGroup(accounts, func(acc AccountWithLoad) bool {
		end := acc.account.SessionWindowEnd
		return end != nil && now.Before(*end) && end.Equal(*minEnd)
	})
}

// A never-used account wins. OAuth breaks only exact time ties, including
// two nil timestamps. The fallback queue has a separate, second-level policy.
func compareLoadLRU(a, b *domain.Account, preferOAuth bool) int {
	switch {
	case a.LastUsedAt == nil && b.LastUsedAt != nil:
		return -1
	case a.LastUsedAt != nil && b.LastUsedAt == nil:
		return 1
	case a.LastUsedAt != nil:
		if order := a.LastUsedAt.Compare(*b.LastUsedAt); order != 0 {
			return order
		}
	}
	if preferOAuth && a.Type != b.Type {
		if a.Type == domain.AccountTypeOAuth {
			return -1
		}
		if b.Type == domain.AccountTypeOAuth {
			return 1
		}
	}
	return 0
}

// Count ties first, then draw once. No list of tied indices is needed.
func selectByLRU(accounts []AccountWithLoad, preferOAuth bool) *AccountWithLoad {
	if len(accounts) == 0 {
		return nil
	}
	best, count := 0, 1
	for i := 1; i < len(accounts); i++ {
		switch compareLoadLRU(accounts[i].account, accounts[best].account, preferOAuth) {
		case -1:
			best, count = i, 1
		case 0:
			count++
		}
	}
	if count == 1 {
		return &accounts[best]
	}
	pick := mathrand.Intn(count)
	for i := best; i < len(accounts); i++ {
		if compareLoadLRU(accounts[i].account, accounts[best].account, preferOAuth) == 0 {
			if pick == 0 {
				return &accounts[i]
			}
			pick--
		}
	}
	return &accounts[best]
}

// loadAttempts owns only the available slice. Keep the complete candidates
// intact for fallback, including accounts reported at or above 100% load.
func loadAttempts(available []AccountWithLoad, preferOAuth, preferSoonestReset bool) iter.Seq[*domain.Account] {
	return func(yield func(*domain.Account) bool) {
		for attempt := 0; len(available) > 0; attempt++ {
			// Keep the first two attempts linear. After repeated contention,
			// rank the remaining snapshot just once.
			// A live reset window can expire between acquisitions, so always
			// re-evaluate that policy after a failed attempt.
			if attempt == 2 && !preferSoonestReset && distinctLoadAccounts(available) {
				yieldLoadRetries(available, preferOAuth, yield)
				return
			}
			pool := filterByMinPriority(available)
			if preferSoonestReset {
				pool = filterBySoonestReset(pool)
			}
			selected := selectByLRU(filterByMinLoadRate(pool), preferOAuth).account
			if !yield(selected) {
				return
			}
			available = slices.DeleteFunc(available, func(item AccountWithLoad) bool {
				return item.account.ID == selected.ID
			})
		}
	}
}

// Reuse the request-owned slice to check uniqueness without a second ID
// index. Duplicate snapshots keep the layered path, which removes all copies
// of the selected ID together and preserves their original tie probabilities.
func distinctLoadAccounts(available []AccountWithLoad) bool {
	slices.SortFunc(available, func(a, b AccountWithLoad) int {
		return cmp.Compare(a.account.ID, b.account.ID)
	})
	for i := 1; i < len(available); i++ {
		if available[i-1].account.ID == available[i].account.ID {
			return false
		}
	}
	return true
}

func yieldLoadRetries(available []AccountWithLoad, preferOAuth bool, yield func(*domain.Account) bool) {
	compare := func(a, b AccountWithLoad) int {
		if order := cmp.Compare(a.account.Priority, b.account.Priority); order != 0 {
			return order
		}
		if order := cmp.Compare(a.loadInfo.LoadRate, b.loadInfo.LoadRate); order != 0 {
			return order
		}
		return compareLoadLRU(a.account, b.account, preferOAuth)
	}
	slices.SortFunc(available, compare)
	// Randomize exact ties independently of the wait queue's coarser shuffle.
	for len(available) > 0 {
		end := 1
		for end < len(available) && compare(available[0], available[end]) == 0 {
			end++
		}
		group := available[:end]
		mathrand.Shuffle(len(group), func(i, j int) { group[i], group[j] = group[j], group[i] })
		for _, item := range group {
			if !yield(item.account) {
				return
			}
		}
		available = available[end:]
	}
}

func SortAccountsByPriorityAndLastUsed(accounts []*domain.Account, preferOAuth bool) {
	sort.SliceStable(accounts, func(i, j int) bool {
		a, b := accounts[i], accounts[j]
		if a.Priority != b.Priority {
			return a.Priority < b.Priority
		}
		switch {
		case a.LastUsedAt == nil && b.LastUsedAt != nil:
			return true
		case a.LastUsedAt != nil && b.LastUsedAt == nil:
			return false
		case a.LastUsedAt == nil && b.LastUsedAt == nil:
			if preferOAuth && a.Type != b.Type {
				return a.Type == domain.AccountTypeOAuth
			}
			return false
		default:
			return a.LastUsedAt.Before(*b.LastUsedAt)
		}
	})
	ShuffleWithinPriorityAndLastUsed(accounts, preferOAuth)
}

// shuffleWithinSortGroups 对排序后的 accountWithLoad 切片，按 (Priority, LoadRate, LastUsedAt) 分组后组内随机打乱。
// 防止并发请求读取同一快照时，确定性排序导致所有请求命中相同账号。
func ShuffleWithinSortGroups(accounts []AccountWithLoad) {
	if len(accounts) <= 1 {
		return
	}
	i := 0
	for i < len(accounts) {
		j := i + 1
		for j < len(accounts) && sameAccountWithLoadGroup(accounts[i], accounts[j]) {
			j++
		}
		if j-i > 1 {
			mathrand.Shuffle(j-i, func(a, b int) {
				accounts[i+a], accounts[i+b] = accounts[i+b], accounts[i+a]
			})
		}
		i = j
	}
}

// sameAccountWithLoadGroup 判断两个 accountWithLoad 是否属于同一排序组
func sameAccountWithLoadGroup(a, b AccountWithLoad) bool {
	if a.account.Priority != b.account.Priority {
		return false
	}
	if a.loadInfo.LoadRate != b.loadInfo.LoadRate {
		return false
	}
	return SameLastUsedAt(a.account.LastUsedAt, b.account.LastUsedAt)
}

// shuffleWithinPriorityAndLastUsed 对排序后的 []*Account 切片，按 (Priority, LastUsedAt) 分组后组内随机打乱。
//
// 注意：当 preferOAuth=true 时，需要保证 OAuth 账号在同组内仍然优先，否则会把排序时的偏好打散掉。
// 因此这里采用"组内分区 + 分区内 shuffle"的方式：
// - 先把同组账号按 (OAuth / 非 OAuth) 拆成两段，保持 OAuth 段在前；
// - 再分别在各段内随机打散，避免热点。
func ShuffleWithinPriorityAndLastUsed(accounts []*domain.Account, preferOAuth bool) {
	if len(accounts) <= 1 {
		return
	}
	i := 0
	for i < len(accounts) {
		j := i + 1
		for j < len(accounts) && SameAccountGroup(accounts[i], accounts[j]) {
			j++
		}
		if j-i > 1 {
			if preferOAuth {
				oauth := make([]*domain.Account, 0, j-i)
				others := make([]*domain.Account, 0, j-i)
				for _, acc := range accounts[i:j] {
					if acc.Type == domain.AccountTypeOAuth {
						oauth = append(oauth, acc)
					} else {
						others = append(others, acc)
					}
				}
				if len(oauth) > 1 {
					mathrand.Shuffle(len(oauth), func(a, b int) { oauth[a], oauth[b] = oauth[b], oauth[a] })
				}
				if len(others) > 1 {
					mathrand.Shuffle(len(others), func(a, b int) { others[a], others[b] = others[b], others[a] })
				}
				copy(accounts[i:], oauth)
				copy(accounts[i+len(oauth):], others)
			} else {
				mathrand.Shuffle(j-i, func(a, b int) {
					accounts[i+a], accounts[i+b] = accounts[i+b], accounts[i+a]
				})
			}
		}
		i = j
	}
}

// sameAccountGroup 判断两个 Account 是否属于同一排序组（Priority + LastUsedAt）
func SameAccountGroup(a, b *domain.Account) bool {
	if a.Priority != b.Priority {
		return false
	}
	return SameLastUsedAt(a.LastUsedAt, b.LastUsedAt)
}

// sameLastUsedAt 判断两个 LastUsedAt 是否相同（精度到秒）
func SameLastUsedAt(a, b *time.Time) bool {
	switch {
	case a == nil && b == nil:
		return true
	case a == nil || b == nil:
		return false
	default:
		return a.Unix() == b.Unix()
	}
}

// sortCandidatesForFallback 根据配置选择排序策略
// mode: "last_used"(按最后使用时间) 或 "random"(随机)
func (s *GatewayService) sortCandidatesForFallback(accounts []*domain.Account, preferOAuth bool, mode string) {
	if mode == "random" {
		// 先按优先级排序，然后在同优先级内随机打乱
		sortAccountsByPriorityOnly(accounts, preferOAuth)
		shuffleWithinPriority(accounts)
	} else {
		// 默认按最后使用时间排序
		SortAccountsByPriorityAndLastUsed(accounts, preferOAuth)
	}
}

// sortAccountsByPriorityOnly 仅按优先级排序
func sortAccountsByPriorityOnly(accounts []*domain.Account, preferOAuth bool) {
	sort.SliceStable(accounts, func(i, j int) bool {
		a, b := accounts[i], accounts[j]
		if a.Priority != b.Priority {
			return a.Priority < b.Priority
		}
		if preferOAuth && a.Type != b.Type {
			return a.Type == domain.AccountTypeOAuth
		}
		return false
	})
}

// shuffleWithinPriority 在同优先级内随机打乱顺序
func shuffleWithinPriority(accounts []*domain.Account) {
	if len(accounts) <= 1 {
		return
	}
	r := mathrand.New(mathrand.NewSource(time.Now().UnixNano()))
	start := 0
	for start < len(accounts) {
		priority := accounts[start].Priority
		end := start + 1
		for end < len(accounts) && accounts[end].Priority == priority {
			end++
		}
		// 对 [start, end) 范围内的账户随机打乱
		if end-start > 1 {
			r.Shuffle(end-start, func(i, j int) {
				accounts[start+i], accounts[start+j] = accounts[start+j], accounts[start+i]
			})
		}
		start = end
	}
}
