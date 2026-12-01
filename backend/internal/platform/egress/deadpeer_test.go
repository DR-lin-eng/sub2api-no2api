package egress

import (
	"errors"
	"net"
	"syscall"
	"testing"
	"time"
)

func TestDeadPeerZeroValueLeavesDialerUnchanged(t *testing.T) {
	d := &net.Dialer{KeepAlive: 30 * time.Second}
	DeadPeer{}.Apply(d)
	if d.KeepAlive != 30*time.Second || d.KeepAliveConfig.Enable || d.Control != nil {
		t.Fatalf("disabled policy mutated dialer: %+v", d)
	}
}

func TestDeadPeerApplyConfiguresProbesAndChainsControl(t *testing.T) {
	previousErr := errors.New("free bind failed")
	calls := 0
	d := &net.Dialer{Control: func(string, string, syscall.RawConn) error { calls++; return previousErr }}
	policy := DeadPeer{Idle: 15 * time.Second, Interval: 5 * time.Second, Count: 3}
	policy.Apply(d)
	if got := policy.UserTimeout(); got != 30*time.Second {
		t.Fatalf("user timeout = %s", got)
	}
	want := net.KeepAliveConfig{Enable: true, Idle: 15 * time.Second, Interval: 5 * time.Second, Count: 3}
	if d.KeepAliveConfig != want || d.KeepAlive != 15*time.Second {
		t.Fatalf("keepalive config = %+v", d.KeepAliveConfig)
	}
	if err := d.Control("tcp", "127.0.0.1:1", nil); !errors.Is(err, previousErr) || calls != 1 {
		t.Fatalf("previous control error must abort the dial, err=%v calls=%d", err, calls)
	}
}

func TestDeadPeerDialSetsOptionsOnRealSocket(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skip(err)
	}
	defer func() { _ = ln.Close() }()
	go func() {
		if c, err := ln.Accept(); err == nil {
			_ = c.Close()
		}
	}()
	d := &net.Dialer{Timeout: time.Second}
	DeadPeer{Idle: 2 * time.Second, Interval: time.Second, Count: 2}.Apply(d)
	conn, err := d.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	_ = conn.Close()
}
