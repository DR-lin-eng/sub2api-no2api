package billing

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

func allocateCacheCreationBillingTokens(tokens domain.UsageTokens) (int, int) {
	cacheCreation5mTokens, cacheCreation1hTokens := NormalizeCacheCreationBreakdown(tokens)
	if tokens.CacheCreationTokens > 0 {
		cacheCreation5mTokens += tokens.CacheCreationTokens - cacheCreation5mTokens - cacheCreation1hTokens
	}
	return cacheCreation5mTokens, cacheCreation1hTokens
}
