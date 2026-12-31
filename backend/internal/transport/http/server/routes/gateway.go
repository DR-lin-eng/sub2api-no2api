package routes

import (
	"bytes"
	"context"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"

	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/identity"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/subscription"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	pkghttputil "github.com/DR-lin-eng/sub2api-no2api/internal/shared/httputil"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/openaivideo"
	"github.com/DR-lin-eng/sub2api-no2api/internal/transport/http/handler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/transport/http/server/middleware"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

// RegisterGatewayRoutes 注册 API 网关路由（Claude/OpenAI/Gemini 兼容）
func RegisterGatewayRoutes(
	r *gin.Engine,
	h *handler.Handlers,
	apiKeyAuth middleware.APIKeyAuthMiddleware,
	apiKeyService *identity.APIKeyService,
	subscriptionService *subscription.SubscriptionService,
	opsService *ops.OpsService,
	settingService *appsettings.SettingService,
	compositeResolver *routing.CompositeRouteResolver,
	cfg *config.Config,
	publicResourceMiddleware ...gin.HandlerFunc,
) {
	bodyLimit := middleware.RequestBodyLimit(cfg.Gateway.MaxBodySize)
	textBodyLimit := middleware.RequestBodyLimit(cfg.Gateway.TextMaxBodySize)
	clientRequestID := middleware.ClientRequestID()
	opsErrorLogger := handler.OpsErrorLoggerMiddleware(opsService)
	endpointNorm := handler.InboundEndpointMiddleware()
	compositeTarget := compositeTargetPlatformMiddleware(compositeResolver, h.OpenAIGateway.IsVideoReadBridgeEnabledForAPIKey)
	compositeGeminiTarget := compositeGeminiTargetPlatformMiddleware(compositeResolver)
	gatewayModelValidation := middleware.GatewayModelValidation()
	groupModelAllowlist := middleware.GroupModelAllowlist()
	// Composite video reads have no model for routing. Let authenticated owner
	// metadata choose their existing task before generic balance admission.
	apiKeyAuth = middleware.WithMultimodalVideoOwnerResolver(apiKeyAuth, h.OpenAIGateway.ResolveMultimodalVideoTaskOwner)

	// 未分组 Key 拦截中间件（按协议格式区分错误响应）
	requireGroupAnthropic := middleware.RequireGroupAssignment(settingService, middleware.AnthropicErrorWriter)
	requireGroupGoogle := middleware.RequireGroupAssignment(settingService, middleware.GoogleErrorWriter)

	r.GET("/v1/api-key-groups", gin.HandlerFunc(apiKeyAuth), h.APIKey.GetAuthenticatedAPIKeyGroups)
	r.GET("/v1/announcements", gin.HandlerFunc(apiKeyAuth), h.Announcement.ListForAuthenticatedAPIKey)

	isOpenAIResponsesCompatibleGatewayPlatform := func(c *gin.Context) bool {
		if domain.UsesOpenAIGateway(getGroupPlatform(c)) {
			return true
		}
		candidates := routing.CompositeCandidatePlatformsFromContext(c.Request.Context())
		if len(candidates) == 0 {
			return false
		}
		for _, platform := range candidates {
			if !domain.UsesOpenAIGateway(platform) {
				return false
			}
		}
		return true
	}
	isOpenAIOnlyEndpointGatewayPlatform := func(c *gin.Context) bool {
		return getGroupPlatform(c) == domain.PlatformOpenAI
	}
	// Multimodal groups only serve media endpoints. Text endpoints must answer
	// with an explicit local 404 instead of falling through to the Anthropic
	// gateway, which has no multimodal accounts to schedule.
	isMultimodalGatewayPlatform := func(c *gin.Context) bool {
		return getGroupPlatform(c) == domain.PlatformMultimodal
	}
	rejectMultimodalTextEndpoint := func(c *gin.Context, endpointName string) {
		ops.MarkOpsClientBusinessLimited(c, ops.OpsClientBusinessLimitedReasonLocalFeatureGate)
		c.JSON(http.StatusNotFound, gin.H{
			"error": gin.H{
				"type":    "not_found_error",
				"message": endpointName + " is not supported for the multimodal platform",
			},
		})
	}
	codexModelsFormat := func(c *gin.Context) {
		// Keep the local list default for existing OpenAI clients.
		key, _ := middleware.GetAPIKeyFromContext(c)
		if c.Query("format") == "codex" || (c.Query("client_version") != "" && key != nil && key.Group != nil && (key.Group.HasPinnedManifest() || key.Group.Platform == domain.PlatformAnthropic || key.Group.Platform == domain.PlatformMiniMax || key.Group.Platform == domain.PlatformComposite)) {
			h.OpenAIGateway.CodexModels(c)
			c.Abort()
			return
		}
		c.Next()
	}

	xSearchHandler := func(c *gin.Context) {
		if getGroupPlatform(c) != domain.PlatformGrok {
			ops.MarkOpsClientBusinessLimited(c, ops.OpsClientBusinessLimitedReasonLocalFeatureGate)
			c.JSON(http.StatusNotFound, gin.H{
				"error": gin.H{"type": "not_found_error", "message": "X Search API is not supported for this platform"},
			})
			return
		}
		h.OpenAIGateway.XSearch(c)
	}
	countTokensHandler := func(c *gin.Context) {
		switch getGroupPlatform(c) {
		case domain.PlatformOpenAI, domain.PlatformKimi, domain.PlatformZhipu, domain.PlatformDeepseek,
			domain.PlatformMiniMax, domain.PlatformOpenCodeGo, domain.PlatformCommandCode, domain.PlatformCline:
			h.OpenAIGateway.CountTokens(c)
		case domain.PlatformGrok:
			h.OpenAIGateway.GrokCountTokens(c)
		default:
			if isMultimodalGatewayPlatform(c) {
				rejectMultimodalTextEndpoint(c, "Count Tokens API")
				return
			}
			h.Gateway.CountTokens(c)
		}
	}
	imagesHandler := func(c *gin.Context) {
		switch getGroupPlatform(c) {
		case domain.PlatformOpenAI:
			h.OpenAIGateway.Images(c)
		case domain.PlatformGrok:
			h.OpenAIGateway.GrokImages(c)
		case domain.PlatformMultimodal:
			h.OpenAIGateway.MultimodalImages(c)
		default:
			ops.MarkOpsClientBusinessLimited(c, ops.OpsClientBusinessLimitedReasonLocalFeatureGate)
			c.JSON(http.StatusNotFound, gin.H{
				"error": gin.H{
					"type":    "not_found_error",
					"message": "Images API is not supported for this platform",
				},
			})
		}
	}
	multimodalVideoOnly := func(next gin.HandlerFunc) gin.HandlerFunc {
		return func(c *gin.Context) {
			if !isMultimodalGatewayPlatform(c) {
				c.JSON(http.StatusNotFound, gin.H{"error": gin.H{"type": "not_found_error", "message": "Videos API is not supported for this platform"}})
				return
			}
			next(c)
		}
	}
	videosHandler := multimodalVideoOnly(h.OpenAIGateway.MultimodalVideos)
	thirdPartyVideoHandler := multimodalVideoOnly(h.OpenAIGateway.ThirdPartyVideoGeneration)
	videoGenerationHandler := func(c *gin.Context) {
		bodyBytes, buffered := pkghttputil.BufferedRequestBody(c.Request)
		if !buffered {
			var err error
			bodyBytes, err = pkghttputil.ReadRequestBodyWithPrealloc(c.Request)
			if err != nil {
				middleware.AbortWithRequestBodyReadFailure(c, "middleware.video_route", err)
				return
			}
		}
		if len(bodyBytes) > 0 {
			resetRequestBody(c, bodyBytes)

			// 尝试解析模型名
			modelName := gjson.GetBytes(bodyBytes, "model").String()
			if modelName != "" {
				videoAPIType, configured, resolveErr := h.OpenAIGateway.ResolveCustomModelVideoAPIType(c.Request.Context(), modelName)
				if resolveErr != nil {
					c.JSON(http.StatusInternalServerError, gin.H{
						"error": gin.H{"type": "api_error", "message": "Failed to resolve video model configuration"},
					})
					return
				}
				if configured {
					switch videoAPIType {
					case "grok":
						h.OpenAIGateway.GrokVideoGeneration(c)
						return
					case "agnes":
						h.OpenAIGateway.AgnesVideoGeneration(c)
						return
					case "multimodal":
						h.OpenAIGateway.MultimodalVideoGeneration(c)
						return
					case domain.ThirdPartyVideoProtocol:
						thirdPartyVideoHandler(c)
						return
					}
				}
			}
		}

		// 回退到平台检查（兼容未配置 CustomModelConfig 的情况）
		platform := getGroupPlatform(c)
		if platform == domain.PlatformGrok || platform == domain.PlatformComposite {
			h.OpenAIGateway.GrokVideoGeneration(c)
			return
		}
		if platform == domain.PlatformMultimodal {
			h.OpenAIGateway.MultimodalVideoGeneration(c)
			return
		}

		ops.MarkOpsClientBusinessLimited(c, ops.OpsClientBusinessLimitedReasonLocalFeatureGate)
		c.JSON(http.StatusNotFound, gin.H{
			"error": gin.H{
				"type":    "not_found_error",
				"message": "Videos API is not supported for this platform",
			},
		})
	}
	videoStatusHandler := func(c *gin.Context) {
		if h.OpenAIGateway.DispatchCompositeMultimodalVideoLookup(c, false) {
			return
		}
		if h.OpenAIGateway.HasAgnesVideoTaskBinding(c, c.Param("request_id")) {
			h.OpenAIGateway.AgnesVideoStatus(c)
			return
		}
		// Video status requests do not carry a model, so composite groups cannot
		// be resolved by compositeTargetPlatformMiddleware. Route them through
		// the platform-specific handler and let scheduler/account selection enforce capacity.
		platform := getGroupPlatform(c)
		if platform == domain.PlatformGrok || platform == domain.PlatformComposite {
			h.OpenAIGateway.GrokVideoStatus(c)
			return
		}
		if platform == domain.PlatformMultimodal {
			h.OpenAIGateway.MultimodalVideoStatus(c)
			return
		}
		ops.MarkOpsClientBusinessLimited(c, ops.OpsClientBusinessLimitedReasonLocalFeatureGate)
		c.JSON(http.StatusNotFound, gin.H{
			"error": gin.H{
				"type":    "not_found_error",
				"message": "Videos API is not supported for this platform",
			},
		})
	}
	videoContentHandler := func(c *gin.Context) {
		if h.OpenAIGateway.DispatchCompositeMultimodalVideoLookup(c, true) {
			return
		}
		if h.OpenAIGateway.HasAgnesVideoTaskBinding(c, c.Param("request_id")) {
			h.OpenAIGateway.AgnesVideoContent(c)
			return
		}
		// Video content requests do not carry a model, so composite groups cannot
		// be resolved by compositeTargetPlatformMiddleware. Route them through
		// the platform-specific handler just like video status lookups.
		platform := getGroupPlatform(c)
		if platform == domain.PlatformGrok || platform == domain.PlatformComposite {
			h.OpenAIGateway.GrokVideoContent(c)
			return
		}
		if platform == domain.PlatformMultimodal {
			h.OpenAIGateway.MultimodalVideoContent(c)
			return
		}
		ops.MarkOpsClientBusinessLimited(c, ops.OpsClientBusinessLimitedReasonLocalFeatureGate)
		c.JSON(http.StatusNotFound, gin.H{
			"error": gin.H{
				"type":    "not_found_error",
				"message": "Videos API is not supported for this platform",
			},
		})
	}
	videoEditHandler := func(c *gin.Context) {
		if getGroupPlatform(c) == domain.PlatformGrok {
			h.OpenAIGateway.GrokVideoEdit(c)
			return
		}
		if getGroupPlatform(c) == domain.PlatformMultimodal {
			h.OpenAIGateway.MultimodalVideoEdit(c)
			return
		}
		ops.MarkOpsClientBusinessLimited(c, ops.OpsClientBusinessLimitedReasonLocalFeatureGate)
		c.JSON(http.StatusNotFound, gin.H{"error": gin.H{"type": "not_found_error", "message": "Videos API is not supported for this platform"}})
	}
	videoExtensionHandler := func(c *gin.Context) {
		if getGroupPlatform(c) == domain.PlatformGrok {
			h.OpenAIGateway.GrokVideoExtension(c)
			return
		}
		if getGroupPlatform(c) == domain.PlatformMultimodal {
			h.OpenAIGateway.MultimodalVideoExtension(c)
			return
		}
		ops.MarkOpsClientBusinessLimited(c, ops.OpsClientBusinessLimitedReasonLocalFeatureGate)
		c.JSON(http.StatusNotFound, gin.H{"error": gin.H{"type": "not_found_error", "message": "Videos API is not supported for this platform"}})
	}
	guardResponsesSubpath := func(next gin.HandlerFunc) gin.HandlerFunc {
		return func(c *gin.Context) {
			if gatewaycore.IsOpenAIResponsesInputTokensRequestPath(c) && isOpenAIResponsesCompatibleGatewayPlatform(c) {
				h.OpenAIGateway.ResponsesInputTokens(c)
				return
			}
			if !gatewaycore.IsForwardableOpenAIResponsesRequestPath(c) {
				ops.MarkOpsClientBusinessLimited(c, ops.OpsClientBusinessLimitedReasonLocalPolicyDenied)
				c.AbortWithStatusJSON(http.StatusNotFound, gin.H{
					"error": gin.H{"type": "not_found_error", "message": "Unsupported responses subpath"},
				})
				return
			}
			next(c)
		}
	}
	// Generated image URLs are short-lived, hash-addressed public assets. The
	// upstream target is resolved from Redis and never accepted from the client.
	r.GET("/generated/:filename", append(publicResourceMiddleware, h.OpenAIGateway.GeneratedImage)...)
	// API网关（Claude API兼容）
	gateway := r.Group("/v1")
	gateway.Use(bodyLimit)
	gateway.Use(clientRequestID)
	gateway.Use(opsErrorLogger)
	gateway.Use(endpointNorm)
	gateway.Use(gin.HandlerFunc(apiKeyAuth))
	gateway.GET("/sub2api/billing", h.Gateway.KeyBillingInfo)
	// Files stream multipart data directly to bounded memory. They carry no
	// model. Require API key and group here, and validate the model on use.
	gateway.POST("/files", requireGroupAnthropic, h.OpenAIGateway.UploadVideoFile)
	gateway.DELETE("/files/:file_id", requireGroupAnthropic, h.OpenAIGateway.DeleteVideoFile)
	gateway.Use(gatewayModelValidation, groupModelAllowlist)
	gateway.Use(compositeTarget)
	gateway.Use(requireGroupAnthropic)
	{
		// /v1/messages: auto-route based on group platform
		gateway.POST("/messages", func(c *gin.Context) {
			if isMultimodalGatewayPlatform(c) {
				rejectMultimodalTextEndpoint(c, "Messages API")
				return
			}
			if isOpenAIResponsesCompatibleGatewayPlatform(c) {
				h.OpenAIGateway.Messages(c)
				return
			}
			h.Gateway.Messages(c)
		})
		// System One carries only JSON text, so it uses the text body limit.
		gateway.POST("/systemone", textBodyLimit, h.Gateway.SystemOne)
		// /v1/messages/count_tokens: OpenAI bridges upstream, Grok estimates
		// locally, and Anthropic-compatible platforms retain their existing path.
		gateway.POST("/messages/count_tokens", countTokensHandler)
		gateway.GET("/models", codexModelsFormat, h.Gateway.Models)
		gateway.GET("/models/:model", h.Gateway.Models)
		gateway.GET("/usage", h.Gateway.Usage)
		gateway.POST("/live", h.OpenAIGateway.Live)
		gateway.GET("/live/:call_id", h.OpenAIGateway.LiveSideband)
		gateway.POST("/realtime/calls", h.OpenAIGateway.Live)
		// OpenAI Responses API: auto-route based on group platform
		gateway.POST("/responses", func(c *gin.Context) {
			if isMultimodalGatewayPlatform(c) {
				rejectMultimodalTextEndpoint(c, "Responses API")
				return
			}
			if isOpenAIResponsesCompatibleGatewayPlatform(c) {
				h.OpenAIGateway.Responses(c)
				return
			}
			h.Gateway.Responses(c)
		})
		gateway.POST("/responses/*subpath", guardResponsesSubpath(func(c *gin.Context) {
			if isMultimodalGatewayPlatform(c) {
				rejectMultimodalTextEndpoint(c, "Responses API")
				return
			}
			if isOpenAIResponsesCompatibleGatewayPlatform(c) {
				h.OpenAIGateway.Responses(c)
				return
			}
			h.Gateway.Responses(c)
		}))
		gateway.POST("/alpha/search", textBodyLimit, h.OpenAIGateway.AlphaSearch)
		gateway.POST("/x_search", textBodyLimit, xSearchHandler)
		registerGrokHTTPRoutes(gateway, h.OpenAIGateway, textBodyLimit)
		gateway.GET("/responses", func(c *gin.Context) {
			h.OpenAIGateway.ResponsesWebSocket(c)
		})
		// OpenAI Chat Completions API: auto-route based on group platform
		gateway.POST("/chat/completions", func(c *gin.Context) {
			if isMultimodalGatewayPlatform(c) {
				rejectMultimodalTextEndpoint(c, "Chat Completions API")
				return
			}
			if isOpenAIResponsesCompatibleGatewayPlatform(c) {
				h.OpenAIGateway.ChatCompletions(c)
				return
			}
			h.Gateway.ChatCompletions(c)
		})
		gateway.POST("/embeddings", textBodyLimit, func(c *gin.Context) {
			if !isOpenAIOnlyEndpointGatewayPlatform(c) {
				ops.MarkOpsClientBusinessLimited(c, ops.OpsClientBusinessLimitedReasonLocalFeatureGate)
				c.JSON(http.StatusNotFound, gin.H{
					"error": gin.H{
						"type":    "not_found_error",
						"message": "Embeddings API is not supported for this platform",
					},
				})
				return
			}
			h.OpenAIGateway.Embeddings(c)
		})
		gateway.POST("/decisions", func(c *gin.Context) {
			if !isOpenAIOnlyEndpointGatewayPlatform(c) {
				ops.MarkOpsClientBusinessLimited(c, ops.OpsClientBusinessLimitedReasonLocalFeatureGate)
				c.JSON(http.StatusNotFound, gin.H{
					"error": gin.H{
						"type":    "not_found_error",
						"message": "Decisions API is not supported for this platform",
					},
				})
				return
			}
			h.OpenAIGateway.Decisions(c)
		})
		gateway.POST("/images/generations", imagesHandler)
		gateway.POST("/images/edits", imagesHandler)
		gateway.POST("/images/generations/async", h.AsyncImage.Submit)
		gateway.POST("/images/edits/async", h.AsyncImage.Submit)
		gateway.GET("/images/tasks/:task_id", h.AsyncImage.Get)
		gateway.POST("/images/batches", h.BatchImage.Submit)
		gateway.GET("/images/batches", h.BatchImage.List)
		gateway.GET("/images/batches/models", h.BatchImage.Models)
		gateway.GET("/images/batches/:id", h.BatchImage.Get)
		gateway.GET("/images/batches/:id/items", h.BatchImage.Items)
		gateway.GET("/images/batches/:id/items/:custom_id/content", h.BatchImage.ItemContent)
		gateway.GET("/images/batches/:id/download", h.BatchImage.Download)
		gateway.POST("/images/batches/:id/cancel", h.BatchImage.Cancel)
		gateway.DELETE("/images/batches/:id", h.BatchImage.DeleteRecord)
		gateway.DELETE("/images/batches/:id/outputs", h.BatchImage.DeleteOutputs)
		gateway.POST("/videos", videosHandler)
		gateway.POST("/videos/generations", videoGenerationHandler)
		gateway.POST("/videos/edits", videoEditHandler)
		gateway.POST("/videos/extensions", videoExtensionHandler)
		gateway.GET("/videos/:request_id", videoStatusHandler)
		gateway.GET("/videos/:request_id/content", videoContentHandler)
	}

	// Gemini 原生 API 兼容层（Gemini SDK/CLI 直连）
	gemini := r.Group("/v1beta")
	gemini.Use(bodyLimit)
	gemini.Use(clientRequestID)
	gemini.Use(opsErrorLogger)
	gemini.Use(endpointNorm)
	gemini.Use(middleware.APIKeyAuthWithSubscriptionGoogle(apiKeyService, subscriptionService, cfg))
	gemini.Use(gatewayModelValidation, groupModelAllowlist)
	gemini.Use(compositeGeminiTarget)
	gemini.Use(requireGroupGoogle)
	{
		gemini.GET("/models", h.Gateway.GeminiV1BetaListModels)
		gemini.GET("/models/:model", h.Gateway.GeminiV1BetaGetModel)
		// Gin treats ":" as a param marker, but Gemini uses "{model}:{action}" in the same segment.
		gemini.POST("/models/*modelAction", h.Gateway.GeminiV1BetaModels)
		gemini.POST("/interactions", h.Gateway.GeminiV1BetaModels)
		gemini.POST("/cachedContents", h.Gateway.GeminiCachedContentsCreate)
		gemini.GET("/cachedContents", h.Gateway.GeminiCachedContentsList)
		gemini.GET("/cachedContents/:cacheID", h.Gateway.GeminiCachedContentsGet)
		gemini.PATCH("/cachedContents/:cacheID", h.Gateway.GeminiCachedContentsPatch)
		gemini.DELETE("/cachedContents/:cacheID", h.Gateway.GeminiCachedContentsDelete)
	}

	// OpenAI Responses API（不带v1前缀的别名）— auto-route based on group platform
	responsesHandler := func(c *gin.Context) {
		if isMultimodalGatewayPlatform(c) {
			rejectMultimodalTextEndpoint(c, "Responses API")
			return
		}
		if isOpenAIResponsesCompatibleGatewayPlatform(c) {
			h.OpenAIGateway.Responses(c)
			return
		}
		h.Gateway.Responses(c)
	}
	r.POST("/responses", bodyLimit, clientRequestID, opsErrorLogger, endpointNorm, gin.HandlerFunc(apiKeyAuth), gatewayModelValidation, groupModelAllowlist, compositeTarget, requireGroupAnthropic, responsesHandler)
	r.POST("/responses/*subpath", bodyLimit, clientRequestID, opsErrorLogger, endpointNorm, gin.HandlerFunc(apiKeyAuth), gatewayModelValidation, groupModelAllowlist, compositeTarget, requireGroupAnthropic, guardResponsesSubpath(responsesHandler))
	r.POST("/alpha/search", textBodyLimit, clientRequestID, opsErrorLogger, endpointNorm, gin.HandlerFunc(apiKeyAuth), gatewayModelValidation, groupModelAllowlist, compositeTarget, requireGroupAnthropic, h.OpenAIGateway.AlphaSearch)
	grokRoot := r.Group("", bodyLimit, clientRequestID, opsErrorLogger, endpointNorm, gin.HandlerFunc(apiKeyAuth), gatewayModelValidation, groupModelAllowlist, compositeTarget, requireGroupAnthropic)
	registerGrokHTTPRoutes(grokRoot, h.OpenAIGateway, textBodyLimit)
	r.POST("/x_search", textBodyLimit, clientRequestID, opsErrorLogger, endpointNorm, gin.HandlerFunc(apiKeyAuth), gatewayModelValidation, groupModelAllowlist, compositeTarget, requireGroupAnthropic, xSearchHandler)
	r.GET("/responses", bodyLimit, clientRequestID, opsErrorLogger, endpointNorm, gin.HandlerFunc(apiKeyAuth), gatewayModelValidation, groupModelAllowlist, compositeTarget, requireGroupAnthropic, func(c *gin.Context) {
		h.OpenAIGateway.ResponsesWebSocket(c)
	})
	// Keep /models as a strict alias of the local /v1/models list endpoint.
	// The explicit ChatGPT Codex manifest remains under /backend-api/codex/models.
	r.GET("/models", bodyLimit, clientRequestID, opsErrorLogger, endpointNorm, gin.HandlerFunc(apiKeyAuth), gatewayModelValidation, groupModelAllowlist, requireGroupAnthropic, codexModelsFormat, h.Gateway.Models)
	r.GET("/models/:model", bodyLimit, clientRequestID, opsErrorLogger, endpointNorm, gin.HandlerFunc(apiKeyAuth), gatewayModelValidation, groupModelAllowlist, requireGroupAnthropic, h.Gateway.Models)
	r.POST("/messages/count_tokens", bodyLimit, clientRequestID, opsErrorLogger, endpointNorm, gin.HandlerFunc(apiKeyAuth), gatewayModelValidation, groupModelAllowlist, compositeTarget, requireGroupAnthropic, countTokensHandler)
	r.POST("/files", bodyLimit, clientRequestID, opsErrorLogger, endpointNorm, gin.HandlerFunc(apiKeyAuth), requireGroupAnthropic, h.OpenAIGateway.UploadVideoFile)
	r.DELETE("/files/:file_id", bodyLimit, clientRequestID, opsErrorLogger, endpointNorm, gin.HandlerFunc(apiKeyAuth), requireGroupAnthropic, h.OpenAIGateway.DeleteVideoFile)
	r.POST("/live", bodyLimit, clientRequestID, opsErrorLogger, endpointNorm, gin.HandlerFunc(apiKeyAuth), gatewayModelValidation, groupModelAllowlist, compositeTarget, requireGroupAnthropic, h.OpenAIGateway.Live)
	r.GET("/live/:call_id", bodyLimit, clientRequestID, opsErrorLogger, endpointNorm, gin.HandlerFunc(apiKeyAuth), gatewayModelValidation, groupModelAllowlist, requireGroupAnthropic, h.OpenAIGateway.LiveSideband)
	r.POST("/realtime/calls", bodyLimit, clientRequestID, opsErrorLogger, endpointNorm, gin.HandlerFunc(apiKeyAuth), gatewayModelValidation, groupModelAllowlist, compositeTarget, requireGroupAnthropic, h.OpenAIGateway.Live)
	codexDirect := r.Group("/backend-api/codex")
	codexDirect.Use(bodyLimit, clientRequestID, opsErrorLogger, endpointNorm, gin.HandlerFunc(apiKeyAuth), gatewayModelValidation, groupModelAllowlist, compositeTarget, requireGroupAnthropic)
	{
		codexDirect.POST("/realtime/calls", h.OpenAIGateway.Live)
		codexDirect.GET("/:call_id", h.OpenAIGateway.LiveSideband)
		codexDirect.POST("/responses", responsesHandler)
		codexDirect.POST("/responses/*subpath", guardResponsesSubpath(responsesHandler))
		codexDirect.POST("/alpha/search", textBodyLimit, h.OpenAIGateway.AlphaSearch)
		codexDirect.GET("/responses", func(c *gin.Context) {
			h.OpenAIGateway.ResponsesWebSocket(c)
		})
		codexDirect.GET("/models", h.OpenAIGateway.CodexModels)
	}
	// OpenAI Chat Completions API（不带v1前缀的别名）— auto-route based on group platform
	r.POST("/chat/completions", bodyLimit, clientRequestID, opsErrorLogger, endpointNorm, gin.HandlerFunc(apiKeyAuth), gatewayModelValidation, groupModelAllowlist, compositeTarget, requireGroupAnthropic, func(c *gin.Context) {
		if isMultimodalGatewayPlatform(c) {
			rejectMultimodalTextEndpoint(c, "Chat Completions API")
			return
		}
		if isOpenAIResponsesCompatibleGatewayPlatform(c) {
			h.OpenAIGateway.ChatCompletions(c)
			return
		}
		h.Gateway.ChatCompletions(c)
	})
	r.POST("/embeddings", textBodyLimit, clientRequestID, opsErrorLogger, endpointNorm, gin.HandlerFunc(apiKeyAuth), gatewayModelValidation, groupModelAllowlist, compositeTarget, requireGroupAnthropic, func(c *gin.Context) {
		if !isOpenAIOnlyEndpointGatewayPlatform(c) {
			ops.MarkOpsClientBusinessLimited(c, ops.OpsClientBusinessLimitedReasonLocalFeatureGate)
			c.JSON(http.StatusNotFound, gin.H{
				"error": gin.H{
					"type":    "not_found_error",
					"message": "Embeddings API is not supported for this platform",
				},
			})
			return
		}
		h.OpenAIGateway.Embeddings(c)
	})
	r.POST("/decisions", bodyLimit, clientRequestID, opsErrorLogger, endpointNorm, gin.HandlerFunc(apiKeyAuth), gatewayModelValidation, groupModelAllowlist, compositeTarget, requireGroupAnthropic, func(c *gin.Context) {
		if !isOpenAIOnlyEndpointGatewayPlatform(c) {
			ops.MarkOpsClientBusinessLimited(c, ops.OpsClientBusinessLimitedReasonLocalFeatureGate)
			c.JSON(http.StatusNotFound, gin.H{
				"error": gin.H{
					"type":    "not_found_error",
					"message": "Decisions API is not supported for this platform",
				},
			})
			return
		}
		h.OpenAIGateway.Decisions(c)
	})
	r.POST("/images/generations", bodyLimit, clientRequestID, opsErrorLogger, endpointNorm, gin.HandlerFunc(apiKeyAuth), gatewayModelValidation, groupModelAllowlist, compositeTarget, requireGroupAnthropic, imagesHandler)
	r.POST("/images/edits", bodyLimit, clientRequestID, opsErrorLogger, endpointNorm, gin.HandlerFunc(apiKeyAuth), gatewayModelValidation, groupModelAllowlist, compositeTarget, requireGroupAnthropic, imagesHandler)
	r.POST("/images/generations/async", bodyLimit, clientRequestID, opsErrorLogger, endpointNorm, gin.HandlerFunc(apiKeyAuth), gatewayModelValidation, groupModelAllowlist, compositeTarget, requireGroupAnthropic, h.AsyncImage.Submit)
	r.POST("/images/edits/async", bodyLimit, clientRequestID, opsErrorLogger, endpointNorm, gin.HandlerFunc(apiKeyAuth), gatewayModelValidation, groupModelAllowlist, compositeTarget, requireGroupAnthropic, h.AsyncImage.Submit)
	r.GET("/images/tasks/:task_id", bodyLimit, clientRequestID, opsErrorLogger, endpointNorm, gin.HandlerFunc(apiKeyAuth), gatewayModelValidation, groupModelAllowlist, compositeTarget, requireGroupAnthropic, h.AsyncImage.Get)
	r.POST("/videos", bodyLimit, clientRequestID, opsErrorLogger, endpointNorm, gin.HandlerFunc(apiKeyAuth), gatewayModelValidation, groupModelAllowlist, compositeTarget, requireGroupAnthropic, videosHandler)
	r.POST("/videos/generations", bodyLimit, clientRequestID, opsErrorLogger, endpointNorm, gin.HandlerFunc(apiKeyAuth), gatewayModelValidation, groupModelAllowlist, compositeTarget, requireGroupAnthropic, videoGenerationHandler)
	r.POST("/videos/edits", bodyLimit, clientRequestID, opsErrorLogger, endpointNorm, gin.HandlerFunc(apiKeyAuth), gatewayModelValidation, groupModelAllowlist, compositeTarget, requireGroupAnthropic, videoEditHandler)
	r.POST("/videos/extensions", bodyLimit, clientRequestID, opsErrorLogger, endpointNorm, gin.HandlerFunc(apiKeyAuth), gatewayModelValidation, groupModelAllowlist, compositeTarget, requireGroupAnthropic, videoExtensionHandler)
	r.GET("/videos/:request_id", bodyLimit, clientRequestID, opsErrorLogger, endpointNorm, gin.HandlerFunc(apiKeyAuth), gatewayModelValidation, groupModelAllowlist, compositeTarget, requireGroupAnthropic, videoStatusHandler)
	r.GET("/videos/:request_id/content", bodyLimit, clientRequestID, opsErrorLogger, endpointNorm, gin.HandlerFunc(apiKeyAuth), gatewayModelValidation, groupModelAllowlist, compositeTarget, requireGroupAnthropic, videoContentHandler)

	// Native Ark (Seedance) video task protocol. It shares the multimodal video
	// owner, hold and settlement path. DELETE settles or releases the task's
	// hold before forwarding, so a deleted task never loses its settlement.
	arkNativeOnly := func(next gin.HandlerFunc) gin.HandlerFunc {
		return func(c *gin.Context) {
			if getGroupPlatform(c) != domain.PlatformMultimodal {
				ops.MarkOpsClientBusinessLimited(c, ops.OpsClientBusinessLimitedReasonLocalFeatureGate)
				c.JSON(http.StatusNotFound, gin.H{"error": gin.H{
					"type":    "not_found_error",
					"message": "Ark video task API is only supported for multimodal groups",
				}})
				return
			}
			next(c)
		}
	}
	arkTaskCreate := arkNativeOnly(h.OpenAIGateway.MultimodalArkVideoTaskCreate)
	arkTaskStatus := arkNativeOnly(h.OpenAIGateway.MultimodalArkVideoTaskStatus)
	arkTaskCancel := arkNativeOnly(h.OpenAIGateway.MultimodalArkVideoTaskCancel)
	for _, prefix := range []string{"/api/v3", "/v1"} {
		r.POST(prefix+"/contents/generations/tasks", bodyLimit, clientRequestID, opsErrorLogger, endpointNorm, gin.HandlerFunc(apiKeyAuth), gatewayModelValidation, groupModelAllowlist, requireGroupAnthropic, arkTaskCreate)
		r.GET(prefix+"/contents/generations/tasks/:request_id", bodyLimit, clientRequestID, opsErrorLogger, endpointNorm, gin.HandlerFunc(apiKeyAuth), gatewayModelValidation, groupModelAllowlist, requireGroupAnthropic, arkTaskStatus)
		r.DELETE(prefix+"/contents/generations/tasks/:request_id", bodyLimit, clientRequestID, opsErrorLogger, endpointNorm, gin.HandlerFunc(apiKeyAuth), gatewayModelValidation, groupModelAllowlist, requireGroupAnthropic, arkTaskCancel)
	}

	// Antigravity 模型列表
	r.GET("/antigravity/models", gin.HandlerFunc(apiKeyAuth), gatewayModelValidation, groupModelAllowlist, requireGroupAnthropic, h.Gateway.AntigravityModels)

	// Antigravity 专用路由（仅使用 antigravity 账户，不混合调度）
	antigravityV1 := r.Group("/antigravity/v1")
	antigravityV1.Use(bodyLimit)
	antigravityV1.Use(clientRequestID)
	antigravityV1.Use(opsErrorLogger)
	antigravityV1.Use(endpointNorm)
	antigravityV1.Use(middleware.ForcePlatform(domain.PlatformAntigravity))
	antigravityV1.Use(gin.HandlerFunc(apiKeyAuth))
	antigravityV1.Use(gatewayModelValidation, groupModelAllowlist)
	antigravityV1.Use(requireGroupAnthropic)
	{
		antigravityV1.POST("/messages", h.Gateway.Messages)
		antigravityV1.POST("/messages/count_tokens", h.Gateway.CountTokens)
		antigravityV1.GET("/models", h.Gateway.AntigravityModels)
		antigravityV1.GET("/usage", h.Gateway.Usage)
	}

	antigravityV1Beta := r.Group("/antigravity/v1beta")
	antigravityV1Beta.Use(bodyLimit)
	antigravityV1Beta.Use(clientRequestID)
	antigravityV1Beta.Use(opsErrorLogger)
	antigravityV1Beta.Use(endpointNorm)
	antigravityV1Beta.Use(middleware.ForcePlatform(domain.PlatformAntigravity))
	antigravityV1Beta.Use(middleware.APIKeyAuthWithSubscriptionGoogle(apiKeyService, subscriptionService, cfg))
	antigravityV1Beta.Use(gatewayModelValidation, groupModelAllowlist)
	antigravityV1Beta.Use(requireGroupGoogle)
	{
		antigravityV1Beta.GET("/models", h.Gateway.GeminiV1BetaListModels)
		antigravityV1Beta.GET("/models/:model", h.Gateway.GeminiV1BetaGetModel)
		antigravityV1Beta.POST("/models/*modelAction", h.Gateway.GeminiV1BetaModels)
	}

}

// getGroupPlatform extracts the group platform from the API Key stored in context.
func getGroupPlatform(c *gin.Context) string {
	apiKey, ok := middleware.GetAPIKeyFromContext(c)
	if !ok || apiKey.Group == nil {
		return ""
	}
	if apiKey.Group.Platform == domain.PlatformComposite {
		if platform, ok := routing.ResolvedTargetPlatformFromContext(c.Request.Context()); ok {
			return platform
		}
	}
	return apiKey.Group.Platform
}

func compositeTargetPlatformMiddleware(resolver *routing.CompositeRouteResolver, videoEnabled ...func(context.Context, *domain.APIKey) bool) gin.HandlerFunc {
	if resolver == nil {
		resolver = routing.NewCompositeRouteResolver(nil)
	}
	return func(c *gin.Context) {
		apiKey, ok := middleware.GetAPIKeyFromContext(c)
		if !ok || apiKey == nil || apiKey.Group == nil || apiKey.Group.Platform != domain.PlatformComposite {
			c.Next()
			return
		}
		if c.Request == nil || c.Request.Method == http.MethodGet {
			c.Next()
			return
		}

		body, err := pkghttputil.ReadRequestBodyWithPrealloc(c.Request)
		if err != nil {
			middleware.AbortWithRequestBodyReadFailure(c, "middleware.request_body", err)
			return
		}

		model := compositeRequestModelFromBody(c.GetHeader("Content-Type"), body)
		if model != "" {
			decision, err := resolver.Resolve(c.Request.Context(), apiKey.Group.ID, model, compositeRouteEndpointForPath(c.Request.URL.Path))
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{"type": "server_error", "message": "Failed to resolve composite model route"}})
				c.Abort()
				return
			}
			if decision.Matched {
				if len(videoEnabled) > 0 && videoEnabled[0] != nil && isCompositePoolResponsesVideoRead(c, decision, body) && (openaivideo.ClientRead(body) || videoEnabled[0](c.Request.Context(), apiKey)) {
					decision.CandidatePlatforms = openAIOnlyCandidatePlatforms(decision.CandidatePlatforms)
					if len(decision.CandidatePlatforms) == 0 {
						c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": gin.H{"type": "invalid_request_error", "message": "No OpenAI account in composite group for video_read"}})
						return
					}
				}
				c.Request = c.Request.WithContext(routing.WithCompositeRouteDecision(c.Request.Context(), decision))
				if upstreamModel := strings.TrimSpace(decision.UpstreamModel); upstreamModel != "" && upstreamModel != model && gjson.ValidBytes(body) {
					if _, modelPath := compositeJSONRequestModel(body); modelPath != "" {
						body = routing.RewriteCompositeRequestModel(body, modelPath, upstreamModel)
					}
				}
			}
		}
		resetRequestBody(c, body)
		c.Next()
	}
}

