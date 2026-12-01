//go:build !linux

package egress

import (
	"syscall"
	"time"
)

func setTCPUserTimeout(string, syscall.RawConn, time.Duration) {}
