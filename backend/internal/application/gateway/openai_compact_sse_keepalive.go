package gateway

import (
	"bufio"
	"errors"
	"net"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gin-gonic/gin"
)

// openAICompactSSEKeepaliveKey 存放 body-signal compact 请求的下游 SSE 心跳器。
const openAICompactSSEKeepaliveKey = "openai_compact_sse_keepalive"

// openAICompactSSEKeepaliveAccountingKey 跨单次请求内的多次心跳启停（如换号重试）累计已写出的注释字节数与提交状态。
const openAICompactSSEKeepaliveAccountingKey = "openai_compact_sse_keepalive_accounting"

type openAICompactSSEKeepaliveAccounting struct {
	bytes     atomic.Int64
	committed atomic.Bool
	lastBeat  atomic.Int64 // Unix nanoseconds, shared with the header/body loops.
}

func getOrCreateOpenAICompactSSEKeepaliveAccounting(c *gin.Context) *openAICompactSSEKeepaliveAccounting {
	if c == nil {
		return &openAICompactSSEKeepaliveAccounting{}
	}
	if value, ok := c.Get(openAICompactSSEKeepaliveAccountingKey); ok {
		if acc, valid := value.(*openAICompactSSEKeepaliveAccounting); valid && acc != nil {
			return acc
		}
	}
	acc := &openAICompactSSEKeepaliveAccounting{}
	c.Set(openAICompactSSEKeepaliveAccountingKey, acc)
	return acc
}

func getOpenAICompactSSEKeepaliveAccounting(c *gin.Context) *openAICompactSSEKeepaliveAccounting {
	if c == nil {
		return nil
	}
	if value, ok := c.Get(openAICompactSSEKeepaliveAccountingKey); ok {
		if acc, valid := value.(*openAICompactSSEKeepaliveAccounting); valid {
			return acc
		}
	}
	return nil
}

// openAICompactSSEKeepalive 在 compact 上游 unary 等待期间向下游写 SSE 注释行
// 心跳。上游 /responses/compact 在模型处理期间不发送任何字节（大上下文可长达
// 数分钟），下游若经过反向代理（Nginx/Cloudflare Tunnel 等），零字节静默会触发
// 代理的空闲/读超时并掐断连接，Codex 只会盲目重连并重复消耗上游 compact
// 配额（#3887）。SSE 注释行在 eventsource 解析层被直接忽略，不会进入客户端
// 事件流。
//
// 常规首拍延迟一个 interval，确认容量不足并进入恢复时可提前发送。硬错误（鉴权/参数/限流）通常在此之前返回，仍走
// 原 JSON+状态码链路（Codex 按 HTTP 状态码重试）；首拍之后状态码固化为 200，
// 后续错误由写回方降级为 response.failed 流内终止事件。
type openAICompactSSEKeepalive struct {
	mu      sync.Mutex
	writer  gin.ResponseWriter
	started bool
	stopped bool
	// bytes 是本轮心跳实例写出的注释字节数；跨重试累计字节存放在 accounting。
	bytes      int
	accounting *openAICompactSSEKeepaliveAccounting
	stop       chan struct{}
}

func (k *openAICompactSSEKeepalive) isStopped() bool {
	if k == nil {
		return true
	}
	k.mu.Lock()
	stopped := k.stopped
	k.mu.Unlock()
	return stopped
}

// StartOpenAICompactSSEKeepalive 为已标记 body-signal 客户端流式的 compact
// 请求启动下游心跳，返回幂等的停止函数。interval<=0 或请求未标记时为 no-op。
//
// 同时把 c.Writer 替换为 openAICompactKeepaliveWriter：请求 goroutine 的任何
// 响应构造都会先在心跳互斥锁下停拍，未被显式拦截的写回路径（如 Forward
// 内部的本地拒绝）也不会与心跳 goroutine 产生数据竞争或字节交错。
func StartOpenAICompactSSEKeepalive(c *gin.Context, interval time.Duration) func() {
	if c == nil || c.Writer == nil || interval <= 0 || !openAICompactClientWantsStream(c) {
		return func() {}
	}
	return startOpenAIStartupSSEKeepalive(c, interval, false)
}

