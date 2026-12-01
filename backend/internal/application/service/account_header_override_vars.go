package service

import (
	"context"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/ctxkey"
	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"

	"golang.org/x/net/http/httpguts"
)

// Header override variables (upstream #9052): {{name}} in an override value is
// replaced with the gateway identity of the current request when forwarding.
//
// Invariants:
//   - Only api_key accounts resolve variables. Other account types drop the whole
//     header, so subscription upstreams never receive gateway identity.
//   - When a variable cannot be resolved (no user context, unknown name) the header
//     is not sent, and same-named client headers are still removed so clients
//     cannot forge the reported value.
//   - Only admin templates are expanded; the result is never parsed again.
//   - Background and cross-user requests (model lists, probes, quota queries) use
//     ApplyHeaderOverrides without identity and therefore never report a user.
const (
	headerOverrideVarOpen  = "{{"
	headerOverrideVarClose = "}}"

	HeaderOverrideVarUserID    = "user_id"
	HeaderOverrideVarAPIKeyID  = "api_key_id"
	HeaderOverrideVarGroupID   = "group_id"
	HeaderOverrideVarRequestID = "request_id"

	maxHeaderOverrideRequestIDLength = 128
)

var headerOverrideVariableNames = map[string]struct{}{
	HeaderOverrideVarUserID:    {},
	HeaderOverrideVarAPIKeyID:  {},
	HeaderOverrideVarGroupID:   {},
	HeaderOverrideVarRequestID: {},
}

// HeaderOverrideRequestScope is the authenticated identity of one inbound request.
type HeaderOverrideRequestScope struct {
	userID   int64
	apiKeyID int64
	groupID  int64
}

type headerOverrideScopeKey struct{}

type headerOverrideConnectionScopeKey struct{}

// WithHeaderOverrideRequestScope attaches the authenticated identity to ctx.
// Non-positive IDs mean the identity is absent and the variable is unresolved.
func WithHeaderOverrideRequestScope(ctx context.Context, userID, apiKeyID int64, groupID *int64) context.Context {
	scope := &HeaderOverrideRequestScope{userID: userID, apiKeyID: apiKeyID}
	if groupID != nil {
		scope.groupID = *groupID
	}
	return context.WithValue(ctx, headerOverrideScopeKey{}, scope)
}

// withHeaderOverrideConnectionScope marks ctx as building connection-level headers
// (OpenAI WS handshake). One connection carries many requests, so {{request_id}}
// is not resolved there and headers containing it are dropped.
func withHeaderOverrideConnectionScope(ctx context.Context) context.Context {
	if ctx == nil {
		return nil
	}
	return context.WithValue(ctx, headerOverrideConnectionScopeKey{}, true)
}

func headerOverrideScopeFromContext(ctx context.Context) *HeaderOverrideRequestScope {
	if ctx == nil {
		return nil
	}
	scope, _ := ctx.Value(headerOverrideScopeKey{}).(*HeaderOverrideRequestScope)
	return scope
}

func headerOverrideHasVariable(value string) bool {
	return strings.Contains(value, headerOverrideVarOpen)
}

// walkHeaderOverrideTemplate scans literals and variable names. Every "{{" must
// form a complete {{name}}; otherwise it returns false.
func walkHeaderOverrideTemplate(value string, literal func(string), variable func(string) bool) bool {
	rest := value
	for {
		open := strings.Index(rest, headerOverrideVarOpen)
		if open < 0 {
			literal(rest)
			return true
		}
		literal(rest[:open])
		rest = rest[open+len(headerOverrideVarOpen):]
		end := strings.Index(rest, headerOverrideVarClose)
		if end < 0 {
			return false
		}
		if !variable(strings.TrimSpace(rest[:end])) {
			return false
		}
		rest = rest[end+len(headerOverrideVarClose):]
	}
}

func validateHeaderOverrideTemplate(lowerName, value string) error {
	if !headerOverrideHasVariable(value) {
		return nil
	}
	unknown := ""
	ok := walkHeaderOverrideTemplate(value, func(string) {}, func(name string) bool {
		if _, known := headerOverrideVariableNames[name]; !known {
			unknown = name
			return false
		}
		return true
	})
	if ok {
		return nil
	}
	if unknown != "" {
		return infraerrors.Newf(http.StatusBadRequest, "INVALID_HEADER_OVERRIDE",
			"header %q uses unknown variable %q", lowerName, unknown)
	}
	return infraerrors.Newf(http.StatusBadRequest, "INVALID_HEADER_OVERRIDE",
		"header %q has a malformed variable placeholder", lowerName)
}

