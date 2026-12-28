package admin

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"

	appaccounts "github.com/DR-lin-eng/sub2api-no2api/internal/application/accounts"
	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/response"
	middleware "github.com/DR-lin-eng/sub2api-no2api/internal/transport/http/server/middleware"
	"github.com/gin-gonic/gin"
)

func (h *AccountHandler) accountVideoTestID(c *gin.Context) (int64, int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid account ID")
		return 0, 0, false
	}
	if reason, machine := middleware.MachineCredentialReason(c); machine {
		middleware.AbortWithError(c, http.StatusForbidden, reason, "A full administrator session is required")
		return 0, 0, false
	}
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		response.Unauthorized(c, "Administrator session required")
		return 0, 0, false
	}
	if h.accountTestService == nil {
		response.InternalError(c, "Account testing is unavailable")
		return 0, 0, false
	}
	c.Header("Cache-Control", "private, no-store")
	c.Header("X-Content-Type-Options", "nosniff")
	return id, subject.UserID, true
}

func (h *AccountHandler) VideoTestOptions(c *gin.Context) {
	id, _, ok := h.accountVideoTestID(c)
	if !ok {
		return
	}
	gid := int64(0)
	if raw := c.Query("group_id"); raw != "" {
		var err error
		gid, err = strconv.ParseInt(raw, 10, 64)
		if err != nil || gid < 0 {
			response.BadRequest(c, "Invalid group ID")
			return
		}
	}
	channelID, err := strconv.ParseInt(c.DefaultQuery("channel_id", "0"), 10, 64)
	if err != nil || channelID < 0 {
		response.BadRequest(c, "Invalid channel ID")
		return
	}
	data, err := h.accountTestService.AccountVideoTestOptions(c.Request.Context(), id, gid, channelID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, data)
}
func (h *AccountHandler) SubmitVideoTest(c *gin.Context) {
	id, actor, ok := h.accountVideoTestID(c)
	if !ok {
		return
	}
	var req appaccounts.VideoTestRequest
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 256<<10)
	decoder := json.NewDecoder(c.Request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&req); err != nil {
		response.BadRequest(c, "Invalid video test request")
		return
	}
	var trailing any
	if decoder.Decode(&trailing) != io.EOF {
		response.BadRequest(c, "Invalid trailing video test data")
		return
	}
	data, err := h.accountTestService.SubmitAccountVideoTest(c.Request.Context(), actor, id, c.GetHeader("Idempotency-Key"), req)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, data)
}
func (h *AccountHandler) GetVideoTest(c *gin.Context) {
	id, actor, ok := h.accountVideoTestID(c)
	if !ok {
		return
	}
	data, err := h.accountTestService.GetAccountVideoTest(c.Request.Context(), actor, id, c.Param("test_id"))
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, data)
}
func (h *AccountHandler) DownloadVideoTest(c *gin.Context) {
	id, actor, ok := h.accountVideoTestID(c)
	if !ok {
		return
	}
	err := h.accountTestService.DownloadAccountVideoTest(c.Request.Context(), c, actor, id, c.Param("test_id"))
	if err != nil && !c.Writer.Written() {
		if infraerrors.Code(err) >= 500 {
			response.Error(c, http.StatusBadGateway, "Video test content is unavailable. Query this same test again.")
			return
		}
		response.ErrorFrom(c, err)
	}
}