// StartOpenAIResponsesSSEKeepalive protects validated streaming Responses
// requests while admission, account selection or token refresh is still pending.
// The first delayed comment commits only transport output, so safe failover and
// the existing protocol-aware error paths remain available. Response construction
// stops the timer under the writer lock before taking over the response.
func StartOpenAIResponsesSSEKeepalive(c *gin.Context, interval time.Duration) func() {
	if c == nil || c.Writer == nil || interval <= 0 || OpenAICompactKeepaliveAdjustedWrittenSize(c) >= 0 {
		return func() {}
	}
	return startOpenAIStartupSSEKeepalive(c, interval, false)
}

// StartOpenAICapacityRetryKeepalive covers backoff and account selection after
// the previous attempt stopped the startup heartbeat. Commit a comment before
// retrying an idle stream, then keep the request's existing heartbeat cadence.
func StartOpenAICapacityRetryKeepalive(c *gin.Context, interval time.Duration) func() {
	if interval <= 0 || c == nil || c.Writer == nil || c.Request == nil || c.Request.Context().Err() != nil ||
		OpenAICompactKeepaliveAdjustedWrittenSize(c) >= 0 {
		return func() {}
	}
	return startOpenAIStartupSSEKeepalive(c, interval, true)
}

func startOpenAIStartupSSEKeepalive(c *gin.Context, interval time.Duration, capacityRetry bool) func() {
	// A handler and its Forward call share one owner while active. Once a prior
	// attempt's keepalive is stopped on failover, a new attempt may start another
	// timer while sharing request-wide byte/commit accounting.
	if value, exists := c.Get(openAICompactSSEKeepaliveKey); exists {
		if existing, ok := value.(*openAICompactSSEKeepalive); ok && !existing.isStopped() {
			return func() {}
		}
	}
	accounting := getOrCreateOpenAICompactSSEKeepaliveAccounting(c)
	if !accounting.committed.Load() && !c.Writer.Written() {
		declareOpenAIStreamResponseMetadataTrailers(c)
	}
	originalWriter := c.Writer
	k := &openAICompactSSEKeepalive{
		writer:     originalWriter,
		started:    accounting.committed.Load() || (capacityRetry && originalWriter.Written()),
		accounting: accounting,
		stop:       make(chan struct{}),
	}
	c.Set(openAICompactSSEKeepaliveKey, k)
	wrappedWriter := &openAICompactKeepaliveWriter{ResponseWriter: originalWriter, k: k}
	c.Writer = wrappedWriter

	if capacityRetry && !originalWriter.Written() {
		k.beat()
	}
	firstDelay := openAIStreamKeepaliveDelay(c, interval)
	var reqDone <-chan struct{}
	if c.Request != nil {
		reqDone = c.Request.Context().Done()
	}
	go func() {
		timer := time.NewTimer(firstDelay)
		defer timer.Stop()
		for {
			select {
			case <-k.stop:
				return
			case <-reqDone:
				return
			case <-timer.C:
			}
			if !k.beat() {
				return
			}
			timer.Reset(interval)
		}
	}()
	return func() {
		k.Stop()
		// Do not leave a pooled middleware writer reachable through the compact
		// wrapper after the request finishes.
		if current, ok := c.Writer.(*openAICompactKeepaliveWriter); ok && current == wrappedWriter {
			c.Writer = originalWriter
		}
	}
}

// beat 在锁内提交（首次）响应头并写出一条 SSE 注释行；返回 false 表示心跳已
// 停止或下游写入失败，goroutine 应退出。
func (k *openAICompactSSEKeepalive) beat() bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.stopped {
		return false
	}
	if !k.started {
		header := k.writer.Header()
		header.Set("Content-Type", "text/event-stream")
		header.Set("Cache-Control", "no-cache")
		header.Set("Connection", "keep-alive")
		header.Set("X-Accel-Buffering", "no")
		k.writer.WriteHeader(http.StatusOK)
		k.started = true
		if k.accounting != nil {
			k.accounting.committed.Store(true)
		}
	}
	n, err := k.writer.Write([]byte(": keepalive\n\n"))
	k.bytes += n
	if k.accounting != nil && n > 0 {
		k.accounting.bytes.Add(int64(n))
		k.accounting.committed.Store(true)
		k.accounting.lastBeat.Store(time.Now().UnixNano())
	}
	if err != nil {
		k.markStoppedLocked()
		return false
	}
	k.writer.Flush()
	return true
}

// Stop 停止心跳；幂等，可与写回路径并发调用。
func (k *openAICompactSSEKeepalive) Stop() {
	k.mu.Lock()
	k.markStoppedLocked()
	k.mu.Unlock()
}

