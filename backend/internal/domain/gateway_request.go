package domain

import (
	"strings"
)

const ClaudeCodeLongContextModelSuffix = "[1m]"

// Claude Code treats [1m] as a client-side context selector and normally removes it
// before provider requests. Normalize leaked suffixes, including its duplicated form.
func NormalizeClaudeCodeLongContextModel(model string) string {
	for len(model) > len(ClaudeCodeLongContextModelSuffix) &&
		strings.EqualFold(model[len(model)-len(ClaudeCodeLongContextModelSuffix):], ClaudeCodeLongContextModelSuffix) {
		model = model[:len(model)-len(ClaudeCodeLongContextModelSuffix)]
	}
	return model
}
