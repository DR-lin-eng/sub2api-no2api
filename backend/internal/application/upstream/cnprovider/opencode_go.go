package cnprovider

import (
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

func OpenCodeGoQuotaURL(baseURL string) string {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		base = domain.DefaultOpenCodeGoBaseURL
	}
	return base + domain.OpenCodeGoUsagePath
}
