package settings

type CodexContinuationMode string

const (
	CodexContinuationOff     CodexContinuationMode = "off"
	CodexContinuationShadow  CodexContinuationMode = "shadow"
	CodexContinuationEnforce CodexContinuationMode = "enforce"
)
