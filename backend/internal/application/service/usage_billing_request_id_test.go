package service

import (
	"context"
	"testing"

	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/ctxkey"
	"github.com/stretchr/testify/require"
)

func TestUsageBillingRequestIDIgnoresCorrelationIDs(t *testing.T) {
	for _, clientID := range []string{"anything", " local:chosen ", "订阅请求"} {
		t.Run(clientID, func(t *testing.T) {
			ctx := context.WithValue(context.Background(), ctxkey.ClientRequestID, clientID)
			ctx = context.WithValue(ctx, ctxkey.RequestID, "attacker-fixed")
			first := context.WithValue(ctx, ctxkey.UsageBillingRequestID, "server-first")
			second := context.WithValue(ctx, ctxkey.UsageBillingRequestID, "server-second")
			require.Equal(t, "local:server-first", gatewaycore.ResolveUsageBillingRequestID(first, "upstream-fixed"))
			require.Equal(t, "local:server-second", gatewaycore.ResolveUsageBillingRequestID(second, "upstream-fixed"))
			require.Equal(t, "local:server-first", gatewaycore.ResolveUsageBillingPayloadFingerprint(first, ""))
			require.Equal(t, "payload-hash", gatewaycore.ResolveUsageBillingPayloadFingerprint(first, "payload-hash"))
		})
	}
}

func TestUsageBillingRequestIDWithoutTrustedContext(t *testing.T) {
	ctx := context.WithValue(context.Background(), ctxkey.ClientRequestID, "anything")
	ctx = context.WithValue(ctx, ctxkey.RequestID, "anything")
	first := gatewaycore.ResolveUsageBillingRequestID(ctx, "")
	second := gatewaycore.ResolveUsageBillingRequestID(ctx, "")
	// Correlation metadata must not turn separate billable operations into retries.
	require.Contains(t, first, "generated:")
	require.NotEqual(t, first, second)
	require.Empty(t, gatewaycore.ResolveUsageBillingPayloadFingerprint(ctx, ""))
	// Background jobs retain the existing explicit, stable settlement ID contract.
	for _, jobContext := range []context.Context{nil, context.Background()} {
		require.Equal(t, "server-job-id", gatewaycore.ResolveUsageBillingRequestID(jobContext, "server-job-id"))
	}
}
