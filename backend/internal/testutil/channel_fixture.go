package testutil

import (
	"context"
	"sort"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
)

// ChannelFixture describes repository input for composed gateway/billing tests.
// It never stores or exposes an application's live cache.
type ChannelModelKey struct {
	GroupID         int64
	Platform, Model string
}
type ChannelGroupPlatformKey struct {
	GroupID  int64
	Platform string
}
type WildcardPricingEntry struct {
	Prefix  string
	Pricing *domain.ChannelModelPricing
}
type WildcardMappingEntry struct{ Prefix, Target string }
type ChannelFixture struct {
	PricingByGroupModel     map[ChannelModelKey]*domain.ChannelModelPricing
	WildcardByGroupPlatform map[ChannelGroupPlatformKey][]*WildcardPricingEntry
	MappingByGroupModel     map[ChannelModelKey]string
	WildcardMappingByGP     map[ChannelGroupPlatformKey][]*WildcardMappingEntry
	ChannelByGroupID        map[int64]*domain.Channel
	GroupPlatform           map[int64]string
	ByID                    map[int64]*domain.Channel
	LoadedAt                time.Time
}

func NewChannelFixture() *ChannelFixture {
	return &ChannelFixture{
		PricingByGroupModel:     map[ChannelModelKey]*domain.ChannelModelPricing{},
		WildcardByGroupPlatform: map[ChannelGroupPlatformKey][]*WildcardPricingEntry{},
		MappingByGroupModel:     map[ChannelModelKey]string{},
		WildcardMappingByGP:     map[ChannelGroupPlatformKey][]*WildcardMappingEntry{},
		ChannelByGroupID:        map[int64]*domain.Channel{}, GroupPlatform: map[int64]string{}, ByID: map[int64]*domain.Channel{},
	}
}
func (f *ChannelFixture) Repository() ports.ChannelRepository {
	return &channelFixtureRepository{fixture: f}
}

type channelFixtureRepository struct {
	ports.ChannelRepository
	fixture *ChannelFixture
}

func (r *channelFixtureRepository) ListAll(context.Context) ([]domain.Channel, error) {
	f := r.fixture
	ids := make([]int64, 0, len(f.ChannelByGroupID))
	for id := range f.ChannelByGroupID {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	out := make([]domain.Channel, 0, len(ids)+len(f.ByID))
	seen := map[int64]bool{}
	for _, gid := range ids {
		original := f.ChannelByGroupID[gid]
		if original == nil {
			continue
		}
		ch := *original.Clone()
		ch.GroupIDs = []int64{gid}
		seen[ch.ID] = true
		keys := []ChannelModelKey{}
		for k := range f.PricingByGroupModel {
			if k.GroupID == gid {
				keys = append(keys, k)
			}
		}
		sort.Slice(keys, func(i, j int) bool {
			if keys[i].Platform != keys[j].Platform {
				return keys[i].Platform < keys[j].Platform
			}
			return keys[i].Model < keys[j].Model
		})
		for _, key := range keys {
			if value := f.PricingByGroupModel[key]; value != nil {
				row := *value
				row.Platform = key.Platform
				row.Models = []string{key.Model}
				ch.ModelPricing = append(ch.ModelPricing, row)
			}
		}
		gpKeys := []ChannelGroupPlatformKey{}
		for k := range f.WildcardByGroupPlatform {
			if k.GroupID == gid {
				gpKeys = append(gpKeys, k)
			}
		}
		sort.Slice(gpKeys, func(i, j int) bool { return gpKeys[i].Platform < gpKeys[j].Platform })
		for _, key := range gpKeys {
			for _, entry := range f.WildcardByGroupPlatform[key] {
				if entry != nil && entry.Pricing != nil {
					row := *entry.Pricing
					row.Platform = key.Platform
					row.Models = []string{entry.Prefix + "*"}
					ch.ModelPricing = append(ch.ModelPricing, row)
				}
			}
		}
		addMapping := func(platform, model, target string) {
			if ch.ModelMapping == nil {
				ch.ModelMapping = map[string]map[string]string{}
			}
			if ch.ModelMapping[platform] == nil {
				ch.ModelMapping[platform] = map[string]string{}
			}
			ch.ModelMapping[platform][model] = target
		}
		for key, target := range f.MappingByGroupModel {
			if key.GroupID == gid {
				addMapping(key.Platform, key.Model, target)
			}
		}
		for key, entries := range f.WildcardMappingByGP {
			if key.GroupID == gid {
				for _, entry := range entries {
					if entry != nil {
						addMapping(key.Platform, entry.Prefix+"*", entry.Target)
					}
				}
			}
		}
		out = append(out, ch)
	}
	extra := []int64{}
	for id := range f.ByID {
		if !seen[id] {
			extra = append(extra, id)
		}
	}
	sort.Slice(extra, func(i, j int) bool { return extra[i] < extra[j] })
	for _, id := range extra {
		if ch := f.ByID[id]; ch != nil {
			out = append(out, *ch.Clone())
		}
	}
	return out, nil
}
func (r *channelFixtureRepository) GetGroupPlatforms(context.Context, []int64) (map[int64]string, error) {
	result := make(map[int64]string, len(r.fixture.GroupPlatform))
	for id, p := range r.fixture.GroupPlatform {
		result[id] = p
	}
	return result, nil
}
