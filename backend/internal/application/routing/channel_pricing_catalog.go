package routing

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/catalog"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/modelcatalog"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
)

// ChannelPricingCatalog reads the channel editor's draft. It never probes an
// upstream or applies the channel's existing price restriction: finding the
// names missing from that restriction is the purpose of the preview.
type ChannelPricingCatalog struct {
	channels *ChannelService
	accounts ports.AccountRepository
	routes   *CompositeRouteResolver
}

func NewChannelPricingCatalog(channels *ChannelService, accounts ports.AccountRepository, routes *CompositeRouteResolver) *ChannelPricingCatalog {
	return &ChannelPricingCatalog{channels: channels, accounts: accounts, routes: routes}
}

type ChannelPricingDraft struct {
	ChannelID          int64
	BillingModelSource string
	Sections           []PricingDraftSection
}

type PricingDraftSection struct {
	Platform string
	GroupIDs []int64
	Mapping  map[string]string
}

// Only pricing identifiers and their public aliases cross the HTTP boundary.
// In upstream mode the explicitly selected billing key is the mapped ID.
type PricingCandidate struct {
	Platform string
	Model    string
	GroupIDs []int64
	Aliases  []string
}

const (
	maxPricingGroups     = 500
	maxPricingCandidates = 10000
)

var errPricingScope = infraerrors.BadRequest("INVALID_PRICING_SCOPE", "Select active groups for the channel's configured platforms")
var errPricingSize = infraerrors.BadRequest("PRICING_CATALOG_TOO_LARGE", "Too many pricing candidates. Select fewer groups and retry.")

func (s *ChannelPricingCatalog) Preview(ctx context.Context, draft ChannelPricingDraft) ([]PricingCandidate, error) {
	if draft.ChannelID < 0 || len(draft.Sections) == 0 || len(draft.Sections) > len(domain.Platforms()) {
		return nil, errPricingScope
	}
	switch draft.BillingModelSource {
	case domain.BillingModelSourceRequested, domain.BillingModelSourceChannelMapped, domain.BillingModelSourceUpstream, domain.BillingModelSourceResponse:
	default:
		return nil, errPricingScope
	}
	byGroup := make(map[int64][]string)
	mappings := make(map[string]map[string]string)
	var ids []int64
	for _, section := range draft.Sections {
		platform := section.Platform
		if _, duplicate := mappings[platform]; duplicate || !domain.IsConcretePlatform(platform) || len(section.GroupIDs) == 0 || len(section.Mapping) > modelcatalog.MaxModels {
			return nil, errPricingScope
		}
		mappings[platform] = section.Mapping
		for _, id := range section.GroupIDs {
			if id <= 0 {
				return nil, errPricingScope
			}
			if _, ok := byGroup[id]; !ok {
				ids = append(ids, id)
				if len(ids) > maxPricingGroups {
					return nil, errPricingScope
				}
			}
			if !slices.Contains(byGroup[id], platform) {
				byGroup[id] = append(byGroup[id], platform)
			}
		}
	}
	if err := validateNoConflictingMappings(mappings); err != nil {
		return nil, err
	}
	if err := s.channels.checkGroupConflicts(ctx, draft.ChannelID, ids); err != nil {
		return nil, err
	}

	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	preview := pricingPreview{source: draft.BillingModelSource, items: make(map[pricingKey]*pricingItem)}
	for _, gid := range ids {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		group, err := s.channels.GetGroupByIDLite(ctx, gid)
		if err != nil {
			return nil, fmt.Errorf("load pricing group: %w", err)
		}
		if group == nil || !group.IsActive() {
			return nil, errPricingScope
		}
		for _, platform := range byGroup[gid] {
			if !isPlatformPricingMatch(group.Platform, platform) {
				return nil, errPricingScope
			}
		}
		// One read per group, even when the same composite group appears under
		// multiple providers. Temporary rate limits must not change the list.
		accounts, err := s.accounts.ListModelAvailabilityCandidates(ctx, &gid, byGroup[gid], false)
		if err != nil {
			return nil, fmt.Errorf("load pricing accounts: %w", err)
		}
		var routes *compositeRouteSnapshot
		if group.Platform == domain.PlatformComposite {
			routes, err = s.routes.loadSnapshot(ctx, gid)
			if err != nil {
				return nil, fmt.Errorf("load pricing routes: %w", err)
			}
		}
		for _, platform := range byGroup[gid] {
			if err := preview.collect(ctx, group, platform, mappings[platform], accounts, routes); err != nil {
				return nil, err
			}
		}
	}
	return preview.sorted(), nil
}