// expandHeaderOverrideTemplate resolves every variable; ok=false means the
// header must not be sent.
func expandHeaderOverrideTemplate(ctx context.Context, value string) (string, bool) {
	scope := headerOverrideScopeFromContext(ctx)
	if scope == nil || scope.userID <= 0 {
		return "", false
	}
	var sent strings.Builder
	sent.Grow(len(value) + 16)
	ok := walkHeaderOverrideTemplate(value, func(literal string) {
		_, _ = sent.WriteString(literal)
	}, func(name string) bool {
		resolved := resolveHeaderOverrideVariable(ctx, scope, name)
		if resolved == "" {
			return false
		}
		_, _ = sent.WriteString(resolved)
		return true
	})
	if !ok {
		return "", false
	}
	expanded := strings.TrimSpace(sent.String())
	if expanded == "" || len(expanded) > maxHeaderOverrideValueLength || !httpguts.ValidHeaderFieldValue(expanded) {
		return "", false
	}
	return expanded, true
}

func resolveHeaderOverrideVariable(ctx context.Context, scope *HeaderOverrideRequestScope, name string) string {
	positive := func(id int64) string {
		if id <= 0 {
			return ""
		}
		return strconv.FormatInt(id, 10)
	}
	switch name {
	case HeaderOverrideVarUserID:
		return positive(scope.userID)
	case HeaderOverrideVarAPIKeyID:
		return positive(scope.apiKeyID)
	case HeaderOverrideVarGroupID:
		// Group fallback re-routes the key after authentication; report the group actually scheduled.
		if groupID := currentAPIKeyRoutingGroupID(ctx); groupID > 0 {
			return positive(groupID)
		}
		return positive(scope.groupID)
	case HeaderOverrideVarRequestID:
		if connectionScoped, _ := ctx.Value(headerOverrideConnectionScopeKey{}).(bool); connectionScoped {
			return ""
		}
		requestID, _ := ctx.Value(ctxkey.RequestID).(string)
		return sanitizeHeaderOverrideRequestID(requestID)
	default:
		return ""
	}
}

// sanitizeHeaderOverrideRequestID limits the only client-influenced variable
// (X-Request-ID) to [A-Za-z0-9._-] so it cannot inject separators into a
// composite template and forge other identity fields.
func sanitizeHeaderOverrideRequestID(requestID string) string {
	requestID = strings.TrimSpace(requestID)
	if len(requestID) > maxHeaderOverrideRequestIDLength {
		requestID = requestID[:maxHeaderOverrideRequestIDLength]
	}
	return strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '_', r == '-':
			return r
		default:
			return '_'
		}
	}, requestID)
}

func (a *Account) supportsHeaderOverrideVariables() bool {
	return a != nil && a.Type == AccountTypeAPIKey
}

// ValidateHeaderOverrideVariableUsage rejects variables on non api_key accounts
// at save time; ApplyHeaderOverridesWithContext enforces the same rule at runtime.
func ValidateHeaderOverrideVariableUsage(accountType string, credentials map[string]any) error {
	if accountType == AccountTypeAPIKey || credentials == nil {
		return nil
	}
	for name, value := range stringMappingFromRaw(credentials[credKeyHeaderOverrides]) {
		if headerOverrideHasVariable(value) {
			return infraerrors.Newf(http.StatusBadRequest, "INVALID_HEADER_OVERRIDE",
				"header %q uses variables, which are only available on API key accounts", name)
		}
	}
	return nil
}

// headerOverrideReportedIdentity returns the variable-derived part of outbound
// headers. Pooled upstream connections (OpenAI WS) fix handshake headers at dial
// time, so requests reporting different identities must not share a connection.
func (a *Account) headerOverrideReportedIdentity(h http.Header) string {
	if !a.supportsHeaderOverrideVariables() {
		return ""
	}
	var names []string
	for name, value := range a.GetHeaderOverrides() {
		if headerOverrideHasVariable(value) {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return ""
	}
	sort.Strings(names)
	var b strings.Builder
	for _, name := range names {
		_, _ = b.WriteString(name)
		_ = b.WriteByte('=')
		for existing, vals := range h {
			if strings.EqualFold(existing, name) {
				_, _ = b.WriteString(strings.Join(vals, ","))
			}
		}
		_ = b.WriteByte('\n')
	}
	return b.String()
}
