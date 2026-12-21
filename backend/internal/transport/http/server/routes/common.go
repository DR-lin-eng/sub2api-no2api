package routes

import (
	"net/http"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/cluster"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/sysutil"
	"github.com/DR-lin-eng/sub2api-no2api/internal/transport/http/server/drain"

	"github.com/gin-gonic/gin"
)

// RegisterCommonRoutes 注册通用路由（健康检查、状态等）
func RegisterCommonRoutes(r *gin.Engine, releaseService *cluster.ClusterReleaseService) {
	// 健康检查
	health := func(c *gin.Context) {
		c.Header(sysutil.BootIDHeader, sysutil.BootID())
		c.Header("Cache-Control", "no-store")
		if drain.Draining() {
			c.JSON(http.StatusServiceUnavailable, gin.H{"status": "draining"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	}
	r.GET("/health", health)
	r.HEAD("/health", health)
	r.GET("/ready", func(c *gin.Context) {
		if drain.Draining() {
			c.JSON(http.StatusServiceUnavailable, gin.H{"ready": false, "reason": "draining"})
			return
		}
		if releaseService == nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"ready": false, "reason": "release_service_unavailable"})
			return
		}
		readiness := releaseService.GetReadiness()
		status := http.StatusOK
		if !readiness.Ready {
			status = http.StatusServiceUnavailable
		}
		// Keep the probe contract deliberately small. Node identity and build
		// versions belong to the authenticated cluster diagnostics endpoint.
		payload := gin.H{"ready": readiness.Ready}
		if readiness.Reason != "" {
			payload["reason"] = readiness.Reason
		}
		c.JSON(status, payload)
	})

	// Claude Code 遥测日志（忽略，直接返回200）
	r.POST("/api/event_logging/batch", func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	// Setup status endpoint (always returns needs_setup: false in normal mode)
	// This is used by the frontend to detect when the service has restarted after setup
	r.GET("/setup/status", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"code": 0,
			"data": gin.H{
				"needs_setup": false,
				"step":        "completed",
			},
		})
	})
}
