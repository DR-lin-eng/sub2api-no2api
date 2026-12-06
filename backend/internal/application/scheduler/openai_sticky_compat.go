package scheduler

import (
	"context"
	"strings"
)

type openAILegacySessionHashContextKey struct{}

var OpenAILegacySessionHashKey = openAILegacySessionHashContextKey{}

type OpenAISessionHashMetadata struct {
	LegacyHash               string `json:"-" yaml:"-"`
	ContentDerived           bool   `json:"-" yaml:"-"`
	ContentRequestTracked    bool   `json:"-" yaml:"-"`
	ContentRequestConcurrent bool   `json:"-" yaml:"-"`
	ContentRequestOverflow   bool   `json:"-" yaml:"-"`
}

func OpenAISessionHashMetadataFromContext(ctx context.Context) OpenAISessionHashMetadata {
	if ctx == nil {
		return OpenAISessionHashMetadata{}
	}
	value := ctx.Value(OpenAILegacySessionHashKey)
	switch metadata := value.(type) {
	case OpenAISessionHashMetadata:
		metadata.LegacyHash = strings.TrimSpace(metadata.LegacyHash)
		return metadata
	case string:
		return OpenAISessionHashMetadata{LegacyHash: strings.TrimSpace(metadata)}
	default:
		return OpenAISessionHashMetadata{}
	}
}

func OpenAIContentSessionRequestTracked(ctx context.Context) bool {
	metadata := OpenAISessionHashMetadataFromContext(ctx)
	return metadata.ContentDerived && metadata.ContentRequestTracked
}

func OpenAIContentSessionRequestOverflow(ctx context.Context) bool {
	metadata := OpenAISessionHashMetadataFromContext(ctx)
	return metadata.ContentDerived && metadata.ContentRequestTracked && metadata.ContentRequestOverflow
}
