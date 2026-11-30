//go:build unit

package repository

import (
	"sort"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/service"
	"github.com/stretchr/testify/require"
)

func TestRedeemHistoryNewerFirstBreaksTiesByID(t *testing.T) {
	now := time.Now()
	older := now.Add(-time.Minute)
	codes := []service.RedeemCode{
		{ID: 1, UsedAt: &now},
		{ID: 9},
		{ID: 3, UsedAt: &older},
		{ID: 2, UsedAt: &now},
		{ID: 8},
	}
	sort.SliceStable(codes, func(i, j int) bool { return redeemHistoryNewerFirst(codes[i], codes[j]) })
	ids := make([]int64, 0, len(codes))
	for _, code := range codes {
		ids = append(ids, code.ID)
	}
	require.Equal(t, []int64{2, 1, 3, 9, 8}, ids)
}
