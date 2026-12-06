package ops

import (
	"context"
	"log"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/pagination"
	"golang.org/x/sync/errgroup"
)

const (
	opsAccountsPageSize          = 100
	opsConcurrencyBatchChunkSize = 200
)

type opsAccountStatsRepository interface {
	ListOpsAccountsForStats(ctx context.Context, platformFilter string, groupIDFilter *int64) ([]domain.Account, error)
}

type opsAccountsSnapshotContextKey struct{}

func (s *OpsService) listAllAccountsForOps(ctx context.Context, platformFilter string, groupIDFilter *int64) ([]domain.Account, error) {
	if accounts, ok := ctx.Value(opsAccountsSnapshotContextKey{}).([]domain.Account); ok {
		return accounts, nil
	}
	if s == nil || s.accountRepo == nil {
		return []domain.Account{}, nil
	}
	if repo, ok := s.accountRepo.(opsAccountStatsRepository); ok {
		return repo.ListOpsAccountsForStats(ctx, platformFilter, groupIDFilter)
	}

	out := make([]domain.Account, 0, 128)
	page := 1
	groupID := int64(0)
	if groupIDFilter != nil {
		groupID = *groupIDFilter
	}
	for {
		accounts, pageInfo, err := s.accountRepo.ListWithFilters(ctx, pagination.PaginationParams{
			Page:     page,
			PageSize: opsAccountsPageSize,
		}, platformFilter, "", "", "", groupID, "")
		if err != nil {
			return nil, err
		}
		if len(accounts) == 0 {
			break
		}

		out = append(out, accounts...)
		if pageInfo != nil && int64(len(out)) >= pageInfo.Total {
			break
		}
		if len(accounts) < opsAccountsPageSize {
			break
		}

		page++
		if page > 10_000 {
			log.Printf("[Ops] listAllAccountsForOps: aborting after too many pages (platform=%q)", platformFilter)
			break
		}
	}

	return out, nil
}

// GetConcurrencySnapshot reuses one account/relation load for both cards. The
// existing methods still own their aggregation semantics and Redis lookups.
func (s *OpsService) GetConcurrencySnapshot(
	ctx context.Context,
	platformFilter string,
	groupIDFilter *int64,
) (
	map[string]*PlatformConcurrencyInfo,
	map[int64]*GroupConcurrencyInfo,
	map[int64]*AccountConcurrencyInfo,
	map[string]*PlatformAvailability,
	map[int64]*GroupAvailability,
	map[int64]*AccountAvailability,
	SessionIDGrowthInfo,
	*time.Time,
	error,
) {
	if err := s.RequireMonitoringEnabled(ctx); err != nil {
		return nil, nil, nil, nil, nil, nil, SessionIDGrowthInfo{}, nil, err
	}
	accounts, err := s.listAllAccountsForOps(ctx, platformFilter, groupIDFilter)
	if err != nil {
		return nil, nil, nil, nil, nil, nil, SessionIDGrowthInfo{}, nil, err
	}
	sharedCtx := context.WithValue(ctx, opsAccountsSnapshotContextKey{}, accounts)
	var platformConcurrency map[string]*PlatformConcurrencyInfo
	var groupConcurrency map[int64]*GroupConcurrencyInfo
	var accountConcurrency map[int64]*AccountConcurrencyInfo
	var platformAvailability map[string]*PlatformAvailability
	var groupAvailability map[int64]*GroupAvailability
	var accountAvailability map[int64]*AccountAvailability
	var collectedAt, availabilityAt *time.Time

	g, gctx := errgroup.WithContext(sharedCtx)
	g.Go(func() error {
		var queryErr error
		platformConcurrency, groupConcurrency, accountConcurrency, collectedAt, queryErr =
			s.GetConcurrencyStats(gctx, platformFilter, groupIDFilter)
		return queryErr
	})
	g.Go(func() error {
		var queryErr error
		platformAvailability, groupAvailability, accountAvailability, availabilityAt, queryErr =
			s.GetAccountAvailabilityStats(gctx, platformFilter, groupIDFilter)
		return queryErr
	})
	if err := g.Wait(); err != nil {
		return nil, nil, nil, nil, nil, nil, SessionIDGrowthInfo{}, nil, err
	}
	if availabilityAt != nil && (collectedAt == nil || availabilityAt.After(*collectedAt)) {
		collectedAt = availabilityAt
	}
	return platformConcurrency, groupConcurrency, accountConcurrency,
		platformAvailability, groupAvailability, accountAvailability,
		buildSessionIDGrowthInfo(accountConcurrency), collectedAt, nil
}

