package routing

import (
	"slices"
	"strings"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/catalog"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/modelcatalog"
)

// Keep provider metadata local to the build. A shared plaza snapshot contains
// only the public name, display price and a per-group video flag.
type plazaMediaAccount struct {
	account  *domain.Account
	mapping  map[string]string
	snapshot *modelcatalog.Snapshot
	// An unrestricted provider may accept a configured channel alias. It
	// must not supply capabilities for another account's discovered ID.
	published map[string]bool
}

type plazaMediaCatalog struct {
	group       *domain.Group
	channel     *domain.Channel
	index       *ChannelCache
	rules       catalog.ChannelVideoRules
	customVideo catalog.VideoCapabilityLookup
	providers   []plazaMediaAccount
}

func newPlazaMediaCatalog(group *domain.Group, channel *domain.Channel, customVideo catalog.VideoCapabilityLookup) *plazaMediaCatalog {
	c := &plazaMediaCatalog{group: group, channel: channel, customVideo: customVideo}
	if channel != nil {
		c.index = NewEmptyChannelCache()
		expandPricingToCache(c.index, channel, group.ID, domain.PlatformMultimodal)
		expandMappingToCache(c.index, channel, group.ID, domain.PlatformMultimodal)
		c.rules, _ = catalog.ParseChannelVideoRules(channel.FeaturesConfig)
	}
	return c
}

// Use the same account read for discovery, output capabilities and eligibility.
// Only video offers supplement the channel list in exclusive groups.
func (c *plazaMediaCatalog) list(
	s *ChannelService, configured []domain.SupportedModel, accounts []domain.Account, autoPublic bool, add func(PlazaModel),
) {
	const platform = domain.PlatformMultimodal
	var discovered []string
	for i := range accounts {
		acc := &accounts[i]
		if !acc.IsMultimodal() {
			continue
		}
		p := plazaMediaAccount{account: acc, mapping: acc.GetModelMapping(), snapshot: modelcatalog.ReadSnapshot(acc.Extra)}
		if c.group.IsExclusive || autoPublic {
			ids := catalog.MultimodalModelIDs(acc, p.mapping, p.snapshot)
			discovered = append(discovered, ids...)
			if len(p.mapping) == 0 {
				p.published = make(map[string]bool, len(ids))
				for _, id := range ids {
					p.published[id] = true
				}
			}
		}
		c.providers = append(c.providers, p)
	}
	if len(c.providers) == 0 {
		return
	}
	emit := func(name string, configured bool) {
		if !modelcatalog.ValidMediaID(name) || !groupAllowsPlazaModel(c.group, name) {
			return
		}
		model, ok := c.offer(s, name, configured)
		if !ok || (!configured && c.group.IsExclusive && !model.SupportsVideo) {
			return
		}
		add(model)
	}
	seen := make(map[string]bool)
	for _, m := range configured {
		if m.Platform == platform {
			emit(m.Name, true)
			seen[strings.ToLower(m.Name)] = true
		}
	}
	for _, id := range discovered {
		key := strings.ToLower(id)
		if !seen[key] {
			emit(id, false)
			seen[key] = true
		}
	}
}

