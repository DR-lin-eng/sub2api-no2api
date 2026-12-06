package gateway

import (
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
)

func buildOpenAIResponsesInputTokensURL(base string) string {
	return gatewayprotocol.BuildOpenAIEndpointURL(base, "/v1/responses/input_tokens")
}

func buildOpenAIDecisionsURL(base string) string {
	return gatewayprotocol.BuildOpenAIEndpointURL(base, "/v1/decisions")
}

// buildOpenAIOAuthCodexResponsesURL builds the Responses endpoint used by an
// OpenAI OAuth account's Codex transport.  Unlike the public OpenAI API, the
// ChatGPT Codex endpoint is rooted at `/backend-api/codex/responses` and most
// custom relays expose the path immediately before `/responses` (for example
// `https://relay.example/backend-api/codex`).  Using the generic `/v1`
// endpoint here would produce `/backend-api/codex/v1/responses`, which these
// relays do not serve.
func BuildOpenAIOAuthCodexResponsesURL(base string) string {
	return gatewayprotocol.BuildOpenAIEndpointURL(base, "/responses")
}
