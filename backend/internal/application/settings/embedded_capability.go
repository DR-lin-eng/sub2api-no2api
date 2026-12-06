package settings

import (
	"context"
	"crypto/hmac"
	"encoding/json"
	"net"
	"net/url"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
)

var (
	ErrEmbeddedCapabilityDenied = infraerrors.Forbidden(
		"EMBEDDED_CAPABILITY_DENIED",
		"embedded capability is not enabled for this menu",
	)
	ErrEmbeddedCapabilityInvalid = infraerrors.Unauthorized(
		"EMBEDDED_CAPABILITY_INVALID",
		"embedded capability is invalid",
	)
)

type embeddedCapabilityMenuItem struct {
	ID                 string `json:"id"`
	URL                string `json:"url"`
	Visibility         string `json:"visibility"`
	ForwardAccessToken bool   `json:"forward_access_token"`
}

func NormalizeEmbeddedCapabilityOrigin(raw string) (string, error) {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Scheme == "" || parsed.Hostname() == "" || parsed.User != nil {
		return "", ErrEmbeddedCapabilityDenied
	}
	if !isAllowedEmbeddedCapabilityURL(parsed) {
		return "", ErrEmbeddedCapabilityDenied
	}
	if parsed.RawQuery != "" || parsed.Fragment != "" || (parsed.Path != "" && parsed.Path != "/") {
		return "", ErrEmbeddedCapabilityDenied
	}
	return normalizedHTTPOrigin(parsed), nil
}

func embeddedCapabilityOriginFromURL(raw string) (string, error) {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Scheme == "" || parsed.Hostname() == "" || parsed.User != nil {
		return "", ErrEmbeddedCapabilityDenied
	}
	if !isAllowedEmbeddedCapabilityURL(parsed) {
		return "", ErrEmbeddedCapabilityDenied
	}
	return normalizedHTTPOrigin(parsed), nil
}

func isAllowedEmbeddedCapabilityURL(parsed *url.URL) bool {
	if parsed == nil {
		return false
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme == "https" {
		return true
	}
	if scheme != "http" {
		return false
	}
	hostname := strings.TrimSuffix(strings.ToLower(parsed.Hostname()), ".")
	if hostname == "localhost" {
		return true
	}
	ip := net.ParseIP(hostname)
	return ip != nil && ip.IsLoopback()
}

func normalizedHTTPOrigin(parsed *url.URL) string {
	scheme := strings.ToLower(parsed.Scheme)
	hostname := strings.ToLower(parsed.Hostname())
	port := parsed.Port()
	if (scheme == "https" && port == "443") || (scheme == "http" && port == "80") {
		port = ""
	}
	host := hostname
	if port != "" {
		host = net.JoinHostPort(hostname, port)
	} else if strings.Contains(hostname, ":") {
		host = "[" + hostname + "]"
	}
	return scheme + "://" + host
}

func (s *SettingService) ResolveEmbeddedCapabilityTarget(
	ctx context.Context,
	menuID string,
	targetOrigin string,
	role string,
) (EmbeddedCapabilityTarget, error) {
	result := EmbeddedCapabilityTarget{}
	if s == nil || s.settingRepo == nil {
		return result, ErrEmbeddedCapabilityDenied
	}
	menuID = strings.TrimSpace(menuID)
	requestedOrigin, err := NormalizeEmbeddedCapabilityOrigin(targetOrigin)
	if err != nil || menuID == "" || len(menuID) > 128 {
		return result, ErrEmbeddedCapabilityDenied
	}

	raw := s.GetCustomMenuItemsRaw(ctx)
	var items []embeddedCapabilityMenuItem
	if err := json.Unmarshal([]byte(raw), &items); err != nil {
		return result, ErrEmbeddedCapabilityDenied
	}
	for _, item := range items {
		if strings.TrimSpace(item.ID) != menuID {
			continue
		}
		if !item.ForwardAccessToken || (item.Visibility == "admin" && role != domain.RoleAdmin) {
			return result, ErrEmbeddedCapabilityDenied
		}
		configuredOrigin, originErr := embeddedCapabilityOriginFromURL(item.URL)
		if originErr != nil || !hmac.Equal([]byte(configuredOrigin), []byte(requestedOrigin)) {
			return result, ErrEmbeddedCapabilityDenied
		}
		return EmbeddedCapabilityTarget{MenuID: menuID, Origin: configuredOrigin}, nil
	}
	return result, ErrEmbeddedCapabilityDenied
}

type EmbeddedCapabilityTarget = domain.EmbeddedCapabilityTarget
