package media

import (
	"context"
)

// API-key-only pools retain native controls. Mixed or unknown pools expose the
// App's common controls so selecting an OAuth account does not discard options.
func (s *MediaStudioService) imageProtocolForGroup(ctx context.Context, group MediaStudioGroupOption, protocol string) string {
	if s.gatewayService == nil {
		return protocol
	}
	return s.gatewayService.ImageProtocolForGroup(ctx, group.GroupID, group.Platform, protocol)
}
