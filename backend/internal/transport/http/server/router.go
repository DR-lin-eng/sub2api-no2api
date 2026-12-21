package server

import (
	"context"
	"database/sql"
	"log"
	"sync/atomic"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/cluster"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/identity"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	approuting "github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/subscription"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/sitemigration"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	coremiddleware "github.com/DR-lin-eng/sub2api-no2api/internal/platform/middleware"
	clientip "github.com/DR-lin-eng/sub2api-no2api/internal/shared/ip"
	"github.com/DR-lin-eng/sub2api-no2api/internal/transport/http/handler"
	adminhandler "github.com/DR-lin-eng/sub2api-no2api/internal/transport/http/handler/admin"
	"github.com/DR-lin-eng/sub2api-no2api/internal/transport/http/server/drain"
	middleware2 "github.com/DR-lin-eng/sub2api-no2api/internal/transport/http/server/middleware"
	"github.com/DR-lin-eng/sub2api-no2api/internal/transport/http/server/routes"
	"github.com/DR-lin-eng/sub2api-no2api/internal/transport/webassets"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
)

const cspOriginsRefreshTimeout = 5 * time.Second

// SetupRouter 配置路由器中间件和路由
func SetupRouter(
	r *gin.Engine,
	handlers *handler.Handlers,
	jwtAuth middleware2.JWTAuthMiddleware,
	optionalJWTAuth middleware2.OptionalJWTAuthMiddleware,
	adminAuth middleware2.AdminAuthMiddleware,
	apiKeyAuth middleware2.APIKeyAuthMiddleware,
	auditLog middleware2.AuditLogMiddleware,
	stepUpAuth middleware2.StepUpAuthMiddleware,
	apiKeyService *identity.APIKeyService,
	subscriptionService *subscription.SubscriptionService,
	opsService *ops.OpsService,
	settingService *appsettings.SettingService,
	compositeResolver *approuting.CompositeRouteResolver,
	clusterReleaseService *cluster.ClusterReleaseService,
	clientIPResolver *clientip.Resolver,
	cfg *config.Config,
	redisClient *redis.Client,
	db *sql.DB,
	migration sitemigration.Store,
	migrationPanel *sitemigration.Panel,
) *gin.Engine {
	// Gin redirects run before middleware; disable automatic API rewrites.
	r.RedirectTrailingSlash = false
	r.RedirectFixedPath = false
	middleware2.SetIngressRejectRecorder(opsService)
	// 缓存动态 CSP origin，避免每个静态资源请求都读取设置。
	var cachedFrameOrigins atomic.Pointer[[]string]
	var cachedConnectOrigins atomic.Pointer[[]string]
	emptyOrigins := []string{}
	cachedFrameOrigins.Store(&emptyOrigins)
	cachedConnectOrigins.Store(&emptyOrigins)

	refreshCSPOrigins := func() {
		ctx, cancel := context.WithTimeout(context.Background(), cspOriginsRefreshTimeout)
		defer cancel()
		frameOrigins, err := settingService.GetFrameSrcOrigins(ctx)
		if err != nil {
			// 获取失败时保留已有缓存，避免 CSP 来源被意外清空。
			return
		}
		connectOrigins, err := settingService.GetConnectSrcOrigins(ctx)
		if err != nil {
			return
		}
		cachedFrameOrigins.Store(&frameOrigins)
		cachedConnectOrigins.Store(&connectOrigins)
	}
	refreshCSPOrigins() // 启动时初始化

	// 应用中间件
	r.Use(clientIPResolver.Middleware())
	r.Use(coremiddleware.NewCredentialAuthIngressLimiter())
	r.Use(middleware2.RequestLogger())
	// 将客户端 IP + UA 注入 request context，供 token 签发/会话绑定/审计日志统一读取。
	r.Use(middleware2.SessionBindingContext(nil))
	r.Use(middleware2.Logger())
	r.Use(middleware2.CORS(cfg.CORS))
	r.Use(middleware2.SecurityHeaders(cfg.Security.CSP, func() []string {
		if p := cachedFrameOrigins.Load(); p != nil {
			return *p
		}
		return nil
	}, func() []string {
		if p := cachedConnectOrigins.Load(); p != nil {
			return *p
		}
		return nil
	}))
	r.Use(middleware2.ServerTiming(cfg.Server.EnableServerTiming))
	r.Use(drain.TrackWebSocketSessions())
	r.Use(middleware2.ClusterReadiness(clusterReleaseService))

	// Serve embedded frontend with settings injection if available
	if web.HasEmbeddedFrontend() {
		frontendServer, err := web.NewFrontendServer(settingService) //nolint:staticcheck // SA4023: the !embed stub always errors; embed builds can return nil
		if err != nil {                                              //nolint:staticcheck // SA4023: see above
			log.Printf("Warning: Failed to create frontend server with settings injection: %v, using legacy mode", err)
			r.Use(web.ServeEmbeddedFrontend())
			settingService.SetOnUpdateCallback(refreshCSPOrigins)
		} else {
			frontendServer.ConfigureLocalAssetLimits(cfg.Server.LocalAssetKiBPerSecond, cfg.Server.LocalAssetMaxInflight)
			// Register combined callback: invalidate HTML cache + refresh CSP origins.
			settingService.SetOnUpdateCallback(func() {
				frontendServer.InvalidateCache()
				refreshCSPOrigins()
			})
			r.Use(frontendServer.Middleware())
		}
	} else {
		settingService.SetOnUpdateCallback(refreshCSPOrigins)
	}

	// 注册路由
	registerRoutes(r, handlers, jwtAuth, optionalJWTAuth, adminAuth, apiKeyAuth, auditLog, stepUpAuth, apiKeyService, subscriptionService, opsService, settingService, compositeResolver, clusterReleaseService, cfg, redisClient, db, migration, migrationPanel)

	return r
}

