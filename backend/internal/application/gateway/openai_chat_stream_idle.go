package gateway

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"io"
	"time"
)

type chatStreamReadGuard struct {
	watchdog *anthropicCompatReadWatchdog
	reader   io.Reader
}

func guardChatStreamReads(body io.ReadCloser, reader io.Reader, cfg *config.Config) (io.Reader, *anthropicCompatReadWatchdog) {
	if cfg == nil || cfg.Gateway.StreamDataIntervalTimeout <= 0 {
		return reader, nil
	}
	watchdog := &anthropicCompatReadWatchdog{body: body, interval: time.Duration(cfg.Gateway.StreamDataIntervalTimeout) * time.Second}
	return chatStreamReadGuard{watchdog, reader}, watchdog
}
func (r chatStreamReadGuard) Read(p []byte) (int, error) {
	r.watchdog.beginRead()
	n, err := r.reader.Read(p)
	r.watchdog.endRead()
	return n, err
}
