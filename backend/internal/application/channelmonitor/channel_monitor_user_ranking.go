package channelmonitor

import (
	"context"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"golang.org/x/sync/singleflight"
)

const (
	ChannelMonitorRankingWindow1h  = "1h"
	ChannelMonitorRankingWindow24h = "24h"

	channelMonitorRankingLimit      = 20
	channelMonitorRankingCacheTTL   = 60 * time.Second
	channelMonitorRankingCacheLimit = 1024
)

// ChannelMonitorUserRankingRow is one viewer-independent ranking row read from
// existing usage_logs/ops_error_logs; ranking never writes per request.
type ChannelMonitorUserRankingRow struct {
	UserID       int64
	Email        string
	Username     string
	SuccessCount int64
	FailureCount int64
	AvgTTFTMs    *int
}

// ChannelMonitorUserRankingRepository is implemented by the monitor repository.
type ChannelMonitorUserRankingRepository interface {
	ListPassiveUserRanking(
		ctx context.Context,
		channelID, groupID *int64,
		provider string,
		models []string,
		startTime, endTime time.Time,
		limit int,
	) ([]*ChannelMonitorUserRankingRow, error)
}

// ChannelMonitorUserRankingItem is the viewer-specific ranking entry. UserID and
// full labels are only set for admins and for the viewer's own row.
type ChannelMonitorUserRankingItem struct {
	Rank         int
	UserID       *int64
	DisplayLabel string
	IsSelf       bool
	RequestCount int64
	SuccessCount int64
	FailureCount int64
	SuccessRate  *float64
	AvgTTFTMs    *int
}

// ChannelMonitorUserRanking is the ranking response for one passive monitor.
type ChannelMonitorUserRanking struct {
	Enabled bool
	Window  string
	Items   []ChannelMonitorUserRankingItem
}

type channelMonitorRankingCacheEntry struct {
	rows      []*ChannelMonitorUserRankingRow
	expiresAt time.Time
}

type channelMonitorRankingCache struct {
	mu      sync.Mutex
	entries map[string]channelMonitorRankingCacheEntry
	group   singleflight.Group
}

func (c *channelMonitorRankingCache) get(key string, now time.Time) ([]*ChannelMonitorUserRankingRow, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entries[key]
	if !ok || !now.Before(entry.expiresAt) {
		return nil, false
	}
	return entry.rows, true
}

func (c *channelMonitorRankingCache) put(key string, rows []*ChannelMonitorUserRankingRow, now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil || len(c.entries) >= channelMonitorRankingCacheLimit {
		c.entries = make(map[string]channelMonitorRankingCacheEntry)
	}
	c.entries[key] = channelMonitorRankingCacheEntry{rows: rows, expiresAt: now.Add(channelMonitorRankingCacheTTL)}
}

// SetUserRankingRepository injects the read-only ranking query.
func (s *ChannelMonitorService) SetUserRankingRepository(repo ChannelMonitorUserRankingRepository) {
	s.rankingRepo = repo
}

// NormalizeChannelMonitorRankingWindow returns the supported window or "".
func NormalizeChannelMonitorRankingWindow(raw string) string {
	switch strings.TrimSpace(raw) {
	case "", ChannelMonitorRankingWindow24h:
		return ChannelMonitorRankingWindow24h
	case ChannelMonitorRankingWindow1h:
		return ChannelMonitorRankingWindow1h
	default:
		return ""
	}
}

func channelMonitorRankingWindowDuration(window string) time.Duration {
	if window == ChannelMonitorRankingWindow1h {
		return time.Hour
	}
	return 24 * time.Hour
}