type pricingKey struct{ platform, model string }
type pricingItem struct {
	PricingCandidate
	aliases map[string]bool
}
type pricingPreview struct {
	source string
	items  map[pricingKey]*pricingItem
}

func (p *pricingPreview) add(platform, model, public string, groupID int64) error {
	model = strings.TrimSpace(model)
	if !modelcatalog.ValidMediaID(model) {
		return nil
	}
	key := pricingKey{platform, domain.NormalizeChannelPricingModelName(model)}
	item := p.items[key]
	if item == nil {
		if len(p.items) >= maxPricingCandidates {
			return errPricingSize
		}
		item = &pricingItem{PricingCandidate: PricingCandidate{Platform: platform, Model: model}, aliases: make(map[string]bool)}
		p.items[key] = item
	}
	// Groups are visited in ascending order.
	if n := len(item.GroupIDs); n == 0 || item.GroupIDs[n-1] != groupID {
		item.GroupIDs = append(item.GroupIDs, groupID)
	}
	if public != model && !item.aliases[public] {
		item.aliases[public] = true
		item.Aliases = append(item.Aliases, public)
	}
	return nil
}

func (p *pricingPreview) sorted() []PricingCandidate {
	rows := make([]PricingCandidate, 0, len(p.items))
	for _, item := range p.items {
		slices.Sort(item.Aliases)
		rows = append(rows, item.PricingCandidate)
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Platform != rows[j].Platform {
			return rows[i].Platform < rows[j].Platform
		}
		return rows[i].Model < rows[j].Model
	})
	return rows
}

type pricingAccount struct {
	account      *domain.Account
	mapping      map[string]string
	ids          map[string]bool
	unrestricted bool
}

// Resolve explicit public mappings before reading any provider metadata.
// A wildcard can serve an exact alias but cannot enumerate arbitrary names.
func preparePricingAccount(a *domain.Account) pricingAccount {
	pa := pricingAccount{account: a, mapping: a.GetModelMapping(), ids: map[string]bool{}}
	add := func(names []string) {
		for _, id := range names {
			if modelcatalog.ValidMediaID(id) {
				pa.ids[id] = true
			}
		}
	}
	if a.IsOpenAIPassthroughEnabled() && !a.IsOpenAIPassthroughModelFilterEnabled() {
		pa.mapping = nil
		pa.unrestricted = true
		return pa
	}
	if a.IsOAuth() && !a.HasExplicitModelMapping() {
		if ids, ok := a.OAuthSupportedModels(); ok {
			pa.mapping = nil
			add(ids)
			return pa
		}
	}
	if a.IsMultimodal() {
		snapshot := modelcatalog.ReadSnapshot(a.Extra)
		for _, id := range catalog.MultimodalModelIDs(a, pa.mapping, snapshot) {
			if a.IsThirdPartyVideoProvider() && snapshot != nil {
				target, _ := domain.ResolveRequestedModelInMapping(pa.mapping, id)
				if modes, ok := modelcatalog.OutputModalities(snapshot.Models[target]); ok && !slices.Contains(modes, "video") {
					continue
				}
			}
			pa.ids[id] = true
		}
		return pa
	}
	if len(pa.mapping) > 0 {
		for id := range pa.mapping {
			if modelcatalog.ValidMediaID(id) {
				pa.ids[id] = true
			}
		}
	} else if a.IsSystemOneCapable() {
		add(a.SystemOnePublicModels())
	} else if snapshot := modelcatalog.ReadSnapshot(a.Extra); snapshot != nil {
		for id := range snapshot.Models {
			pa.ids[id] = true
		}
	} else {
		pa.unrestricted = true
	}
	return pa
}

