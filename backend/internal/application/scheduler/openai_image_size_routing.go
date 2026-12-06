package scheduler

import (
	"context"
	"errors"
	"slices"
	"sync/atomic"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

const openAIImageSizeTierUnsupportedReason = "image_size_tier_unsupported"

type OpenAIImageSizeRoutingCtxKey struct{}

type openAIImageSizePassCtxKey struct{}

func OpenAIImageSizeRoutingFromContext(ctx context.Context) (string, bool) {
	if ctx == nil {
		return "", false
	}
	size, ok := ctx.Value(OpenAIImageSizeRoutingCtxKey{}).(string)
	return size, ok
}

type openAIImageSizeStickyAccountsCtxKey struct{}

// withOpenAIImageSizeStickyAccount 在未指定尺寸的选号轮次中标记请求已粘在 accountID 上
// （会话粘性、previous_response_id），档位偏好不约束这些账号；其他请求原样返回 ctx。
func WithOpenAIImageSizeStickyAccount(ctx context.Context, accountID int64) context.Context {
	if ctx == nil || accountID <= 0 {
		return ctx
	}
	if pass, _ := ctx.Value(openAIImageSizePassCtxKey{}).(*openAIImageSizePass); pass == nil || pass.tier != "" {
		return ctx
	}
	prev, _ := ctx.Value(openAIImageSizeStickyAccountsCtxKey{}).([]int64)
	if slices.Contains(prev, accountID) {
		return ctx
	}
	ids := make([]int64, len(prev), len(prev)+1)
	copy(ids, prev)
	return context.WithValue(ctx, openAIImageSizeStickyAccountsCtxKey{}, append(ids, accountID))
}

func isOpenAIImageSizeStickyAccount(ctx context.Context, account *domain.Account) bool {
	if ctx == nil || account == nil {
		return false
	}
	ids, _ := ctx.Value(openAIImageSizeStickyAccountsCtxKey{}).([]int64)
	return slices.Contains(ids, account.ID)
}

// openAIImageSizePass 是一轮选号的尺寸档位约束。
type openAIImageSizePass struct {
	// tier 非空时只放行允许该档位的账号（请求尺寸可识别）。
	tier string
	// rank 在 tier 为空时生效：只放行档位偏好层级等于 rank 的账号，
	// 请求已粘在其上的账号（会话粘性、previous_response_id）不受约束。
	rank int
	// queuedIDs 是较早轮次只能排队的账号，本轮不再选它们。
	queuedIDs map[int64]struct{}
	// nextRank 是本轮排除过的后续层级中最小的一级；为 openAIImageSizePreferenceRanks 时后续各轮没有候选。
	nextRank atomic.Int32
}

func (p *openAIImageSizePass) noteLaterRank(rank int) {
	for {
		current := p.nextRank.Load()
		if int32(rank) >= current || p.nextRank.CompareAndSwap(current, int32(rank)) {
			return
		}
	}
}

// openAIImageSizePreferenceRanks 是未指定尺寸请求的不限、4K、2K、1K 四级偏好。
const openAIImageSizePreferenceRanks = 4

// openAIImageSizeVetoReason 判定账号是否被当前选号轮次的尺寸档位约束排除。
func OpenAIImageSizeVetoReason(ctx context.Context, account *domain.Account) (bool, string) {
	if ctx == nil || account == nil {
		return false, ""
	}
	pass, _ := ctx.Value(openAIImageSizePassCtxKey{}).(*openAIImageSizePass)
	if pass == nil {
		return false, ""
	}
	mask := account.OpenAIImageSizeMask()
	if pass.tier != "" {
		if domain.OpenAIImageSizeMaskSupports(mask, pass.tier) {
			return false, ""
		}
		return true, openAIImageSizeTierUnsupportedReason
	}
	if _, queued := pass.queuedIDs[account.ID]; queued {
		return true, openAIImageSizeTierUnsupportedReason
	}
	if isOpenAIImageSizeStickyAccount(ctx, account) {
		return false, ""
	}
	rank := 3
	switch {
	case mask == 0 || mask == 7:
		rank = 0
	case mask&4 != 0:
		rank = 1
	case mask&2 != 0:
		rank = 2
	}
	if rank == pass.rank {
		return false, ""
	}
	if rank > pass.rank {
		pass.noteLaterRank(rank)
	}
	return true, openAIImageSizeTierUnsupportedReason
}

// openAIImageSizeSpilloverPass 报告本轮是否在较早轮次只拿到排队结果之后进行。这些轮次选号时不写会话粘性绑定，
// 抢到槽位后由 bindOpenAIImageSizeSpilloverAccount 处理绑定。
func OpenAIImageSizeSpilloverPass(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	pass, _ := ctx.Value(openAIImageSizePassCtxKey{}).(*openAIImageSizePass)
	return pass != nil && len(pass.queuedIDs) > 0
}

type openAIAccountSelectFunc func(ctx context.Context) (*AccountSelectionResult, domain.OpenAIAccountScheduleDecision, error)

// selectOpenAIAccountByImageSizePasses 按尺寸档位约束选号，ctx 未记录生图尺寸时直接选号。
// 可识别档位的请求只选一轮，只放行允许该档位的账号。未传、auto 或无法识别的尺寸按偏好层级逐层选号：
// 先选不限档位的账号，再依次降级到允许 4K、2K、1K 的账号，跳过本轮未见到账号的层级。
// 较早轮次抢到槽位的结果优先；某轮只能排队时把该账号留作后备并继续尝试后续层级，
// 都抢不到槽位时返回最早的排队结果。返回的 LatencyMs 是各轮合计耗时。
func SelectOpenAIAccountByImageSizePasses(ctx context.Context, selectFn openAIAccountSelectFunc) (*AccountSelectionResult, domain.OpenAIAccountScheduleDecision, error) {
	size, ok := OpenAIImageSizeRoutingFromContext(ctx)
	if !ok {
		return selectFn(ctx)
	}
	if tier, explicit := domain.ClassifyImageBillingTier(size); explicit {
		return selectFn(context.WithValue(ctx, openAIImageSizePassCtxKey{}, &openAIImageSizePass{tier: tier}))
	}
	start := time.Now()
	var (
		waiting         *AccountSelectionResult
		waitingDecision domain.OpenAIAccountScheduleDecision
		lastDecision    domain.OpenAIAccountScheduleDecision
		lastErr         error
	)
	queuedIDs := make(map[int64]struct{})
	finish := func(selection *AccountSelectionResult, decision domain.OpenAIAccountScheduleDecision, err error) (*AccountSelectionResult, domain.OpenAIAccountScheduleDecision, error) {
		decision.LatencyMs = time.Since(start).Milliseconds()
		return selection, decision, err
	}
	for rank := 0; rank < openAIImageSizePreferenceRanks; {
		pass := &openAIImageSizePass{rank: rank, queuedIDs: queuedIDs}
		pass.nextRank.Store(openAIImageSizePreferenceRanks)
		selection, decision, err := selectFn(context.WithValue(ctx, openAIImageSizePassCtxKey{}, pass))
		switch {
		case err == nil && selection != nil && selection.Account != nil:
			if selection.Acquired || selection.WaitPlan == nil {
				return finish(selection, decision, nil)
			}
			if waiting == nil {
				waiting, waitingDecision = selection, decision
			}
			queuedIDs[selection.Account.ID] = struct{}{}
		case err != nil && !errors.Is(err, domain.ErrNoAvailableAccounts) && !errors.Is(err, ErrNoAvailableCompactAccounts):
			if waiting != nil {
				return finish(waiting, waitingDecision, nil)
			}
			return finish(selection, decision, err)
		default:
			lastDecision, lastErr = decision, err
		}
		rank = int(pass.nextRank.Load())
	}
	if waiting != nil {
		return finish(waiting, waitingDecision, nil)
	}
	return finish(nil, lastDecision, lastErr)
}
