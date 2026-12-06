package testutil

import (
	"context"
	"sync/atomic"

	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
)

// userRPMCacheStub 记录每种计数器被调用的次数，并可注入返回值与错误。
type UserRPMCacheStub struct {
	UserGroupCalls int32 `json:"-" yaml:"-"`
	UserCalls      int32 `json:"-" yaml:"-"`

	UserGroupCounts []int `json:"-" yaml:"-"` // 依次返回的计数值
	UserGroupErr    error `json:"-" yaml:"-"`
	UserCounts      []int `json:"-" yaml:"-"`
	userErr         error
}

func (s *UserRPMCacheStub) IncrementUserGroupRPM(_ context.Context, _, _ int64) (int, error) {
	idx := int(atomic.AddInt32(&s.UserGroupCalls, 1)) - 1
	if s.UserGroupErr != nil {
		return 0, s.UserGroupErr
	}
	if idx < len(s.UserGroupCounts) {
		return s.UserGroupCounts[idx], nil
	}
	return 1, nil
}

func (s *UserRPMCacheStub) IncrementUserRPM(_ context.Context, _ int64) (int, error) {
	idx := int(atomic.AddInt32(&s.UserCalls, 1)) - 1
	if s.userErr != nil {
		return 0, s.userErr
	}
	if idx < len(s.UserCounts) {
		return s.UserCounts[idx], nil
	}
	return 1, nil
}

func (s *UserRPMCacheStub) GetUserGroupRPM(_ context.Context, _, _ int64) (int, error) {
	return 0, nil
}

func (s *UserRPMCacheStub) GetUserRPM(_ context.Context, _ int64) (int, error) {
	return 0, nil
}

// rpmOverrideRepoStub 专用于 checkRPM 分支测试，只实现必要方法。
type RpmOverrideRepoStub struct {
	ports.UserGroupRateRepository

	Override *int  `json:"-" yaml:"-"`
	Err      error `json:"-" yaml:"-"`
	Calls    int32 `json:"-" yaml:"-"`
}

func (s *RpmOverrideRepoStub) GetRPMOverrideByUserAndGroup(_ context.Context, _, _ int64) (*int, error) {
	atomic.AddInt32(&s.Calls, 1)
	if s.Err != nil {
		return nil, s.Err
	}
	return s.Override, nil
}
