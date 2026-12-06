package gateway

import (
	mathrand "math/rand"
	"sort"

	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

type openAIAccountLoadChannelGroup struct {
	key      string
	accounts []AccountWithLoad
}

func sameOpenAIAccountLoadRank(left, right AccountWithLoad) bool {
	if left.account == nil || right.account == nil || left.loadInfo == nil || right.loadInfo == nil {
		return false
	}
	if left.account.Priority != right.account.Priority || left.loadInfo.LoadRate != right.loadInfo.LoadRate {
		return false
	}
	switch {
	case left.account.LastUsedAt == nil && right.account.LastUsedAt == nil:
		return true
	case left.account.LastUsedAt == nil || right.account.LastUsedAt == nil:
		return false
	default:
		return left.account.LastUsedAt.Equal(*right.account.LastUsedAt)
	}
}

func betterOpenAIAccountLoadRank(left, right AccountWithLoad) bool {
	if left.account.Priority != right.account.Priority {
		return left.account.Priority < right.account.Priority
	}
	if left.loadInfo.LoadRate != right.loadInfo.LoadRate {
		return left.loadInfo.LoadRate < right.loadInfo.LoadRate
	}
	switch {
	case left.account.LastUsedAt == nil && right.account.LastUsedAt != nil:
		return true
	case left.account.LastUsedAt != nil && right.account.LastUsedAt == nil:
		return false
	case left.account.LastUsedAt == nil && right.account.LastUsedAt == nil:
		return false
	default:
		return left.account.LastUsedAt.Before(*right.account.LastUsedAt)
	}
}

func interleaveOpenAIAPIKeyChannelsByLoad(accounts []AccountWithLoad) []AccountWithLoad {
	if len(accounts) <= 1 {
		return accounts
	}
	result := make([]AccountWithLoad, 0, len(accounts))
	for start := 0; start < len(accounts); {
		end := start + 1
		for end < len(accounts) &&
			accounts[start].account.Priority == accounts[end].account.Priority &&
			accounts[start].loadInfo.LoadRate == accounts[end].loadInfo.LoadRate {
			end++
		}
		result = append(result, interleaveOpenAIAPIKeyChannelLoadBucket(accounts[start:end])...)
		start = end
	}
	return result
}

func interleaveOpenAIAPIKeyChannelLoadBucket(accounts []AccountWithLoad) []AccountWithLoad {
	groups := make([]openAIAccountLoadChannelGroup, 0, len(accounts))
	indexes := make(map[string]int, len(accounts))
	apiKeyChannels := make(map[string]struct{})
	for _, item := range accounts {
		key := appscheduler.OpenAIUpstreamChannelKey(item.account)
		if item.account != nil && item.account.Type == domain.AccountTypeAPIKey {
			apiKeyChannels[key] = struct{}{}
		}
		idx, ok := indexes[key]
		if !ok {
			idx = len(groups)
			indexes[key] = idx
			groups = append(groups, openAIAccountLoadChannelGroup{key: key})
		}
		groups[idx].accounts = append(groups[idx].accounts, item)
	}
	if len(apiKeyChannels) <= 1 {
		return accounts
	}

	sort.SliceStable(groups, func(i, j int) bool {
		return betterOpenAIAccountLoadRank(groups[i].accounts[0], groups[j].accounts[0])
	})
	for start := 0; start < len(groups); {
		end := start + 1
		for end < len(groups) && sameOpenAIAccountLoadRank(groups[start].accounts[0], groups[end].accounts[0]) {
			end++
		}
		if end-start > 1 {
			mathrand.Shuffle(end-start, func(i, j int) {
				groups[start+i], groups[start+j] = groups[start+j], groups[start+i]
			})
		}
		start = end
	}

	result := make([]AccountWithLoad, 0, len(accounts))
	for round := 0; len(result) < len(accounts); round++ {
		for _, group := range groups {
			if round < len(group.accounts) {
				result = append(result, group.accounts[round])
			}
		}
	}
	return result
}

type openAIAccountChannelGroup struct {
	key      string
	accounts []*domain.Account
}

func sameOpenAIAccountRank(left, right *domain.Account) bool {
	if left == nil || right == nil || left.Priority != right.Priority {
		return false
	}
	switch {
	case left.LastUsedAt == nil && right.LastUsedAt == nil:
		return true
	case left.LastUsedAt == nil || right.LastUsedAt == nil:
		return false
	default:
		return left.LastUsedAt.Equal(*right.LastUsedAt)
	}
}

func betterOpenAIAccountRank(left, right *domain.Account) bool {
	if left == nil {
		return false
	}
	if right == nil {
		return true
	}
	if left.Priority != right.Priority {
		return left.Priority < right.Priority
	}
	switch {
	case left.LastUsedAt == nil && right.LastUsedAt != nil:
		return true
	case left.LastUsedAt != nil && right.LastUsedAt == nil:
		return false
	case left.LastUsedAt == nil && right.LastUsedAt == nil:
		return false
	default:
		return left.LastUsedAt.Before(*right.LastUsedAt)
	}
}

func interleaveOpenAIAPIKeyChannels(accounts []*domain.Account) []*domain.Account {
	if len(accounts) <= 1 {
		return accounts
	}
	result := make([]*domain.Account, 0, len(accounts))
	for start := 0; start < len(accounts); {
		end := start + 1
		for end < len(accounts) && accounts[start].Priority == accounts[end].Priority {
			end++
		}
		result = append(result, interleaveOpenAIAPIKeyChannelPriorityBucket(accounts[start:end])...)
		start = end
	}
	return result
}

func interleaveOpenAIAPIKeyChannelPriorityBucket(accounts []*domain.Account) []*domain.Account {
	groups := make([]openAIAccountChannelGroup, 0, len(accounts))
	indexes := make(map[string]int, len(accounts))
	apiKeyChannels := make(map[string]struct{})
	for _, account := range accounts {
		key := appscheduler.OpenAIUpstreamChannelKey(account)
		if account != nil && account.Type == domain.AccountTypeAPIKey {
			apiKeyChannels[key] = struct{}{}
		}
		idx, ok := indexes[key]
		if !ok {
			idx = len(groups)
			indexes[key] = idx
			groups = append(groups, openAIAccountChannelGroup{key: key})
		}
		groups[idx].accounts = append(groups[idx].accounts, account)
	}
	if len(apiKeyChannels) <= 1 {
		return accounts
	}
	sort.SliceStable(groups, func(i, j int) bool {
		return betterOpenAIAccountRank(groups[i].accounts[0], groups[j].accounts[0])
	})
	for start := 0; start < len(groups); {
		end := start + 1
		for end < len(groups) && sameOpenAIAccountRank(groups[start].accounts[0], groups[end].accounts[0]) {
			end++
		}
		if end-start > 1 {
			mathrand.Shuffle(end-start, func(i, j int) {
				groups[start+i], groups[start+j] = groups[start+j], groups[start+i]
			})
		}
		start = end
	}

	result := make([]*domain.Account, 0, len(accounts))
	for round := 0; len(result) < len(accounts); round++ {
		for _, group := range groups {
			if round < len(group.accounts) {
				result = append(result, group.accounts[round])
			}
		}
	}
	return result
}

func selectOpenAIAccountByChannelLRU(accounts []*domain.Account) *domain.Account {
	if len(accounts) == 0 {
		return nil
	}
	if len(accounts) == 1 {
		return accounts[0]
	}

	groups := make([]openAIAccountChannelGroup, 0, len(accounts))
	indexes := make(map[string]int, len(accounts))
	apiKeyChannels := make(map[string]struct{})
	for _, account := range accounts {
		key := appscheduler.OpenAIUpstreamChannelKey(account)
		if account != nil && account.Type == domain.AccountTypeAPIKey {
			apiKeyChannels[key] = struct{}{}
		}
		idx, ok := indexes[key]
		if !ok {
			idx = len(groups)
			indexes[key] = idx
			groups = append(groups, openAIAccountChannelGroup{key: key})
		}
		groups[idx].accounts = append(groups[idx].accounts, account)
	}
	if len(apiKeyChannels) <= 1 {
		selected := accounts[0]
		for _, account := range accounts[1:] {
			if betterOpenAIAccountRank(account, selected) {
				selected = account
			}
		}
		return selected
	}

	channelLastUsed := func(group openAIAccountChannelGroup) *domain.Account {
		var newest *domain.Account
		for _, account := range group.accounts {
			if account == nil || account.LastUsedAt == nil {
				continue
			}
			if newest == nil || newest.LastUsedAt.Before(*account.LastUsedAt) {
				newest = account
			}
		}
		return newest
	}
	bestGroups := make([]int, 0, len(groups))
	var oldestChannelUse *domain.Account
	for i, group := range groups {
		lastUsed := channelLastUsed(group)
		switch {
		case len(bestGroups) == 0:
			bestGroups = append(bestGroups, i)
			oldestChannelUse = lastUsed
		case lastUsed == nil && oldestChannelUse != nil:
			bestGroups = []int{i}
			oldestChannelUse = nil
		case lastUsed != nil && oldestChannelUse == nil:
			continue
		case lastUsed == nil && oldestChannelUse == nil:
			bestGroups = append(bestGroups, i)
		case lastUsed.LastUsedAt.Before(*oldestChannelUse.LastUsedAt):
			bestGroups = []int{i}
			oldestChannelUse = lastUsed
		case lastUsed.LastUsedAt.Equal(*oldestChannelUse.LastUsedAt):
			bestGroups = append(bestGroups, i)
		}
	}
	selectedGroup := groups[bestGroups[mathrand.Intn(len(bestGroups))]]
	bestAccounts := make([]*domain.Account, 0, len(selectedGroup.accounts))
	var oldestAccount *domain.Account
	for _, account := range selectedGroup.accounts {
		switch {
		case len(bestAccounts) == 0:
			bestAccounts = append(bestAccounts, account)
			oldestAccount = account
		case account.LastUsedAt == nil && oldestAccount.LastUsedAt != nil:
			bestAccounts = []*domain.Account{account}
			oldestAccount = account
		case account.LastUsedAt != nil && oldestAccount.LastUsedAt == nil:
			continue
		case account.LastUsedAt == nil && oldestAccount.LastUsedAt == nil:
			bestAccounts = append(bestAccounts, account)
		case account.LastUsedAt.Before(*oldestAccount.LastUsedAt):
			bestAccounts = []*domain.Account{account}
			oldestAccount = account
		case account.LastUsedAt.Equal(*oldestAccount.LastUsedAt):
			bestAccounts = append(bestAccounts, account)
		}
	}
	return bestAccounts[mathrand.Intn(len(bestAccounts))]
}
