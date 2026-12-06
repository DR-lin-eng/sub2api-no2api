package openaiws

import (
	"context"
	"time"

	coderws "github.com/coder/websocket"
)

func StartOpenAIWSIngressClientPing(ctx context.Context, clientConn *coderws.Conn, interval time.Duration) func() {
	if clientConn == nil || interval <= 0 {
		return func() {}
	}
	pingCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-pingCtx.Done():
				return
			case <-ticker.C:
				onePingCtx, onePingCancel := context.WithTimeout(pingCtx, 5*time.Second)
				_ = clientConn.Ping(onePingCtx)
				onePingCancel()
			}
		}
	}()
	return func() {
		cancel()
		<-done
	}
}
