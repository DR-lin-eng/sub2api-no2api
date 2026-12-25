package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/modelcatalog"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/openai"

	"github.com/tidwall/gjson"
	"golang.org/x/sync/errgroup"
)

var ErrPinnedModelsUnavailable = errors.New("no usable pinned model source")

// FetchPinnedModels only runs on explicit opt-in. Read up to ten accounts
// in one batch, with three parallel fetches at most and deterministic precedence.
func (s *OpenAIGatewayService) FetchPinnedModels(ctx context.Context, group *domain.Group, codex bool, version, etag string, maxSwitches int) (*CodexModelsManifest, int64, error) {
	if !group.HasPinnedManifest() || s == nil || s.accountRepo == nil {
		return nil, 0, ErrPinnedModelsUnavailable
	}
	pin := group.ModelsListConfig.Manifest
	if len(pin.AccountIDs) > domain.MaxManifestAccounts {
		return nil, 0, ErrPinnedModelsUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, codexModelsManifestRequestTimeout)
	defer cancel()
	accounts, err := s.accountRepo.GetByIDs(ctx, pin.AccountIDs)
	if err != nil {
		return nil, 0, err
	}
	byID := make(map[int64]*domain.Account, len(accounts))
	for _, a := range accounts {
		if a != nil && a.IsOpenAI() && a.IsActive() && a.Schedulable && a.MatchesSchedulingGroup(&group.ID) &&
			(!group.RequireOAuthOnly || a.IsOAuth()) && (!group.RequirePrivacySet || a.IsPrivacySet()) &&
			(!a.AutoPauseOnExpired || a.ExpiresAt == nil || a.ExpiresAt.After(time.Now())) {
			byID[a.ID] = a
		}
	}
	sources := make([]pinnedSource, len(pin.AccountIDs))
	var workers errgroup.Group
	workers.SetLimit(3)
	for i, id := range pin.AccountIDs {
		a := byID[id]
		if a == nil {
			continue
		}
		delete(byID, id)
		workers.Go(func() error {
			sources[i] = s.fetchModelSource(ctx, group, a, codex, version)
			return nil
		})
	}
	_ = workers.Wait()
	if ctx.Err() != nil {
		return nil, 0, ctx.Err()
	}
	successful := sources[:0]
	for _, source := range sources {
		if source.account != nil {
			successful = append(successful, source)
		}
	}
	if len(successful) == 0 && pin.FallbackToScheduler {
		excluded := map[int64]struct{}{}
		for attempt := 0; attempt <= maxSwitches; attempt++ {
			if ctx.Err() != nil {
				return nil, 0, ctx.Err()
			}
			a, selectErr := s.SelectAccountForModelWithExclusions(ctx, &group.ID, "", "", excluded)
			if selectErr != nil || a == nil {
				break
			}
			if _, seen := excluded[a.ID]; seen {
				break
			}
			excluded[a.ID] = struct{}{}
			if !a.IsOpenAI() || !a.MatchesSchedulingGroup(&group.ID) || (group.RequirePrivacySet && !a.IsPrivacySet()) || (group.RequireOAuthOnly && !a.IsOAuth()) {
				continue
			}
			src := s.fetchModelSource(ctx, group, a, codex, version)
			if src.account != nil {
				successful = append(successful, src)
				break
			}
			if !IsRetryableCodexModelsManifestError(src.err) {
				break
			}
		}
	}
	if len(successful) == 0 {
		return nil, 0, ErrPinnedModelsUnavailable
	}
	body, err := mergePinnedModels(successful, group, codex, s.CodexChannelModelFilter(ctx, group, nil))
	if err != nil {
		return nil, 0, err
	}
	return catalogForClient(body, etag), successful[0].account.ID, nil
}

type pinnedSource struct {
	account *domain.Account
	body    []byte
	err     error
}

func catalogForClient(body []byte, etag string) *CodexModelsManifest {
	return codexModelsManifestForClient(&CodexModelsManifest{Body: body, ETag: codexModelsManifestBodyETag(body)}, etag)
}

