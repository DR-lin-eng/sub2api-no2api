//go:build unit

package domain

import (
	"testing"
)

func TestPlatformRegistryMembership(t *testing.T) {
	ids := ConcretePlatformIDs()
	if len(ids) != 15 {
		t.Fatalf("expected 15 concrete platforms, got %d: %v", len(ids), ids)
	}
	seen := map[string]bool{}
	for _, id := range ids {
		if seen[id] {
			t.Fatalf("duplicate platform %q", id)
		}
		seen[id] = true
	}
	if IsConcretePlatform(PlatformComposite) {
		t.Fatal("composite must not be a concrete platform")
	}
	for _, id := range []string{PlatformKimi, PlatformZhipu, PlatformDeepseek, PlatformMiniMax} {
		if !IsCNProviderPlatform(id) || !IsMultiProtocolPlatform(id) || IsModelRoutedPlatform(id) {
			t.Fatalf("%s must be a CN multi-protocol provider routed by inbound protocol", id)
		}
	}
	for _, id := range []string{PlatformOpenCodeGo, PlatformCommandCode, PlatformCline} {
		if IsCNProviderPlatform(id) || !IsMultiProtocolPlatform(id) || !IsModelRoutedPlatform(id) || !UsesOpenAIGateway(id) {
			t.Fatalf("%s must be a model-routed multi-protocol OpenAI-gateway provider", id)
		}
	}
	for _, id := range []string{PlatformTypeSafe, PlatformMultimodal, PlatformAnthropic, PlatformGemini} {
		if UsesOpenAIGateway(id) || IsMultiProtocolPlatform(id) {
			t.Fatalf("%s must stay outside the OpenAI multi-protocol family", id)
		}
	}
}

func TestPlatformsReturnsCopy(t *testing.T) {
	list := Platforms()
	list[0].ID = "mutated"
	if spec, ok := LookupPlatform(PlatformAnthropic); !ok || spec.ID != PlatformAnthropic {
		t.Fatal("Platforms must not expose the registry backing array")
	}
}
