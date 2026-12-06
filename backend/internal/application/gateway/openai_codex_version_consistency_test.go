//go:build unit

package gateway

import (
	"strings"
	"testing"

	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/stretchr/testify/require"
)

func TestCodexVersionConstants_Consistency(t *testing.T) {
	require.Equal(t, appsettings.CodexCLIVersion, appsettings.CodexCLIVersion,
		"codexCLIVersion and openAICodexProbeVersion must stay in sync")

	require.True(t, strings.Contains(appsettings.CodexCLIUserAgent, "codex_cli_rs/"+appsettings.CodexCLIVersion),
		"codexCLIUserAgent must embed codexCLIVersion")

	require.True(t, strings.Contains(appsettings.DefaultOpenAICodexUserAgent, appsettings.CodexCLIVersion),
		"DefaultOpenAICodexUserAgent must embed codexCLIVersion")
}
