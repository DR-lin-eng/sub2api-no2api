package gateway

import (
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
)

func extractOpenAIImagesBillableCountFromSSEBody(body string) int {
	return gatewayprotocol.ExtractOpenAIImagesBillableCountFromSSEBody(body)
}

func CollectOpenAIImageOutputSizesFromSSEBody(body string) []string {
	return gatewayprotocol.CollectOpenAIImageOutputSizesFromSSEBody(body)
}

func extractOpenAIImagesBillableCountFromJSONBytes(body []byte) int {
	return gatewayprotocol.ExtractOpenAIImagesBillableCountFromJSONBytes(body)
}
