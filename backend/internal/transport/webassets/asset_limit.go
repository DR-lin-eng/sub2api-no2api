//go:build embed

package web

import (
	"io/fs"
	"time"

	"golang.org/x/time/rate"
)

// Apply an optional per-process admission budget before any response bytes
// are sent. Reject overload without tying up goroutines in a waiting queue.
type localAssetLimit struct {
	slots chan struct{}
	bytes *rate.Limiter
}

// ConfigureLocalAssetLimits runs during router setup, before serving requests.
// Only the normal embedded asset server participates. Setup must remain usable.
func (s *FrontendServer) ConfigureLocalAssetLimits(kibPerSecond, maxInflight int) {
	if kibPerSecond <= 0 && maxInflight <= 0 {
		return
	}
	limit := &localAssetLimit{}
	if maxInflight > 0 {
		limit.slots = make(chan struct{}, maxInflight)
	}
	if kibPerSecond > 0 {
		perSecond := kibPerSecond * 1024
		// Allow a complete cold start even when the steady rate is low.
		burst := max(2<<20, perSecond)
		if entries, err := fs.ReadDir(s.distFS, "assets"); err == nil {
			for _, file := range entries {
				if info, err := file.Info(); err == nil && info.Size() > int64(burst) {
					burst = int(info.Size())
				}
			}
		}
		limit.bytes = rate.NewLimiter(rate.Limit(perSecond), burst)
	}
	s.localLimit = limit
}

func (l *localAssetLimit) acquire(dist fs.FS, path string) bool {
	if l.slots != nil {
		select {
		case l.slots <- struct{}{}:
		default:
			return false
		}
	}
	if l.bytes != nil {
		info, err := fs.Stat(dist, path)
		if err != nil || !l.bytes.AllowN(time.Now(), int(info.Size())) {
			l.release()
			return false
		}
	}
	return true
}

func (l *localAssetLimit) release() {
	if l.slots != nil {
		<-l.slots
	}
}