func (c *plazaMediaCatalog) offer(s *ChannelService, name string, configured bool) (PlazaModel, bool) {
	const platform = domain.PlatformMultimodal
	routed := name
	if c.index != nil {
		if target := lookupMappingAcrossPlatforms(c.index, c.group.ID, platform, strings.ToLower(name)); target != "" {
			routed = target
		}
	}
	model := PlazaModel{Name: name, Platform: platform}
	var release string
	var matched, declared, conflictingPrices bool
	for _, p := range c.providers {
		target := routed
		if len(p.mapping) != 0 {
			var ok bool
			target, ok = domain.ResolveRequestedModelInMapping(p.mapping, routed)
			if !ok {
				continue
			}
		} else if !configured && !p.published[routed] {
			continue
		}
		var price *domain.ChannelModelPricing
		if c.channel != nil {
			bill := routed
			switch c.channel.BillingModelSource {
			case domain.BillingModelSourceRequested:
				bill = name
			case domain.BillingModelSourceUpstream:
				bill = target
			}
			price = lookupPricingAcrossPlatforms(c.index, c.group.ID, platform, bill)
			if c.channel.RestrictModels && price == nil {
				continue
			}
		}
		var modes []string
		var explicit bool
		if p.snapshot != nil {
			modes, explicit = modelcatalog.OutputModalities(p.snapshot.Models[target])
		}
		video := slices.Contains(modes, "video")
		if explicit && !video && p.account.IsThirdPartyVideoProvider() {
			continue // This protocol cannot serve an explicitly non-video output.
		}
		declared = declared || explicit
		if !explicit {
			video = p.account.IsThirdPartyVideoProvider() || catalog.IsBuiltInVideoModel(target) ||
				catalog.IsBuiltInVideoModel(routed) || catalog.IsBuiltInVideoModel(name)
		}
		model.SupportsVideo = model.SupportsVideo || video
		identity := catalog.SeedanceTarget(p.account, routed, target)
		if !matched {
			release, model.Pricing = identity, price
		} else {
			// The scheduler has not chosen an account yet. Avoid quoting one
			// provider's default or upstream price for a different provider.
			if release != identity {
				release = ""
			}
			if model.Pricing != price {
				model.Pricing = nil
				conflictingPrices = true
			}
		}
		matched = true
	}
	if !matched {
		return PlazaModel{}, false
	}

	if !declared && len(c.rules.Limits(platform, name)) != 0 {
		model.SupportsVideo = true
	}
	if c.customVideo != nil {
		if video, configured := c.customVideo(name); configured {
			model.SupportsVideo = video
		}
	}
	fixed := c.group.ModelPricingFor(name)
	if (fixed != nil && fixed.BillingMode == domain.BillingModeVideo) ||
		(model.Pricing != nil && model.Pricing.BillingMode == domain.BillingModeVideo) {
		model.SupportsVideo = true
	}
	if !model.SupportsVideo {
		row := []domain.SupportedModel{{Name: name, Platform: platform, Pricing: model.Pricing}}
		s.fillGlobalPricingFallback(row)
		model.Pricing, model.Currency = row[0].Pricing, row[0].Currency
	} else if !conflictingPrices && release != "" && pricingNeedsFallback(model.Pricing) {
		if price, currency := s.seedanceDisplayPrice(release); price != nil {
			if model.Pricing != nil {
				price.TimePricing = model.Pricing.TimePricing
			}
			model.Pricing, model.Currency = price, currency
		}
	}
	return model, true
}

func plazaGrokVideoEligible(accounts []domain.Account, name, routed string) bool {
	for i := range accounts {
		acc := &accounts[i]
		if eligible, _ := acc.GrokMediaGenerationEligibility(); eligible && acc.IsModelSupportedForRequest(name, routed) {
			return true
		}
	}
	return false
}

func addExclusiveGrokVideos(group *domain.Group, pg *PlazaGroup, ch *domain.Channel, accounts []domain.Account, add func(*PlazaGroup, PlazaModel)) {
	const platform = domain.PlatformGrok
	for i := range accounts {
		acc := &accounts[i]
		if eligible, _ := acc.GrokMediaGenerationEligibility(); !eligible {
			continue
		}
		for id, target := range acc.GetModelMapping() {
			if !modelcatalog.ValidMediaID(id) || !catalog.IsBuiltInVideoModel(target) ||
				!groupAllowsPlazaModel(group, id) || !channelAllowsAutoModel(ch, platform, id) ||
				!acc.IsModelSupported(id) {
				continue
			}
			add(pg, PlazaModel{Name: id, Platform: platform, SupportsVideo: true})
		}
	}
}

func plazaGrokVideoPricing(group *domain.Group, name string) *domain.ChannelModelPricing {
	card := &domain.ChannelModelPricing{BillingMode: domain.BillingModeVideo}
	for _, tier := range []struct {
		label string
		price *float64
	}{{"480p", group.VideoPrice480P}, {"720p", group.VideoPrice720P}, {"1080p", group.VideoPrice1080P}} {
		price := tier.price
		if price == nil {
			value, ok := appbilling.DefaultGrokImagineVideoPrice(name, tier.label)
			if !ok {
				continue
			}
			price = &value
		}
		card.Intervals = append(card.Intervals, domain.PricingInterval{TierLabel: tier.label, PerRequestPrice: price})
	}
	if len(card.Intervals) == 0 {
		return nil
	}
	return card
}