func compositeRequestModelFromBody(contentType string, body []byte) string {
	if model, _ := compositeJSONRequestModel(body); model != "" {
		return model
	}
	return compositeMultipartModelFromBody(contentType, body)
}

// compositeJSONRequestModel also reads Live/Realtime session.model so Codex
// voice calls resolve through the same route registry as Responses.
func compositeJSONRequestModel(body []byte) (string, string) {
	for _, path := range [...]string{"model", "session.model"} {
		result := gjson.GetBytes(body, path)
		if result.Type != gjson.String {
			continue
		}
		if model := strings.TrimSpace(result.String()); model != "" {
			return model, path
		}
	}
	return "", ""
}

func compositeMultipartModelFromBody(contentType string, body []byte) string {
	mediaType, params, err := mime.ParseMediaType(strings.TrimSpace(contentType))
	if err != nil || !strings.EqualFold(mediaType, "multipart/form-data") {
		return ""
	}
	boundary := strings.TrimSpace(params["boundary"])
	if boundary == "" {
		return ""
	}
	reader := multipart.NewReader(bytes.NewReader(body), boundary)
	for {
		part, err := reader.NextPart()
		if errors.Is(err, io.EOF) {
			return ""
		}
		if err != nil {
			return ""
		}
		fieldName := part.FormName()
		if part.FileName() != "" || (fieldName != "model" && fieldName != "session") {
			continue
		}
		data, err := io.ReadAll(part)
		if err != nil {
			return ""
		}
		if fieldName == "session" {
			if model, _ := compositeJSONRequestModel(data); model != "" {
				return model
			}
			continue
		}
		return strings.TrimSpace(string(data))
	}
}

