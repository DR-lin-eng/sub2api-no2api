//go:build linux

package egress

import (
	"log/slog"
	"strings"
	"syscall"
	"time"
)

// tcpUserTimeout is TCP_USER_TIMEOUT from include/uapi/linux/tcp.h.
const tcpUserTimeout = 0x12

// setTCPUserTimeout is best effort like the standard library keep-alive
// options: a failure is logged and the dial continues without it.
func setTCPUserTimeout(network string, raw syscall.RawConn, timeout time.Duration) {
	if timeout <= 0 || !strings.HasPrefix(network, "tcp") {
		return
	}
	var sockErr error
	if err := raw.Control(func(fd uintptr) {
		sockErr = syscall.SetsockoptInt(int(fd), syscall.IPPROTO_TCP, tcpUserTimeout, int(timeout.Milliseconds()))
	}); err != nil {
		sockErr = err
	}
	if sockErr != nil {
		slog.Warn("upstream_tcp_user_timeout_not_set", "network", network, "error", sockErr)
	}
}
