package scheduler

import (
	"context"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

func WithSchedulerCandidateExclusions(ctx context.Context, excludedIDs map[int64]struct{}) context.Context {
	if ctx == nil || len(excludedIDs) == 0 {
		return ctx
	}
	copyIDs := make(map[int64]struct{}, len(excludedIDs))
	for id := range excludedIDs {
		if id > 0 {
			copyIDs[id] = struct{}{}
		}
	}
	if len(copyIDs) == 0 {
		return ctx
	}
	return context.WithValue(ctx, gatewayprotocol.SchedulerCandidateExclusionsKey{}, copyIDs)
}

func WithSchedulerCandidatePredicate(ctx context.Context, predicate func(*domain.Account) bool) context.Context {
	if ctx == nil || predicate == nil {
		return ctx
	}
	if previous, ok := ctx.Value(gatewayprotocol.SchedulerCandidatePredicateKey{}).(func(*domain.Account) bool); ok && previous != nil {
		current := predicate
		predicate = func(account *domain.Account) bool {
			return previous(account) && current(account)
		}
	}
	return context.WithValue(ctx, gatewayprotocol.SchedulerCandidatePredicateKey{}, predicate)
}

type schedulerCandidateBatchPredicateKey struct{}

type schedulerCandidatePriorityIDsKey struct{}

func schedulerCandidateExcluded(ctx context.Context, accountID int64) bool {
	if ctx == nil || accountID <= 0 {
		return false
	}
	excluded, ok := ctx.Value(gatewayprotocol.SchedulerCandidateExclusionsKey{}).(map[int64]struct{})
	if !ok {
		return false
	}
	_, exists := excluded[accountID]
	return exists
}

func schedulerCandidateMatchesRequest(ctx context.Context, account *domain.Account) bool {
	if ctx == nil || account == nil {
		return account != nil
	}
	predicate, ok := ctx.Value(gatewayprotocol.SchedulerCandidatePredicateKey{}).(func(*domain.Account) bool)
	return !ok || predicate == nil || predicate(account)
}

type schedulerCandidateBatchPredicate func([]*domain.Account) []bool

func WithSchedulerCandidateBatchPredicate(ctx context.Context, predicate schedulerCandidateBatchPredicate) context.Context {
	if ctx == nil || predicate == nil {
		return ctx
	}
	if previous, ok := ctx.Value(schedulerCandidateBatchPredicateKey{}).(schedulerCandidateBatchPredicate); ok && previous != nil {
		current := predicate
		predicate = func(accounts []*domain.Account) []bool {
			left := previous(accounts)
			right := current(accounts)
			result := make([]bool, len(accounts))
			if len(left) != len(accounts) || len(right) != len(accounts) {
				return result
			}
			for i := range accounts {
				result[i] = left[i] && right[i]
			}
			return result
		}
	}
	return context.WithValue(ctx, schedulerCandidateBatchPredicateKey{}, predicate)
}

func schedulerCandidateBatchMatches(ctx context.Context, accounts []*domain.Account) []bool {
	result := make([]bool, len(accounts))
	if ctx == nil {
		for i := range result {
			result[i] = true
		}
		return result
	}
	predicate, ok := ctx.Value(schedulerCandidateBatchPredicateKey{}).(schedulerCandidateBatchPredicate)
	if !ok || predicate == nil {
		for i := range result {
			result[i] = true
		}
		return result
	}
	matches := predicate(accounts)
	if len(matches) != len(accounts) {
		return result
	}
	return matches
}

func WithSchedulerCandidatePriorityIDs(ctx context.Context, ids []int64) context.Context {
	if ctx == nil || len(ids) == 0 {
		return ctx
	}
	unique := make([]int64, 0, len(ids))
	seen := make(map[int64]struct{}, len(ids))
	for _, id := range ids {
		if id <= 0 {
			continue
		}
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		unique = append(unique, id)
	}
	if len(unique) == 0 {
		return ctx
	}
	return context.WithValue(ctx, schedulerCandidatePriorityIDsKey{}, unique)
}

func SchedulerCandidatePriorityIDs(ctx context.Context) []int64 {
	if ctx == nil {
		return nil
	}
	ids, _ := ctx.Value(schedulerCandidatePriorityIDsKey{}).([]int64)
	return ids
}
