package testutil

import (
	"context"
)

type AuthCacheInvalidatorStub struct {
	UserIDs  []int64  `json:"-" yaml:"-"`
	GroupIDs []int64  `json:"-" yaml:"-"`
	Keys     []string `json:"-" yaml:"-"`
}

func (s *AuthCacheInvalidatorStub) InvalidateAuthCacheByKey(ctx context.Context, key string) {
	s.Keys = append(s.Keys, key)
}

func (s *AuthCacheInvalidatorStub) InvalidateAuthCacheByUserID(ctx context.Context, userID int64) {
	s.UserIDs = append(s.UserIDs, userID)
}

func (s *AuthCacheInvalidatorStub) InvalidateAuthCacheByGroupID(ctx context.Context, groupID int64) {
	s.GroupIDs = append(s.GroupIDs, groupID)
}
