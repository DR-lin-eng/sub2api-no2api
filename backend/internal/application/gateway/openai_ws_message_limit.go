package gateway

import (
	"time"

	openaiws "github.com/DR-lin-eng/sub2api-no2api/internal/application/openaiws"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// openAIWSHTTPBridgeThreshold returns the first-message size from which an
// account's WebSocket session is bridged to HTTP, and where the value came
// from. The node-local budget applies unless a recent upstream handshake
// announced a smaller limit, in which case the threshold drops just below it.
func (s *OpenAIGatewayService) openAIWSHTTPBridgeThreshold(account *domain.Account) (int64, string) {
	local := s.openAIWSHTTPBridgeLocalThresholdBytesForAccount(account)
	if account != nil {
		if limit, ok := openaiws.OpenAIWSUpstreamMessageLimits.Lookup(account.ID, time.Now()); ok {
			upstream := limit - openaiws.OpenAIWSUpstreamMessageLimitMargin
			if upstream <= 0 {
				upstream = limit
			}
			if local <= 0 || upstream < local {
				return upstream, openaiws.OpenAIWSBridgeThresholdSourceUpstream
			}
		}
	}
	return local, openaiws.OpenAIWSBridgeThresholdSourceConfig
}
