//go:build unit

package service

func ptrString[T ~string](v T) *string {
	s := string(v)
	return &s
}
