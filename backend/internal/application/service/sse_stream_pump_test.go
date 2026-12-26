//go:build unit

package service

import (
	"bufio"
	"context"
	"errors"
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/stretchr/testify/require"
)

func drainSSELinePump(t *testing.T, pump *gatewayprotocol.SseStreamPump[gatewayprotocol.SseLineEvent]) ([]string, error) {
	t.Helper()
	var lines []string
	for {
		select {
		case ev, ok := <-pump.Events():
			if !ok {
				return lines, nil
			}
			if ev.Err != nil {
				return lines, ev.Err
			}
			lines = append(lines, ev.Line)
		case <-time.After(5 * time.Second):
			t.Fatal("pump did not finish")
		}
	}
}

func TestSSELinePump_DeliversLinesInOrderAndClosesOnEOF(t *testing.T) {
	scanner, scanBuf := gatewayprotocol.NewPooledSSEScanner(strings.NewReader("data: a\n\ndata: b\n"), 0)
	before := time.Now().UnixNano()
	pump := gatewayprotocol.StartSSELinePump(scanner, scanBuf, true)
	defer pump.Stop()

	lines, err := drainSSELinePump(t, pump)
	require.NoError(t, err)
	require.Equal(t, []string{"data: a", "", "data: b"}, lines)
	require.GreaterOrEqual(t, pump.LastReadAt(), before)
}

func TestSSELinePump_DropsStandaloneNewlineKeepalives(t *testing.T) {
	input := "\n\n" +
		"data: first\n\n\n" +
		": comment heartbeat\n\n\n" +
		"data: second\r\n\r\n\r\n"
	scanner, scanBuf := gatewayprotocol.NewPooledSSEScanner(strings.NewReader(input), 0)
	pump := gatewayprotocol.StartSSELinePump(scanner, scanBuf, false)
	defer pump.Stop()

	lines, err := drainSSELinePump(t, pump)
	require.NoError(t, err)
	require.Equal(t, []string{
		"data: first", "",
		": comment heartbeat", "",
		"data: second", "",
	}, lines)
}

func TestSSELinePump_GrowsPastPooledBufferWithoutCorruptingLines(t *testing.T) {
	long := strings.Repeat("x", 3*gatewayprotocol.SseScannerBuf64KSize)
	scanner, scanBuf := gatewayprotocol.NewPooledSSEScanner(strings.NewReader("short\n"+long+"\ntail\n"), 4*gatewayprotocol.SseScannerBuf64KSize)
	pump := gatewayprotocol.StartSSELinePump(scanner, scanBuf, false)
	defer pump.Stop()

	lines, err := drainSSELinePump(t, pump)
	require.NoError(t, err)
	require.Equal(t, []string{"short", long, "tail"}, lines)
}

func TestSSELinePump_ReportsLineTooLong(t *testing.T) {
	for _, limit := range []int{256, gatewayprotocol.SseScannerBuf64KSize} {
		scanner, scanBuf := gatewayprotocol.NewPooledSSEScanner(strings.NewReader(strings.Repeat("x", 2*limit)+"\n"), limit)
		pump := gatewayprotocol.StartSSELinePump(scanner, scanBuf, false)
		defer pump.Stop()

		_, err := drainSSELinePump(t, pump)
		require.ErrorIs(t, err, bufio.ErrTooLong)
		_, ok := <-pump.Events()
		require.False(t, ok)
	}
}

func TestSSELinePump_StopUnblocksPendingSendAndIsIdempotent(t *testing.T) {
	// 超过队列容量的行数，且消费者不读取：泵必须在 stop 后退出。
	scanner, scanBuf := gatewayprotocol.NewPooledSSEScanner(strings.NewReader(strings.Repeat("line\n", 4*gatewayprotocol.SseStreamPumpDefaultQueueSize)), 0)
	pump := gatewayprotocol.StartSSELinePump(scanner, scanBuf, false)
	pump.Stop()
	pump.Stop()

	deadline := time.After(5 * time.Second)
	for {
		select {
		case _, ok := <-pump.Events():
			if !ok {
				return
			}
		case <-deadline:
			t.Fatal("pump goroutine did not exit after stop")
		}
	}
}

