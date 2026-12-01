package egress

import (
	"net"
	"syscall"
	"time"
)

// DeadPeer bounds how long a connection whose peer stopped answering stays
// open: keep-alive probing starts after Idle, repeats every Interval and the
// kernel aborts after Count unanswered probes. On Linux TCP_USER_TIMEOUT is set
// to the same total so unacknowledged request bytes are bounded as well.
// The zero value is disabled and leaves the dialer unchanged.
type DeadPeer struct {
	Idle     time.Duration
	Interval time.Duration
	Count    int
}

func (p DeadPeer) Enabled() bool {
	return p.Idle > 0 && p.Interval > 0 && p.Count > 0
}

// UserTimeout is idle + interval*count, the abort deadline after the last
// received packet.
func (p DeadPeer) UserTimeout() time.Duration {
	if !p.Enabled() {
		return 0
	}
	return p.Idle + p.Interval*time.Duration(p.Count)
}

// Apply configures d in place. An existing Control hook (for example IPv6
// free bind) runs first and its error still aborts the dial.
func (p DeadPeer) Apply(d *net.Dialer) {
	if d == nil || !p.Enabled() {
		return
	}
	d.KeepAlive = p.Idle
	d.KeepAliveConfig = net.KeepAliveConfig{Enable: true, Idle: p.Idle, Interval: p.Interval, Count: p.Count}
	timeout := p.UserTimeout()
	previous := d.Control
	d.Control = func(network, address string, raw syscall.RawConn) error {
		if previous != nil {
			if err := previous(network, address, raw); err != nil {
				return err
			}
		}
		setTCPUserTimeout(network, raw, timeout)
		return nil
	}
}
