package accounttransport

import (
	"bytes"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
	"io"
	"net/http"
	"strings"
)

func normalizeOllamaOutboundBody(req *http.Request) error {
	if req == nil || req.URL == nil || req.GetBody == nil || req.Method != http.MethodPost || req.ContentLength > 64<<20 || req.Header.Get("Content-Encoding") != "" {
		return nil
	}
	host := strings.ToLower(req.URL.Hostname())
	if host != "ollama.com" && host != "www.ollama.com" {
		return nil
	}
	source, err := req.GetBody()
	if err != nil {
		return err
	}
	raw, err := io.ReadAll(io.LimitReader(source, (64<<20)+1))
	_ = source.Close()
	if err != nil {
		return err
	}
	if len(raw) > 64<<20 || !gjson.ValidBytes(raw) {
		return nil
	}
	out := raw
	if strings.HasSuffix(strings.TrimRight(req.URL.Path, "/"), "/chat/completions") {
		out = normalizeOllamaReasoningRequest(out)
	}
	responses := strings.HasSuffix(strings.TrimRight(req.URL.Path, "/"), "/responses")
	limitField := "max_tokens"
	if responses {
		limitField = "max_output_tokens"
	}
	if val := gjson.GetBytes(out, limitField); val.Type == gjson.Number && val.Int() > 65535 {
		out, err = sjson.SetBytes(out, limitField, 65535)
		if err != nil {
			return err
		}
	}
	if !responses {
		if val := gjson.GetBytes(out, "max_completion_tokens"); val.Type == gjson.Number && val.Int() > 65535 {
			out, err = sjson.SetBytes(out, "max_completion_tokens", 65535)
			if err != nil {
				return err
			}
		}
	}
	if responses {
		max := gjson.GetBytes(out, "max_tokens")
		current := gjson.GetBytes(out, "max_output_tokens")
		if max.Type == gjson.Number && max.Int() > 65535 {
			if !current.Exists() {
				out, err = sjson.SetBytes(out, "max_output_tokens", 65535)
				if err != nil {
					return err
				}
			}
			out, err = sjson.DeleteBytes(out, "max_tokens")
			if err != nil {
				return err
			}
		}
	}
	if !bytes.Equal(out, raw) {
		_ = req.Body.Close()
		req.Body = io.NopCloser(bytes.NewReader(out))
		req.GetBody = func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(out)), nil }
		req.ContentLength = int64(len(out))
		req.Header.Del("Content-Length")
	}
	return nil
}
