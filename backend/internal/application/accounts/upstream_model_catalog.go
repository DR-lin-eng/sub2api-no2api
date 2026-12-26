package accounts

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	openaiupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/openai"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/modelcatalog"
)

var ErrUpstreamModelCatalogChanged = errors.New("upstream model catalog or account identity changed during refresh")

type modelCatalogCaptureKey struct{}

type modelCatalogCapture struct {
	metadata   map[string]modelcatalog.Descriptor
	scope      string
	multimodal bool
}

func captureUpstreamModelCatalog(ctx context.Context, body []byte, ids []string) error {
	capture, _ := ctx.Value(modelCatalogCaptureKey{}).(*modelCatalogCapture)
	if capture == nil {
		return nil
	}
	parse := modelcatalog.Parse
	if capture.multimodal {
		parse = modelcatalog.ParseMultimodal
	}
	metadata, err := parse(body, ids)
	if err != nil {
		return newUpstreamModelSyncUpstreamError("Upstream model metadata is invalid or incomplete", err)
	}
	for id, d := range metadata {
		if _, duplicate := capture.metadata[id]; duplicate {
			return newUpstreamModelSyncUpstreamError("Upstream model catalog contains duplicate models", nil)
		}
		capture.metadata[id] = d
	}
	return nil
}

func (s *AccountTestService) FetchUpstreamSupportedModels(ctx context.Context, account *domain.Account) ([]string, error) {
	catalog, err := s.FetchUpstreamModelCatalog(ctx, account)
	if err != nil {
		return nil, err
	}
	return catalog.Models, nil
}

// FetchUpstreamModelCatalog reuses the selected account's transport and reads
// metadata from the same bounded response. It has no persistence side effects.
func (s *AccountTestService) FetchUpstreamModelCatalog(ctx context.Context, account *domain.Account) (*modelcatalog.Catalog, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	capture := &modelCatalogCapture{metadata: map[string]modelcatalog.Descriptor{}, multimodal: account != nil && account.IsMultimodal()}
	ids, err := s.fetchUpstreamSupportedModels(context.WithValue(ctx, modelCatalogCaptureKey{}, capture), account)
	if err != nil {
		return nil, err
	}
	if account.IsThirdPartyVideoProvider() {
		// Mixed catalogs may explicitly advertise text or image outputs. Keep
		// unannotated IDs (including opaque aliases) for operator selection.
		ids = slices.DeleteFunc(ids, func(id string) bool {
			var outputs []string
			if raw := capture.metadata[id]["output_modalities"]; len(raw) == 0 || json.Unmarshal(raw, &outputs) != nil || len(outputs) == 0 {
				return false
			}
			if slices.ContainsFunc(outputs, func(v string) bool { return strings.EqualFold(strings.TrimSpace(v), "video") }) {
				return false
			}
			delete(capture.metadata, id)
			return true
		})
		if len(ids) == 0 {
			return nil, newUpstreamModelSyncUpstreamError("Video provider returned no video models", nil)
		}
	}
	catalog := &modelcatalog.Catalog{
		Models:         ids,
		Metadata:       capture.metadata,
		DiscoveryScope: capture.scope,
	}
	if account.IsMultimodal() {
		catalog.RecommendedMappings = modelcatalog.RecommendedMappings(ids)
	}
	if _, err := catalog.Snapshot(account.Platform, time.Now()); err != nil {
		return nil, newUpstreamModelSyncUpstreamError("Upstream model metadata exceeds limits", err)
	}
	return catalog, nil
}

// SyncUpstreamModelCatalog is the manual admin application use case. Preview
// uses Fetch only. Background refresh persists through the same narrow port.
func (s *AccountTestService) SyncUpstreamModelCatalog(ctx context.Context, account *domain.Account) (*modelcatalog.Catalog, error) {
	started := time.Now()
	catalog, err := s.FetchUpstreamModelCatalog(ctx, account)
	if err != nil {
		return nil, err
	}
	if account.ID > 0 && s.accountRepo != nil {
		repo, ok := s.accountRepo.(openaiupstream.UpstreamModelCatalogRepository)
		if !ok {
			return nil, fmt.Errorf("model catalog persistence is not configured")
		}
		snapshot, err := catalog.Snapshot(account.Platform, started)
		if err != nil {
			return nil, err
		}
		if err := repo.UpdateUpstreamModelCatalog(ctx, account, snapshot); err != nil {
			return nil, err
		}
		if account.IsGrok() || account.IsMultimodal() {
			extra := make(map[string]any, len(account.Extra)+1)
			for key, value := range account.Extra {
				extra[key] = value
			}
			extra[modelcatalog.ExtraKey] = snapshot
			account.Extra = extra
		}
		if account.IsMultimodal() && s.upstreamModelsCache != nil {
			s.upstreamModelsCache.InvalidateAvailableModelsCache(nil, account.Platform)
			for _, groupID := range account.GroupIDs {
				s.upstreamModelsCache.InvalidateAvailableModelsCache(&groupID, account.Platform)
			}
		}
	}
	return catalog, nil
}
