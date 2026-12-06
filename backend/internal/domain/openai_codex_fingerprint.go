package domain

import (
	"strings"
)

type CodexFingerprintMode string

const (
	CodexFingerprintOff     CodexFingerprintMode = "off"
	CodexFingerprintDevice  CodexFingerprintMode = "device"
	CodexFingerprintSession CodexFingerprintMode = "session"
	CodexFingerprintFull    CodexFingerprintMode = "full"

	CodexFingerprintModeExtraKey = "codex_fingerprint_mode"
	CodexFingerprintWSKeyHeader  = "x-sub2api-internal-codex-fingerprint-key"
	// codexFingerprintIDsContextKey stores the per-attempt identity plan. The
	// request body and outbound headers must consume the same plan so turn IDs
	// and timestamps cannot drift between the two representations.
	CodexFingerprintIDsContextKey = "codex_fingerprint_ids"
)

// GetCodexFingerprintMode keeps existing accounts opt-out unless an
// administrator explicitly selects a convergence mode.
func (a *Account) GetCodexFingerprintMode() CodexFingerprintMode {
	if a == nil || !a.IsOpenAIOAuth() {
		return CodexFingerprintOff
	}

	switch CodexFingerprintMode(strings.ToLower(strings.TrimSpace(a.GetExtraString(CodexFingerprintModeExtraKey)))) {
	case CodexFingerprintDevice:
		return CodexFingerprintDevice
	case CodexFingerprintSession:
		return CodexFingerprintSession
	case CodexFingerprintFull:
		return CodexFingerprintFull
	default:
		return CodexFingerprintOff
	}
}
