package protocol

import (
	"context"
	"sync"
	"time"
)

type SingleAccountRetryProbeContextKey struct{}

// singleAccountRetryProbe 在首次需要时判定是否进入单账号退避重试模式，同一请求内至多判定一次。
type SingleAccountRetryProbe struct {
	once   sync.Once
	check  func(ctx context.Context) bool `json:"-" yaml:"-"`
	result bool
}

func SingleAccountRetryProbeResult(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	probe, _ := ctx.Value(SingleAccountRetryProbeContextKey{}).(*SingleAccountRetryProbe)
	if probe == nil {
		return false
	}
	// 判定结果在整个请求内复用，不能因调用时 ctx 已取消而被记成 false。
	probe.once.Do(func() {
		probeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		defer cancel()
		probe.result = probe.check(probeCtx)
	})
	return probe.result
}

func WithSingleAccountRetryProbe(ctx context.Context, check func(ctx context.Context) bool) context.Context {
	if ctx == nil || check == nil {
		return ctx
	}
	return context.WithValue(ctx, SingleAccountRetryProbeContextKey{}, &SingleAccountRetryProbe{check: check})
}
