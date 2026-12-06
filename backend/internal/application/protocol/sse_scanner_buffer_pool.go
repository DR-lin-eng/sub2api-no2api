package protocol

import (
	"sync"
)

const SseScannerBuf64KSize = 64 * 1024

// sseScannerBuf64K 是定长数组：scanner 遇超长行扩容出的缓冲不属于该类型，
// 无法归还入池，池内单元素恒为 64K 且不含指针。
type SseScannerBuf64K [SseScannerBuf64KSize]byte

var sseScannerBuf64KPool = sync.Pool{
	New: func() any {
		return new(SseScannerBuf64K)
	},
}

func GetSSEScannerBuf64K() *SseScannerBuf64K {
	v := sseScannerBuf64KPool.Get()
	buf, ok := v.(*SseScannerBuf64K)
	if !ok || buf == nil {
		return new(SseScannerBuf64K)
	}
	return buf
}

func PutSSEScannerBuf64K(buf *SseScannerBuf64K) {
	if buf == nil {
		return
	}
	sseScannerBuf64KPool.Put(buf)
}