func buildSessionIDGrowthInfo(accounts map[int64]*AccountConcurrencyInfo) SessionIDGrowthInfo {
	info := SessionIDGrowthInfo{}
	for accountID, account := range accounts {
		if account == nil {
			continue
		}
		info.TotalPerMinute += account.SessionIDGrowthPerMinute
		if account.SessionIDGrowthPerMinute > info.MaxPerMinute {
			info.MaxPerMinute = account.SessionIDGrowthPerMinute
			info.MaxAccountID = accountID
		}
	}
	return info
}

func SessionIDGrowthInfoFromAccounts(accounts map[int64]*AccountConcurrencyInfo) SessionIDGrowthInfo {
	return buildSessionIDGrowthInfo(accounts)
}

func (s *OpsService) getAccountsLoadMapBestEffort(ctx context.Context, accounts []domain.Account) map[int64]*domain.AccountLoadInfo {
	if s == nil || s.concurrencyService == nil {
		return map[int64]*domain.AccountLoadInfo{}
	}
	if len(accounts) == 0 {
		return map[int64]*domain.AccountLoadInfo{}
	}

	// De-duplicate IDs (and keep the max concurrency to avoid under-reporting).
	unique := make(map[int64]int, len(accounts))
	for _, acc := range accounts {
		if acc.ID <= 0 {
			continue
		}
		lf := acc.EffectiveLoadFactor()
		if prev, ok := unique[acc.ID]; !ok || lf > prev {
			unique[acc.ID] = lf
		}
	}

	batch := make([]domain.AccountWithConcurrency, 0, len(unique))
	for id, maxConc := range unique {
		batch = append(batch, domain.AccountWithConcurrency{
			ID:             id,
			MaxConcurrency: maxConc,
		})
	}

	out := make(map[int64]*domain.AccountLoadInfo, len(batch))
	for i := 0; i < len(batch); i += opsConcurrencyBatchChunkSize {
		end := i + opsConcurrencyBatchChunkSize
		if end > len(batch) {
			end = len(batch)
		}
		part, err := s.concurrencyService.GetAccountsLoadBatch(ctx, batch[i:end])
		if err != nil {
			// Best-effort: return zeros rather than failing the ops UI.
			log.Printf("[Ops] GetAccountsLoadBatch failed: %v", err)
			continue
		}
		for k, v := range part {
			out[k] = v
		}
	}

	return out
}

