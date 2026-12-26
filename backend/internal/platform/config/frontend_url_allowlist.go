package config

import (
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"

	"golang.org/x/net/http/httpguts"
)

// A reset base can include a deployment path. Only the configured string is
// used in mail. The canonical origin is used solely for comparison.
func parseFrontendBase(raw string) (*url.URL, error) {
	if strings.ContainsAny(raw, " \t\r\n?#\\") {
		return nil, fmt.Errorf("invalid frontend base URL")
	}
	u, err := url.Parse(raw)
	if err != nil || !isHTTPScheme(u.Scheme) || u.Hostname() == "" || !httpguts.ValidHostHeader(u.Host) ||
		strings.HasSuffix(u.Host, ":") || strings.ContainsAny(u.Host, "*%") {
		return nil, fmt.Errorf("invalid HTTP(S) host")
	}
	if u.User != nil {
		return nil, fmt.Errorf("must not include userinfo")
	}
	if port := u.Port(); port != "" {
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 || strconv.Itoa(n) != port {
			return nil, fmt.Errorf("invalid port")
		}
	}
	return u, nil
}

// NormalizeFrontendURLAllowlist validates, trims trailing slashes, and
// deduplicates the configured bases while retaining administrator order.
func NormalizeFrontendURLAllowlist(entries []string) ([]string, error) {
	normalized := make([]string, 0, len(entries))
	seen := make(map[string]struct{}, len(entries))
	for i, entry := range entries {
		cleaned := strings.TrimSpace(entry)
		_, err := parseFrontendBase(cleaned)
		if err != nil {
			return nil, fmt.Errorf("invalid frontend URL at position %d: %w", i+1, err)
		}
		cleaned = strings.TrimRight(cleaned, "/")
		if _, exists := seen[cleaned]; exists {
			continue
		}
		seen[cleaned] = struct{}{}
		normalized = append(normalized, cleaned)
	}
	return normalized, nil
}

// NormalizeFrontendOrigin canonicalizes an http(s) origin. Request origins
// require an empty path, while configured base URLs may contain a path.
func NormalizeFrontendOrigin(raw string, requireEmptyPath bool) string {
	u, err := parseFrontendBase(strings.TrimSpace(raw))
	if err != nil || (requireEmptyPath && u.Path != "") {
		return ""
	}
	scheme := u.Scheme
	hostname := strings.ToLower(u.Hostname())
	port := u.Port()
	if (scheme == "http" && port == "80") || (scheme == "https" && port == "443") {
		port = ""
	}
	if port != "" {
		return scheme + "://" + net.JoinHostPort(hostname, port)
	}
	if strings.Contains(hostname, ":") {
		return scheme + "://[" + hostname + "]"
	}
	return scheme + "://" + hostname
}

func validateFrontendURLAllowlist(cfg *Config) error {
	if len(cfg.Server.FrontendURLAllowlist) == 0 {
		return nil
	}
	values, err := NormalizeFrontendURLAllowlist(cfg.Server.FrontendURLAllowlist)
	if err != nil {
		return fmt.Errorf("server.frontend_url_allowlist invalid: %w", err)
	}
	cfg.Server.FrontendURLAllowlist = values
	for _, value := range values {
		warnIfInsecureURL("server.frontend_url_allowlist", value)
	}
	return nil
}
