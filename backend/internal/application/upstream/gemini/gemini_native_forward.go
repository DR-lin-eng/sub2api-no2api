package gemini

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/accounttransport"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	vertexupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/vertex"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/geminicli"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/logger"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/responseheaders"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/upstreamerror"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

func (s *GeminiMessagesCompatService) ForwardNative(ctx context.Context, c *gin.Context, account *domain.Account, originalModel string, action string, stream bool, body []byte) (*domain.ForwardResult, error) {
	return s.forwardGemini(ctx, c, account, originalModel, action, stream, body, nil)
}

// A non-nil interaction ID destination selects the Interactions wire contract.
// Both endpoints share transport, egress, retry budgets and account error policy.
func (s *GeminiMessagesCompatService) forwardGemini(ctx context.Context, c *gin.Context, account *domain.Account, originalModel string, action string, stream bool, body []byte, interactionID *string) (*domain.ForwardResult, error) {
	gatewayprotocol.BeginUpstreamResponseModelObservation(c)
	beginGeminiImageOutputObservation(c)
	startTime := time.Now()

	if strings.TrimSpace(originalModel) == "" {
		return nil, s.writeGoogleError(c, http.StatusBadRequest, "Missing model in URL")
	}
	if strings.TrimSpace(action) == "" {
		return nil, s.writeGoogleError(c, http.StatusBadRequest, "Missing action in URL")
	}
	if len(body) == 0 {
		return nil, s.writeGoogleError(c, http.StatusBadRequest, "Request body is empty")
	}

	if interactionID == nil {
		// 过滤掉 parts 为空的消息（Gemini API 不接受空 parts）
		if filteredBody, err := gatewayprotocol.FilterEmptyPartsFromGeminiRequest(body); err == nil {
			body = filteredBody
		}

		switch action {
		case "generateContent", "streamGenerateContent", "countTokens":
			// ok
		default:
			return nil, s.writeGoogleError(c, http.StatusNotFound, "Unsupported action: "+action)
		}

	}

	mappedModel := originalModel
	if interactionID != nil || account.Type == domain.AccountTypeAPIKey || account.Type == domain.AccountTypeServiceAccount {
		mappedModel = account.GetMappedModel(originalModel)
	}
	// Gemini validates tool-call signatures strictly. Claude targets reject the
	// Gemini dummy signature, so preserve the request's original signature there.
	if interactionID == nil && !gatewayprotocol.IsClaudeModelName(mappedModel) {
		body = gatewayprotocol.EnsureGeminiFunctionCallThoughtSignatures(body)
	}

	if action != "countTokens" && gatewayprotocol.InternalGeminiImageGenerationDenied(c, body, originalModel, mappedModel) {
		return nil, s.writeGoogleError(c, http.StatusBadRequest, gatewayprotocol.ImageGenerationPermissionMessage())
	}
	boundCacheGateway := geminiCachedContentBound(ctx) && isGeminiBoundCacheGateway(account)
	proxyURL := ""
	if account.ProxyID != nil && account.Proxy != nil {
		proxyURL = account.Proxy.URL()
	}

	useUpstreamStream := stream
	upstreamAction := action
	if account.Type == domain.AccountTypeOAuth && !stream && action == "generateContent" && strings.TrimSpace(account.GetCredential("project_id")) != "" {
		// Code Assist's non-streaming generateContent may return no content; use streaming upstream and aggregate.
		useUpstreamStream = true
		upstreamAction = "streamGenerateContent"
	}
	forceAIStudio := action == "countTokens"

	var buildReq func(ctx context.Context) (*http.Request, string, error)

	// cachedContentLocation is the location of the Vertex explicit cache the request references, if any.
	var cachedContentLocation string

	if interactionID != nil {
		var err error
		buildReq, err = s.interactionRequestBuilder(account, mappedModel, body)
		if err != nil {
			return nil, s.writeGoogleError(c, http.StatusBadRequest, err.Error())
		}
	} else {
		switch account.Type {
		case domain.AccountTypeAPIKey:
			buildReq = func(ctx context.Context) (*http.Request, string, error) {
				apiKey := account.GetCredential("api_key")
				if strings.TrimSpace(apiKey) == "" {
					return nil, "", errors.New("gemini api_key not configured")
				}

				baseURL := account.GetGeminiBaseURL(geminicli.AIStudioBaseURL)
				normalizedBaseURL, err := s.ValidateUpstreamBaseURL(baseURL)
				if err != nil {
					return nil, "", err
				}

				fullURL, err := BuildGeminiAIStudioModelActionURL(normalizedBaseURL, mappedModel, upstreamAction, useUpstreamStream)
				if err != nil {
					return nil, "", err
				}

				upstreamReq, err := http.NewRequestWithContext(ctx, http.MethodPost, fullURL, bytes.NewReader(body))
				if err != nil {
					return nil, "", err
				}
				upstreamReq.Header.Set("Content-Type", "application/json")
				upstreamReq.Header.Set("x-goog-api-key", apiKey)
				return upstreamReq, "x-request-id", nil
			}

		case domain.AccountTypeOAuth:
			buildReq = func(ctx context.Context) (*http.Request, string, error) {
				if s.tokenProvider == nil {
					return nil, "", errors.New("gemini token provider not configured")
				}
				accessToken, err := s.tokenProvider.GetAccessToken(ctx, account)
				if err != nil {
					return nil, "", err
				}

				projectID := strings.TrimSpace(account.GetCredential("project_id"))

				// Two modes for OAuth:
				// 1. With project_id -> Code Assist API (wrapped request)
				// 2. Without project_id -> AI Studio API (direct OAuth, like API key but with Bearer token)
				if projectID != "" && !forceAIStudio {
					// Mode 1: Code Assist API
					baseURL, err := s.ValidateUpstreamBaseURL(geminicli.GeminiCliBaseURL)
					if err != nil {
						return nil, "", err
					}
					fullURL := fmt.Sprintf("%s/v1internal:%s", strings.TrimRight(baseURL, "/"), upstreamAction)
					if useUpstreamStream {
						fullURL += "?alt=sse"
					}

					wrapped := map[string]any{
						"model":   mappedModel,
						"project": projectID,
					}
					var inner any
					if err := json.Unmarshal(body, &inner); err != nil {
						return nil, "", fmt.Errorf("failed to parse gemini request: %w", err)
					}
					wrapped["request"] = inner
					wrappedBytes, _ := json.Marshal(wrapped)

					upstreamReq, err := http.NewRequestWithContext(ctx, http.MethodPost, fullURL, bytes.NewReader(wrappedBytes))
					if err != nil {
						return nil, "", err
					}
					upstreamReq.Header.Set("Content-Type", "application/json")
					upstreamReq.Header.Set("Authorization", "Bearer "+accessToken)
					upstreamReq.Header.Set("User-Agent", geminicli.GeminiCLIUserAgent)
					return upstreamReq, "x-request-id", nil
				} else {
					// Mode 2: AI Studio API with OAuth (like API key mode, but using Bearer token)
					baseURL := account.GetGeminiBaseURL(geminicli.AIStudioBaseURL)
					normalizedBaseURL, err := s.ValidateUpstreamBaseURL(baseURL)
					if err != nil {
						return nil, "", err
					}

					fullURL, err := BuildGeminiAIStudioModelActionURL(normalizedBaseURL, mappedModel, upstreamAction, useUpstreamStream)
					if err != nil {
						return nil, "", err
					}

					upstreamReq, err := http.NewRequestWithContext(ctx, http.MethodPost, fullURL, bytes.NewReader(body))
					if err != nil {
						return nil, "", err
					}
					upstreamReq.Header.Set("Content-Type", "application/json")
					upstreamReq.Header.Set("Authorization", "Bearer "+accessToken)
					return upstreamReq, "x-request-id", nil
				}
			}

		case domain.AccountTypeServiceAccount:
			cachedContentLocation = gatewayprotocol.VertexCachedContentLocationInBody(body)
			buildReq = func(ctx context.Context) (*http.Request, string, error) {
				if s.tokenProvider == nil {
					return nil, "", errors.New("gemini token provider not configured")
				}
				accessToken, err := s.tokenProvider.GetAccessToken(ctx, account)
				if err != nil {
					return nil, "", err
				}

				fullURL, err := vertexupstream.BuildVertexGeminiURL(account.VertexProjectID(), gatewayprotocol.VertexGeminiRequestLocation(account, mappedModel, cachedContentLocation), mappedModel, upstreamAction, useUpstreamStream)
				if err != nil {
					return nil, "", err
				}

				upstreamReq, err := http.NewRequestWithContext(ctx, http.MethodPost, fullURL, bytes.NewReader(body))
				if err != nil {
					return nil, "", err
				}
				upstreamReq.Header.Set("Content-Type", "application/json")
				upstreamReq.Header.Set("Authorization", "Bearer "+accessToken)
				return upstreamReq, "x-request-id", nil
			}

		default:
			return nil, s.writeGoogleError(c, http.StatusBadGateway, "Unsupported account type: "+account.Type)
		}

	}
	var requestIDHeader string
	var resp *http.Response
	// checkedPolicy 是循环内对当前 resp 的错误策略检查结果，未检查时为 nil。
	var checkedPolicy *domain.ErrorPolicyResult
	maxAttempts := s.geminiMaxAttemptsPerAccount()
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		upstreamReq, idHeader, err := buildReq(ctx)
		if err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return nil, err
			}
			if failoverErr := s.handleVertexServiceAccountNotFound(ctx, c, account, err); failoverErr != nil {
				return nil, failoverErr
			}
			// Local build error: don't retry.
			if strings.Contains(err.Error(), "missing project_id") {
				return nil, s.writeGoogleError(c, http.StatusBadRequest, err.Error())
			}
			return nil, s.writeGoogleError(c, http.StatusBadGateway, err.Error())
		}
		requestIDHeader = idHeader

		resp, err = accounttransport.DoAccountHTTPUpstream(s.httpUpstream, upstreamReq, proxyURL, account)
		if err != nil {
			transportErr := s.handleUpstreamTransportError(ctx, c, account, err)
			// countTokens falls back to a local estimate instead of failing over.
			var failoverErr *domain.UpstreamFailoverError
			if action == "countTokens" && errors.As(transportErr, &failoverErr) {
				estimated := estimateGeminiCountTokens(body)
				c.JSON(http.StatusOK, map[string]any{"totalTokens": estimated})
				return &domain.ForwardResult{
					RequestID:     "",
					Usage:         domain.ClaudeUsage{},
					Model:         originalModel,
					UpstreamModel: mappedModel,
					Stream:        false,
					Duration:      time.Since(startTime),
					FirstTokenMs:  nil,
				}, nil
			}
			return nil, transportErr
		}

		// 错误策略优先：匹配则跳过重试直接处理。绑定显式缓存的第三方网关错误属于上游池，跳过账号级策略。
		if boundCacheGateway {
			break
		}
		checked, rebuilt := s.checkErrorPolicyInLoop(ctx, account, resp, mappedModel)
		resp = rebuilt
		checkedPolicy = checked
		if checked != nil && *checked != appscheduler.ErrorPolicyNone {
			break
		}

		if resp.StatusCode >= 400 && s.shouldRetryGeminiUpstreamError(account, resp.StatusCode) {
			respBody := s.readUpstreamErrorBody(resp)
			_ = resp.Body.Close()
			// Don't treat insufficient-scope as transient.
			if resp.StatusCode == 403 && isGeminiInsufficientScope(resp.Header, respBody) {
				resp = &http.Response{
					StatusCode: resp.StatusCode,
					Header:     resp.Header.Clone(),
					Body:       io.NopCloser(bytes.NewReader(respBody)),
				}
				break
			}
			if resp.StatusCode == 429 && attempt < maxAttempts {
				s.handleGeminiUpstreamError(ctx, account, resp.StatusCode, resp.Header, respBody)
			}
			if attempt < maxAttempts {
				upstreamReqID := resp.Header.Get(requestIDHeader)
				if upstreamReqID == "" {
					upstreamReqID = resp.Header.Get("x-goog-request-id")
				}
				upstreamMsg := strings.TrimSpace(upstreamerror.InternalExtractUpstreamErrorMessage(respBody))
				upstreamMsg = upstreamerror.SanitizeUpstreamErrorMessage(upstreamMsg)
				upstreamDetail := ""
				if s.cfg != nil && s.cfg.Gateway.LogUpstreamErrorBody {
					maxBytes := s.cfg.Gateway.LogUpstreamErrorBodyMaxBytes
					if maxBytes <= 0 {
						maxBytes = 2048
					}
					upstreamDetail = ops.TruncateString(string(respBody), maxBytes)
				}
				ops.AppendOpsUpstreamError(c, domain.OpsUpstreamErrorEvent{
					Platform:           account.Platform,
					AccountID:          account.ID,
					AccountName:        account.Name,
					UpstreamStatusCode: resp.StatusCode,
					UpstreamRequestID:  upstreamReqID,
					Kind:               "retry",
					Message:            upstreamMsg,
					Detail:             upstreamDetail,
				})

				logger.LegacyPrintf("service.gemini_messages_compat", "Gemini account %d: upstream status %d, retry %d/%d", account.ID, resp.StatusCode, attempt, maxAttempts)
				sleepGeminiBackoff(attempt)
				continue
			}
			if action == "countTokens" {
				estimated := estimateGeminiCountTokens(body)
				c.JSON(http.StatusOK, map[string]any{"totalTokens": estimated})
				return &domain.ForwardResult{
					RequestID:     "",
					Usage:         domain.ClaudeUsage{},
					Model:         originalModel,
					UpstreamModel: mappedModel,
					Stream:        false,
					Duration:      time.Since(startTime),
					FirstTokenMs:  nil,
				}, nil
			}
			// Final attempt: surface the upstream error body (passed through below) instead of a generic retry error.
			resp = &http.Response{
				StatusCode: resp.StatusCode,
				Header:     resp.Header.Clone(),
				Body:       io.NopCloser(bytes.NewReader(respBody)),
			}
			break
		}

		break
	}
	defer func() { _ = resp.Body.Close() }()

	requestID := resp.Header.Get(requestIDHeader)
	if requestID == "" {
		requestID = resp.Header.Get("x-goog-request-id")
	}
	if requestID != "" {
		c.Header("x-request-id", requestID)
	}

	isOAuth := account.Type == domain.AccountTypeOAuth

	if resp.StatusCode >= 400 {
		respBody := s.readUpstreamErrorBody(resp)
		// Best-effort fallback for OAuth tokens missing AI Studio scopes when calling countTokens.
		// This avoids Gemini SDKs failing hard during preflight token counting.
		// Checked before error policy so it always works regardless of custom error codes.
		if action == "countTokens" && isOAuth && isGeminiInsufficientScope(resp.Header, respBody) {
			estimated := estimateGeminiCountTokens(body)
			c.JSON(http.StatusOK, map[string]any{"totalTokens": estimated})
			return &domain.ForwardResult{
				RequestID:     requestID,
				Usage:         domain.ClaudeUsage{},
				Model:         originalModel,
				UpstreamModel: mappedModel,
				Stream:        false,
				Duration:      time.Since(startTime),
				FirstTokenMs:  nil,
			}, nil
		}

		if boundCacheGateway && (resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 || (account.IsPoolMode() && account.IsPoolModeRetryableStatus(resp.StatusCode))) {
			ops.AppendOpsUpstreamError(c, domain.OpsUpstreamErrorEvent{
				Platform:           account.Platform,
				AccountID:          account.ID,
				AccountName:        account.Name,
				UpstreamStatusCode: resp.StatusCode,
				UpstreamRequestID:  requestID,
				Kind:               "bound_cache_upstream",
				Message:            upstreamerror.SanitizeUpstreamErrorMessage(strings.TrimSpace(upstreamerror.InternalExtractUpstreamErrorMessage(respBody))),
			})
			return nil, boundCacheGatewayFailoverError(account, resp.StatusCode, respBody)
		}

		// 统一错误策略：自定义错误码 + 临时不可调度
		if s.rateLimitService != nil {
			policy := s.finalErrorPolicy(ctx, account, resp.StatusCode, respBody, mappedModel, checkedPolicy)
			switch policy {
			case appscheduler.ErrorPolicySkipped:
				if failoverErr := s.skippedErrorPolicyFailoverError(c, account, resp.StatusCode, respBody, requestID); failoverErr != nil {
					return nil, failoverErr
				}
				if account.IsCustomErrorCodesEnabled() {
					_ = s.recordGeminiCustomCodeSkippedError(c, account, resp.StatusCode, requestID, respBody)
					return nil, s.writeGoogleError(c, http.StatusInternalServerError, geminiCustomCodeSkippedClientMessage)
				}
				respBody = unwrapIfNeeded(isOAuth, respBody)
				contentType := resp.Header.Get("Content-Type")
				if contentType == "" {
					contentType = "application/json"
				}
				ops.MarkResponseCommitted(c)
				c.Data(resp.StatusCode, contentType, respBody)
				return nil, fmt.Errorf("gemini upstream error: %d (skipped by error policy)", resp.StatusCode)
			case appscheduler.ErrorPolicyMatched, appscheduler.ErrorPolicyTempUnscheduled:
				if policy == appscheduler.ErrorPolicyMatched {
					s.handleGeminiUpstreamError(ctx, account, resp.StatusCode, resp.Header, respBody)
				}
				evBody := unwrapIfNeeded(isOAuth, respBody)
				upstreamMsg := strings.TrimSpace(upstreamerror.InternalExtractUpstreamErrorMessage(evBody))
				upstreamMsg = upstreamerror.SanitizeUpstreamErrorMessage(upstreamMsg)
				upstreamDetail := ""
				if s.cfg != nil && s.cfg.Gateway.LogUpstreamErrorBody {
					maxBytes := s.cfg.Gateway.LogUpstreamErrorBodyMaxBytes
					if maxBytes <= 0 {
						maxBytes = 2048
					}
					upstreamDetail = ops.TruncateString(string(evBody), maxBytes)
				}
				ops.AppendOpsUpstreamError(c, domain.OpsUpstreamErrorEvent{
					Platform:           account.Platform,
					AccountID:          account.ID,
					AccountName:        account.Name,
					UpstreamStatusCode: resp.StatusCode,
					UpstreamRequestID:  requestID,
					Kind:               "failover",
					Message:            upstreamMsg,
					Detail:             upstreamDetail,
				})
				return nil, &domain.UpstreamFailoverError{StatusCode: resp.StatusCode, ResponseBody: respBody}
			}
		}

		// ErrorPolicyNone → 原有逻辑
		s.handleGeminiUpstreamError(ctx, account, resp.StatusCode, resp.Header, respBody)
		// 精确匹配服务端配置类 400 错误，触发 failover + 临时封禁
		if resp.StatusCode == http.StatusBadRequest {
			msg400 := strings.ToLower(strings.TrimSpace(upstreamerror.InternalExtractUpstreamErrorMessage(respBody)))
			if gatewayprotocol.IsGoogleProjectConfigError(msg400) {
				evBody := unwrapIfNeeded(isOAuth, respBody)
				upstreamMsg := upstreamerror.SanitizeUpstreamErrorMessage(strings.TrimSpace(upstreamerror.InternalExtractUpstreamErrorMessage(evBody)))
				upstreamDetail := ""
				if s.cfg != nil && s.cfg.Gateway.LogUpstreamErrorBody {
					maxBytes := s.cfg.Gateway.LogUpstreamErrorBodyMaxBytes
					if maxBytes <= 0 {
						maxBytes = 2048
					}
					upstreamDetail = ops.TruncateString(string(evBody), maxBytes)
				}
				log.Printf("[Gemini] status=400 google_config_error failover=true upstream_message=%q account=%d", upstreamMsg, account.ID)
				ops.AppendOpsUpstreamError(c, domain.OpsUpstreamErrorEvent{
					Platform:           account.Platform,
					AccountID:          account.ID,
					AccountName:        account.Name,
					UpstreamStatusCode: resp.StatusCode,
					UpstreamRequestID:  requestID,
					Kind:               "failover",
					Message:            upstreamMsg,
					Detail:             upstreamDetail,
				})
				return nil, &domain.UpstreamFailoverError{StatusCode: resp.StatusCode, ResponseBody: evBody, RetryableOnSameAccount: true}
			}
		}
		if s.shouldFailoverGeminiUpstreamError(resp.StatusCode) {
			evBody := unwrapIfNeeded(isOAuth, respBody)
			upstreamMsg := strings.TrimSpace(upstreamerror.InternalExtractUpstreamErrorMessage(evBody))
			upstreamMsg = upstreamerror.SanitizeUpstreamErrorMessage(upstreamMsg)
			upstreamDetail := ""
			if s.cfg != nil && s.cfg.Gateway.LogUpstreamErrorBody {
				maxBytes := s.cfg.Gateway.LogUpstreamErrorBodyMaxBytes
				if maxBytes <= 0 {
					maxBytes = 2048
				}
				upstreamDetail = ops.TruncateString(string(evBody), maxBytes)
			}
			ops.AppendOpsUpstreamError(c, domain.OpsUpstreamErrorEvent{
				Platform:           account.Platform,
				AccountID:          account.ID,
				AccountName:        account.Name,
				UpstreamStatusCode: resp.StatusCode,
				UpstreamRequestID:  requestID,
				Kind:               "failover",
				Message:            upstreamMsg,
				Detail:             upstreamDetail,
			})
			return nil, &domain.UpstreamFailoverError{StatusCode: resp.StatusCode, ResponseBody: evBody}
		}

		respBody = unwrapIfNeeded(isOAuth, respBody)
		upstreamMsg := strings.TrimSpace(upstreamerror.InternalExtractUpstreamErrorMessage(respBody))
		upstreamMsg = upstreamerror.SanitizeUpstreamErrorMessage(upstreamMsg)
		upstreamDetail := ""
		if s.cfg != nil && s.cfg.Gateway.LogUpstreamErrorBody {
			maxBytes := s.cfg.Gateway.LogUpstreamErrorBodyMaxBytes
			if maxBytes <= 0 {
				maxBytes = 2048
			}
			upstreamDetail = ops.TruncateString(string(respBody), maxBytes)
			logger.LegacyPrintf("service.gemini_messages_compat", "[Gemini] native upstream error %d: %s", resp.StatusCode, gatewayprotocol.TruncateForLog(respBody, s.cfg.Gateway.LogUpstreamErrorBodyMaxBytes))
		}
		ops.InternalSetOpsUpstreamError(c, resp.StatusCode, upstreamMsg, upstreamDetail)
		ops.AppendOpsUpstreamError(c, domain.OpsUpstreamErrorEvent{
			Platform:           account.Platform,
			AccountID:          account.ID,
			AccountName:        account.Name,
			UpstreamStatusCode: resp.StatusCode,
			UpstreamRequestID:  requestID,
			Kind:               "http_error",
			Message:            upstreamMsg,
			Detail:             upstreamDetail,
		})

		contentType := resp.Header.Get("Content-Type")
		if contentType == "" {
			contentType = "application/json"
		}
		ops.MarkResponseCommitted(c)
		c.Data(resp.StatusCode, contentType, respBody)
		if upstreamMsg == "" {
			return nil, fmt.Errorf("gemini upstream error: %d", resp.StatusCode)
		}
		return nil, fmt.Errorf("gemini upstream error: %d message=%s", resp.StatusCode, upstreamMsg)
	}

	if interactionID != nil {
		return s.readInteraction(c, resp, account, requestID, originalModel, mappedModel, stream, body, startTime, interactionID)
	}
	var usage *domain.ClaudeUsage
	var firstTokenMs *int
	clientDisconnect, streamFinished := false, false
	var groundingQueries geminiGroundingQueries
	var observeGrounding func([]byte)
	if action != "countTokens" && account.Platform == domain.PlatformGemini && configuredGeminiGroundingPrice(gatewayprotocol.GetAPIKeyFromContext(c)) != nil {
		observeGrounding = groundingQueries.observe
	}

	if stream {
		streamRes, err := s.handleNativeStreamingResponseObserved(c, resp, startTime, isOAuth, account, requestID, observeGrounding)
		if err != nil {
			return nil, err
		}
		usage = streamRes.usage
		firstTokenMs = streamRes.firstTokenMs
		clientDisconnect, streamFinished = streamRes.clientDisconnect, streamRes.finished
	} else {
		if useUpstreamStream {
			var best geminiResponseSignal
			collected, usageObj, stats, err := collectGeminiSSEObserved(resp.Body, isOAuth, func(rawBytes []byte) {
				if observeGrounding != nil {
					observeGrounding(rawBytes)
				}
				if sig, ok := detectGeminiResponseSignal(rawBytes); ok && sig.Kind > best.Kind {
					best = sig
				}
			}, s.cfg)
			if err != nil {
				return nil, s.writeGoogleError(c, http.StatusBadGateway, "Failed to read upstream stream")
			}
			s.finalizeGeminiSSESignal(c, account, false, requestID, best, stats.dataEvents > 0, stats.fallback)
			b, _ := json.Marshal(collected)
			gatewayprotocol.UpstreamResponseModelObserverFromContext(c).ObserveGemini(b)
			observeGeminiImageOutputs(c, b)
			c.Data(http.StatusOK, "application/json", b)
			usage = usageObj
		} else {
			usageResp, err := s.handleNativeNonStreamingResponseObserved(c, resp, isOAuth, account, requestID, observeGrounding)
			if err != nil {
				return nil, err
			}
			usage = usageResp
		}
	}

	if usage == nil {
		usage = &domain.ClaudeUsage{}
	}

	// 图片生成计费
	imageInputSize := s.extractImageInputSize(body)
	imageSize := domain.NormalizeOpenAIImageSizeTier(imageInputSize)
	imageCount := resolveGeminiImageCount(c, originalModel, mappedModel)
	if clientDisconnect && !streamFinished {
		imageCount = observedGeminiImageOutputs(c)
	}

	queryCount := len(groundingQueries)
	responseModel := gatewayprotocol.ObservedUpstreamResponseModel(c)
	if responseModel == "" {
		responseModel = mappedModel
	}
	if imageCount > 0 || gatewayprotocol.ObservedUpstreamResponseModelConflict(c) || !geminiPerQueryGrounding(responseModel) {
		queryCount = 0
	}
	return &domain.ForwardResult{
		GeminiGroundingQueryCount:     queryCount,
		RequestID:                     requestID,
		Usage:                         *usage,
		Model:                         originalModel,
		UpstreamModel:                 mappedModel,
		UpstreamResponseModel:         gatewayprotocol.ObservedUpstreamResponseModel(c),
		UpstreamResponseModelConflict: gatewayprotocol.ObservedUpstreamResponseModelConflict(c),
		Stream:                        stream,
		Duration:                      time.Since(startTime),
		FirstTokenMs:                  firstTokenMs,
		ClientDisconnect:              clientDisconnect,
		GeminiImageOutputObserved:     observedGeminiImageOutputs(c) > 0,
		ImageCount:                    imageCount,
		ImageSize:                     imageSize,
		ImageInputSize:                imageInputSize,
		UpstreamPriceMultiplier:       gatewayprotocol.VertexUpstreamPriceMultiplier(s.cfg, account, mappedModel, cachedContentLocation),
	}, nil
}

