package channelmonitor

import (
	"context"
	"fmt"
)

// ChannelMonitorViewerScope restricts authenticated monitor views to monitors
// whose passive target the viewer may use. A nil scope is unrestricted.
type ChannelMonitorViewerScope struct {
	AllowedGroupIDs map[int64]struct{}
}

// NewChannelMonitorViewerScope builds a scope from the viewer's available groups.
func NewChannelMonitorViewerScope(groupIDs []int64) *ChannelMonitorViewerScope {
	allowed := make(map[int64]struct{}, len(groupIDs))
	for _, id := range groupIDs {
		if id > 0 {
			allowed[id] = struct{}{}
		}
	}
	return &ChannelMonitorViewerScope{AllowedGroupIDs: allowed}
}

// channelMonitorScopeResolver memoizes channel -> group lookups for one request.
type channelMonitorScopeResolver struct {
	svc           *ChannelMonitorService
	scope         *ChannelMonitorViewerScope
	channelGroups map[int64][]int64
}

func (s *ChannelMonitorService) newScopeResolver(scope *ChannelMonitorViewerScope) *channelMonitorScopeResolver {
	return &channelMonitorScopeResolver{svc: s, scope: scope, channelGroups: map[int64][]int64{}}
}

// visible reports whether the scoped viewer may see monitor m. Active monitors
// probe an external endpoint and have no group target, so they stay visible.
func (r *channelMonitorScopeResolver) visible(ctx context.Context, m *ChannelMonitor) (bool, error) {
	if r.scope == nil || m == nil {
		return true, nil
	}
	if m.GroupID != nil {
		_, ok := r.scope.AllowedGroupIDs[*m.GroupID]
		return ok, nil
	}
	if m.ChannelID == nil {
		return true, nil
	}
	groups, ok := r.channelGroups[*m.ChannelID]
	if !ok {
		if r.svc.channelRepo == nil {
			return false, nil
		}
		loaded, err := r.svc.channelRepo.GetGroupIDs(ctx, *m.ChannelID)
		if err != nil {
			return false, fmt.Errorf("load channel monitor channel groups: %w", err)
		}
		groups = loaded
		r.channelGroups[*m.ChannelID] = groups
	}
	for _, id := range groups {
		if _, allowed := r.scope.AllowedGroupIDs[id]; allowed {
			return true, nil
		}
	}
	return false, nil
}

// ListUserViewForViewer filters ListUserView by the viewer scope.
func (s *ChannelMonitorService) ListUserViewForViewer(ctx context.Context, scope *ChannelMonitorViewerScope) ([]*UserMonitorView, error) {
	if scope == nil {
		return s.ListUserView(ctx)
	}
	monitors, err := s.repo.ListEnabled(ctx)
	if err != nil {
		return nil, fmt.Errorf("list enabled monitors: %w", err)
	}
	resolver := s.newScopeResolver(scope)
	visible := make(map[int64]struct{}, len(monitors))
	for _, m := range monitors {
		ok, err := resolver.visible(ctx, m)
		if err != nil {
			return nil, err
		}
		if ok {
			visible[m.ID] = struct{}{}
		}
	}
	views, err := s.ListUserView(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]*UserMonitorView, 0, len(views))
	for _, v := range views {
		if _, ok := visible[v.ID]; ok {
			out = append(out, v)
		}
	}
	return out, nil
}

// GetUserDetailForViewer returns ErrChannelMonitorNotFound for out-of-scope monitors.
func (s *ChannelMonitorService) GetUserDetailForViewer(ctx context.Context, id int64, scope *ChannelMonitorViewerScope) (*UserMonitorDetail, error) {
	if err := s.ensureMonitorVisible(ctx, id, scope); err != nil {
		return nil, err
	}
	return s.GetUserDetail(ctx, id)
}

// GetUserDetailsForViewer silently drops out-of-scope IDs, matching how
// disabled or missing IDs are dropped by GetUserDetails.
func (s *ChannelMonitorService) GetUserDetailsForViewer(ctx context.Context, ids []int64, scope *ChannelMonitorViewerScope) ([]*UserMonitorDetail, error) {
	if scope == nil || len(ids) == 0 {
		return s.GetUserDetails(ctx, ids)
	}
	monitors, err := s.repo.ListEnabled(ctx)
	if err != nil {
		return nil, fmt.Errorf("list enabled monitors: %w", err)
	}
	byID := make(map[int64]*ChannelMonitor, len(monitors))
	for _, m := range monitors {
		byID[m.ID] = m
	}
	resolver := s.newScopeResolver(scope)
	filtered := make([]int64, 0, len(ids))
	for _, id := range ids {
		m, ok := byID[id]
		if !ok {
			continue
		}
		visible, err := resolver.visible(ctx, m)
		if err != nil {
			return nil, err
		}
		if visible {
			filtered = append(filtered, id)
		}
	}
	if len(filtered) == 0 {
		return []*UserMonitorDetail{}, nil
	}
	return s.GetUserDetails(ctx, filtered)
}

func (s *ChannelMonitorService) ensureMonitorVisible(ctx context.Context, id int64, scope *ChannelMonitorViewerScope) error {
	if scope == nil {
		return nil
	}
	m, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return err
	}
	visible, err := s.newScopeResolver(scope).visible(ctx, m)
	if err != nil {
		return err
	}
	if !visible {
		return ErrChannelMonitorNotFound
	}
	return nil
}