func (k *openAICompactSSEKeepalive) markStoppedLocked() {
	if k.stopped {
		return
	}
	k.stopped = true
	close(k.stop)
}

// StopOpenAICompactSSEKeepaliveCommitted 停止当前请求的 compact 心跳（若有）
// 并报告响应头是否已被心跳提交为 200。写回方以此决定继续走原 JSON/状态码
// 链路，还是降级为流内终止事件。调用后不会再有心跳字节写出，且经由互斥锁
// 与心跳 goroutine 建立 happens-before，调用方可安全接管 ResponseWriter。
func StopOpenAICompactSSEKeepaliveCommitted(c *gin.Context) bool {
	if c == nil {
		return false
	}
	committed := false
	if value, ok := c.Get(openAICompactSSEKeepaliveKey); ok {
		if k, valid := value.(*openAICompactSSEKeepalive); valid && k != nil {
			k.mu.Lock()
			k.markStoppedLocked()
			committed = k.started
			k.mu.Unlock()
		}
	}
	if acc := getOpenAICompactSSEKeepaliveAccounting(c); acc != nil && acc.committed.Load() {
		committed = true
	}
	return committed
}

// OpenAICompactKeepaliveAdjustedWrittenSize 返回排除 compact/stream 心跳和
// replay-safe Codex rate-limit 控制帧后的语义响应字节数；无这些字节时等价于
// c.Writer.Size()。handler 以"Forward 前后 Size 是否变化"判定是否已向客户端
// 写出不可重放响应，不能被心跳或首个控制帧污染。仅保活/控制字节时归一化为
// -1（gin 的"未写出"哨兵值），与提交前的快照可比。
func OpenAICompactKeepaliveAdjustedWrittenSize(c *gin.Context) int {
	if c == nil || c.Writer == nil {
		return -1
	}
	streamKeepaliveBytes := 0
	if value, ok := c.Get(openAIStreamKeepaliveBytesKey); ok {
		streamKeepaliveBytes, _ = value.(int)
	}

	size := c.Writer.Size()
	compactKeepaliveBytes := 0
	if value, ok := c.Get(openAICompactSSEKeepaliveKey); ok {
		if k, valid := value.(*openAICompactSSEKeepalive); valid && k != nil {
			k.mu.Lock()
			if current, wrapped := c.Writer.(*openAICompactKeepaliveWriter); wrapped && current.k == k {
				size = k.writer.Size()
			}
			compactKeepaliveBytes = k.bytes
			k.mu.Unlock()
		}
	}
	if acc := getOpenAICompactSSEKeepaliveAccounting(c); acc != nil {
		if total := int(acc.bytes.Load()); total > compactKeepaliveBytes {
			compactKeepaliveBytes = total
		}
	}
	if size < 0 {
		return size
	}
	// A flushed Codex control preamble is visible to the client for latency
	// feedback but remains replay-safe. Exclude it from the semantic response
	// size used by the handler's failover/commit checks until real output lands.
	controlOutputBytes := 0
	if value, ok := c.Get(openAIStreamControlOutputBytesKey); ok {
		controlOutputBytes, _ = value.(int)
	}
	keepaliveBytes := compactKeepaliveBytes + streamKeepaliveBytes + controlOutputBytes
	if keepaliveBytes <= 0 {
		return size
	}
	if real := size - keepaliveBytes; real > 0 {
		return real
	}
	return -1
}

// cloneOpenAIUncommittedResponseHeaders snapshots response headers without
// treating the read as response construction. In compact mode, calling the
// wrapper's Header method would stop the keepalive before the upstream request.
func cloneOpenAIUncommittedResponseHeaders(c *gin.Context) http.Header {
	if c == nil || c.Writer == nil {
		return make(http.Header)
	}
	if writer, ok := c.Writer.(*openAICompactKeepaliveWriter); ok && writer.k != nil {
		writer.k.mu.Lock()
		defer writer.k.mu.Unlock()
		if writer.ResponseWriter == nil {
			return make(http.Header)
		}
		return writer.ResponseWriter.Header().Clone()
	}
	return c.Writer.Header().Clone()
}

