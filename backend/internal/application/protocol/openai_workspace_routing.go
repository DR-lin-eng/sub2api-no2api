package protocol

import (
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

const (
	OpenAIAccountRoutingOverrideHeader  = "x-openai-account-routing-override"
	OpenAIWorkspaceRoutingDiscoveryURL  = "https://chatgpt.com/backend-api/wham/accounts/check"
	OpenAIWorkspaceRoutingTimeout       = 10 * time.Second
	OpenAIWorkspaceRoutingBodyLimit     = 1 << 20
	OpenAIWorkspaceRoutingCacheControl  = "no-store"
	OpenAIWorkspaceRoutingDeniedTTL     = time.Minute
	OpenAIWorkspaceRoutingFailureReason = domain.GatewayFailureReason("openai_workspace_routing_unavailable")
)
