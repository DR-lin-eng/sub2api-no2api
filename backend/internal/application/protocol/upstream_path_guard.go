package protocol

import (
	"fmt"
	"strings"
)

const (
	MaxUpstreamPathSegmentLen = 128
	MaxUpstreamPathSegments   = 8
)

func isSafeUpstreamPathSegmentByte(b byte) bool {
	switch {
	case b >= 'a' && b <= 'z', b >= 'A' && b <= 'Z', b >= '0' && b <= '9':
		return true
	case b == '_', b == '-', b == '.':
		return true
	default:
		return false
	}
}

// isSafeUpstreamPathSegment uses a closed allowlist so client-controlled values
// cannot alter the path structure of an upstream URL.
func IsSafeUpstreamPathSegment(segment string) bool {
	if segment == "" || len(segment) > MaxUpstreamPathSegmentLen {
		return false
	}
	dotsOnly := true
	for i := 0; i < len(segment); i++ {
		if !isSafeUpstreamPathSegmentByte(segment[i]) {
			return false
		}
		if segment[i] != '.' {
			dotsOnly = false
		}
	}
	return !dotsOnly
}

func SanitizedUpstreamPathSuffix(raw string) (string, bool) {
	suffix := strings.TrimSpace(raw)
	if suffix == "" {
		return "", true
	}
	if !strings.HasPrefix(suffix, "/") {
		return "", false
	}
	segments := strings.Split(strings.TrimPrefix(suffix, "/"), "/")
	if len(segments) > MaxUpstreamPathSegments {
		return "", false
	}
	for _, segment := range segments {
		if !IsSafeUpstreamPathSegment(segment) {
			return "", false
		}
	}
	return suffix, true
}

func ValidateUpstreamPathSegment(kind, segment string) error {
	if IsSafeUpstreamPathSegment(strings.TrimSpace(segment)) {
		return nil
	}
	return fmt.Errorf("invalid %s for upstream url path", kind)
}
