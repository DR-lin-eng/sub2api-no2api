package gateway

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/accounttransport"
	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	grokupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/grok"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/mediaprotocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/logger"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// cancelMultimodalArkTask implements native Ark DELETE without losing billing
// proof. The task is read first and run through the status billing path, so a
// finished task is settled (or a failed one released) before Ark deletes it.
// Running tasks cannot be cancelled by Ark and are rejected locally. A queued
// task's pending hold is released only after Ark accepts the cancellation;
// if that release fails, the expired-hold sweeper still returns the balance.
func (s *OpenAIGatewayService) cancelMultimodalArkTask(
	ctx context.Context,
	c *gin.Context,
	account *domain.Account,
	route multimodalUpstream,
	requestID string,
	startTime time.Time,
) (*domain.OpenAIForwardResult, error) {
	token, _, err := s.InternalGetRequestCredential(ctx, c, account)
	if err != nil {
		return nil, err
	}
	statusURL, err := route.driver.URL(account.GetMultimodalBaseURL(), mediaprotocol.VideoStatus, route.rawID)
	if err != nil {
		return nil, err
	}
	resp, err := s.doArkTaskRequest(ctx, c, account, token, http.MethodGet, statusURL, route.rawID)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusNotFound {
		_ = resp.Body.Close()
		return s.completeRepeatedArkCancel(ctx, c, account, requestID, resp, startTime)
	}
	if resp.StatusCode >= 300 {
		defer func() { _ = resp.Body.Close() }()
		if resp.StatusCode < 400 {
			return nil, fmt.Errorf("unexpected native media redirect (HTTP %d)", resp.StatusCode)
		}
		return s.handleMultimodalMediaErrorResponse(ctx, resp, c, account, arkRequestID(resp), "")
	}
	body, err := gatewayprotocol.ReadUpstreamResponseBody(resp.Body, s.cfg, c, func(c *gin.Context) {
		writeMultimodalMediaErrorResponse(c, http.StatusBadGateway, "upstream_error", "Upstream response too large")
	})
	_ = resp.Body.Close()
	if err != nil {
		return nil, err
	}
	task, err := route.driver.DecodeTask(mediaprotocol.VideoStatus, body, route.rawID)
	if err != nil {
		return nil, err
	}
	rendered, err := nativeVideoResponse(route.driver, account.ID, task, c)
	if err != nil {
		return nil, err
	}
	rendered = RenderMultimodalVideoResponse(mediaprotocol.VideoStatus, grokupstream.GrokMediaRequestInfo{}, nil, rendered)
	if _, err := s.applyMultimodalVideoBilling(ctx, c, account, mediaprotocol.VideoStatus, requestID, nil, rendered); err != nil {
		return nil, err
	}
	if task.Status == "in_progress" {
		writeMultimodalMediaErrorResponse(c, http.StatusConflict, "invalid_request_error",
			"Running Ark video tasks cannot be cancelled; wait for the task to finish")
		return &domain.OpenAIForwardResult{RequestID: arkRequestID(resp), Duration: time.Since(startTime)}, nil
	}

	deleteURL, err := route.driver.URL(account.GetMultimodalBaseURL(), mediaprotocol.VideoCancel, route.rawID)
	if err != nil {
		return nil, err
	}
	delResp, err := s.doArkTaskRequest(ctx, c, account, token, http.MethodDelete, deleteURL, route.rawID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = delResp.Body.Close() }()
	if delResp.StatusCode >= 300 {
		if delResp.StatusCode < 400 {
			return nil, fmt.Errorf("unexpected native media redirect (HTTP %d)", delResp.StatusCode)
		}
		return s.handleMultimodalMediaErrorResponse(ctx, delResp, c, account, arkRequestID(delResp), "")
	}
	if task.Status == "queued" {
		if err := s.releasePendingArkHold(ctx, requestID); err != nil {
			return nil, err
		}
	}
	c.JSON(delResp.StatusCode, gin.H{})
	return &domain.OpenAIForwardResult{RequestID: arkRequestID(delResp), Duration: time.Since(startTime)}, nil
}

