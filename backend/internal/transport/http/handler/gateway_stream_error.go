package handler

import (
	"encoding/json"
	"strings"

	"github.com/gin-gonic/gin"
)

const messageErrorSentKey = "gateway.messages.error_sent"

// Keep at most the event name across writes. Skip data lines in bulk, even
// when a single event contains megabytes of base64. CRLF may straddle writes.
type messageErrorEvent struct {
	line            [13]byte
	used            int
	named, cr, sent bool
}

func (e *messageErrorEvent) follow(data string) bool {
	for len(data) > 0 && !e.sent {
		if e.cr {
			e.cr = false
			if data[0] == '\n' {
				data = data[1:]
				continue
			}
		}
		i := strings.IndexAny(data, "\r\n")
		if i < 0 {
			e.used += copy(e.line[e.used:], data)
			break
		}
		e.used += copy(e.line[e.used:], data[:i])
		if e.used == 0 {
			e.sent = e.named
			e.named = false
		} else if name, ok := strings.CutPrefix(string(e.line[:e.used]), "event:"); ok {
			e.named = strings.TrimPrefix(name, " ") == "error"
		}
		e.used = 0
		e.cr = data[i] == '\r'
		data = data[i+1:]
	}
	return e.sent
}

func (w *opsCaptureWriter) observeMessageError(payload string) {
	if w.ctx == nil || w.messageError.sent || w.ctx.Request == nil {
		return
	}
	if !w.messageStream {
		if !strings.HasSuffix(w.ctx.Request.URL.Path, "/messages") || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/event-stream") {
			return
		}
		w.messageStream = true
	}
	if w.messageError.follow(payload) {
		w.ctx.Set(messageErrorSentKey, true)
	}
}

func writeGatewayStreamError(c *gin.Context, typ, code, message string) {
	if c.GetBool(messageErrorSentKey) {
		return
	}
	// Encode each field with the JSON encoder: Go quoting can emit invalid JSON control escapes.
	var data strings.Builder
	_, _ = data.WriteString("event: error\ndata: ")
	enc := json.NewEncoder(&data)
	enc.SetEscapeHTML(false)
	type detail struct {
		Type    string `json:"type"`
		Code    string `json:"code,omitempty"`
		Message string `json:"message"`
	}
	event := struct {
		Type  string `json:"type"`
		Error detail `json:"error"`
	}{"error", detail{typ, code, message}}
	if err := enc.Encode(event); err != nil {
		_ = c.Error(err)
		return
	}
	_ = data.WriteByte('\n')
	if _, err := c.Writer.WriteString(data.String()); err != nil {
		_ = c.Error(err)
		return
	}
	c.Set(messageErrorSentKey, true)
	c.Writer.Flush()
}
