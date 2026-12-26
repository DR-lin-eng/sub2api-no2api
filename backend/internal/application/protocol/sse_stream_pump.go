package protocol

import (
	"bufio"
	"context"
	"errors"
	"io"
	"log/slog"
	"runtime/debug"
	"sync/atomic"
	"time"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
)

const SseStreamPumpDefaultQueueSize = 16

var ErrSSEReaderPanic = errors.New("SSE reader panicked")

// sseScanSource 是泵可驱动的行扫描源（*bufio.Scanner 及其包装）。
type sseScanSource interface {
	Scan() bool
	Err() error
}

// sseLineEvent 是行泵交付的单次读取结果。
type SseLineEvent struct {
	Line string `json:"-" yaml:"-"`
	Err  error  `json:"-" yaml:"-"`
}

// newPooledSSEScanner 构造以池化 64K 缓冲为初始缓冲的行扫描器。调用方必须
// 把返回的缓冲交给 startSSEStreamPump/startSSELinePump，或在 scanner 不再
// 使用后 putSSEScannerBuf64K。
func NewPooledSSEScanner(r io.Reader, maxLineSize int) (*bufio.Scanner, *SseScannerBuf64K) {
	if maxLineSize <= 0 {
		maxLineSize = appbilling.DefaultMaxLineSize
	}
	scanner := bufio.NewScanner(r)
	scanBuf := GetSSEScannerBuf64K()
	scanner.Buffer(scanBuf[:0:min(len(scanBuf), maxLineSize)], maxLineSize)
	return scanner, scanBuf
}

// sseStreamPumpConfig 描述一次泵送。
type SseStreamPumpConfig[S sseScanSource, T any] struct {
	// source 是被泵送的扫描源。
	Source S `json:"-" yaml:"-"`
	// scanBuf 是 source 底层 scanner 使用的池化缓冲，泵 goroutine 退出时归还。
	ScanBuf *SseScannerBuf64K `json:"-" yaml:"-"`
	// queueSize 是事件队列容量，负数使用默认值。
	QueueSize int `json:"-" yaml:"-"`
	// trackReadTime 供按上游读间隔计时的调用方使用。
	TrackReadTime bool `json:"-" yaml:"-"`
	// FilterNoopBlankLines keeps event boundaries and drops empty events.
	// Source must expose Bytes() []byte when this option is enabled.
	FilterNoopBlankLines bool `json:"-" yaml:"-"`
	// event 在每次 Scan 成功后构造事件，必须拷贝所需数据。
	Event func(source S) T `json:"-" yaml:"-"`
	// errEvent 把扫描错误包装为事件。
	ErrEvent func(err error) T `json:"-" yaml:"-"`
	// send 可选：自定义入队（背压、逐事件确认等）。返回 false 表示泵应退出。
	// 实现必须在 ctx 取消后及时返回。
	Send func(ctx context.Context, events chan<- T, ev T) bool `json:"-" yaml:"-"`
}

// sseStreamPump 在独立 goroutine 中读取上游并通过 events 交付。
type SseStreamPump[T any] struct {
	// events 在上游结束（或泵停止）后关闭。
	events <-chan T
	// stop 可重复调用。已阻塞的上游 Read 仍由调用方关闭 Body 解除。
	stop   context.CancelFunc `json:"-" yaml:"-"`
	readAt atomic.Int64
	// sourceReadAt includes bytes consumed by a source that filters lines
	// internally and can still be blocked inside Scan.
	sourceReadAt func() int64
}

// startSSEStreamPump 启动泵 goroutine；调用方 defer pump.stop()。
func StartSSEStreamPump[S sseScanSource, T any](cfg SseStreamPumpConfig[S, T]) *SseStreamPump[T] {
	// 下游断开后，调用方可能仍需从上游读取最终用量。
	ctx, stop := context.WithCancel(context.Background())
	done := ctx.Done()
	queueSize := cfg.QueueSize
	if queueSize < 0 {
		queueSize = SseStreamPumpDefaultQueueSize
	}
	events := make(chan T, queueSize)
	p := &SseStreamPump[T]{events: events, stop: stop}
	if cfg.TrackReadTime {
		p.readAt.Store(time.Now().UnixNano())
		if activity, ok := any(cfg.Source).(interface{ LastReadAt() int64 }); ok {
			p.sourceReadAt = activity.LastReadAt
			if tracking, ok := any(cfg.Source).(interface{ EnableReadTimeTracking() }); ok {
				tracking.EnableReadTimeTracking()
			}
		}
	}
	var lineSource interface{ Bytes() []byte }
	if cfg.FilterNoopBlankLines {
		lineSource, _ = any(cfg.Source).(interface{ Bytes() []byte })
	}
	send := func(ev T) bool {
		if cfg.Send != nil {
			return cfg.Send(ctx, events, ev)
		}
		return SendSSEStreamPumpEvent(events, done, ev)
	}
	go func() {
		var lineFilter SSENoopBlankLineFilter
		defer close(events)
		defer PutSSEScannerBuf64K(cfg.ScanBuf)
		defer func() {
			if recover() != nil {
				slog.Error("sse_reader_panic", "stack", string(debug.Stack()))
				_ = send(cfg.ErrEvent(ErrSSEReaderPanic))
			}
		}()
		for {
			select {
			case <-done:
				return
			default:
			}
			if !cfg.Source.Scan() {
				break
			}
			if cfg.TrackReadTime && p.sourceReadAt == nil {
				p.readAt.Store(time.Now().UnixNano())
			}
			if lineSource != nil && !lineFilter.KeepLine(lineSource.Bytes()) {
				continue
			}
			if !send(cfg.Event(cfg.Source)) {
				return
			}
		}
		if err := cfg.Source.Err(); err != nil {
			_ = send(cfg.ErrEvent(err))
		}
	}()
	return p
}

func SendSSEStreamPumpEvent[T any](events chan<- T, done <-chan struct{}, ev T) bool {
	select {
	case events <- ev:
		return true
	case <-done:
		return false
	}
}

// lastReadAt 返回最近一次成功读到上游数据的时间（UnixNano）。
func (p *SseStreamPump[T]) LastReadAt() int64 {
	readAt := p.readAt.Load()
	if p.sourceReadAt != nil {
		readAt = max(readAt, p.sourceReadAt())
	}
	return readAt
}

// startSSELinePump 以默认队列泵送 scanner 的文本行。
func StartSSELinePump(scanner *bufio.Scanner, scanBuf *SseScannerBuf64K, trackReadTime bool) *SseStreamPump[SseLineEvent] {
	return StartSSEStreamPump(SseStreamPumpConfig[*bufio.Scanner, SseLineEvent]{
		Source:               scanner,
		ScanBuf:              scanBuf,
		QueueSize:            SseStreamPumpDefaultQueueSize,
		TrackReadTime:        trackReadTime,
		FilterNoopBlankLines: true,
		Event:                func(s *bufio.Scanner) SseLineEvent { return SseLineEvent{Line: s.Text()} },
		ErrEvent:             func(err error) SseLineEvent { return SseLineEvent{Err: err} },
	})
}

// Events returns the same receive-only event stream owned by the pump.
func (p *SseStreamPump[T]) Events() <-chan T { return p.events }

func (p *SseStreamPump[T]) Stop() { p.stop() }
