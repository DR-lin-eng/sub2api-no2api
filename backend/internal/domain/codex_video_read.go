package domain

const (
	// CodexVideoReadBridgeExtraKey is the canonical account.extra key for
	// OAuth overrides and explicit API key video relays.
	CodexVideoReadBridgeExtraKey = "codex_video_read_bridge"
	// CodexVideoReadBridgeLegacyExtraKey is the legacy alias for
	// CodexVideoReadBridgeExtraKey.
	CodexVideoReadBridgeLegacyExtraKey = "codex_video_read_bridge_enabled"
	featureKeyCodexVideoReadBridge     = CodexVideoReadBridgeExtraKey
)

// CodexVideoReadBridgeOverride returns the channel-level override for OpenAI
// server-side video_read bridging. Nil means follow the global/account policy.
func (c *Channel) CodexVideoReadBridgeOverride(platform string) *bool {
	if c == nil {
		return nil
	}
	return platformBoolOverride(c.FeaturesConfig, featureKeyCodexVideoReadBridge, platform)
}

// CodexVideoReadBridgeOverride returns the account-level override for OpenAI
// server-side video_read bridging. Nil means follow the channel/global policy
// for OAuth accounts. API Key accounts require an explicit true value in the
// gateway capability check and never inherit this policy implicitly.
func (a *Account) CodexVideoReadBridgeOverride() *bool {
	if a == nil || a.Platform != PlatformOpenAI || a.Extra == nil {
		return nil
	}
	if raw, exists := a.Extra[featureKeyCodexVideoReadBridge]; exists {
		if v, ok := raw.(bool); ok {
			return boolOverridePtr(v)
		}
		if raw == nil {
			return nil
		}
	}
	if override := boolOverrideFromMap(a.Extra, CodexVideoReadBridgeLegacyExtraKey); override != nil {
		return override
	}
	openaiConfig, _ := a.Extra[PlatformOpenAI].(map[string]any)
	return boolOverrideFromMap(openaiConfig, featureKeyCodexVideoReadBridge, CodexVideoReadBridgeLegacyExtraKey)
}

// VideoReadPrincipalPresentKey is only a screening hint for slim scheduler snapshots.
// The bridge independently requires an actual account ID before any upload.
const VideoReadPrincipalPresentKey = "video_read_principal_present"
