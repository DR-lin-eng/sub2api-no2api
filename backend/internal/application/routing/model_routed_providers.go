package routing

// DefaultCommandCodeModelIDs is the offline model list used before the first
// upstream /models sync; synced account metadata takes priority.
func DefaultCommandCodeModelIDs() []string {
	return []string{"claude-sonnet-4-6", "gpt-5.5", "deepseek/deepseek-v4-flash", "deepseek/deepseek-v4-pro"}
}

// DefaultClineModelIDs is the offline Cline model list (Chat Completions only).
func DefaultClineModelIDs() []string {
	return []string{"deepseek/deepseek-v4-flash", "deepseek/deepseek-v4-pro", "anthropic/claude-sonnet-4.6"}
}
