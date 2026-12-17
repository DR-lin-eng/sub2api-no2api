//go:build unit

package gateway

import (
	"strings"
	"testing"

	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/openai"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
	"golang.org/x/mod/semver"
)

func TestCodexVersionConstants_Consistency(t *testing.T) {
	for _, descriptor := range [][]byte{openai.CodexGPT61TerraMetadata, openai.CodexGPT63AstraMetadata} {
		minimum := gjson.GetBytes(descriptor, "minimal_client_version").String()
		require.True(t, semver.IsValid("v"+minimum))
		require.GreaterOrEqual(t, semver.Compare("v"+appsettings.CodexCLIVersion, "v"+minimum), 0)
	}

	require.True(t, strings.Contains(appsettings.CodexCLIUserAgent, "codex_cli_rs/"+appsettings.CodexCLIVersion),
		"codexCLIUserAgent must embed codexCLIVersion")

	require.True(t, strings.Contains(appsettings.DefaultOpenAICodexUserAgent, appsettings.CodexCLIVersion),
		"DefaultOpenAICodexUserAgent must embed codexCLIVersion")
}

func TestCodexVersionFloorOnlyForSyncedValue(t *testing.T) {
	repo := testutil.NewSettingRepositoryStub()
	repo.Data[domain.SettingKeyOpenAICodexClientVersionSynced] = "0.146.0"
	settings := appsettings.NewSettingService(repo, nil)
	require.Equal(t, appsettings.CodexCLIVersion, settings.GetOpenAICodexClientVersion(t.Context()))
	repo.Data[domain.SettingKeyOpenAICodexClientVersion] = "0.150.0"
	settings.InvalidateOpenAICodexClientVersionCache()
	require.Equal(t, "0.150.0", settings.GetOpenAICodexClientVersion(t.Context()))
}
