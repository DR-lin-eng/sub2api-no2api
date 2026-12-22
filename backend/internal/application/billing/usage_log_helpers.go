package billing

import (
	"strings"
)

func OptionalTrimmedStringPtr(raw string) *string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

// UsageSentModel keeps explicit wire provenance for HTTP passthrough, where
// an identity mapping is still evidence that the upstream model was observed.
func UsageSentModel(sent, model, requested string, passthrough bool) *string {
	if passthrough {
		return OptionalTrimmedStringPtr(sent)
	}
	return OptionalUsageUpstreamModel(sent, model, requested)
}

// optionalUsageUpstreamModel keeps the column sparse for ordinary requests
// while preserving every mapping shape that cannot be reconstructed from model
// alone. In particular, channel mappings can leave upstreamModel == model while
// requestedModel differs, and looped channel/account mappings can make the final
// upstream equal the original request.
func OptionalUsageUpstreamModel(upstreamModel, model, requestedModel string) *string {
	upstreamModel = strings.TrimSpace(upstreamModel)
	if upstreamModel == "" {
		return nil
	}
	model = strings.TrimSpace(model)
	requestedModel = strings.TrimSpace(requestedModel)
	if upstreamModel == model && requestedModel == model {
		return nil
	}
	return OptionalTrimmedStringPtr(upstreamModel)
}

func ForwardResultBillingModel(requestedModel, upstreamModel string) string {
	if trimmed := strings.TrimSpace(requestedModel); trimmed != "" {
		return trimmed
	}
	return strings.TrimSpace(upstreamModel)
}

func OptionalInt64Ptr(v int64) *int64 {
	if v == 0 {
		return nil
	}
	return &v
}
