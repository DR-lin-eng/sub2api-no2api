//go:build unit

package admin

import (
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/stretchr/testify/require"
)

func TestNormalizeAccountConcurrencyDefaultsInvalidGrokOAuthToOne(t *testing.T) {
	require.Equal(t, 1, normalizeAccountConcurrency(domain.PlatformGrok, domain.AccountTypeOAuth, 0))
	require.Equal(t, 1, normalizeAccountConcurrency(domain.PlatformGrok, domain.AccountTypeOAuth, -5))
}

func TestNormalizeAccountConcurrencyPreservesExplicitValues(t *testing.T) {
	require.Equal(t, 50, normalizeAccountConcurrency(domain.PlatformGrok, domain.AccountTypeOAuth, 50))
	require.Equal(t, 2, normalizeAccountConcurrency(domain.PlatformOpenAI, domain.AccountTypeOAuth, 2))
	require.Equal(t, 2, normalizeAccountConcurrency(domain.PlatformGrok, domain.AccountTypeAPIKey, 2))
}