func compositeGeminiTargetPlatformMiddleware(resolver *routing.CompositeRouteResolver) gin.HandlerFunc {
	if resolver == nil {
		resolver = routing.NewCompositeRouteResolver(nil)
	}
	return func(c *gin.Context) {
		apiKey, ok := middleware.GetAPIKeyFromContext(c)
		if ok && apiKey != nil && apiKey.Group != nil && apiKey.Group.Platform == domain.PlatformComposite {
			model := compositeGeminiModelFromParams(c)
			if c.Request.Method == http.MethodPost && c.FullPath() == handler.EndpointGeminiInteractions {
				data, err := pkghttputil.ReadRequestBodyWithPrealloc(c.Request)
				if err != nil {
					middleware.AbortWithRequestBodyReadFailure(c, "middleware.composite_gemini_route", err)
					return
				}
				resetRequestBody(c, data)
				model = strings.TrimPrefix(strings.TrimSpace(gjson.GetBytes(data, "model").Str), "models/")
			}
			if model != "" {
				decision, err := resolver.Resolve(c.Request.Context(), apiKey.Group.ID, model, routing.CompositeRouteEndpointGemini)
				if err != nil {
					c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{"type": "server_error", "message": "Failed to resolve composite model route"}})
					c.Abort()
					return
				}
				if decision.Matched {
					c.Request = c.Request.WithContext(routing.WithCompositeRouteDecision(c.Request.Context(), decision))
				}
			}
			if _, resolved := routing.ResolvedTargetPlatformFromContext(c.Request.Context()); !resolved {
				c.Request = c.Request.WithContext(routing.WithResolvedTargetPlatform(c.Request.Context(), domain.PlatformGemini))
			}
		}
		c.Next()
	}
}