func (pa pricingAccount) target(model string) (string, bool) {
	target := model
	if len(pa.mapping) > 0 {
		var ok bool
		target, ok = domain.ResolveRequestedModelInMapping(pa.mapping, model)
		if !ok || (pa.mapping[model] != "" && !pa.ids[model]) {
			return "", false
		}
	} else if !pa.unrestricted && !pa.ids[model] {
		return "", false
	}
	if pa.account.IsOpenAI() {
		if pa.account.IsOAuth() || pa.account.IsShadow() || pa.account.IsOpenAIPassthroughEnabled() {
			target = domain.ResolveOpenAIAccountUpstreamModelForRequest(pa.account, model, false)
		}
		if domain.IsRetiredOpenAISubscriptionModel(pa.account, target) {
			return "", false
		}
	}
	return target, strings.TrimSpace(target) != ""
}

func (p *pricingPreview) collect(ctx context.Context, group *domain.Group, platform string, mapping map[string]string, accounts []domain.Account, routes *compositeRouteSnapshot) error {
	var providers []pricingAccount
	names := map[string]bool{}
	for i := range accounts {
		a := &accounts[i]
		if a.Platform != platform || (group.RequireOAuthOnly && !a.IsOAuth()) || (group.RequirePrivacySet && !a.IsPrivacySet()) {
			continue
		}
		if group.HasPinnedManifest() && !group.ModelsListConfig.Manifest.FallbackToScheduler && !slices.Contains(group.ModelsListConfig.Manifest.AccountIDs, a.ID) {
			continue
		}
		pa := preparePricingAccount(a)
		providers = append(providers, pa)
		for id := range pa.ids {
			names[id] = true
		}
	}
	if len(providers) == 0 {
		return nil
	}
	if len(names) == 0 && slices.ContainsFunc(providers, func(pa pricingAccount) bool { return pa.unrestricted }) {
		for _, id := range DefaultModelsListCandidateIDs(platform) {
			names[id] = true
		}
	}
	for src, dst := range mapping {
		if strings.TrimSpace(dst) != "" {
			names[strings.TrimSpace(src)] = true
		}
	}
	if routes != nil {
		for key := range routes.exact {
			names[key.model] = true
		}
	}
	// Exact group names can also make a wildcard-only account enumerable.
	if group.ModelAllowlistEnabled() {
		for _, id := range group.ModelAllowlist.Models {
			names[strings.TrimSpace(id)] = true
		}
	} else if group.CustomModelsListEnabled() {
		for _, id := range group.ModelsListConfig.Models {
			names[strings.TrimSpace(id)] = true
		}
	}
	ch := &domain.Channel{ModelMapping: map[string]map[string]string{platform: mapping}}
	index := NewEmptyChannelCache()
	expandMappingToCache(index, ch, group.ID, platform)
	for _, public := range slices.Sorted(maps.Keys(names)) {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !modelcatalog.ValidMediaID(public) || !groupAllowsPlazaModel(group, public) {
			continue
		}
		for _, request := range pricingRouteTargets(routes, platform, public) {
			routed := lookupMappingAcrossPlatforms(index, group.ID, platform, strings.ToLower(request))
			if routed == "" {
				routed = request
			}
			for _, pa := range providers {
				target, ok := pa.target(routed)
				if !ok {
					continue
				}
				bill := routed
				switch p.source {
				case domain.BillingModelSourceRequested:
					bill = request
				case domain.BillingModelSourceUpstream:
					bill = target
				}
				if err := p.add(platform, bill, public, group.ID); err != nil {
					return err
				}
				if p.source != domain.BillingModelSourceUpstream {
					break
				}
			}
		}
	}
	return nil
}

func pricingRouteTargets(routes *compositeRouteSnapshot, platform, id string) []string {
	if routes == nil {
		return []string{id}
	}
	var targets []string
	anyRoute, _ := routes.match(id, CompositeRouteEndpointAny)
	if anyRoute == nil {
		targets = append(targets, id)
	}
	for _, endpoint := range []string{CompositeRouteEndpointAny, CompositeRouteEndpointMessages, CompositeRouteEndpointCountTokens, CompositeRouteEndpointResponses, CompositeRouteEndpointChatCompletions, CompositeRouteEndpointEmbeddings, CompositeRouteEndpointDecisions, CompositeRouteEndpointImages, CompositeRouteEndpointVideos, CompositeRouteEndpointGemini} {
		route, ok := routes.match(id, endpoint)
		if !ok || route.TargetPlatform != platform {
			continue
		}
		target := route.UpstreamModel
		if target == "" {
			target = id
		}
		if !slices.Contains(targets, target) {
			targets = append(targets, target)
		}
	}
	return targets
}
