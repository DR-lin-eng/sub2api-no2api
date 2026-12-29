package admin

import (
	"net/http"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/response"
	"github.com/DR-lin-eng/sub2api-no2api/internal/transport/http/server/middleware"
	"github.com/gin-gonic/gin"
)

type pricingCandidatesRequest struct {
	ChannelID          int64  `json:"channel_id" binding:"min=0"`
	BillingModelSource string `json:"billing_model_source" binding:"required,oneof=requested upstream channel_mapped response_model"`
	Sections           []struct {
		Platform string            `json:"platform" binding:"required,max=50"`
		GroupIDs []int64           `json:"group_ids" binding:"required,min=1,max=500,dive,gt=0"`
		Mapping  map[string]string `json:"model_mapping"`
	} `json:"sections" binding:"required,min=1,max=32,dive"`
}

type pricingCandidateResponse struct {
	Platform string   `json:"platform"`
	Model    string   `json:"model"`
	GroupIDs []int64  `json:"group_ids"`
	Aliases  []string `json:"aliases,omitempty"`
}

// PricingCandidates previews unsaved group selections and mappings without
// writing channel data or exposing account objects to the browser.
func (h *ChannelHandler) PricingCandidates(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	if reason, machine := middleware.MachineCredentialReason(c); machine {
		middleware.AbortWithError(c, http.StatusForbidden, reason, "A full administrator session is required")
		return
	}
	var req pricingCandidatesRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid channel pricing selection")
		return
	}
	draft := routing.ChannelPricingDraft{ChannelID: req.ChannelID, BillingModelSource: req.BillingModelSource}
	for _, section := range req.Sections {
		draft.Sections = append(draft.Sections, routing.PricingDraftSection{
			Platform: section.Platform, GroupIDs: section.GroupIDs, Mapping: section.Mapping,
		})
	}
	rows, err := h.catalog.Preview(c.Request.Context(), draft)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	out := make([]pricingCandidateResponse, 0, len(rows))
	for _, row := range rows {
		out = append(out, pricingCandidateResponse{Platform: row.Platform, Model: row.Model, GroupIDs: row.GroupIDs, Aliases: row.Aliases})
	}
	response.Success(c, gin.H{"models": out})
}