func compositeGeminiModelFromParams(c *gin.Context) string {
	if c == nil {
		return ""
	}
	if model := strings.TrimSpace(c.Param("model")); model != "" {
		return model
	}
	modelAction := strings.TrimPrefix(strings.TrimSpace(c.Param("modelAction")), "/")
	if modelAction == "" {
		return ""
	}
	if idx := strings.LastIndex(modelAction, ":"); idx >= 0 {
		return strings.TrimSpace(modelAction[:idx])
	}
	return modelAction
}

func resetRequestBody(c *gin.Context, body []byte) {
	c.Request = pkghttputil.WithBufferedRequestBody(c.Request, body)
	c.Request.Body = io.NopCloser(bytes.NewReader(body))
	c.Request.ContentLength = int64(len(body))
	c.Request.Header.Set("Content-Length", strconv.Itoa(len(body)))
}

func compositeRouteEndpointForPath(path string) string {
	switch {
	case strings.Contains(path, "/messages/count_tokens"):
		return routing.CompositeRouteEndpointCountTokens
	case strings.Contains(path, "/messages"):
		return routing.CompositeRouteEndpointMessages
	case strings.Contains(path, "/responses"),
		strings.Contains(path, "/alpha/search"),
		strings.Contains(path, "/realtime/calls"),
		strings.HasSuffix(strings.TrimRight(path, "/"), "/live"):
		return routing.CompositeRouteEndpointResponses
	case strings.Contains(path, "/chat/completions"):
		return routing.CompositeRouteEndpointChatCompletions
	case strings.Contains(path, "/embeddings"):
		return routing.CompositeRouteEndpointEmbeddings
	case strings.Contains(path, "/decisions"):
		return routing.CompositeRouteEndpointDecisions
	case strings.Contains(path, "/images/"):
		return routing.CompositeRouteEndpointImages
	case path == "/videos" || path == "/v1/videos" || strings.Contains(path, "/videos/"):
		return routing.CompositeRouteEndpointVideos
	case strings.Contains(path, "/v1beta/"):
		return routing.CompositeRouteEndpointGemini
	default:
		return routing.CompositeRouteEndpointAny
	}
}

