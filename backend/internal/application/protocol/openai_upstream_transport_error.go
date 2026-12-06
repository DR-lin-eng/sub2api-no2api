package protocol

import (
	"context"
	"errors"
	"net"
	"strings"
	"syscall"
	"time"
)

// openAITransportErrorTempUnschedDuration is how long an account is temporarily
// unscheduled after proxy credential rejection (matches tokenRefreshTempUnschedDuration).
// Reachability faults (DNS/TCP/routing) use a shorter 30s cooldown so brief proxy
// restarts or DNS blips recover automatically without stranding accounts for 10m.
const (
	OpenAITransportErrorTempUnschedDuration        = 10 * time.Minute
	OpenAITransportReachabilityTempUnschedDuration = 30 * time.Second
	OpenAITransportTimeoutRuntimeCooldown          = 30 * time.Second
)

// openAITransportErrorClass describes how to react to a transport-level upstream
// failure — i.e. the HTTP round-trip never completed (proxy / DNS / TCP / TLS
// error, no HTTP status code received).
type openAITransportErrorClass uint8

const (
	OpenAITransportTransient openAITransportErrorClass = iota
	OpenAITransportReachability
	openAITransportProxyAuth
)

// Persistent reports whether retrying the same proxy/account immediately is
// pointless and the account should be temporarily unscheduled.
func (c openAITransportErrorClass) Persistent() bool {
	return c != OpenAITransportTransient
}

// CooldownDuration returns the temporary unschedulable duration for persistent
// transport faults (0 for transient errors).
func (c openAITransportErrorClass) CooldownDuration() time.Duration {
	switch c {
	case openAITransportProxyAuth:
		return OpenAITransportErrorTempUnschedDuration
	case OpenAITransportReachability:
		return OpenAITransportReachabilityTempUnschedDuration
	default:
		return 0
	}
}

var openAIProxyAuthTransportErrorMarkers = []string{
	"authentication failed",         // SOCKS5 RFC1929 / proxy credentials rejected (expired account)
	"proxy authentication required", // HTTP proxy 407
}

// openAIReachabilityTransportErrorMarkers are substrings (matched case-insensitively
// against the raw transport error) that indicate a proxy/DNS/routing reachability fault.
// Matched signals are intentionally specific failure *reasons*, not the operation
// (e.g. we match "connection refused", not "proxyconnect") so that a transient
// failure of the same operation (a proxy timeout) is NOT misclassified as durable.
var openAIReachabilityTransportErrorMarkers = []string{
	"connection refused", // proxy/upstream endpoint down
	"no route to host",
	"network is unreachable",
	"no such host", // DNS resolution failure (bad/expired proxy hostname)
}

// classifyOpenAITransportError decides whether a transport-level upstream error
// is proxy credential rejection (10m cooldown), network/proxy reachability fault
// (30s cooldown), or a transient blip (retry first, then fail over while keeping
// the account schedulable).
func ClassifyOpenAITransportError(err error) openAITransportErrorClass {
	if err == nil {
		return OpenAITransportTransient
	}

	msg := strings.ToLower(err.Error())
	for _, marker := range openAIProxyAuthTransportErrorMarkers {
		if strings.Contains(msg, marker) {
			return openAITransportProxyAuth
		}
	}

	// — Typed reachability checks (preferred) —————————————————————————————————
	if errors.Is(err, syscall.ECONNREFUSED) ||
		errors.Is(err, syscall.EHOSTUNREACH) ||
		errors.Is(err, syscall.ENETUNREACH) {
		return OpenAITransportReachability
	}
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) && dnsErr.IsNotFound {
		return OpenAITransportReachability
	}

	// — String-marker fallback ————————————————————————————————————————————————
	for _, marker := range openAIReachabilityTransportErrorMarkers {
		if strings.Contains(msg, marker) {
			return OpenAITransportReachability
		}
	}
	return OpenAITransportTransient
}

// handleOpenAIUpstreamTransportError handles a transport-level upstream failure
// (Do/DoWithTLS returned a non-HTTP error: proxy/DNS/TCP/TLS). It:
//  1. records the failure in Ops error logs (status 0, kind=request_error);
//  2. for durable faults (expired/rejected proxy creds, dead proxy, DNS/routing)
//     temporarily unschedules the account (DB + in-memory) and logs a stable
//     warn event that alert rules can key on;
//  3. returns an error that is *UpstreamFailoverError (so the handler fails over
//     to a healthy account) for all non-canceled errors, or a plain error for
//     context.Canceled (client gone — no failover, no eviction).
//
// It deliberately does NOT write to the response: the handler owns the response
// (failover, or a protocol-correct error once failover is exhausted).
//
// passthrough tags the Ops error event for the OpenAI passthrough forward path.
// isClientCanceledTransportError reports a round-trip aborted because the client
// request context was canceled; it says nothing about upstream health.
func IsClientCanceledTransportError(ctx context.Context, err error) bool {
	return errors.Is(err, context.Canceled) && ctx != nil && errors.Is(ctx.Err(), context.Canceled)
}
