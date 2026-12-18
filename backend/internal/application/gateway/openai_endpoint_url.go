package gateway

import (
	"errors"
	"net/url"
	"strings"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
)

func buildOpenAIResponsesInputTokensURL(base string) string {
	return gatewayprotocol.BuildOpenAIEndpointURL(base, "/v1/responses/input_tokens")
}

func buildOpenAIDecisionsURL(base string) string {
	return gatewayprotocol.BuildOpenAIEndpointURL(base, "/v1/decisions")
}

func buildOpenAIFilesURL(base string) string {
	normalized := strings.TrimSpace(base)
	if parsed, err := url.Parse(normalized); err == nil {
		path := strings.TrimRight(parsed.Path, "/")
		if strings.HasSuffix(path, "/responses") {
			parsed.Path = strings.TrimSuffix(path, "/responses")
			parsed.RawPath = ""
			normalized = parsed.String()
		}
	}
	return gatewayprotocol.BuildOpenAIEndpointURL(normalized, "/v1/files")
}

func appendOpenAIFilesIDURL(filesURL, fileID string) (string, error) {
	if !isValidUpstreamVideoFileID(fileID) {
		return "", errors.New("invalid video file ID")
	}
	parsed, err := url.Parse(strings.TrimSpace(filesURL))
	if err != nil {
		return "", err
	}
	parsed.Path = strings.TrimRight(parsed.Path, "/") + "/" + fileID
	parsed.RawPath = ""
	parsed.Fragment = ""
	return parsed.String(), nil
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
