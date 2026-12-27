package routing

import (
	"context"
	"errors"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/catalog"
)

type channelVideoRulesEntry struct {
	rules catalog.ChannelVideoRules
	err   error
}

// VideoRulesForGroup reads the same snapshot as pricing. During error backoff
// an empty channel cache is not evidence that submissions are unrestricted.
func (s *ChannelService) VideoRulesForGroup(ctx context.Context, groupID int64) (catalog.ChannelVideoRules, error) {
	cache, err := s.LoadCache(ctx)
	if err != nil {
		return catalog.ChannelVideoRules{}, err
	}
	if cache.isErrorFallback {
		return catalog.ChannelVideoRules{}, errors.New("video channel settings unavailable")
	}
	ch := cache.channelByGroupID[groupID]
	if ch == nil || !ch.IsActive() {
		return catalog.ChannelVideoRules{}, nil
	}
	entry := cache.videoRules[ch.ID]
	return entry.rules, entry.err
}
