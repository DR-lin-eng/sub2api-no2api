//go:build unit

package repository

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestSchedulerMetadataPreservesArkRouting(t *testing.T) {
	acc := domain.Account{Platform: domain.PlatformMultimodal, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{"media_protocol": "ark", "base_url": "https://media.example", "model_mapping": map[string]any{"seedance": "ep-test"}}}
	snapshot := buildSchedulerMetadataAccount(acc)
	require.True(t, snapshot.SupportsOpenAIEndpointCapability(domain.OpenAIEndpointCapabilityArkVideoGeneration))
	require.Equal(t, "ep-test", snapshot.GetMappedModel("seedance"))
	require.NotContains(t, snapshot.Credentials, "base_url")
	delete(acc.Credentials, "media_protocol")
	relay := buildSchedulerMetadataAccount(acc)
	require.False(t, relay.SupportsOpenAIEndpointCapability(domain.OpenAIEndpointCapabilityArkVideoGeneration))
}