func (s *OpenAIGatewayService) fetchModelSource(ctx context.Context, g *domain.Group, a *domain.Account, codex bool, version string) pinnedSource {
	if ctx.Err() != nil {
		return pinnedSource{err: ctx.Err()}
	}
	slot, err := s.TryAcquireAccountSlot(ctx, a.ID, a.Concurrency)
	if err != nil || slot == nil || !slot.Acquired {
		return pinnedSource{err: ErrPinnedModelsUnavailable}
	}
	if slot.ReleaseFunc != nil {
		defer slot.ReleaseFunc()
	}
	var m *CodexModelsManifest
	if !codex && a.IsOpenAIApiKey() {
		m, err = s.fetchStandardKeyModels(ctx, a)
	} else {
		m, err = s.FetchCodexModelsManifest(ctx, a, version, "")
	}
	if err != nil {
		return pinnedSource{err: err}
	}
	if m == nil || m.NotModified {
		return pinnedSource{err: ErrPinnedModelsUnavailable}
	}
	body := m.Body
	if codex {
		m, err = ProjectCodexModelsManifestForAccount(m, a, g, "")
		if err == nil {
			body = m.Body
		}
	} else {
		if !a.IsOpenAIApiKey() {
			body, err = standardOpenAIModelsBody(body, true)
		}
		if err == nil {
			body, err = projectStandardAliases(body, a, g)
		}
	}
	if err != nil {
		return pinnedSource{err: err}
	}
	return pinnedSource{account: a, body: body}
}

// Use the same transport, ETag revalidation and bounded cache, but no Codex
// identity headers or client_version query for the Platform API.
func (s *OpenAIGatewayService) fetchStandardKeyModels(ctx context.Context, a *domain.Account) (*CodexModelsManifest, error) {
	endpoint := a.GetOpenAIBaseURL()
	if endpoint == "" {
		endpoint = "https://api.openai.com"
	}
	base, err := s.ValidateUpstreamBaseURL(endpoint)
	if err != nil {
		return nil, err
	}
	url, err := buildCodexModelsManifestURL(base, true, "")
	if err != nil {
		return nil, err
	}
	q := url.Query()
	q.Del("client_version")
	url.RawQuery = q.Encode()
	key := strings.TrimSpace(a.GetOpenAIProtocolAPIKey())
	if key == "" {
		return nil, ErrPinnedModelsUnavailable
	}
	headers := make(http.Header)
	headers.Set("Authorization", "Bearer "+key)
	headers.Set("Accept", "application/json")
	a.ApplyHeaderOverrides(headers)
	req := codexModelsManifestRequest{url: url.String(), headers: headers, account: a, credentialAccount: a, accountID: a.ID, credentialAccountID: a.ID, accountConcurrency: a.Concurrency, useAPIKeyUpstream: true, standard: true}
	if a.ProxyID != nil && a.Proxy != nil {
		req.proxyURL = a.Proxy.URL()
	}
	return s.fetchCachedAPIKeyCodexModelsManifest(ctx, req, "")
}

