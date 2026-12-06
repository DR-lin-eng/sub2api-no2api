package ports

import (
	"context"

	req "github.com/imroc/req/v3"
)

// PrivacyClientFactory creates an HTTP client for privacy API calls.
// Injected from repository layer to avoid import cycles.
type PrivacyClientFactory func(ctx context.Context, proxyURL string) (*req.Client, error)