func estimateGeminiCountTokens(reqBody []byte) int {
	total := 0

	// systemInstruction.parts[].text
	gjson.GetBytes(reqBody, "systemInstruction.parts").ForEach(func(_, part gjson.Result) bool {
		if t := strings.TrimSpace(part.Get("text").String()); t != "" {
			total += estimateTokensForText(t)
		}
		return true
	})

	// contents[].parts[].text
	gjson.GetBytes(reqBody, "contents").ForEach(func(_, content gjson.Result) bool {
		content.Get("parts").ForEach(func(_, part gjson.Result) bool {
			if t := strings.TrimSpace(part.Get("text").String()); t != "" {
				total += estimateTokensForText(t)
			}
			return true
		})
		return true
	})

	if total < 0 {
		return 0
	}
	return total
}

func estimateTokensForText(s string) int {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	runes := []rune(s)
	if len(runes) == 0 {
		return 0
	}
	ascii := 0
	for _, r := range runes {
		if r <= 0x7f {
			ascii++
		}
	}
	asciiRatio := float64(ascii) / float64(len(runes))
	if asciiRatio >= 0.8 {
		// Roughly 4 chars per token for English-like text.
		return (len(runes) + 3) / 4
	}
	// For CJK-heavy text, approximate 1 rune per token.
	return len(runes)
}

