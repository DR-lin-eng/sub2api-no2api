package catalog

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

type CustomModelRequestAdapterDefinition struct {
	Version int `json:"version"`
	Match   struct {
		Endpoint string `json:"endpoint"`
		Mode     string `json:"mode"`
	} `json:"match"`
	Upstream struct {
		Path        string `json:"path"`
		ContentType string `json:"content_type"`
	} `json:"upstream"`
	Headers struct {
		Set map[string]any `json:"set"`
	} `json:"headers"`
	Body struct {
		Mode  string         `json:"mode"`
		Value map[string]any `json:"value"`
	} `json:"body"`
}

const (
	maxCustomModelRequestAdapterBytes       = 64 << 10
	MaxCustomModelAdaptedRequestOverhead    = 256 << 10
	MaxCustomModelRenderedUpstreamPathBytes = 8 << 10

	customModelEndpointMatchExact  = "exact"
	CustomModelEndpointMatchPrefix = "prefix"
)

func ValidateCustomModelRequestAdapter(rawAdapter map[string]any) error {
	if len(rawAdapter) == 0 {
		return nil
	}
	encoded, err := json.Marshal(rawAdapter)
	if err != nil {
		return fmt.Errorf("%w: request adapter is not valid JSON", domain.ErrCustomModelConfigInvalid)
	}
	if len(encoded) > maxCustomModelRequestAdapterBytes {
		return fmt.Errorf("%w: request adapter exceeds %d bytes", domain.ErrCustomModelConfigInvalid, maxCustomModelRequestAdapterBytes)
	}
	var adapter CustomModelRequestAdapterDefinition
	if err := json.Unmarshal(encoded, &adapter); err != nil {
		return fmt.Errorf("%w: decode request adapter", domain.ErrCustomModelConfigInvalid)
	}
	if adapter.Version != 0 && adapter.Version != 1 {
		return fmt.Errorf("%w: unsupported request adapter version %d", domain.ErrCustomModelConfigInvalid, adapter.Version)
	}
	switch strings.ToLower(strings.TrimSpace(adapter.Match.Mode)) {
	case "", customModelEndpointMatchExact, CustomModelEndpointMatchPrefix:
	default:
		return fmt.Errorf("%w: unsupported match mode %q", domain.ErrCustomModelConfigInvalid, adapter.Match.Mode)
	}
	for field, path := range map[string]string{
		"match endpoint": adapter.Match.Endpoint,
		"upstream path":  adapter.Upstream.Path,
	} {
		path = strings.TrimSpace(path)
		if path == "" {
			continue
		}
		if !IsCustomModelAbsolutePath(path) {
			return fmt.Errorf("%w: %s must be an absolute URL path", domain.ErrCustomModelConfigInvalid, field)
		}
		if err := validateCustomModelTemplateString(path); err != nil {
			return err
		}
	}
	contentType := strings.ToLower(strings.TrimSpace(adapter.Upstream.ContentType))
	switch contentType {
	case "", "preserve", "application/json", "multipart/form-data":
	default:
		return fmt.Errorf("%w: unsupported content type %q", domain.ErrCustomModelConfigInvalid, contentType)
	}
	bodyMode := strings.ToLower(strings.TrimSpace(adapter.Body.Mode))
	switch bodyMode {
	case "", "off", "merge", "replace":
	default:
		return fmt.Errorf("%w: unsupported body mode %q", domain.ErrCustomModelConfigInvalid, bodyMode)
	}
	if contentType == "multipart/form-data" && bodyMode != "" && bodyMode != "off" {
		return fmt.Errorf("%w: multipart request bodies only support off mode", domain.ErrCustomModelConfigInvalid)
	}
	for name, rawValue := range adapter.Headers.Set {
		value, ok := rawValue.(string)
		if !ok {
			return fmt.Errorf("%w: header %q must be a string", domain.ErrCustomModelConfigInvalid, name)
		}
		if _, _, err := domain.NormalizeHeaderOverrideEntry(name, value); err != nil {
			return fmt.Errorf("%w: %v", domain.ErrCustomModelConfigInvalid, err)
		}
		if err := validateCustomModelTemplateString(value); err != nil {
			return err
		}
	}
	return validateCustomModelTemplateValue(adapter.Body.Value)
}

func validateCustomModelTemplateValue(value any) error {
	switch typed := value.(type) {
	case string:
		return validateCustomModelTemplateString(typed)
	case map[string]any:
		for _, item := range typed {
			if err := validateCustomModelTemplateValue(item); err != nil {
				return err
			}
		}
	case []any:
		for _, item := range typed {
			if err := validateCustomModelTemplateValue(item); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateCustomModelTemplateString(value string) error {
	remaining := value
	for {
		start := strings.Index(remaining, "{{")
		if start < 0 {
			if strings.Contains(remaining, "}}") {
				return fmt.Errorf("%w: unmatched template delimiter", domain.ErrCustomModelConfigInvalid)
			}
			return nil
		}
		endOffset := strings.Index(remaining[start+2:], "}}")
		if endOffset < 0 {
			return fmt.Errorf("%w: unterminated template variable", domain.ErrCustomModelConfigInvalid)
		}
		path := strings.TrimSpace(remaining[start+2 : start+2+endOffset])
		if !strings.HasPrefix(path, "request.") || len(path) <= len("request.") || strings.ContainsAny(path, "{} \t\r\n") {
			return fmt.Errorf("%w: invalid template variable %q", domain.ErrCustomModelConfigInvalid, path)
		}
		remaining = remaining[start+2+endOffset+2:]
	}
}

func IsCustomModelAbsolutePath(path string) bool {
	return strings.HasPrefix(path, "/") &&
		!strings.HasPrefix(path, "//") &&
		!strings.Contains(path, "://") &&
		!strings.ContainsAny(path, "\\?#\r\n")
}
