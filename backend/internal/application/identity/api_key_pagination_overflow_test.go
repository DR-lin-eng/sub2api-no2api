//go:build unit

package identity

import (
	"math"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/pagination"
	"github.com/stretchr/testify/require"
)

func TestAPIKeyPaginationOverflowReturnsEmpty(t *testing.T) {
	require.Empty(t, paginateAPIKeys([]domain.APIKey{{ID: 1}}, pagination.PaginationParams{Page: math.MaxInt, PageSize: 20}))
	require.Len(t, paginateAPIKeys([]domain.APIKey{{ID: 1}}, pagination.PaginationParams{Page: 1, PageSize: 20}), 1)
}