func TestSSELinePump_StopWhileBlockedInReadExitsAfterBodyClose(t *testing.T) {
	pr, pw := io.Pipe()
	scanner, scanBuf := gatewayprotocol.NewPooledSSEScanner(pr, 0)
	pump := gatewayprotocol.StartSSELinePump(scanner, scanBuf, false)

	_, err := pw.Write([]byte("data: 1\n"))
	require.NoError(t, err)
	ev := <-pump.Events()
	require.Equal(t, "data: 1", ev.Line)

	pump.Stop()
	require.NoError(t, pr.CloseWithError(errors.New("body closed")))
	deadline := time.After(5 * time.Second)
	for {
		select {
		case _, ok := <-pump.Events():
			if !ok {
				return
			}
		case <-deadline:
			t.Fatal("pump goroutine did not exit after body close")
		}
	}
}

func TestSSEStreamPump_CustomEventAndSendHook(t *testing.T) {
	type numbered struct {
		n    int
		line string
		err  error
	}
	scanner, scanBuf := gatewayprotocol.NewPooledSSEScanner(strings.NewReader("a\nb\nc\n"), 0)
	n := 0
	var sent []string
	pump := gatewayprotocol.StartSSEStreamPump(gatewayprotocol.SseStreamPumpConfig[*bufio.Scanner, numbered]{
		Source:    scanner,
		ScanBuf:   scanBuf,
		QueueSize: 0,
		Event: func(s *bufio.Scanner) numbered {
			n++
			return numbered{n: n, line: s.Text()}
		},
		ErrEvent: func(err error) numbered { return numbered{err: err} },
		Send: func(ctx context.Context, events chan<- numbered, ev numbered) bool {
			sent = append(sent, ev.line)
			return gatewayprotocol.SendSSEStreamPumpEvent(events, ctx.Done(), ev)
		},
	})
	defer pump.Stop()

	var got []numbered
	for ev := range pump.Events() {
		got = append(got, ev)
	}
	require.Equal(t, []numbered{{n: 1, line: "a"}, {n: 2, line: "b"}, {n: 3, line: "c"}}, got)
	require.Equal(t, []string{"a", "b", "c"}, sent)
}

func TestSSEStreamPump_StopCancelsSendBeforeNextScan(t *testing.T) {
	scanner, scanBuf := gatewayprotocol.NewPooledSSEScanner(strings.NewReader("a\nb\n"), 0)
	sending := make(chan struct{})
	var lines []string
	pump := gatewayprotocol.StartSSEStreamPump(gatewayprotocol.SseStreamPumpConfig[*bufio.Scanner, string]{
		Source: scanner, ScanBuf: scanBuf,
		Event: (*bufio.Scanner).Text,
		Send: func(ctx context.Context, _ chan<- string, line string) bool {
			lines = append(lines, line)
			if len(lines) == 1 {
				close(sending)
				<-ctx.Done()
				// A ready send may still succeed when cancellation arrives.
				return true
			}
			return false
		},
	})
	defer pump.Stop()
	select {
	case <-sending:
	case <-time.After(5 * time.Second):
		t.Fatal("pump did not reach the send")
	}
	pump.Stop()
	select {
	case _, ok := <-pump.Events():
		require.False(t, ok)
	case <-time.After(5 * time.Second):
		t.Fatal("pump still blocked after stop")
	}
	require.Equal(t, []string{"a"}, lines)
}

