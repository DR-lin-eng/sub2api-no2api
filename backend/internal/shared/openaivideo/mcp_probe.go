package openaivideo

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/jsonview"
	"github.com/tidwall/gjson"
)

const (
	maxToolsListPages         = 8
	maxToolsListResponseBytes = 8 << 20
	maxToolsListCursorBytes   = 4096
)

type mcpHTTPStatusError struct {
	code int
	body string
}

func (e mcpHTTPStatusError) Error() string {
	return fmt.Sprintf("openaivideo: MCP request failed with status %d: %s", e.code, e.body)
}

type mcpRPCError struct {
	code int64
	msg  string
}

func (e mcpRPCError) Error() string {
	return fmt.Sprintf("openaivideo: MCP error %d: %s", e.code, e.msg)
}

func shouldRetryToolsListWithInitialize(err error) bool {
	if err == nil {
		return false
	}
	if _, ok := errors.AsType[mcpRPCError](err); ok {
		return true
	}
	if httpErr, ok := errors.AsType[mcpHTTPStatusError](err); ok {
		switch httpErr.code {
		case http.StatusBadRequest, http.StatusNotFound, http.StatusConflict, http.StatusPreconditionRequired:
			return true
		}
	}
	return false
}

func isUnknownVideoToolRPCError(code int64, message string, data gjson.Result) bool {
	if data.IsObject() {
		if toolName := strings.TrimSpace(data.Get("name").String()); toolName != "" && toolName != videoViewTool {
			return false
		}
	}
	switch code {
	case -32001, -32601, -32602:
	default:
		return false
	}
	lower := strings.ToLower(strings.TrimSpace(message))
	return strings.Contains(lower, "unknown tool") ||
		strings.Contains(lower, "tool not found") ||
		(strings.Contains(lower, videoViewTool) && strings.Contains(lower, "not found"))
}

// ProbeVideoTool starts stateless and initializes a session only on a
// protocol rejection. No file reference or video bytes enter the probe.
func (r Remote) ProbeVideoTool(ctx context.Context) (bool, error) {
	if err := r.checkReady(); err != nil {
		return false, err
	}
	probeCtx, cancel := withStageTimeout(ctx, createTimeout)
	defer cancel()
	lease := WorkingLeaseFromContext(ctx)
	list := func(initialize bool) (bool, error) {
		session := mcpSession{remote: r, isToolsList: true, workingLease: lease, headerTimeout: r.effectiveHeaderTimeout(), idleReadTimout: r.effectiveIdleReadTimeout()}
		defer session.close(probeCtx)
		if lease != nil {
			defer lease.ClearReadBytes()
		}
		if initialize {
			if err := session.initialize(probeCtx); err != nil {
				return false, err
			}
			if lease != nil {
				lease.ClearReadBytes()
			}
		} else {
			session.protocol = mcpProtocolVersion
		}
		return session.listHasVideoViewTool(probeCtx)
	}
	supported, err := list(false)
	if err != nil && probeCtx.Err() == nil && shouldRetryToolsListWithInitialize(err) {
		supported, err = list(true)
	}
	if ctx != nil && ctx.Err() != nil {
		return false, ctx.Err()
	}
	return supported, err
}

func (s *mcpSession) listHasVideoViewTool(ctx context.Context) (bool, error) {
	var cursor string
	seen := make(map[string]bool, maxToolsListPages)
	for page := 0; page < maxToolsListPages; page++ {
		doc := newStringDoc(`{"jsonrpc":"2.0","method":"tools/list","params":{}}`)
		if err := doc.Set("id", 100+page); err != nil {
			return false, err
		}
		if cursor != "" {
			if err := doc.Set("params.cursor", cursor); err != nil {
				return false, err
			}
		}
		result, err := s.request(ctx, doc.Bytes(), strconv.Itoa(100+page))
		if err != nil {
			return false, err
		}
		found, next, err := videoToolPage(result)
		if s.workingLease != nil {
			s.workingLease.ClearReadBytes()
		}
		if err != nil || found || next == "" {
			return found, err
		}
		if seen[next] {
			return false, errors.New("openaivideo: repeated MCP tools/list cursor")
		}
		seen[next] = true
		cursor = next
	}
	return false, errors.New("openaivideo: incomplete MCP tools/list pagination")
}

// Scan in place. Retain only a bounded cursor beyond the page's memory lease.
func videoToolPage(result []byte) (bool, string, error) {
	parsed := jsonview.ParseRaw(result)
	tools := parsed.Get("tools")
	if !parsed.IsObject() || !tools.IsArray() || !gjson.ValidBytes(result) {
		return false, "", errors.New("openaivideo: invalid MCP tools/list response")
	}
	found := false
	tools.ForEach(func(_, tool gjson.Result) bool {
		found = strings.TrimSpace(tool.Get("name").Str) == videoViewTool
		return !found
	})
	if found {
		return true, "", nil
	}
	cursor := parsed.Get("nextCursor")
	if cursor.Type == gjson.Null {
		return false, "", nil
	}
	if cursor.Type != gjson.String || len(cursor.Str) > maxToolsListCursorBytes {
		return false, "", errors.New("openaivideo: invalid MCP tools/list cursor")
	}
	return false, strings.Clone(strings.TrimSpace(cursor.Str)), nil
}