// GetUserRanking ranks users of a passive monitor target by request volume.
// Non-admin viewers need channel_monitor_user_ranking_enabled and only see
// masked labels; admins always see the ranking with user identity.
func (s *ChannelMonitorService) GetUserRanking(
	ctx context.Context,
	id int64,
	window string,
	viewerUserID int64,
	admin bool,
	scope *ChannelMonitorViewerScope,
) (*ChannelMonitorUserRanking, error) {
	window = NormalizeChannelMonitorRankingWindow(window)
	if window == "" {
		return nil, ErrChannelMonitorInvalidRankingWindow
	}
	result := &ChannelMonitorUserRanking{Window: window, Items: []ChannelMonitorUserRankingItem{}}
	if !admin && !s.viewerPolicy(ctx).UserRankingEnabled {
		return result, nil
	}
	m, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if !m.Enabled {
		return nil, ErrChannelMonitorNotFound
	}
	if !admin {
		visible, err := s.newScopeResolver(scope).visible(ctx, m)
		if err != nil {
			return nil, err
		}
		if !visible {
			return nil, ErrChannelMonitorNotFound
		}
	}
	result.Enabled = true
	if defaultMonitorMode(m.MonitorMode) != MonitorModePassive || s.rankingRepo == nil {
		return result, nil
	}
	rows, err := s.loadRankingRows(ctx, m, window)
	if err != nil {
		return nil, err
	}
	result.Items = buildChannelMonitorRankingItems(rows, viewerUserID, admin)
	return result, nil
}

func (s *ChannelMonitorService) loadRankingRows(ctx context.Context, m *ChannelMonitor, window string) ([]*ChannelMonitorUserRankingRow, error) {
	key := strconv.FormatInt(m.ID, 10) + ":" + window + ":" + strconv.FormatInt(m.UpdatedAt.UnixNano(), 10)
	if rows, ok := s.rankingCache.get(key, time.Now()); ok {
		return rows, nil
	}
	value, err, _ := s.rankingCache.group.Do(key, func() (any, error) {
		end := time.Now().UTC()
		start := end.Add(-channelMonitorRankingWindowDuration(window))
		models := append([]string{m.PrimaryModel}, m.ExtraModels...)
		rows, err := s.rankingRepo.ListPassiveUserRanking(
			context.WithoutCancel(ctx), m.ChannelID, m.GroupID, m.Provider, models, start, end, channelMonitorRankingLimit,
		)
		if err != nil {
			return nil, err
		}
		s.rankingCache.put(key, rows, time.Now())
		return rows, nil
	})
	if err != nil {
		return nil, err
	}
	rows, _ := value.([]*ChannelMonitorUserRankingRow)
	return rows, nil
}

func buildChannelMonitorRankingItems(rows []*ChannelMonitorUserRankingRow, viewerUserID int64, admin bool) []ChannelMonitorUserRankingItem {
	items := make([]ChannelMonitorUserRankingItem, 0, len(rows))
	for i, row := range rows {
		if row == nil {
			continue
		}
		total := row.SuccessCount + row.FailureCount
		item := ChannelMonitorUserRankingItem{
			Rank:         i + 1,
			IsSelf:       viewerUserID > 0 && row.UserID == viewerUserID,
			RequestCount: total,
			SuccessCount: row.SuccessCount,
			FailureCount: row.FailureCount,
			AvgTTFTMs:    row.AvgTTFTMs,
		}
		if total > 0 {
			rate := float64(row.SuccessCount) * 100 / float64(total)
			item.SuccessRate = &rate
		}
		label := row.Username
		if label == "" {
			label = row.Email
		}
		if admin || item.IsSelf {
			uid := row.UserID
			item.UserID = &uid
			item.DisplayLabel = label
		} else {
			item.DisplayLabel = maskChannelMonitorRankingLabel(label)
		}
		items = append(items, item)
	}
	return items
}

func maskChannelMonitorRankingLabel(label string) string {
	if at := strings.IndexByte(label, '@'); at >= 0 {
		label = label[:at]
	}
	r, size := utf8.DecodeRuneInString(label)
	if size == 0 || r == utf8.RuneError {
		return "***"
	}
	return string(r) + "***"
}
