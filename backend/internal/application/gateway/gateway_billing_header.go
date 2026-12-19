package gateway

import (
	"regexp"
	"strings"

	clientidentity "github.com/DR-lin-eng/sub2api-no2api/internal/application/clientidentity"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/claude"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/jsonview"
	"github.com/tidwall/gjson"
)

// ccVersionInBillingRe matches the semver part of cc_version.
var ccVersionInBillingRe = regexp.MustCompile(`cc_version=\d+\.\d+\.\d+`)

var ccVersionWithFingerprintInBillingRe = regexp.MustCompile(`cc_version=\d+\.\d+\.\d+\.[0-9a-fA-F]{3}\b`)

// effectiveBillingUserAgent follows the final OAuth header selection, including
// forced mimicry when fingerprint unification is disabled.
func effectiveBillingUserAgent(tokenType string, mimicClaudeCode bool, fingerprint *domain.Fingerprint) string {
	if tokenType == "oauth" && mimicClaudeCode {
		return claude.DefaultHeaders["User-Agent"]
	}
	if fingerprint == nil {
		return ""
	}
	return fingerprint.UserAgent
}

// syncBillingHeaderVersion rewrites cc_version in x-anthropic-billing-header
// system text blocks to match the version extracted from userAgent.
// Only touches system array blocks whose text starts with "x-anthropic-billing-header".
func syncBillingHeaderVersion(body []byte, userAgent string) []byte {
	version := clientidentity.ExtractCLIVersion(userAgent)
	if version == "" || len(body) == 0 {
		return body
	}

	systemResult := jsonview.ParseRaw(body).Get("system")
	if !systemResult.IsArray() {
		return body
	}

	replacement := "cc_version=" + version
	// The fingerprint depends only on the original messages and version, so it
	// is the same for every billing block. Compute it lazily, at most once.
	fingerprintedReplacement := ""
	var edits []jsonview.Edit
	systemResult.ForEach(func(_, item gjson.Result) bool {
		text := item.Get("text")
		if text.Exists() && text.Type == gjson.String &&
			strings.HasPrefix(text.String(), "x-anthropic-billing-header") {
			if fingerprintedReplacement == "" && ccVersionWithFingerprintInBillingRe.MatchString(text.Str) {
				fingerprintedReplacement = replacement + "." + computeClaudeCodeFingerprint(body, version)
			}
			newText := ccVersionWithFingerprintInBillingRe.ReplaceAllString(text.String(), fingerprintedReplacement)
			newText = ccVersionInBillingRe.ReplaceAllString(newText, replacement)
			if newText != text.String() {
				if edit, ok := jsonview.NewEdit(text, mustJSONString(newText)); ok {
					edits = append(edits, edit)
				}
			}
		}
		return true
	})
	if out, ok := jsonview.Apply(body, edits); ok {
		return out
	}
	return body
}
