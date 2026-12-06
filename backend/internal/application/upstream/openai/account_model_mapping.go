package openai

// OAuthSupportedModelsSyncedAtExtraKey records when the capability snapshot
// was obtained. The timestamp is informational; a failed refresh keeps the
// previous known-good snapshot so routing fails closed.
const OAuthSupportedModelsSyncedAtExtraKey = "oauth_supported_models_synced_at"