// restoreOpenAIUncommittedResponseHeaders restores a retry attempt's header
// mutations without stopping an active compact keepalive. Once any response
// bytes are committed, headers are immutable and must not be restored.
func restoreOpenAIUncommittedResponseHeaders(c *gin.Context, snapshot http.Header) {
	if c == nil || c.Writer == nil {
		return
	}
	if writer, ok := c.Writer.(*openAICompactKeepaliveWriter); ok && writer.k != nil {
		writer.k.mu.Lock()
		defer writer.k.mu.Unlock()
		if writer.ResponseWriter == nil || writer.ResponseWriter.Written() {
			return
		}
		replaceOpenAIResponseHeaders(writer.ResponseWriter.Header(), snapshot)
		return
	}
	if c.Writer.Written() {
		return
	}
	replaceOpenAIResponseHeaders(c.Writer.Header(), snapshot)
}

func replaceOpenAIResponseHeaders(dst, src http.Header) {
	if dst == nil {
		return
	}
	for key := range dst {
		dst.Del(key)
	}
	for key, values := range src {
		for _, value := range values {
			dst.Add(key, value)
		}
	}
}

// openAICompactKeepaliveWriter 包装 gin.ResponseWriter：写侧方法先停拍心跳
// （互斥锁下建立 happens-before），读侧方法仅加锁不停拍——热路径的状态读取
// （如 Forward 前的 Size 快照）不能误杀心跳。心跳 goroutine 直接写内层
// writer（k.writer），不经过本包装器，不会递归。
type openAICompactKeepaliveWriter struct {
	gin.ResponseWriter
	k *openAICompactSSEKeepalive
}

// suspend 停拍心跳；幂等。任何响应构造（含 Header 访问——写响应必先操作
// 响应头）都视为请求侧接管 ResponseWriter。
func (w *openAICompactKeepaliveWriter) suspend() {
	if w.k == nil {
		return
	}
	w.k.Stop()
}

func (w *openAICompactKeepaliveWriter) Header() http.Header {
	w.suspend()
	if w.ResponseWriter == nil {
		return http.Header{}
	}
	return w.ResponseWriter.Header()
}

func (w *openAICompactKeepaliveWriter) Write(data []byte) (int, error) {
	w.suspend()
	if w.ResponseWriter == nil {
		return 0, nil
	}
	return w.ResponseWriter.Write(data)
}

func (w *openAICompactKeepaliveWriter) WriteString(s string) (int, error) {
	w.suspend()
	if w.ResponseWriter == nil {
		return 0, nil
	}
	return w.ResponseWriter.WriteString(s)
}

func (w *openAICompactKeepaliveWriter) WriteHeader(code int) {
	w.suspend()
	if w.ResponseWriter == nil {
		return
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *openAICompactKeepaliveWriter) WriteHeaderNow() {
	w.suspend()
	if w.ResponseWriter == nil {
		return
	}
	w.ResponseWriter.WriteHeaderNow()
}

func (w *openAICompactKeepaliveWriter) Flush() {
	w.suspend()
	if w.ResponseWriter == nil {
		return
	}
	w.ResponseWriter.Flush()
}

func (w *openAICompactKeepaliveWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	if w.ResponseWriter == nil {
		return nil, nil, errors.New("response writer released")
	}
	return w.ResponseWriter.Hijack()
}

func (w *openAICompactKeepaliveWriter) CloseNotify() <-chan bool {
	if w.ResponseWriter == nil {
		ch := make(chan bool)
		close(ch)
		return ch
	}
	return w.ResponseWriter.CloseNotify()
}

func (w *openAICompactKeepaliveWriter) Pusher() http.Pusher {
	if w.ResponseWriter == nil {
		return nil
	}
	return w.ResponseWriter.Pusher()
}

func (w *openAICompactKeepaliveWriter) Status() int {
	if w.k == nil || w.ResponseWriter == nil {
		return 0
	}
	w.k.mu.Lock()
	defer w.k.mu.Unlock()
	return w.ResponseWriter.Status()
}

func (w *openAICompactKeepaliveWriter) Size() int {
	if w.k == nil || w.ResponseWriter == nil {
		return 0
	}
	w.k.mu.Lock()
	defer w.k.mu.Unlock()
	return w.ResponseWriter.Size()
}

func (w *openAICompactKeepaliveWriter) Written() bool {
	if w.k == nil || w.ResponseWriter == nil {
		return false
	}
	w.k.mu.Lock()
	defer w.k.mu.Unlock()
	return w.ResponseWriter.Written()
}
