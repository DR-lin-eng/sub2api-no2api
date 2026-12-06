package gateway

import (
	"bufio"
	"io"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
)

// sseScannerLease 表示函数对池化 scanner 缓冲的所有权。同步读取路径
// defer release()；改走泵路径时用 take() 把所有权移交给泵 goroutine，
// 之后 release() 为 no-op。仅限创建它的 goroutine 使用。
type sseScannerLease struct {
	buf *gatewayprotocol.SseScannerBuf64K
}

func (l *sseScannerLease) release() {
	if l == nil || l.buf == nil {
		return
	}
	gatewayprotocol.PutSSEScannerBuf64K(l.buf)
	l.buf = nil
}

func (l *sseScannerLease) take() *gatewayprotocol.SseScannerBuf64K {
	if l == nil {
		return nil
	}
	buf := l.buf
	l.buf = nil
	return buf
}

// newLeasedSSEScanner 同 newPooledSSEScanner，但以 lease 形式返回缓冲所有权。
func newLeasedSSEScanner(r io.Reader, maxLineSize int) (*bufio.Scanner, *sseScannerLease) {
	scanner, scanBuf := gatewayprotocol.NewPooledSSEScanner(r, maxLineSize)
	return scanner, &sseScannerLease{buf: scanBuf}
}