// completeRepeatedArkCancel keeps DELETE idempotent: once the task is gone
// upstream, a hold already settled or released proves the earlier cancel or
// delete finished. Anything else stays an upstream 404.
func (s *OpenAIGatewayService) completeRepeatedArkCancel(
	ctx context.Context,
	c *gin.Context,
	account *domain.Account,
	requestID string,
	resp *http.Response,
	startTime time.Time,
) (*domain.OpenAIForwardResult, error) {
	record, err := s.lookupMultimodalVideoBalance(ctx, requestID)
	if err != nil {
		return nil, appbilling.ErrBalanceHoldFailed.WithCause(err)
	}
	if record != nil && (record.Status == appbilling.BalanceHoldStatusSettled || record.Status == appbilling.BalanceHoldStatusReleased) {
		c.JSON(http.StatusOK, gin.H{})
		return &domain.OpenAIForwardResult{RequestID: arkRequestID(resp), Duration: time.Since(startTime)}, nil
	}
	writeMultimodalMediaErrorResponse(c, http.StatusNotFound, "not_found_error", "Ark video task not found")
	return &domain.OpenAIForwardResult{RequestID: arkRequestID(resp), Duration: time.Since(startTime)}, nil
}

func (s *OpenAIGatewayService) releasePendingArkHold(ctx context.Context, requestID string) error {
	record, err := s.lookupMultimodalVideoBalance(ctx, requestID)
	if err != nil {
		return appbilling.ErrBalanceHoldFailed.WithCause(err)
	}
	if record == nil || record.Status != appbilling.BalanceHoldStatusPending {
		return nil
	}
	if err := s.ReleaseMultimodalVideoBalance(ctx, record); err != nil {
		logger.L().Warn("multimodal_video.release_cancelled_task_failed",
			zap.String("hold_key", record.HoldKey), zap.Error(err))
		return err
	}
	return nil
}

func (s *OpenAIGatewayService) doArkTaskRequest(
	ctx context.Context,
	c *gin.Context,
	account *domain.Account,
	token, method, targetURL, rawID string,
) (*http.Response, error) {
	upstreamCtx, release := detachUpstreamContext(ctx)
	upstreamCtx = accounttransport.WithHTTPUpstreamRedirectsDisabled(upstreamCtx)
	req, err := http.NewRequestWithContext(upstreamCtx, method, targetURL, nil)
	if err != nil {
		release()
		return nil, err
	}
	SetActualOpenAIUpstreamEndpoint(c, strings.TrimSuffix(req.URL.Path, "/"+rawID)+"/{task_id}")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	account.ApplyHeaderOverridesWithContext(ctx, req.Header)
	proxyURL := ""
	if account.ProxyID != nil && account.Proxy != nil {
		proxyURL = account.Proxy.URL()
	}
	upstreamStart := time.Now()
	resp, err := accounttransport.DoAccountHTTPUpstream(s.httpUpstream, req, proxyURL, account)
	ops.SetOpsLatencyMs(c, domain.OpsUpstreamLatencyMsKey, time.Since(upstreamStart).Milliseconds())
	if err != nil {
		release()
		return nil, s.handleOpenAIUpstreamTransportError(ctx, c, account, err, false)
	}
	resp.Body = &releaseOnClose{ReadCloser: resp.Body, release: release}
	return resp, nil
}

func arkRequestID(resp *http.Response) string {
	if resp == nil {
		return ""
	}
	return appsettings.FirstNonEmpty(resp.Header.Get("x-request-id"), resp.Header.Get("x-tt-logid"))
}

// releaseOnClose ends the detached upstream context once the body is closed.
type releaseOnClose struct {
	io.ReadCloser
	release context.CancelFunc
}

func (r *releaseOnClose) Close() error {
	err := r.ReadCloser.Close()
	r.release()
	return err
}
