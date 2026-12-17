package accounts

import (
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/modelcatalog"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/jsonx"
)

func (s *AccountTestService) appendClineRecommendedModels(listReq *http.Request, account *domain.Account, models []string, remainingBytes int) []string {
	combined := s.clineModelIDs(listReq, account, models, remainingBytes)
	merged := protocol.DedupeAndSortModelIDs(combined)
	if len(merged) > modelcatalog.MaxModels {
		return protocol.DedupeAndSortModelIDs(models)
	}
	return merged
}

func (s *AccountTestService) clineModelIDs(listReq *http.Request, account *domain.Account, models []string, remainingBytes int) []string {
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
		target, err = url.Parse(validated)
		if err != nil {
			return models
		}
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
	type clineRecommendedModel struct {
		ID string `json:"id"`
	}
	var payload struct {
		ClinePass []clineRecommendedModel `json:"clinePass"`
		Free      []clineRecommendedModel `json:"free"`
	}
	if jsonx.Unmarshal(body, &payload) != nil {
		return models
	}
	if len(payload.ClinePass)+len(payload.Free) > modelcatalog.MaxModels {
		return models
	}
	// Never let a malformed optional ID invalidate the primary snapshot.
	for _, group := range [][]clineRecommendedModel{payload.ClinePass, payload.Free} {
		for _, entry := range group {
			if id := strings.TrimSpace(entry.ID); modelcatalog.ValidID(id) {
				models = append(models, id)
			}
		}
	}
	return models
}
