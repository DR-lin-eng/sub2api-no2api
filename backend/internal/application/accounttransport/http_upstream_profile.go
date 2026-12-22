package accounttransport

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// HTTPUpstreamProfile marks HTTP upstream requests that need provider-specific
// transport policy.
type HTTPUpstreamProfile string

const (
	HTTPUpstreamProfileDefault      HTTPUpstreamProfile = ""
	HTTPUpstreamProfileOpenAI       HTTPUpstreamProfile = "openai"
	HTTPUpstreamProfileOpenAIStream HTTPUpstreamProfile = "openai_stream"
)

type httpUpstreamProfileContextKey struct{}

type httpUpstreamDisableRedirectsContextKey struct{}

type httpUpstreamPublicDestinationContextKey struct{}

type httpUpstreamPublicUploadContextKey struct{}
type httpUpstreamPublicVideoContextKey struct{}

type openAIStreamSchedulingContextKey struct{}

// WithHTTPUpstreamProfile injects an upstream transport profile into ctx.
func WithHTTPUpstreamProfile(ctx context.Context, profile HTTPUpstreamProfile) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	if profile == HTTPUpstreamProfileDefault {
		return ctx
	}
	return context.WithValue(ctx, httpUpstreamProfileContextKey{}, profile)
}

// HTTPUpstreamProfileFromContext resolves the upstream transport profile from ctx.
func HTTPUpstreamProfileFromContext(ctx context.Context) HTTPUpstreamProfile {
	if ctx == nil {
		return HTTPUpstreamProfileDefault
	}
	profile, ok := ctx.Value(httpUpstreamProfileContextKey{}).(HTTPUpstreamProfile)
	if !ok {
		return HTTPUpstreamProfileDefault
	}
	switch profile {
	case HTTPUpstreamProfileOpenAI, HTTPUpstreamProfileOpenAIStream:
		return profile
	default:
		return HTTPUpstreamProfileDefault
	}
}

// WithHTTPUpstreamRedirectsDisabled prevents credential-bearing probes from
// following redirects through the shared upstream client.
func WithHTTPUpstreamRedirectsDisabled(ctx context.Context) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, httpUpstreamDisableRedirectsContextKey{}, true)
}

func HTTPUpstreamRedirectsDisabled(ctx context.Context) bool {
	return ctx != nil && ctx.Value(httpUpstreamDisableRedirectsContextKey{}) == true
}

// WithHTTPUpstreamPublicDestination requires public destination validation and
// DNS pinning for user-controlled image downloads, independently of upstream
// allowlist settings. The selected account egress route is still preserved.
func WithHTTPUpstreamPublicDestination(ctx context.Context) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, httpUpstreamPublicDestinationContextKey{}, true)
}

func HTTPUpstreamPublicDestination(ctx context.Context) bool {
	return ctx != nil && ctx.Value(httpUpstreamPublicDestinationContextKey{}) == true
}

// PublicVideoDownloadTimeout bounds the complete video transfer, including
// redirects. Keep the shorter image download budget for other callers.
const PublicVideoDownloadTimeout = 2 * time.Minute

func WithPublicVideoDownload(ctx context.Context) context.Context {
	ctx = WithHTTPUpstreamPublicDestination(WithHTTPUpstreamRedirectsDisabled(ctx))
	return context.WithValue(ctx, httpUpstreamPublicVideoContextKey{}, true)
}

func IsPublicVideoDownload(ctx context.Context) bool {
	return ctx != nil && ctx.Value(httpUpstreamPublicVideoContextKey{}) == true
}

// WithHTTPUpstreamPublicUpload marks a bounded PUT to an upstream-issued HTTPS
// storage URL. It retains public-IP/DNS validation and never follows redirects.
// It does not authorize POSTs, private destinations, or credential forwarding.
func WithHTTPUpstreamPublicUpload(ctx context.Context) context.Context {
	ctx = WithHTTPUpstreamPublicDestination(WithHTTPUpstreamRedirectsDisabled(ctx))
	return context.WithValue(ctx, httpUpstreamPublicUploadContextKey{}, true)
}

func HTTPUpstreamPublicUpload(ctx context.Context) bool {
	return ctx != nil && ctx.Value(httpUpstreamPublicUploadContextKey{}) == true
}

// WithOpenAIStreamScheduling marks scheduler work that will open a streaming
// OpenAI-compatible upstream request. Stream degradation only affects these
// requests; non-stream scheduling keeps its existing behavior.
func WithOpenAIStreamScheduling(ctx context.Context, stream bool) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	if !stream {
		return ctx
	}
	return context.WithValue(ctx, openAIStreamSchedulingContextKey{}, true)
}

func IsOpenAIStreamScheduling(ctx context.Context) bool {
	return ctx != nil && ctx.Value(openAIStreamSchedulingContextKey{}) == true
}

// OpenAIStreamResponseHeaderTimeoutError distinguishes the stream response-
// header deadline from dial, TLS, caller-context, and non-stream timeouts.
type OpenAIStreamResponseHeaderTimeoutError struct {
	err error
}

func (e *OpenAIStreamResponseHeaderTimeoutError) Error() string {
	if e == nil || e.err == nil {
		return "openai stream response header timeout"
	}
	return e.err.Error()
}

func (e *OpenAIStreamResponseHeaderTimeoutError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.err
}

func (e *OpenAIStreamResponseHeaderTimeoutError) Timeout() bool { return true }

func (e *OpenAIStreamResponseHeaderTimeoutError) Temporary() bool { return true }

// WrapOpenAIStreamResponseHeaderTimeout wraps only the stable errors emitted by
// net/http and x/net/http2 when ResponseHeaderTimeout expires.
func WrapOpenAIStreamResponseHeaderTimeout(err error) error {
	if err == nil {
		return nil
	}
	message := strings.ToLower(err.Error())
	if !strings.Contains(message, "timeout awaiting response headers") {
		return err
	}
	return &OpenAIStreamResponseHeaderTimeoutError{err: err}
}

func IsOpenAIStreamResponseHeaderTimeout(err error) bool {
	var target *OpenAIStreamResponseHeaderTimeoutError
	return errors.As(err, &target)
}

func OpenAIHTTPUpstreamProfile(ctx context.Context, _ *domain.Account, stream bool) HTTPUpstreamProfile {
	if stream && !domain.OpenAIImageGenerationIntentFromContext(ctx) {
		return HTTPUpstreamProfileOpenAIStream
	}
	return HTTPUpstreamProfileOpenAI
}
