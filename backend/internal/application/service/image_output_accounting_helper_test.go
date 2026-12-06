package service

import (
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
)

func countOpenAIImageOutputsFromSSEBody(body string) int {
	return gatewayprotocol.CountOpenAIImageOutputsFromSSEBody(body)
}
