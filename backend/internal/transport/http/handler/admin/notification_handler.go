package admin

import (
	"net/http"

	notify "github.com/DR-lin-eng/sub2api-no2api/internal/modules/adminnotify"
	notifyapp "github.com/DR-lin-eng/sub2api-no2api/internal/modules/adminnotify/usecase"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/response"
	"github.com/gin-gonic/gin"
)

type NotificationHandler struct {
	service *notifyapp.Service
}

func NewNotificationHandler(s *notifyapp.Service) *NotificationHandler {
	return &NotificationHandler{service: s}
}

func (h *NotificationHandler) Get(c *gin.Context) {
	out, err := h.service.Get(c.Request.Context())
	if !response.ErrorFrom(c, err) {
		response.Success(c, out)
	}
}

func (h *NotificationHandler) Save(c *gin.Context) {
	var input notifyapp.Input
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 32<<10)
	if c.ShouldBindJSON(&input) != nil {
		response.BadRequest(c, "Invalid notification settings")
		return
	}
	out, err := h.service.Save(c.Request.Context(), input)
	if !response.ErrorFrom(c, err) {
		response.Success(c, out)
	}
}

func (h *NotificationHandler) Test(c *gin.Context) {
	var input struct {
		Provider notify.Provider `json:"provider"`
		Secret   string          `json:"secret"`
		Language string          `json:"language"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 2048)
	if c.ShouldBindJSON(&input) != nil {
		response.BadRequest(c, "Invalid test notification")
		return
	}
	err := h.service.Test(c.Request.Context(), input.Provider, input.Secret, input.Language)
	if !response.ErrorFrom(c, err) {
		response.Success(c, gin.H{"sent": true})
	}
}
