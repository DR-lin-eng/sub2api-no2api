package admin

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/service"
	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/response"
	"github.com/gin-gonic/gin"
)

// GetStatusSummary returns per-status account counts under the active
// non-status filters for the admin accounts health KPI bar.
// GET /api/v1/admin/accounts/status-summary
func (h *AccountHandler) GetStatusSummary(c *gin.Context) {
	summaryService, ok := h.adminService.(service.AdminAccountStatusSummaryService)
	if !ok {
		response.Error(c, http.StatusServiceUnavailable, "account service does not support status summary")
		return
	}

	platform := c.Query("platform")
	accountType := c.Query("type")
	search := strings.TrimSpace(c.Query("search"))
	if len(search) > 100 {
		search = search[:100]
	}
	privacyMode := strings.TrimSpace(c.Query("privacy_mode"))

	oauthQuotaFilter, filterErr := parseAccountOAuthQuotaFilter(c)
	if filterErr != nil {
		response.ErrorFrom(c, filterErr)
		return
	}
	planTypeFilter, planFilterErr := parseAccountOAuthPlanFilter(c)
	if planFilterErr != nil {
		response.ErrorFrom(c, planFilterErr)
		return
	}
	excelBPSFilter, bpsFilterErr := parseAccountExcelBPSFilter(c)
	if bpsFilterErr != nil {
		response.ErrorFrom(c, bpsFilterErr)
		return
	}

	var groupID int64
	if groupIDStr := c.Query("group"); groupIDStr != "" {
		if groupIDStr == accountListGroupUngroupedQueryValue {
			groupID = service.AccountListGroupUngrouped
		} else {
			parsedGroupID, parseErr := strconv.ParseInt(groupIDStr, 10, 64)
			if parseErr != nil || parsedGroupID < 0 {
				response.ErrorFrom(c, infraerrors.BadRequest("INVALID_GROUP_FILTER", "invalid group filter"))
				return
			}
			groupID = parsedGroupID
		}
	}

	summary, err := summaryService.GetAccountStatusSummary(c.Request.Context(), service.AccountStatusSummaryFilter{
		Platform:         platform,
		AccountType:      accountType,
		Search:           search,
		GroupID:          groupID,
		PrivacyMode:      privacyMode,
		OAuthQuotaFilter: oauthQuotaFilter,
		ExcelBPSFilter:   excelBPSFilter,
		PlanTypeFilter:   planTypeFilter,
	})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, summary)
}
