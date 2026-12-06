package gateway

import (
	"testing"
)

// Optional concrete collaborators used to be pointers. Interfaces must preserve
// their nil presence semantics before construction side effects run.
func TestGatewayConstructorsPreserveTypedNilCollaborators(t *testing.T) {
	var rate *struct{ GatewayRateLimitPolicy }
	var tokens *struct{ GatewayOpenAITokenProvider }
	var settings *struct{ GatewaySettingsReader }
	var activity *struct{ GatewayLastUsedScheduler }
	svc := NewOpenAIGatewayService(nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, rate, nil, nil, activity, tokens, nil, nil, nil, nil, settings, nil)
	if svc.rateLimitService != nil || svc.openAITokenProvider != nil || svc.settingService != nil || svc.deferredService != nil {
		t.Fatal("optional typed nil became a present gateway collaborator")
	}
	classic := NewGatewayService(nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, rate, nil, nil, nil, activity, nil, nil, nil, nil, settings, nil, nil, nil, nil, nil, nil)
	if classic.rateLimitService != nil || classic.settingService != nil || classic.deferredService != nil {
		t.Fatal("optional typed nil became a present gateway collaborator")
	}
}
