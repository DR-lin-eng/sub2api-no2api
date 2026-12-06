package service

import (
	"context"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/accounttransport"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

func TestWithHTTPUpstreamProfile_DefaultKeepsContext(t *testing.T) {
	ctx := context.Background()
	got := accounttransport.WithHTTPUpstreamProfile(ctx, HTTPUpstreamProfileDefault)
	if got != ctx {
		t.Fatal("default profile should not wrap context")
	}
}

func TestWithHTTPUpstreamProfile_OpenAI(t *testing.T) {
	ctx := accounttransport.WithHTTPUpstreamProfile(context.TODO(), HTTPUpstreamProfileOpenAI)
	if profile := accounttransport.HTTPUpstreamProfileFromContext(ctx); profile != HTTPUpstreamProfileOpenAI {
		t.Fatalf("expected profile %q, got %q", HTTPUpstreamProfileOpenAI, profile)
	}
}

func TestWithHTTPUpstreamRedirectsDisabled(t *testing.T) {
	//nolint:staticcheck // Exercises the defensive nil-context fallback.
	ctx := accounttransport.WithHTTPUpstreamRedirectsDisabled(nil)
	if !accounttransport.HTTPUpstreamRedirectsDisabled(ctx) {
		t.Fatal("expected redirects to be disabled")
	}
	if accounttransport.HTTPUpstreamRedirectsDisabled(context.Background()) {
		t.Fatal("redirects should remain enabled by default")
	}
}

func TestOpenAIHTTPUpstreamProfile_StreamOnly(t *testing.T) {
	apiKey := &Account{Type: AccountTypeAPIKey}
	oauth := &Account{Type: AccountTypeOAuth}

	if got := accounttransport.OpenAIHTTPUpstreamProfile(context.Background(), apiKey, true); got != HTTPUpstreamProfileOpenAIStream {
		t.Fatalf("API-key stream profile = %q, want %q", got, HTTPUpstreamProfileOpenAIStream)
	}
	if got := accounttransport.OpenAIHTTPUpstreamProfile(context.Background(), apiKey, false); got != HTTPUpstreamProfileOpenAI {
		t.Fatalf("API-key non-stream profile = %q, want %q", got, HTTPUpstreamProfileOpenAI)
	}
	if got := accounttransport.OpenAIHTTPUpstreamProfile(context.Background(), oauth, true); got != HTTPUpstreamProfileOpenAIStream {
		t.Fatalf("OAuth stream profile = %q, want %q", got, HTTPUpstreamProfileOpenAIStream)
	}
	imageCtx := domain.WithOpenAIImageGenerationIntent(context.Background())
	if got := accounttransport.OpenAIHTTPUpstreamProfile(imageCtx, oauth, true); got != HTTPUpstreamProfileOpenAI {
		t.Fatalf("image generation stream profile = %q, want %q", got, HTTPUpstreamProfileOpenAI)
	}
}
