package gateway

import (
	"context"
	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/ctxkey"
	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"strings"
)

func ensureOllamaPricing(ctx context.Context, c *gin.Context, account *domain.Account, body []byte, resolver GatewayModelPricingResolver, billing GatewayBillingEngine) error {
	if account == nil || !account.IsOllamaCloud() {
		return nil
	}
	model := strings.TrimSpace(gjson.GetBytes(body, "model").String())
	outbound := account.GetMappedModel(model)
	if outbound == "" {
		outbound = model
	}
	if lookup, ok := billing.(interface{ HasIdentifiedPositiveTokenPricing(string) bool }); ok && !strings.Contains(strings.ToLower(outbound), "claude") && lookup.HasIdentifiedPositiveTokenPricing(outbound) {
		return nil
	}
	var group *domain.Group
	var groupID *int64
	if ctx != nil {
		group, _ = ctx.Value(ctxkey.Group).(*domain.Group)
	}
	if group == nil && c != nil {
		if raw, ok := c.Get("api_key"); ok {
			if key, ok := raw.(*domain.APIKey); ok && key != nil {
				group, groupID = key.Group, key.GroupID
			}
		}
	}
	if group != nil {
		id := group.ID
		groupID = &id
	}
	if resolver != nil {
		for _, name := range []string{model, outbound} {
			resolved := resolver.Resolve(ctx, domain.PricingInput{Model: name, Group: group, GroupID: groupID})
			if resolved != nil && (resolved.Source == appbilling.PricingSourceGroup || resolved.Source == appbilling.PricingSourceChannel) && appbilling.ResolvedConfiguredPriceHasValue(resolved) {
				return nil
			}
		}
	}
	if c != nil {
		ops.MarkOpsClientBusinessLimited(c, domain.OpsClientBusinessLimitedReasonLocalModelConfiguration)
		ops.MarkResponseCommitted(c)
		payload := gin.H{"error": gin.H{"type": "invalid_request_error", "code": "MODEL_PRICING_MISSING", "message": "Ollama Cloud model has no configured price"}}
		if c.Request != nil && strings.HasSuffix(strings.TrimRight(c.Request.URL.Path, "/"), "/messages") {
			payload["type"] = "error"
		}
		c.JSON(400, payload)
	}
	return infraerrors.BadRequest("MODEL_PRICING_MISSING", "Ollama Cloud model has no configured price")
}
