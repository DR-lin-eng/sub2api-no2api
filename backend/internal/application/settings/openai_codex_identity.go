package settings

import (
	"regexp"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/openai"
)

const (
	CodexUpstreamMinVersion  = "0.144.0"
	codexClientVersionMaxLen = 64
)

var codexClientVersionPattern = regexp.MustCompile(`^[0-9]+(\.[0-9]+){1,3}(-[0-9A-Za-z.]+)?$`)

func NormalizeCodexClientVersion(version string) string {
	version = strings.TrimSpace(version)
	if version == "" || len(version) > codexClientVersionMaxLen || !codexClientVersionPattern.MatchString(version) {
		return ""
	}
	return version
}

func BuildCodexCLIUserAgent(version string) string {
	if version = NormalizeCodexClientVersion(version); version == "" {
		return CodexCLIUserAgent
	}
	return openai.CodexCLIOriginator + "/" + version + CodexCLIUserAgentSuffix
}
