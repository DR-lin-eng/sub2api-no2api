package admin

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/transport/http/handler/dto"
	"github.com/DR-lin-eng/sub2api-no2api/internal/transport/http/server/middleware"
	"github.com/gin-gonic/gin"
)

func adminRedeemCodeForRequest(c *gin.Context, code *domain.RedeemCode) *dto.AdminRedeemCode {
	result := dto.RedeemCodeFromServiceAdmin(code)
	if result != nil && !middleware.CanReadRedeemSecrets(c) {
		result.Code = "********"
	}
	return result
}

func redactPaymentVoucher(c *gin.Context, order *AdminPaymentOrderResult) *AdminPaymentOrderResult {
	if order != nil && !middleware.CanReadRedeemSecrets(c) {
		order.RechargeCode = ""
	}
	return order
}
