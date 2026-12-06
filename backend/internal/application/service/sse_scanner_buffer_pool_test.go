package service

import (
	"testing"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/stretchr/testify/require"
)

func TestSSEScannerBuf64KPool_GetPutDoesNotPanic(t *testing.T) {
	buf := gatewayprotocol.GetSSEScannerBuf64K()
	require.NotNil(t, buf)
	require.Equal(t, gatewayprotocol.SseScannerBuf64KSize, len(buf[:]))

	buf[0] = 1
	gatewayprotocol.PutSSEScannerBuf64K(buf)

	// 允许传入 nil，确保不会 panic
	gatewayprotocol.PutSSEScannerBuf64K(nil)
}