func isCompositePoolResponsesVideoRead(c *gin.Context, decision routing.CompositeRouteDecision, body []byte) bool {
	if c == nil || c.Request == nil || c.Request.URL == nil {
		return false
	}
	if strings.TrimSpace(decision.TargetPlatform) != "" || len(decision.CandidatePlatforms) == 0 {
		return false
	}
	path := strings.TrimRight(c.Request.URL.Path, "/")
	if path != "/v1/responses" && path != "/responses" && path != "/backend-api/codex/responses" {
		return false
	}
	if !openaivideo.MayContainVideoReference(body) {
		return false
	}
	_, matched, _ := openaivideo.Reference(body)
	return matched
}

func openAIOnlyCandidatePlatforms(candidates []string) []string {
	out := make([]string, 0, 1)
	for _, platform := range candidates {
		if platform == domain.PlatformOpenAI {
			out = append(out, platform)
		}
	}
	return out
}

func registerGrokHTTPRoutes(group *gin.RouterGroup, gateway *handler.OpenAIGatewayHandler, textLimit gin.HandlerFunc) {
	group.POST("/web_search", textLimit, gateway.GrokWebSearch)
	group.POST("/tts", textLimit, gateway.GrokVoice)
	group.POST("/stt", gateway.GrokVoice)
	group.POST("/custom-voices", gateway.GrokVoice)
	group.GET("/custom-voices", gateway.GrokVoice)
	group.GET("/custom-voices/:voice_id", gateway.GrokVoice)
	group.GET("/custom-voices/:voice_id/audio", gateway.GrokVoice)
	group.PATCH("/custom-voices/:voice_id", textLimit, gateway.GrokVoice)
	group.DELETE("/custom-voices/:voice_id", gateway.GrokVoice)
}
