//go:build unit

package routing

// testPtrString returns a pointer to the given string value.
func testPtrString(v string) *string { return &v }
