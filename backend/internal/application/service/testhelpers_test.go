//go:build unit

package service

// testPtrBool returns a pointer to the given bool value.
func testPtrBool(v bool) *bool { return &v }
