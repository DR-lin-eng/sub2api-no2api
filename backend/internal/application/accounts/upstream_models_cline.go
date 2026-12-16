package accounts

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/modelcatalog"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/jsonx"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
)

func (s *AccountTestService) appendClineRecommendedModels(listReq *http.Request, account *domain.Account, models []string, remainingBytes int) []string {
	if account == nil || account.Platform != domain.PlatformCline || listReq == nil || listReq.URL == nil ||
		!strings.EqualFold(strings.TrimSuffix(listReq.URL.Hostname(), "."), "api.cline.bot") || remainingBytes <= 0 {
		return models
	}
	target, err := url.Parse("https://api.cline.bot/api/v1/ai/cline/recommended-models")
	if err != nil {
		return models
	}
	if s.cfg != nil && s.cfg.Security.URLAllowlist.Enabled {
		validated, err := s.validateUpstreamBaseURL(target.String())
		if err != nil {
			return models
		}
		target, _ = url.Parse(validated)
	}
	req := listReq.Clone(listReq.Context())
	req.URL, req.Host = target, target.Host
	resp, err := s.doUpstreamModelsRequest(req, upstreamModelsProxyURL(account), account)
	if err != nil {
		slog.Warn("cline recommended models request failed", "account_id", account.ID, "error", err)
		return models
	}
	defer func() { _ = resp.Body.Close() }()
	limit := min(int64(remainingBytes), protocol.ResolveModelsListReadLimit(s.cfg))
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil || resp.StatusCode < 200 || resp.StatusCode >= 300 || int64(len(body)) > limit {
		return models
	}
	var payload struct {
		ClinePass []struct {
			ID string `json:"id"`
		} `json:"clinePass"`
		Free []struct {
			ID string `json:"id"`
		} `json:"free"`
	}
	if jsonx.Unmarshal(body, &payload) != nil || len(models)+len(payload.ClinePass)+len(payload.Free) > modelcatalog.MaxModels {
		return models
	}
	merged := make([]string, 0, len(models)+len(payload.ClinePass)+len(payload.Free))
	merged = append(merged, models...)
	for _, entry := range payload.ClinePass {
		merged = append(merged, entry.ID)
	}
	for _, entry := range payload.Free {
		merged = append(merged, entry.ID)
	}
	return protocol.DedupeAndSortModelIDs(merged)
}
