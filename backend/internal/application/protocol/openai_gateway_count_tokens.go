package protocol

import (
	"bytes"
)

func IsHTMLResponse(body []byte) bool {
	trimmed := bytes.TrimSpace(body)
	doctypeLen := len("<!doctype html")
	if len(trimmed) >= doctypeLen && bytes.EqualFold(trimmed[:doctypeLen], []byte("<!doctype html")) {
		return true
	}
	htmlLen := len("<html")
	return len(trimmed) >= htmlLen && bytes.EqualFold(trimmed[:htmlLen], []byte("<html"))
}
