package ops

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

func (s *OpsSystemLogSink) writeRedisSystemLogs(ctx context.Context, inputs []*domain.OpsInsertSystemLogInput) (int, error) {
	if s == nil || s.recentLogs == nil {
		return 0, fmt.Errorf("redis system log store is not configured")
	}
	return s.recentLogs.AppendRecentLogs(ctx, inputs)
}

func (s *OpsSystemLogSink) ListRedisSystemLogs(ctx context.Context, filter *domain.OpsSystemLogFilter) (*domain.OpsSystemLogList, error) {
	if s == nil || s.recentLogs == nil {
		return nil, fmt.Errorf("redis system log store is not configured")
	}
	if filter == nil {
		filter = &domain.OpsSystemLogFilter{}
	}
	items, err := s.recentLogs.RecentLogs(ctx)
	if err != nil {
		return nil, err
	}
	matched := make([]*domain.OpsSystemLog, 0, len(items))
	for _, item := range items {
		if matchesOpsSystemLog(item, filter) {
			matched = append(matched, item)
		}
	}
	sort.SliceStable(matched, func(i, j int) bool {
		if matched[i].CreatedAt.Equal(matched[j].CreatedAt) {
			return matched[i].ID > matched[j].ID
		}
		return matched[i].CreatedAt.After(matched[j].CreatedAt)
	})

	page := filter.Page
	if page <= 0 {
		page = 1
	}
	pageSize := filter.PageSize
	if pageSize <= 0 {
		pageSize = 50
	}
	if pageSize > 200 {
		pageSize = 200
	}
	start := len(matched)
	if page-1 <= len(matched)/pageSize {
		start = (page - 1) * pageSize
	}
	end := start + pageSize
	if end > len(matched) {
		end = len(matched)
	}
	return &domain.OpsSystemLogList{
		Logs:     matched[start:end],
		Total:    len(matched),
		Page:     page,
		PageSize: pageSize,
	}, nil
}

func (s *OpsSystemLogSink) DeleteRedisSystemLogs(ctx context.Context, filter *domain.OpsSystemLogCleanupFilter) (int64, error) {
	if s == nil || s.recentLogs == nil {
		return 0, fmt.Errorf("redis system log store is not configured")
	}
	hasConstraint := hasOpsSystemLogCleanupConstraint(filter)
	if !hasConstraint && (filter == nil || !filter.ClearAll) {
		return 0, fmt.Errorf("cleanup requires at least one filter condition")
	}
	if hasConstraint && filter.ClearAll {
		return 0, fmt.Errorf("clear_all cannot be combined with filter conditions")
	}
	listFilter := opsSystemLogCleanupListFilter(filter)
	return s.recentLogs.RemoveRecentLogs(ctx, func(item *domain.OpsSystemLog) bool {
		return matchesOpsSystemLog(item, listFilter)
	})
}

func matchesOpsSystemLog(item *domain.OpsSystemLog, filter *domain.OpsSystemLogFilter) bool {
	if item == nil || filter == nil {
		return item != nil
	}
	if filter.StartTime != nil && !filter.StartTime.IsZero() && item.CreatedAt.Before(filter.StartTime.UTC()) {
		return false
	}
	if filter.EndTime != nil && !filter.EndTime.IsZero() && !item.CreatedAt.Before(filter.EndTime.UTC()) {
		return false
	}
	if v := strings.TrimSpace(filter.Host); v != "" && item.Host != v {
		return false
	}
	if v := strings.ToLower(strings.TrimSpace(filter.Level)); v != "" && strings.ToLower(item.Level) != v {
		return false
	}
	if v := strings.TrimSpace(filter.Component); v != "" && item.Component != v {
		return false
	}
	if v := strings.TrimSpace(filter.RequestID); v != "" && item.RequestID != v {
		return false
	}
	if v := strings.TrimSpace(filter.ClientRequestID); v != "" && item.ClientRequestID != v {
		return false
	}
	if filter.UserID != nil && *filter.UserID > 0 && (item.UserID == nil || *item.UserID != *filter.UserID) {
		return false
	}
	if filter.APIKeyID != nil && *filter.APIKeyID > 0 && (item.APIKeyID == nil || *item.APIKeyID != *filter.APIKeyID) {
		return false
	}
	if filter.AccountID != nil && *filter.AccountID > 0 && (item.AccountID == nil || *item.AccountID != *filter.AccountID) {
		return false
	}
	if v := strings.TrimSpace(filter.Platform); v != "" && item.Platform != v {
		return false
	}
	if v := strings.TrimSpace(filter.Model); v != "" && item.Model != v {
		return false
	}
	if query := strings.ToLower(strings.TrimSpace(filter.Query)); query != "" {
		extra, _ := json.Marshal(item.Extra)
		haystack := strings.ToLower(strings.Join([]string{
			item.Message,
			item.RequestID,
			item.ClientRequestID,
			string(extra),
		}, "\n"))
		if !strings.Contains(haystack, query) {
			return false
		}
	}
	return true
}

func opsSystemLogCleanupListFilter(filter *domain.OpsSystemLogCleanupFilter) *domain.OpsSystemLogFilter {
	if filter == nil {
		return &domain.OpsSystemLogFilter{}
	}
	return &domain.OpsSystemLogFilter{
		StartTime:       filter.StartTime,
		EndTime:         filter.EndTime,
		Host:            filter.Host,
		Level:           filter.Level,
		Component:       filter.Component,
		RequestID:       filter.RequestID,
		ClientRequestID: filter.ClientRequestID,
		UserID:          filter.UserID,
		APIKeyID:        filter.APIKeyID,
		AccountID:       filter.AccountID,
		Platform:        filter.Platform,
		Model:           filter.Model,
		Query:           filter.Query,
	}
}

func hasOpsSystemLogCleanupConstraint(filter *domain.OpsSystemLogCleanupFilter) bool {
	if filter == nil {
		return false
	}
	if (filter.StartTime != nil && !filter.StartTime.IsZero()) || (filter.EndTime != nil && !filter.EndTime.IsZero()) {
		return true
	}
	if filter.UserID != nil && *filter.UserID > 0 {
		return true
	}
	if filter.APIKeyID != nil && *filter.APIKeyID > 0 {
		return true
	}
	if filter.AccountID != nil && *filter.AccountID > 0 {
		return true
	}
	return strings.TrimSpace(filter.Host) != "" ||
		strings.TrimSpace(filter.Level) != "" ||
		strings.TrimSpace(filter.Component) != "" ||
		strings.TrimSpace(filter.RequestID) != "" ||
		strings.TrimSpace(filter.ClientRequestID) != "" ||
		strings.TrimSpace(filter.Platform) != "" ||
		strings.TrimSpace(filter.Model) != "" ||
		strings.TrimSpace(filter.Query) != ""
}
