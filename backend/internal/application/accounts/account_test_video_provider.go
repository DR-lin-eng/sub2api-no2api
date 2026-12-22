package accounts

import (
	"slices"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/gin-gonic/gin"
)

// Connection checks must not submit a billable generation or send a video
// provider credential to a text endpoint.
func (s *AccountTestService) testVideoProviderCatalog(c *gin.Context, account *domain.Account, model string) error {
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-store")
	model = strings.TrimSpace(model)
	s.sendEvent(c, domain.TestEvent{Type: "test_start", Model: model})
	ids, err := s.FetchUpstreamSupportedModels(c.Request.Context(), account)
	if err != nil || len(ids) == 0 {
		return s.sendErrorAndEnd(c, "Video provider model discovery failed")
	}
	if model != "" && !slices.Contains(ids, account.GetMappedModel(model)) {
		return s.sendErrorAndEnd(c, "The video provider did not list the selected model")
	}
	s.sendEvent(c, domain.TestEvent{Type: "content", Text: "GET /v1/models OK"})
	s.sendEvent(c, domain.TestEvent{Type: "test_complete", Success: true})
	return nil
}
