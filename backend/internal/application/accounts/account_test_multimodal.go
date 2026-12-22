package accounts

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/accounttransport"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/mediaprotocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/httpbody"
	"github.com/gin-gonic/gin"
)

// Both manual tests and scheduled tests use a read-only probe. Never submit
// a billable video, send the key to a text endpoint, or expose task records.
func (s *AccountTestService) testMultimodalConnection(c *gin.Context, account *domain.Account) error {
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-store")
	c.Header("X-Accel-Buffering", "no")
	s.sendEvent(c, domain.TestEvent{Type: "test_start"})

	ctx, cancel := context.WithTimeout(accounttransport.WithHTTPUpstreamRedirectsDisabled(c.Request.Context()), 15*time.Second)
	defer cancel()
	driver, err := mediaprotocol.Select(account.GetCredential("media_protocol"))
	if err != nil || account.Type != domain.AccountTypeAPIKey {
		return s.sendErrorAndEnd(c, "Invalid multimodal account configuration")
	}
	if driver == nil {
		if _, err := s.FetchUpstreamSupportedModels(ctx, account); err != nil {
			return s.sendErrorAndEnd(c, "Could not read the media relay model list")
		}
		s.sendEvent(c, domain.TestEvent{Type: "content", Text: "Media relay model list is accessible."})
	} else {
		if err := s.probeArkTasks(ctx, account, driver); err != nil {
			return s.sendErrorAndEnd(c, err.Error())
		}
		s.sendEvent(c, domain.TestEvent{Type: "content", Text: "Seedance task API is accessible. No video was generated or model access verified."})
	}
	s.sendEvent(c, domain.TestEvent{Type: "test_complete", Success: true})
	return nil
}

func (s *AccountTestService) probeArkTasks(ctx context.Context, account *domain.Account, driver mediaprotocol.Driver) error {
	key := strings.TrimSpace(account.GetOpenAIProtocolAPIKey())
	if key == "" {
		return fmt.Errorf("missing Ark API key")
	}
	base, err := s.validateUpstreamBaseURL(account.GetMultimodalBaseURL())
	if err != nil {
		return fmt.Errorf("invalid or disallowed Ark base URL")
	}
	endpoint, err := driver.URL(base, mediaprotocol.VideoGenerate, "")
	if err != nil {
		return fmt.Errorf("invalid Ark task endpoint")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint+"?page_size=1&filter.status=queued", nil)
	if err != nil {
		return fmt.Errorf("failed to create Ark probe")
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Accept", "application/json")
	account.ApplyHeaderOverrides(req.Header)
	resp, err := s.doAccountTestHTTPUpstream(req, upstreamModelsProxyURL(account), account)
	if err != nil {
		return fmt.Errorf("could not connect to the Ark task API")
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("upstream Ark task API returned HTTP %d", resp.StatusCode)
	}
	body, err := httpbody.ReadAllLimited(resp.Body, 256<<10)
	var page struct {
		Total *int64     `json:"total"`
		Items []struct{} `json:"items"`
	}
	if err != nil || json.Unmarshal(body, &page) != nil || page.Total == nil || *page.Total < 0 || page.Items == nil {
		return fmt.Errorf("invalid Ark task list response")
	}
	return nil
}
