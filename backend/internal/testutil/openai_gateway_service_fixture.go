package testutil

import (
	"context"
)

type CancelReadCloser struct{}

func (c CancelReadCloser) Read(p []byte) (int, error) { return 0, context.Canceled }

func (c CancelReadCloser) Close() error { return nil }
