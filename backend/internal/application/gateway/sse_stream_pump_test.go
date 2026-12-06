//go:build unit

package gateway

import (
	"strings"
	"testing"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/stretchr/testify/require"
)

func TestSSEScannerLease_ReleaseAfterTakeIsNoop(t *testing.T) {
	_, lease := newLeasedSSEScanner(strings.NewReader(""), 0)
	buf := lease.take()
	require.NotNil(t, buf)
	require.Nil(t, lease.take())
	lease.release()
	gatewayprotocol.PutSSEScannerBuf64K(buf)

	_, lease = newLeasedSSEScanner(strings.NewReader(""), 0)
	lease.release()
	lease.release()
	require.Nil(t, lease.buf)

	var nilLease *sseScannerLease
	nilLease.release()
	require.Nil(t, nilLease.take())
}
