package antigravity

import (
	"errors"
)

// antigravityCompatCommittedNoContentError reports a compat stream that
// committed HTTP 200 with a pre-content keepalive and then ended, timed out or
// failed without any content. The response can no longer fail over.
type antigravityCompatCommittedNoContentError struct {
	msg string
	err error
}

func NewAntigravityCompatCommittedNoContentError(msg string, cause error) error {
	return &antigravityCompatCommittedNoContentError{msg: msg, err: cause}
}

func (e *antigravityCompatCommittedNoContentError) Error() string {
	if e.err != nil {
		return e.msg + ": " + e.err.Error()
	}
	return e.msg
}

func (e *antigravityCompatCommittedNoContentError) Unwrap() error { return e.err }

// IsAntigravityCompatCommittedNoContent reports whether err is a committed
// compat stream that produced no content.
func IsAntigravityCompatCommittedNoContent(err error) bool {
	var target *antigravityCompatCommittedNoContentError
	return errors.As(err, &target)
}
