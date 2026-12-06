package domain

// Web search emulation constants
const (
	ToolTypeWebSearchPrefix = "web_search"
	ToolTypeGoogleSearch    = "google_search"
	ToolNameWebSearch       = "web_search"
	ToolNameGoogleSearch    = "google_search"
	ToolNameWebSearch2025   = "web_search_20250305"

	WebSearchDefaultMaxResults = 5
	DefaultWebSearchModel      = "claude-sonnet-4-6"
	WebSearchMsgIDPrefix       = "msg_ws_"
	WebSearchToolUseIDPrefix   = "srvtoolu_ws_"
	TokenEstimateDivisor       = 4

	// featureKeyWebSearchEmulation is the key used in Account.Extra and Channel.FeaturesConfig.
	FeatureKeyWebSearchEmulation = "web_search_emulation"
)
