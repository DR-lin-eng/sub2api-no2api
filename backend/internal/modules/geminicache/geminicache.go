// Package geminicache holds the pure protocol rules of Gemini explicit context
// caching (cachedContents): gateway resource IDs, request references and the
// create/patch payload validation. It does not touch storage or the network.
package geminicache

import (
	"bytes"
	"crypto/rand"
	"encoding/base32"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

const (
	// NamePrefix is the resource name prefix shared by the gateway and AI Studio.
	NamePrefix = "cachedContents/"
	// NotFoundResponse mirrors the AI Studio body for missing, expired or foreign caches.
	NotFoundResponse = `{"error":{"code":403,"message":"CachedContent not found (or permission denied)","status":"PERMISSION_DENIED"}}`
	// UpstreamTagPrefix tags upstream caches with the gateway ID in displayName.
	UpstreamTagPrefix = "s2a-"
	// UsageRequestIDPrefix prefixes usage_logs.request_id of cache creation charges.
	UsageRequestIDPrefix = "gcache:"

	DefaultTTL             = time.Hour
	DisplayNameMaxRunes    = 128
	ListDefaultPageSize    = 50
	ListMaxPageSize        = 1000
	publicIDRandomBytes    = 25
	maxGoogleDurationValue = float64(math.MaxInt64 / int64(time.Second))
)

var (
	publicIDPattern  = regexp.MustCompile(`^[a-z0-9]{1,64}$`)
	aiStudioName     = regexp.MustCompile(`^cachedContents/[A-Za-z0-9_-]+$`)
	vertexName       = regexp.MustCompile(`^projects/[A-Za-z0-9_.:-]+/locations/([a-z0-9-]+)/cachedContents/[A-Za-z0-9_-]+$`)
	publicIDEncoding = base32.StdEncoding.WithPadding(base32.NoPadding)
	referencePaths   = []string{"cachedContent", "generateContentRequest.cachedContent"}
)

// NewPublicID returns a 40 character lowercase base32 identifier.
func NewPublicID() (string, error) {
	var b [publicIDRandomBytes]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return strings.ToLower(publicIDEncoding.EncodeToString(b[:])), nil
}

// ParsePublicID accepts "cachedContents/{id}" or a bare id.
func ParsePublicID(name string) (string, bool) {
	id := strings.TrimPrefix(strings.TrimSpace(name), NamePrefix)
	if !publicIDPattern.MatchString(id) {
		return "", false
	}
	return id, true
}

// CreateUsageRequestID is the idempotent request id of a cache creation charge.
func CreateUsageRequestID(publicID string) string {
	return UsageRequestIDPrefix + "create:" + publicID
}

// ExtendUsageRequestID is the idempotent usage key of one TTL extension; the
// new expiry makes a retried PATCH to the same expiry bill once.
func ExtendUsageRequestID(publicID string, expireUnix int64) string {
	return fmt.Sprintf("%sextend:%s:%d", UsageRequestIDPrefix, publicID, expireUnix)
}

// IsAIStudioUpstreamName reports whether name is an AI Studio cache resource name.
func IsAIStudioUpstreamName(name string) bool { return aiStudioName.MatchString(name) }

// VertexUpstreamLocation returns the location of a Vertex cache resource name.
func VertexUpstreamLocation(name string) (string, bool) {
	m := vertexName.FindStringSubmatch(name)
	if m == nil {
		return "", false
	}
	return m[1], true
}

// ValidUpstreamName reports whether an upstream create response name is usable.
func ValidUpstreamName(name string) bool {
	return aiStudioName.MatchString(name) || vertexName.MatchString(name)
}

// Reference is the location of a cachedContent reference in a request body.
type Reference struct {
	Name  string
	Paths []string
}

// FindReference returns the cache referenced by a generateContent or
// countTokens body, or nil. Duplicate keys, snake_case spellings and
// conflicting references are rejected so the validated reference is exactly
// the one sent upstream.
func FindReference(body []byte) (*Reference, error) {
	if !bytes.Contains(body, []byte("ached")) {
		return nil, nil
	}
	root := gjson.ParseBytes(body)
	if !root.IsObject() {
		return nil, nil
	}
	if err := checkReferenceKeys(root, "cachedContent", "generateContentRequest"); err != nil {
		return nil, err
	}
	if nested := root.Get("generateContentRequest"); nested.IsObject() {
		if err := checkReferenceKeys(nested, "cachedContent"); err != nil {
			return nil, err
		}
	}
	var ref *Reference
	for _, path := range referencePaths {
		value := root.Get(path)
		if !value.Exists() || value.Type == gjson.Null {
			continue
		}
		if value.Type != gjson.String {
			return nil, errors.New("cachedContent must be a string")
		}
		name := strings.TrimSpace(value.String())
		if name == "" {
			continue
		}
		if ref == nil {
			ref = &Reference{Name: name}
		} else if ref.Name != name {
			return nil, errors.New("conflicting cachedContent references")
		}
		ref.Paths = append(ref.Paths, path)
	}
	return ref, nil
}

func checkReferenceKeys(obj gjson.Result, uniqueKeys ...string) error {
	seen := make(map[string]bool, len(uniqueKeys))
	var err error
	obj.ForEach(func(key, value gjson.Result) bool {
		name := key.String()
		switch {
		case name == "cached_content":
			err = errors.New("cached_content is not supported, use cachedContent")
		case name == "generate_content_request" && (value.Get("cachedContent").Exists() || value.Get("cached_content").Exists()):
			err = errors.New("generate_content_request is not supported with cachedContent, use generateContentRequest")
		case slices.Contains(uniqueKeys, name):
			if seen[name] {
				err = fmt.Errorf("duplicate %s field", name)
			}
			seen[name] = true
		}
		return err == nil
	})
	return err
}

// RewriteReference replaces every reference location with the upstream name.
func RewriteReference(body []byte, ref *Reference, upstreamName string) ([]byte, error) {
	if ref == nil {
		return body, nil
	}
	out := body
	for _, path := range ref.Paths {
		next, err := sjson.SetBytes(out, path, upstreamName)
		if err != nil {
			return nil, err
		}
		out = next
	}
	return out, nil
}

// CreateRequest is a validated cache creation request.
type CreateRequest struct {
	// Model is the client model name without the "models/" prefix.
	Model       string
	TTL         time.Duration
	DisplayName string
	// TTLExplicit reports whether the client set ttl or expireTime.
	TTLExplicit bool
	payload     map[string]any
}

// TTLForLimit returns the TTL to use under an account limit. A request with an
// explicit TTL above the limit cannot use that account.
func (r *CreateRequest) TTLForLimit(limit time.Duration) (time.Duration, bool) {
	if limit <= 0 || r.TTL <= limit {
		return r.TTL, true
	}
	if r.TTLExplicit {
		return 0, false
	}
	return limit, true
}

// UpstreamBody builds the upstream create body for a model resource.
func (r *CreateRequest) UpstreamBody(upstreamModel, publicID string, ttl time.Duration) ([]byte, error) {
	payload := make(map[string]any, len(r.payload)+3)
	for k, v := range r.payload {
		payload[k] = v
	}
	payload["model"] = upstreamModel
	payload["ttl"] = FormatTTL(ttl)
	payload["displayName"] = UpstreamTagPrefix + publicID
	return json.Marshal(payload)
}

// FormatTTL renders a TTL as whole Google duration seconds.
func FormatTTL(ttl time.Duration) string {
	return strconv.FormatInt(int64(math.Ceil(ttl.Seconds())), 10) + "s"
}

// ParseCreateRequest validates a create body. A missing TTL defaults to one
// hour, capped at maxTTL. Numbers are preserved verbatim.
func ParseCreateRequest(body []byte, now time.Time, maxTTL time.Duration, validModel func(string) bool) (*CreateRequest, error) {
	payload, err := decodePayload(body)
	if err != nil {
		return nil, err
	}
	rawModel, _ := payload["model"].(string)
	model := strings.TrimPrefix(strings.TrimSpace(rawModel), "models/")
	if model == "" {
		return nil, errors.New("model is required")
	}
	if validModel != nil && !validModel(model) {
		return nil, errors.New("model name must be in the format 'models/{model_name}'")
	}
	ttl, err := parseExpiration(payload, now)
	if err != nil {
		return nil, err
	}
	explicit := ttl > 0
	if ttl == 0 {
		ttl = DefaultTTL
		if maxTTL > 0 && ttl > maxTTL {
			ttl = maxTTL
		}
	}
	if maxTTL > 0 && ttl > maxTTL {
		return nil, fmt.Errorf("ttl exceeds the maximum allowed %ds", int64(maxTTL.Seconds()))
	}
	displayName := ""
	if raw, ok := payload["displayName"]; ok && raw != nil {
		s, ok := raw.(string)
		if !ok {
			return nil, errors.New("displayName must be a string")
		}
		if utf8.RuneCountInString(s) > DisplayNameMaxRunes {
			return nil, fmt.Errorf("displayName must be at most %d characters", DisplayNameMaxRunes)
		}
		displayName = s
	}
	for _, key := range []string{"name", "model", "displayName", "ttl", "expireTime", "createTime", "updateTime", "usageMetadata"} {
		delete(payload, key)
	}
	return &CreateRequest{Model: model, TTL: ttl, DisplayName: displayName, TTLExplicit: explicit, payload: payload}, nil
}

// ParsePatchRequest validates a patch body; only the expiration may change.
func ParsePatchRequest(body []byte, updateMask string, now time.Time, maxTTL time.Duration) (time.Duration, error) {
	payload, err := decodePayload(body)
	if err != nil {
		return 0, err
	}
	for key := range payload {
		switch key {
		case "ttl", "expireTime", "name":
		default:
			return 0, errors.New("can not update immutable fields (model or display_name)")
		}
	}
	for _, field := range strings.Split(updateMask, ",") {
		switch strings.TrimSpace(field) {
		case "", "ttl", "expireTime", "expire_time":
		default:
			return 0, errors.New("can not update immutable fields (model or display_name)")
		}
	}
	ttl, err := parseExpiration(payload, now)
	if err != nil {
		return 0, err
	}
	if ttl == 0 {
		return 0, errors.New("ttl or expireTime is required")
	}
	if maxTTL > 0 && ttl > maxTTL {
		return 0, fmt.Errorf("ttl exceeds the maximum allowed %ds", int64(maxTTL.Seconds()))
	}
	return ttl, nil
}

var fieldAliases = map[string]string{
	"display_name":   "displayName",
	"expire_time":    "expireTime",
	"create_time":    "createTime",
	"update_time":    "updateTime",
	"usage_metadata": "usageMetadata",
}

func decodePayload(body []byte) (map[string]any, error) {
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	var payload map[string]any
	if err := dec.Decode(&payload); err != nil || payload == nil {
		return nil, errors.New("request body must be a JSON object")
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("request body must be a JSON object")
	}
	for alias, canonical := range fieldAliases {
		value, ok := payload[alias]
		if !ok {
			continue
		}
		if _, dup := payload[canonical]; dup {
			return nil, fmt.Errorf("only one of %s or %s may be set", canonical, alias)
		}
		delete(payload, alias)
		payload[canonical] = value
	}
	return payload, nil
}

func parseExpiration(payload map[string]any, now time.Time) (time.Duration, error) {
	rawTTL, hasTTL := payload["ttl"]
	rawExpire, hasExpire := payload["expireTime"]
	hasTTL = hasTTL && rawTTL != nil
	hasExpire = hasExpire && rawExpire != nil
	if hasTTL && hasExpire {
		return 0, errors.New("only one of ttl or expireTime may be set")
	}
	if hasTTL {
		s, ok := rawTTL.(string)
		if !ok {
			return 0, errors.New("ttl must be a duration string such as \"3600s\"")
		}
		return parseGoogleDuration(s)
	}
	if hasExpire {
		s, ok := rawExpire.(string)
		if !ok {
			return 0, errors.New("expireTime must be an RFC 3339 timestamp")
		}
		expire, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(s))
		if err != nil {
			return 0, errors.New("expireTime must be an RFC 3339 timestamp")
		}
		ttl := expire.Sub(now)
		if ttl <= 0 {
			return 0, errors.New("expireTime must be in the future")
		}
		return time.Duration(math.Ceil(ttl.Seconds())) * time.Second, nil
	}
	return 0, nil
}