// ForwardAIStudioGET forwards a GET request to AI Studio (generativelanguage.googleapis.com) for
// endpoints like /v1beta/models and /v1beta/models/{model}.
//
// This is used to support Gemini SDKs that call models listing endpoints before generation.
func (s *GeminiMessagesCompatService) ForwardAIStudioGET(ctx context.Context, account *domain.Account, path string) (*UpstreamHTTPResult, error) {
	return s.forwardAIStudioGETWithQuery(ctx, account, path, GeminiListModelsQuery{})
}

func (s *GeminiMessagesCompatService) ForwardListModelsWithQuery(ctx context.Context, account *domain.Account, query GeminiListModelsQuery) (*UpstreamHTTPResult, error) {
	return s.forwardAIStudioGETWithQuery(ctx, account, "/v1beta/models", query)
}

func (s *GeminiMessagesCompatService) forwardAIStudioGETWithQuery(ctx context.Context, account *domain.Account, path string, query GeminiListModelsQuery) (*UpstreamHTTPResult, error) {
	if account == nil {
		return nil, errors.New("account is nil")
	}
	sanitizedPath, ok := gatewayprotocol.SanitizedUpstreamPathSuffix(path)
	if !ok || sanitizedPath == "" {
		return nil, errors.New("invalid path")
	}
	path = sanitizedPath

	baseURL := account.GetGeminiBaseURL(geminicli.AIStudioBaseURL)
	normalizedBaseURL, err := s.ValidateUpstreamBaseURL(baseURL)
	if err != nil {
		return nil, err
	}
	values, err := query.toURLValues()
	if err != nil {
		return nil, err
	}
	fullURL := strings.TrimRight(normalizedBaseURL, "/") + path
	if len(values) > 0 {
		fullURL += "?" + values.Encode()
	}

	var proxyURL string
	if account.ProxyID != nil && account.Proxy != nil {
		proxyURL = account.Proxy.URL()
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fullURL, nil)
	if err != nil {
		return nil, err
	}

	switch account.Type {
	case domain.AccountTypeAPIKey:
		apiKey := strings.TrimSpace(account.GetCredential("api_key"))
		if apiKey == "" {
			return nil, errors.New("gemini api_key not configured")
		}
		req.Header.Set("x-goog-api-key", apiKey)
	case domain.AccountTypeOAuth:
		if s.tokenProvider == nil {
			return nil, errors.New("gemini token provider not configured")
		}
		accessToken, err := s.tokenProvider.GetAccessToken(ctx, account)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+accessToken)
	default:
		return nil, fmt.Errorf("unsupported account type: %s", account.Type)
	}

	resp, err := accounttransport.DoAccountHTTPUpstream(s.httpUpstream, req, proxyURL, account)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	wwwAuthenticate := resp.Header.Get("Www-Authenticate")
	filteredHeaders := responseheaders.FilterHeaders(resp.Header, s.responseHeaderFilter)
	if wwwAuthenticate != "" {
		filteredHeaders.Set("Www-Authenticate", wwwAuthenticate)
	}
	return &UpstreamHTTPResult{
		StatusCode: resp.StatusCode,
		Headers:    filteredHeaders,
		Body:       body,
	}, nil
}

func (s *GeminiMessagesCompatService) extractImageInputSize(body []byte) string {
	return gatewayprotocol.ExtractGeminiImageInputSize(body)
}
