package gateway

import (
	"testing"
)

// Composition fixtures intentionally wire the real implementations when
// comparing their billing or changing their runtime configuration.
func gatewayDependencyForTest[T any](t testing.TB, value any) T {
	t.Helper()
	dependency, ok := value.(T)
	if !ok {
		t.Fatalf("unexpected gateway fixture dependency %T", value)
	}
	return dependency
}