func parseGoogleDuration(raw string) (time.Duration, error) {
	raw = strings.TrimSpace(raw)
	if !strings.HasSuffix(raw, "s") {
		return 0, errors.New("ttl must be a duration string such as \"3600s\"")
	}
	seconds, err := strconv.ParseFloat(strings.TrimSuffix(raw, "s"), 64)
	if err != nil || math.IsNaN(seconds) || math.IsInf(seconds, 0) {
		return 0, errors.New("ttl must be a duration string such as \"3600s\"")
	}
	if seconds <= 0 {
		return 0, errors.New("ttl must be positive")
	}
	if seconds > maxGoogleDurationValue {
		return 0, errors.New("ttl is too large")
	}
	return time.Duration(math.Ceil(seconds)) * time.Second, nil
}

// UpstreamMeta is the metadata returned by an upstream create or patch.
type UpstreamMeta struct {
	Name            string
	TotalTokenCount int64
	ExpireTime      time.Time
}

// ParseUpstreamMeta parses an upstream cache resource body.
func ParseUpstreamMeta(body []byte) UpstreamMeta {
	out := UpstreamMeta{
		Name:            strings.TrimSpace(gjson.GetBytes(body, "name").String()),
		TotalTokenCount: gjson.GetBytes(body, "usageMetadata.totalTokenCount").Int(),
	}
	if raw := gjson.GetBytes(body, "expireTime").String(); raw != "" {
		if t, err := time.Parse(time.RFC3339Nano, raw); err == nil {
			out.ExpireTime = t
		}
	}
	return out
}

// ClampExpire returns the local expiration: the upstream value, never later than limit.
func ClampExpire(upstream, limit time.Time) time.Time {
	if upstream.IsZero() || upstream.After(limit) {
		return limit
	}
	return upstream
}

// IsNotFound reports whether an upstream error means the cache no longer exists.
func IsNotFound(statusCode int, body []byte) bool {
	if statusCode == 404 {
		return true
	}
	if statusCode != 403 && statusCode != 400 {
		return false
	}
	msg := strings.ToLower(gjson.GetBytes(body, "error.message").String())
	return strings.Contains(msg, "cachedcontent not found") || strings.Contains(msg, "cached content not found")
}
