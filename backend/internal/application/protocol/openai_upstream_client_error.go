package protocol

const (
	OpenAIUpstreamClientErrorFallbackType    = "invalid_request_error"
	OpenAIUpstreamClientErrorFallbackMessage = "Upstream rejected the request"
	// OpenAIGenericUpstreamFailureClientMessage is the local terminal message
	// used after the bounded account failover budget is exhausted. The upstream
	// sentinel itself is kept for internal classification, but is never useful
	// client-facing information.
	OpenAIGenericUpstreamFailureClientMessage = "Upstream service temporarily unavailable"
	OpenAIGenericUpstreamFailureMessage       = "Upstream request failed"
)