// GetConcurrencyStats returns real-time concurrency usage aggregated by platform/group/account.
//
// Optional filters:
// - platformFilter: only include accounts in that platform (best-effort reduces DB load)
// - groupIDFilter: only include accounts that belong to that group
func (s *OpsService) GetConcurrencyStats(
	ctx context.Context,
	platformFilter string,
	groupIDFilter *int64,
) (map[string]*PlatformConcurrencyInfo, map[int64]*GroupConcurrencyInfo, map[int64]*AccountConcurrencyInfo, *time.Time, error) {
	if err := s.RequireMonitoringEnabled(ctx); err != nil {
		return nil, nil, nil, nil, err
	}

	accounts, err := s.listAllAccountsForOps(ctx, platformFilter, groupIDFilter)
	if err != nil {
		return nil, nil, nil, nil, err
	}

	collectedAt := time.Now()
	loadMap := s.getAccountsLoadMapBestEffort(ctx, accounts)
	accountIDs := make([]int64, 0, len(accounts))
	for _, acc := range accounts {
		if acc.ID > 0 && acc.Platform == domain.PlatformOpenAI {
			accountIDs = append(accountIDs, acc.ID)
		}
	}
	metrics := s.sessionIDRateMetrics
	if metrics == nil {
		metrics = DefaultOpenAISessionIDRateMetrics()
	}
	sessionGrowth := metrics.Snapshot(accountIDs, collectedAt)

	platform := make(map[string]*PlatformConcurrencyInfo)
	group := make(map[int64]*GroupConcurrencyInfo)
	account := make(map[int64]*AccountConcurrencyInfo)

	for _, acc := range accounts {
		if acc.ID <= 0 {
			continue
		}

		var matchedGroup *domain.Group
		if groupIDFilter != nil && *groupIDFilter > 0 {
			for _, grp := range acc.Groups {
				if grp == nil || grp.ID <= 0 {
					continue
				}
				if grp.ID == *groupIDFilter {
					matchedGroup = grp
					break
				}
			}
			// Group filter provided: skip accounts not in that group.
			if matchedGroup == nil {
				continue
			}
		}

		load := loadMap[acc.ID]
		currentInUse := int64(0)
		waiting := int64(0)
		if load != nil {
			currentInUse = int64(load.CurrentConcurrency)
			waiting = int64(load.WaitingCount)
		}

		// Account-level view picks one display group (the first group).
		displayGroupID := int64(0)
		displayGroupName := ""
		if matchedGroup != nil {
			displayGroupID = matchedGroup.ID
			displayGroupName = matchedGroup.Name
		} else if len(acc.Groups) > 0 && acc.Groups[0] != nil {
			displayGroupID = acc.Groups[0].ID
			displayGroupName = acc.Groups[0].Name
		}

		if _, ok := account[acc.ID]; !ok {
			info := &AccountConcurrencyInfo{
				AccountID:                acc.ID,
				AccountName:              acc.Name,
				Platform:                 acc.Platform,
				GroupID:                  displayGroupID,
				GroupName:                displayGroupName,
				CurrentInUse:             currentInUse,
				MaxCapacity:              int64(acc.Concurrency),
				WaitingInQueue:           waiting,
				SessionIDGrowthPerMinute: sessionGrowth.Counts[acc.ID],
			}
			if info.MaxCapacity > 0 {
				info.LoadPercentage = float64(info.CurrentInUse) / float64(info.MaxCapacity) * 100
			}
			account[acc.ID] = info
		}

		// Platform aggregation.
		if acc.Platform != "" {
			if _, ok := platform[acc.Platform]; !ok {
				platform[acc.Platform] = &PlatformConcurrencyInfo{
					Platform: acc.Platform,
				}
			}
			p := platform[acc.Platform]
			p.MaxCapacity += int64(acc.Concurrency)
			p.CurrentInUse += currentInUse
			p.WaitingInQueue += waiting
			p.SessionIDGrowthPerMinute += sessionGrowth.Counts[acc.ID]
			if sessionGrowth.Counts[acc.ID] > p.MaxSessionIDGrowthPerMinute {
				p.MaxSessionIDGrowthPerMinute = sessionGrowth.Counts[acc.ID]
			}
		}

		// Group aggregation (one account may contribute to multiple groups).
		if matchedGroup != nil {
			grp := matchedGroup
			if _, ok := group[grp.ID]; !ok {
				group[grp.ID] = &GroupConcurrencyInfo{
					GroupID:   grp.ID,
					GroupName: grp.Name,
					Platform:  grp.Platform,
				}
			}
			g := group[grp.ID]
			if g.GroupName == "" && grp.Name != "" {
				g.GroupName = grp.Name
			}
			if g.Platform != "" && grp.Platform != "" && g.Platform != grp.Platform {
				// Groups are expected to be platform-scoped. If mismatch is observed, avoid misleading labels.
				g.Platform = ""
			}
			g.MaxCapacity += int64(acc.Concurrency)
			g.CurrentInUse += currentInUse
			g.WaitingInQueue += waiting
			g.SessionIDGrowthPerMinute += sessionGrowth.Counts[acc.ID]
			if sessionGrowth.Counts[acc.ID] > g.MaxSessionIDGrowthPerMinute {
				g.MaxSessionIDGrowthPerMinute = sessionGrowth.Counts[acc.ID]
			}
		} else {
			for _, grp := range acc.Groups {
				if grp == nil || grp.ID <= 0 {
					continue
				}
				if _, ok := group[grp.ID]; !ok {
					group[grp.ID] = &GroupConcurrencyInfo{
						GroupID:   grp.ID,
						GroupName: grp.Name,
						Platform:  grp.Platform,
					}
				}
				g := group[grp.ID]
				if g.GroupName == "" && grp.Name != "" {
					g.GroupName = grp.Name
				}
				if g.Platform != "" && grp.Platform != "" && g.Platform != grp.Platform {
					// Groups are expected to be platform-scoped. If mismatch is observed, avoid misleading labels.
					g.Platform = ""
				}
				g.MaxCapacity += int64(acc.Concurrency)
				g.CurrentInUse += currentInUse
				g.WaitingInQueue += waiting
				g.SessionIDGrowthPerMinute += sessionGrowth.Counts[acc.ID]
				if sessionGrowth.Counts[acc.ID] > g.MaxSessionIDGrowthPerMinute {
					g.MaxSessionIDGrowthPerMinute = sessionGrowth.Counts[acc.ID]
				}
			}
		}
	}

	for _, info := range platform {
		if info.MaxCapacity > 0 {
			info.LoadPercentage = float64(info.CurrentInUse) / float64(info.MaxCapacity) * 100
		}
	}
	for _, info := range group {
		if info.MaxCapacity > 0 {
			info.LoadPercentage = float64(info.CurrentInUse) / float64(info.MaxCapacity) * 100
		}
	}

	return platform, group, account, &collectedAt, nil
}