func mergePinnedModels(sources []pinnedSource, group *domain.Group, codex bool, filters ...ChannelModelFilter) ([]byte, error) {
	field, idField := "data", "id"
	if codex {
		field, idField = "models", "slug"
	}
	models := make(map[string]json.RawMessage)
	ids := make([]string, 0)
	size := 0
	var envelope map[string]json.RawMessage
	add := func(id string, entry json.RawMessage) error {
		if previous, exists := models[id]; exists && codex {
			var first, next modelcatalog.Descriptor
			if json.Unmarshal(previous, &first) == nil && json.Unmarshal(entry, &next) == nil {
				if tiers, declared := modelcatalog.IntersectServiceTiers([]json.RawMessage{first["service_tiers"], next["service_tiers"]}); declared {
					first["service_tiers"] = tiers
					merged, err := json.Marshal(first)
					if err != nil {
						return err
					}
					size += len(merged) - len(previous)
					if size > modelcatalog.MaxBodyBytes {
						return errors.New("merged model catalog exceeds limit")
					}
					models[id] = merged
				}
			}
			return nil
		}
		if _, exists := models[id]; exists || !modelcatalog.ValidID(id) {
			return nil
		}
		size += len(entry)
		if size > modelcatalog.MaxBodyBytes || len(ids) >= modelcatalog.MaxModels {
			return errors.New("merged model catalog exceeds limit")
		}
		models[id] = entry
		ids = append(ids, id)
		return nil
	}
	for i, source := range sources {
		env, entries, err := modelCatalogEntries(source.body, field)
		if err != nil {
			return nil, err
		}
		if i == 0 {
			envelope = env
		}
		for _, entry := range entries {
			id := gjson.GetBytes(entry, idField).Str
			if codex && domain.IsGPTImageGenerationModel(id) {
				continue
			}
			if src := source.account; src.IsOAuth() && domain.IsRetiredOpenAISubscriptionModel(src, domain.ResolveOpenAIAccountUpstreamModelForRequest(src, id, false)) {
				continue
			}
			if err := add(id, entry); err != nil {
				return nil, err
			}
		}
	}
	if !codex && gatewayprotocol.GroupAllowsImageGeneration(group) {
		seen := make(map[string]struct{}, len(ids))
		for _, id := range ids {
			seen[id] = struct{}{}
		}
		for _, src := range sources {
			for _, model := range OAuthImageModels(src.account, seen) {
				entry, err := json.Marshal(model)
				if err != nil {
					return nil, err
				}
				if err = add(model.ID, entry); err != nil {
					return nil, err
				}
			}
		}
	}
	if group.ModelAllowlistEnabled() {
		ids = group.ModelAllowlist.FilterForListing(ids)
	} else if group.CustomModelsListEnabled() {
		ids = (domain.GroupRuntimeModelAllowlist{Enabled: true, Models: group.ModelsListConfig.Models}).FilterForListing(ids)
	}
	if len(filters) > 0 {
		ids = filters[0].FilterIDs(ids)
	}
	entries := make([]json.RawMessage, 0, len(ids))
	for _, id := range ids {
		if raw, ok := models[id]; ok {
			entries = append(entries, raw)
		}
	}
	envelope[field], _ = json.Marshal(entries)
	body, err := json.Marshal(envelope)
	if len(body) > modelcatalog.MaxBodyBytes {
		return nil, errors.New("model response exceeds limit")
	}
	return body, err
}

// modelCatalogEntries requires a real array. An empty array is authoritative;
// absent fields, null and error envelopes must not become successful empty lists.
func modelCatalogEntries(body []byte, field string) (map[string]json.RawMessage, []json.RawMessage, error) {
	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(body, &envelope); err != nil {
		return nil, nil, err
	}
	raw := bytes.TrimSpace(envelope[field])
	if len(raw) == 0 || raw[0] != '[' {
		return nil, nil, fmt.Errorf("missing or invalid %s array", field)
	}
	var entries []json.RawMessage
	if err := json.Unmarshal(raw, &entries); err != nil {
		return nil, nil, err
	}
	if len(entries) > modelcatalog.MaxModels {
		return nil, nil, fmt.Errorf("too many model entries")
	}
	return envelope, entries, nil
}

