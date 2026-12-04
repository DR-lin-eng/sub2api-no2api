package service

import (
	"bufio"
	"context"
	"io"
	"sync/atomic"
	"time"
)

// 统一的上游 SSE 读取泵。
//
// 各网关流式路径都需要「独立 goroutine 读上游 + channel 交付 + 主循环 select
// keepalive/超时」的结构。本文件把该结构收敛为 sseStreamPump，并强制 scanner
// 初始缓冲来自 sseScannerBuf64KPool：
//
//   - 缓冲由泵 goroutine 持有，goroutine 退出（EOF、读错误或 stop 后解除阻塞）
//     时才归还，因此 stop 之后仍阻塞在 Read 上的 scanner 不会与下一个租用者
//     共享底层数组。
//   - 池元素是定长 *[64K]byte：超长行触发的扩容缓冲归 bufio.Scanner 私有，
//     随 scanner 一起被 GC，永远不会进入池，池内不会常驻超大 buffer。
//   - 交付的事件只携带 scanner.Text() 等已拷贝的数据，不得引用 scanner.Bytes()。

const sseStreamPumpDefaultQueueSize = 16

// sseScanSource 是泵可驱动的行扫描源（*bufio.Scanner 及其包装）。
type sseScanSource interface {
	Scan() bool
	Err() error
}

// sseLineEvent 是行泵交付的单次读取结果。
type sseLineEvent struct {
	line string
	err  error
}

// sseScannerLease 表示函数对池化 scanner 缓冲的所有权。同步读取路径
// defer release()；改走泵路径时用 take() 把所有权移交给泵 goroutine，
// 之后 release() 为 no-op。仅限创建它的 goroutine 使用。
type sseScannerLease struct {
	buf *sseScannerBuf64K
}

func (l *sseScannerLease) release() {
	if l == nil || l.buf == nil {
		return
	}
	putSSEScannerBuf64K(l.buf)
	l.buf = nil
}

func (l *sseScannerLease) take() *sseScannerBuf64K {
	if l == nil {
		return nil
	}
	buf := l.buf
	l.buf = nil
	return buf
}

// newPooledSSEScanner 构造以池化 64K 缓冲为初始缓冲的行扫描器。调用方必须
// 把返回的缓冲交给 startSSEStreamPump/startSSELinePump，或在 scanner 不再
// 使用后 putSSEScannerBuf64K。
func newPooledSSEScanner(r io.Reader, maxLineSize int) (*bufio.Scanner, *sseScannerBuf64K) {
	if maxLineSize <= 0 {
		maxLineSize = defaultMaxLineSize
	}
	scanner := bufio.NewScanner(r)
	scanBuf := getSSEScannerBuf64K()
	scanner.Buffer(scanBuf[:0:min(len(scanBuf), maxLineSize)], maxLineSize)
	return scanner, scanBuf
}

// newLeasedSSEScanner 同 newPooledSSEScanner，但以 lease 形式返回缓冲所有权。
func newLeasedSSEScanner(r io.Reader, maxLineSize int) (*bufio.Scanner, *sseScannerLease) {
	scanner, scanBuf := newPooledSSEScanner(r, maxLineSize)
	return scanner, &sseScannerLease{buf: scanBuf}
}

// sseStreamPumpConfig 描述一次泵送。
type sseStreamPumpConfig[S sseScanSource, T any] struct {
	// source 是被泵送的扫描源。
	source S
	// scanBuf 是 source 底层 scanner 使用的池化缓冲，泵 goroutine 退出时归还。
	scanBuf *sseScannerBuf64K
	// queueSize 是事件队列容量，负数使用默认值。
	queueSize int
	// trackReadTime 供按上游读间隔计时的调用方使用。
	trackReadTime bool
	// event 在每次 Scan 成功后构造事件，必须拷贝所需数据。
	event func(source S) T
	// errEvent 把扫描错误包装为事件。
	errEvent func(err error) T
	// send 可选：自定义入队（背压、逐事件确认等）。返回 false 表示泵应退出。
	// 实现必须在 ctx 取消后及时返回。
	send func(ctx context.Context, events chan<- T, ev T) bool
}

// sseStreamPump 在独立 goroutine 中读取上游并通过 events 交付。
type sseStreamPump[T any] struct {
	// events 在上游结束（或泵停止）后关闭。
	events <-chan T
	// stop 可重复调用。已阻塞的上游 Read 仍由调用方关闭 Body 解除。
	stop   context.CancelFunc
	readAt atomic.Int64
}

// startSSEStreamPump 启动泵 goroutine；调用方 defer pump.stop()。
func startSSEStreamPump[S sseScanSource, T any](cfg sseStreamPumpConfig[S, T]) *sseStreamPump[T] {
	// 下游断开后，调用方可能仍需从上游读取最终用量。
	ctx, stop := context.WithCancel(context.Background())
	done := ctx.Done()
	queueSize := cfg.queueSize
	if queueSize < 0 {
		queueSize = sseStreamPumpDefaultQueueSize
	}
	events := make(chan T, queueSize)
	p := &sseStreamPump[T]{events: events, stop: stop}
	if cfg.trackReadTime {
		p.readAt.Store(time.Now().UnixNano())
	}
	send := func(ev T) bool {
		if cfg.send != nil {
			return cfg.send(ctx, events, ev)
		}
		return sendSSEStreamPumpEvent(events, done, ev)
	}
	go func() {
		defer close(events)
		defer putSSEScannerBuf64K(cfg.scanBuf)
		for {
			select {
			case <-done:
				return
			default:
			}
			if !cfg.source.Scan() {
				break
			}
			if cfg.trackReadTime {
				p.readAt.Store(time.Now().UnixNano())
			}
			if !send(cfg.event(cfg.source)) {
				return
			}
		}
		if err := cfg.source.Err(); err != nil {
			_ = send(cfg.errEvent(err))
		}
	}()
	return p
}

func sendSSEStreamPumpEvent[T any](events chan<- T, done <-chan struct{}, ev T) bool {
	select {
	case events <- ev:
		return true
	case <-done:
		return false
	}
}

// lastReadAt 返回最近一次成功读到上游数据的时间（UnixNano）。
func (p *sseStreamPump[T]) lastReadAt() int64 {
	return p.readAt.Load()
}

// startSSELinePump 以默认队列泵送 scanner 的文本行。
func startSSELinePump(scanner *bufio.Scanner, scanBuf *sseScannerBuf64K, trackReadTime bool) *sseStreamPump[sseLineEvent] {
	return startSSEStreamPump(sseStreamPumpConfig[*bufio.Scanner, sseLineEvent]{
		source:        scanner,
		scanBuf:       scanBuf,
		queueSize:     sseStreamPumpDefaultQueueSize,
		trackReadTime: trackReadTime,
		event:         func(s *bufio.Scanner) sseLineEvent { return sseLineEvent{line: s.Text()} },
		errEvent:      func(err error) sseLineEvent { return sseLineEvent{err: err} },
	})
}