// listAllActiveUsersForOps returns all active users with their concurrency settings.
func (s *OpsService) listAllActiveUsersForOps(ctx context.Context) ([]domain.User, error) {
	if s == nil || s.userRepo == nil {
		return []domain.User{}, nil
	}

	out := make([]domain.User, 0, 128)
	page := 1
	for {
		users, pageInfo, err := s.userRepo.ListWithFilters(ctx, pagination.PaginationParams{
			Page:     page,
			PageSize: opsAccountsPageSize,
		}, domain.UserListFilters{
			Status: domain.StatusActive,
		})
		if err != nil {
			return nil, err
		}
		if len(users) == 0 {
			break
		}

		out = append(out, users...)
		if pageInfo != nil && int64(len(out)) >= pageInfo.Total {
			break
		}
		if len(users) < opsAccountsPageSize {
			break
		}

		page++
		if page > 10_000 {
			log.Printf("[Ops] listAllActiveUsersForOps: aborting after too many pages")
			break
		}
	}

	return out, nil
}

// getUsersLoadMapBestEffort returns user load info for the given users.
func (s *OpsService) getUsersLoadMapBestEffort(ctx context.Context, users []domain.User) map[int64]*domain.UserLoadInfo {
	if s == nil || s.concurrencyService == nil {
		return map[int64]*domain.UserLoadInfo{}
	}
	if len(users) == 0 {
		return map[int64]*domain.UserLoadInfo{}
	}

	// De-duplicate IDs (and keep the max concurrency to avoid under-reporting).
	unique := make(map[int64]int, len(users))
	for _, u := range users {
		if u.ID <= 0 {
			continue
		}
		if prev, ok := unique[u.ID]; !ok || u.Concurrency > prev {
			unique[u.ID] = u.Concurrency
		}
	}

	batch := make([]domain.UserWithConcurrency, 0, len(unique))
	for id, maxConc := range unique {
		batch = append(batch, domain.UserWithConcurrency{
			ID:             id,
			MaxConcurrency: maxConc,
		})
	}

	out := make(map[int64]*domain.UserLoadInfo, len(batch))
	for i := 0; i < len(batch); i += opsConcurrencyBatchChunkSize {
		end := i + opsConcurrencyBatchChunkSize
		if end > len(batch) {
			end = len(batch)
		}
		part, err := s.concurrencyService.GetUsersLoadBatch(ctx, batch[i:end])
		if err != nil {
			// Best-effort: return zeros rather than failing the ops UI.
			log.Printf("[Ops] GetUsersLoadBatch failed: %v", err)
			continue
		}
		for k, v := range part {
			out[k] = v
		}
	}

	return out
}

// GetUserConcurrencyStats returns real-time concurrency usage for all active users.
func (s *OpsService) GetUserConcurrencyStats(ctx context.Context) (map[int64]*UserConcurrencyInfo, *time.Time, error) {
	if err := s.RequireMonitoringEnabled(ctx); err != nil {
		return nil, nil, err
	}

	users, err := s.listAllActiveUsersForOps(ctx)
	if err != nil {
		return nil, nil, err
	}

	collectedAt := time.Now()
	loadMap := s.getUsersLoadMapBestEffort(ctx, users)

	result := make(map[int64]*UserConcurrencyInfo)

	for _, u := range users {
		if u.ID <= 0 {
			continue
		}

		load := loadMap[u.ID]
		currentInUse := int64(0)
		waiting := int64(0)
		if load != nil {
			currentInUse = int64(load.CurrentConcurrency)
			waiting = int64(load.WaitingCount)
		}

		// Skip users with no concurrency activity
		if currentInUse == 0 && waiting == 0 {
			continue
		}

		info := &UserConcurrencyInfo{
			UserID:         u.ID,
			UserEmail:      u.Email,
			Username:       u.Username,
			CurrentInUse:   currentInUse,
			MaxCapacity:    int64(u.Concurrency),
			WaitingInQueue: waiting,
		}
		if info.MaxCapacity > 0 {
			info.LoadPercentage = float64(info.CurrentInUse) / float64(info.MaxCapacity) * 100
		}
		result[u.ID] = info
	}

	return result, &collectedAt, nil
}
