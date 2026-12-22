package errorpolicy

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/upstreamerror"
	"github.com/gin-gonic/gin"
)

const errorPassthroughServiceContextKey = "error_passthrough_service"

// BindErrorPassthroughService 将错误透传服务绑定到请求上下文，供 service 层在非 failover 场景下复用规则。
func BindErrorPassthroughService(c *gin.Context, svc *ErrorPassthroughService) {
	if c == nil || svc == nil {
		return
	}
	c.Set(errorPassthroughServiceContextKey, svc)
}

func GetBoundErrorPassthroughService(c *gin.Context) ports.ErrorPassthroughMatcher {
	if c == nil {
		return nil
	}
	v, ok := c.Get(errorPassthroughServiceContextKey)
	if !ok {
		return nil
	}
	svc, ok := v.(*ErrorPassthroughService)
	if !ok {
		return nil
	}
	return svc
}

// applyErrorPassthroughRule 按规则改写错误响应；未命中时返回默认响应参数。
func ApplyErrorPassthroughRule(
	c *gin.Context,
	platform string,
	upstreamStatus int,
	responseBody []byte,
	defaultStatus int,
	defaultErrType string,
	defaultErrMsg string,
) (status int, errType string, errMsg string, matched bool) {
	return ApplyErrorPassthroughRuleWithMessage(
		c, platform, upstreamStatus, responseBody, defaultStatus, defaultErrType, defaultErrMsg, upstreamerror.ExtractUpstreamErrorMessage,
	)
}

// applyErrorPassthroughRuleWithMessage 同 applyErrorPassthroughRule，但由调用方提供
// 上游消息提取器（如 Grok 媒体路径需识别 xAI 扁平错误体）。
func ApplyErrorPassthroughRuleWithMessage(
	c *gin.Context,
	platform string,
	upstreamStatus int,
	responseBody []byte,
	defaultStatus int,
	defaultErrType string,
	defaultErrMsg string,
	extractMessage func([]byte) string,
) (status int, errType string, errMsg string, matched bool) {
	status = defaultStatus
	errType = defaultErrType
	errMsg = defaultErrMsg

	svc := GetBoundErrorPassthroughService(c)
	if svc == nil {
		return status, errType, errMsg, false
	}

	rule := svc.MatchRule(platform, upstreamStatus, responseBody)
	if rule == nil {
		return status, errType, errMsg, false
	}

	status = upstreamStatus
	if !rule.PassthroughCode && rule.ResponseCode != nil {
		status = *rule.ResponseCode
	}

	errMsg = extractMessage(responseBody)
	if !rule.PassthroughBody && rule.CustomMessage != nil {
		errMsg = *rule.CustomMessage
	}

	// 命中 skip_monitoring 时在 context 中标记，供 ops_error_logger 跳过记录。
	if rule.SkipMonitoring {
		c.Set(domain.OpsSkipPassthroughKey, true)
	}

	// 与现有 failover 场景保持一致：命中规则时统一返回 upstream_error。
	errType = "upstream_error"
	return status, errType, errMsg, true
}

// ApplyCompositeAccountSelectionErrorRule matches a synthetic, fixed signal.
// No scheduler errors or caller-controlled message text enter the matcher.
func ApplyCompositeAccountSelectionErrorRule(c *gin.Context, platforms []string, status int, message string) (int, string) {
	svc, ok := GetBoundErrorPassthroughService(c).(*ErrorPassthroughService)
	if !ok || svc == nil || status != 503 {
		return status, message
	}
	rule := svc.matchRule(platforms, status, []byte(compositeNoAvailableAccountsKeyword), true)
	if rule == nil {
		return status, message
	}
	if !rule.PassthroughCode && rule.ResponseCode != nil {
		status = *rule.ResponseCode
	}
	if !rule.PassthroughBody && rule.CustomMessage != nil {
		message = *rule.CustomMessage
	}
	if rule.SkipMonitoring {
		c.Set(domain.OpsSkipPassthroughKey, true)
	}
	return status, message
}