// registerRoutes 注册所有 HTTP 路由
func registerRoutes(
	r *gin.Engine,
	h *handler.Handlers,
	jwtAuth middleware2.JWTAuthMiddleware,
	optionalJWTAuth middleware2.OptionalJWTAuthMiddleware,
	adminAuth middleware2.AdminAuthMiddleware,
	apiKeyAuth middleware2.APIKeyAuthMiddleware,
	auditLog middleware2.AuditLogMiddleware,
	stepUpAuth middleware2.StepUpAuthMiddleware,
	apiKeyService *identity.APIKeyService,
	subscriptionService *subscription.SubscriptionService,
	opsService *ops.OpsService,
	settingService *appsettings.SettingService,
	compositeResolver *approuting.CompositeRouteResolver,
	clusterReleaseService *cluster.ClusterReleaseService,
	cfg *config.Config,
	redisClient *redis.Client,
	db *sql.DB,
	migration sitemigration.Store,
	migrationPanel *sitemigration.Panel,
) {
	// 通用路由（健康检查、状态等）
	routes.RegisterCommonRoutes(r, clusterReleaseService)

	// API v1
	v1 := r.Group("/api/v1")

	// 面板 API 限流器：认证接口按用户 ID、公开接口按安全客户端 IP，
	// 防止高频刷管理面接口打爆数据库（阈值可在系统设置中调整）。
	panelRateLimiter := middleware2.NewPanelRateLimiter(redisClient, settingService)

	// 注册各模块路由
	routes.RegisterAuthRoutes(v1, h, jwtAuth, auditLog, redisClient, db, settingService, panelRateLimiter)
	routes.RegisterOAuth2ProviderRoutes(r, h, jwtAuth, panelRateLimiter, redisClient)
	routes.RegisterUserRoutes(v1, h, jwtAuth, auditLog, settingService, panelRateLimiter, stepUpAuth)
	routes.RegisterChannelMonitorPublicRoutes(v1, h, optionalJWTAuth, settingService, panelRateLimiter)
	routes.RegisterModelPlazaRoutes(v1, h, optionalJWTAuth, settingService, panelRateLimiter)
	routes.RegisterAdminRoutes(v1, h, adminAuth, auditLog, stepUpAuth, settingService, panelRateLimiter, adminhandler.SiteMigration(migration), adminhandler.SiteMigrationPanel(migrationPanel, h.Admin.Setting))
	routes.RegisterMCPRoutes(v1, h, auditLog, stepUpAuth, settingService, panelRateLimiter, cfg.CORS.AllowedOrigins, redisClient)
	routes.RegisterMCPOAuthRoutes(r, v1, h, redisClient)
	routes.RegisterGatewayRoutes(r, h, apiKeyAuth, apiKeyService, subscriptionService, opsService, settingService, compositeResolver, cfg, panelRateLimiter.PublicFixedWindow("generated-image", 120, time.Minute, coremiddleware.RateLimitFailOpen))
	routes.RegisterPaymentRoutes(v1, h.Payment, h.PaymentWebhook, h.Admin.Payment, jwtAuth, adminAuth, auditLog, settingService, panelRateLimiter, redisClient)

	handler.RegisterPageRoutes(v1, cfg.Pricing.DataDir, gin.HandlerFunc(jwtAuth), gin.HandlerFunc(adminAuth), settingService)
}