// 并发泵共享缓冲池时不得串行：每条流只能看到自己的数据（-race 下同时校验
// 缓冲归还时机）。
func TestSSELinePump_ConcurrentStreamsDoNotShareBuffers(t *testing.T) {
	const streams = 64
	const linesPerStream = 200
	var wg sync.WaitGroup
	errs := make(chan error, streams)
	for i := 0; i < streams; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			want := strings.Repeat(string(rune('a'+id%26)), 512+id)
			scanner, scanBuf := gatewayprotocol.NewPooledSSEScanner(strings.NewReader(strings.Repeat(want+"\n", linesPerStream)), 0)
			pump := gatewayprotocol.StartSSELinePump(scanner, scanBuf, false)
			defer pump.Stop()
			count := 0
			for ev := range pump.Events() {
				if ev.Err != nil || ev.Line != want {
					errs <- errors.New("stream observed foreign or corrupted line")
					return
				}
				count++
			}
			if count != linesPerStream {
				errs <- errors.New("stream lost lines")
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		require.NoError(t, err)
	}
}

func BenchmarkSSELinePump(b *testing.B) {
	for _, test := range []struct {
		name          string
		trackReadTime bool
	}{
		{name: "Untimed"},
		{name: "Timed", trackReadTime: true},
	} {
		b.Run(test.name, func(b *testing.B) {
			benchmarkSSELinePump(b, test.trackReadTime)
		})
	}
}

func benchmarkSSELinePump(b *testing.B, trackReadTime bool) {
	payload := strings.Repeat("data: {\"type\":\"content_block_delta\",\"delta\":{\"text\":\"hello\"}}\n\n", 64)
	b.ReportAllocs()
	b.SetBytes(int64(len(payload)))
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			scanner, scanBuf := gatewayprotocol.NewPooledSSEScanner(strings.NewReader(payload), 0)
			pump := gatewayprotocol.StartSSELinePump(scanner, scanBuf, trackReadTime)
			for range pump.Events() {
			}
			pump.Stop()
		}
	})
}

func BenchmarkSSELinePumpBaseline(b *testing.B) {
	b.Run("UnpooledTimed", func(b *testing.B) { benchmarkSSELinePumpBaseline(b, false, true) })
	b.Run("PooledTimed", func(b *testing.B) { benchmarkSSELinePumpBaseline(b, true, true) })
	b.Run("PooledUntimed", func(b *testing.B) { benchmarkSSELinePumpBaseline(b, true, false) })
}

func benchmarkSSELinePumpBaseline(b *testing.B, pooled, trackReadTime bool) {
	payload := strings.Repeat("data: {\"type\":\"content_block_delta\",\"delta\":{\"text\":\"hello\"}}\n\n", 64)
	b.ReportAllocs()
	b.SetBytes(int64(len(payload)))
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			scanner := bufio.NewScanner(strings.NewReader(payload))
			var scanBuf *gatewayprotocol.SseScannerBuf64K
			if pooled {
				scanBuf = gatewayprotocol.GetSSEScannerBuf64K()
				scanner.Buffer(scanBuf[:0], appbilling.DefaultMaxLineSize)
			} else {
				scanner.Buffer(make([]byte, 0, gatewayprotocol.SseScannerBuf64KSize), appbilling.DefaultMaxLineSize)
			}
			events := make(chan gatewayprotocol.SseLineEvent, gatewayprotocol.SseStreamPumpDefaultQueueSize)
			done := make(chan struct{})
			var readAt atomic.Int64
			if trackReadTime {
				readAt.Store(time.Now().UnixNano())
			}
			go func() {
				defer gatewayprotocol.PutSSEScannerBuf64K(scanBuf)
				defer close(events)
				for scanner.Scan() {
					if trackReadTime {
						readAt.Store(time.Now().UnixNano())
					}
					if !gatewayprotocol.SendSSEStreamPumpEvent(events, done, gatewayprotocol.SseLineEvent{Line: scanner.Text()}) {
						return
					}
				}
				if err := scanner.Err(); err != nil {
					_ = gatewayprotocol.SendSSEStreamPumpEvent(events, done, gatewayprotocol.SseLineEvent{Err: err})
				}
			}()
			for range events {
			}
			close(done)
		}
	})
}