// standardOpenAIModelsBody projects either representation onto the OpenAI /v1/models
// shape. Manifest entries are rebuilt to a minimal entry set; plain OpenAI lists keep
// their upstream fields. Both keep display_name, which the admin picker and alias
// projection read.
func standardOpenAIModelsBody(body []byte, fromManifest bool) ([]byte, error) {
	field, idField := "data", "id"
	if fromManifest {
		field, idField = "models", "slug"
	}
	_, entries, err := modelCatalogEntries(body, field)
	if err != nil {
		return nil, err
	}
	models := make([]json.RawMessage, 0, len(entries))
	seen := make(map[string]struct{}, len(entries))
	for _, raw := range entries {
		var entry map[string]json.RawMessage
		if err := json.Unmarshal(raw, &entry); err != nil || entry == nil {
			return nil, fmt.Errorf("model entry must be an object")
		}
		var id string
		if err := json.Unmarshal(entry[idField], &id); err != nil || strings.TrimSpace(id) == "" {
			return nil, fmt.Errorf("model entry has no valid %s", idField)
		}
		id = strings.TrimSpace(id)
		if _, ok := seen[id]; ok || strings.Contains(id, "*") {
			continue
		}
		seen[id] = struct{}{}
		if fromManifest {
			// Codex manifest entries carry dozens of client-only fields (instructions,
			// model_messages, reasoning levels) that must not reach the public catalog,
			// so the entry is rebuilt from scratch. Carry over the small subset of
			// user-facing metadata (display_name, context_window, max_context_window)
			// explicitly instead of dropping them with the rest.
			var displayName string
			if err := json.Unmarshal(entry["display_name"], &displayName); err == nil {
				displayName = strings.TrimSpace(displayName)
			}
			contextWindow, hasContextWindow := parsePositiveJSONInt64(entry["context_window"])
			maxContextWindow, hasMaxContextWindow := parsePositiveJSONInt64(entry["max_context_window"])
			entry = make(map[string]json.RawMessage)
			if displayName != "" {
				entry["display_name"], _ = json.Marshal(displayName)
			}
			if hasContextWindow {
				entry["context_window"], _ = json.Marshal(contextWindow)
			}
			if hasMaxContextWindow {
				entry["max_context_window"], _ = json.Marshal(maxContextWindow)
			}
		}
		entry["id"], _ = json.Marshal(id)
		entry["object"] = json.RawMessage(`"model"`)
		if len(entry["created"]) == 0 || string(entry["created"]) == "null" {
			entry["created"] = json.RawMessage(`0`)
		}
		if len(entry["owned_by"]) == 0 || string(entry["owned_by"]) == "null" {
			entry["owned_by"] = json.RawMessage(`"openai"`)
		}
		encoded, err := json.Marshal(entry)
		if err != nil {
			return nil, err
		}
		models = append(models, encoded)
	}
	return json.Marshal(struct {
		Object string            `json:"object"`
		Data   []json.RawMessage `json:"data"`
	}{Object: "list", Data: models})
}

func parsePositiveJSONInt64(raw json.RawMessage) (int64, bool) {
	if len(raw) == 0 {
		return 0, false
	}
	var value int64
	if err := json.Unmarshal(raw, &value); err != nil || value <= 0 {
		return 0, false
	}
	return value, true
}

// OAuthImageModels returns locally supported GPT image models
// that OpenAI's Codex manifest omits (it lists Responses drivers, not
// image_generation models). Shared by the admin test picker and pinned
// /v1/models discovery so both apply identical passthrough and mapping rules.
func OAuthImageModels(account *domain.Account, seen map[string]struct{}) []openai.Model {
	if account == nil || !account.IsOpenAIOAuth() {
		return nil
	}
	passthrough := account.IsOpenAIPassthroughEnabled()
	if seen == nil {
		seen = make(map[string]struct{})
	}
	supplemented := make([]openai.Model, 0)
	for _, model := range openai.DefaultModels {
		if _, exists := seen[model.ID]; exists {
			continue
		}
		if !domain.IsGPTImageGenerationModel(model.ID) || !account.IsModelSupported(model.ID) {
			continue
		}
		if !passthrough && !domain.IsGPTImageGenerationModel(account.GetMappedModel(model.ID)) {
			continue
		}
		supplemented = append(supplemented, model)
		seen[model.ID] = struct{}{}
	}
	// Image models that a configured alias points at are absent from the Codex
	// manifest, so the projection alone cannot surface them. Resolve each public
	// name to its target and keep the entry when that target is an image model.
	// Judging by the target rather than the public name keeps a lookalike name
	// (for example an alias spelled "gpt-image-*" that maps to a text model)
	// from being synthesized. Passthrough keeps native image names without
	// applying mapping targets.
	mapping := account.GetModelMapping()
	if len(mapping) == 0 {
		return supplemented
	}
	publicIDs := make([]string, 0, len(mapping))
	for publicID := range mapping {
		publicIDs = append(publicIDs, publicID)
	}
	sort.Strings(publicIDs)
	for _, publicID := range publicIDs {
		if strings.Contains(publicID, "*") {
			continue
		}
		if _, exists := seen[publicID]; exists {
			continue
		}
		target := publicID
		if !passthrough {
			target = account.GetMappedModel(publicID)
		}
		if !domain.IsGPTImageGenerationModel(target) {
			continue
		}
		supplemented = append(supplemented, openai.Model{
			ID:          publicID,
			Object:      "model",
			Type:        "model",
			OwnedBy:     "openai",
			DisplayName: publicID,
		})
		seen[publicID] = struct{}{}
	}
	return supplemented
}
