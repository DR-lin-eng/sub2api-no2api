package billing

import (
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/stretchr/testify/require"
)

func TestRequestTypeCyberBlocked(t *testing.T) {
	require.True(t, domain.RequestTypeCyberBlocked.IsValid())
	require.Equal(t, "cyber", domain.RequestTypeCyberBlocked.String())

	rt, err := ParseUsageRequestType("cyber")
	require.NoError(t, err)
	require.Equal(t, domain.RequestTypeCyberBlocked, rt)

	// 显式 cyber 被 EffectiveRequestType 保留（不被 legacy 推导覆盖）
	u := &domain.UsageLog{RequestType: domain.RequestTypeCyberBlocked, Stream: true}
	require.Equal(t, domain.RequestTypeCyberBlocked, u.EffectiveRequestType())

	// Sync 保留 cyber 且不覆盖真实 stream
	u.SyncRequestTypeAndLegacyFields()
	require.Equal(t, domain.RequestTypeCyberBlocked, u.RequestType)
	require.True(t, u.Stream, "cyber 不应覆盖真实 stream 字段")
}
