//go:build unit

package service

import (
	"bytes"

	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
)

func aggregateMultimodalImageSSE(body []byte) ([]byte, bool) {
	collector := gatewaycore.NewMultimodalImageSSECollector()
	if err := gatewaycore.ReadMultimodalSSEFrames(bytes.NewReader(body), config.DefaultUpstreamResponseReadMaxBytes, collector.AddFrame); err != nil {
		return nil, false
	}
	encoded, err := collector.Response()
	return encoded, err == nil
}
