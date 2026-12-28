package gateway

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/mediaprotocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/modelcatalog"
)

const ThirdPartyVideoSource = "第三方视频供应商"

// VideoSources is derived from the same schedulable accounts as the public
// model list. Never cache or return upstream aliases, credentials or URLs.
type VideoSources struct {
	seedance     map[string]string
	models       map[string]mediaprotocol.ThirdPartyVideoRules
	shared       map[string]bool
	unrestricted bool
	outputs      map[string][]string
}

func (s VideoSources) SeedanceModels() map[string]string { return maps.Clone(s.seedance) }

func (s VideoSources) OutputModalities(model string) ([]string, bool) {
	modes, ok := s.outputs[model]
	return slices.Clone(modes), ok
}

type multimodalCatalog struct {
	ids     []string
	sources VideoSources
}

func (s VideoSources) Rules(model string) (mediaprotocol.ThirdPartyVideoRules, bool) {
	if s.shared[model] {
		return mediaprotocol.ThirdPartyVideoRules{}, false
	}
	rules, ok := s.models[model]
	if !ok && s.unrestricted {
		return mediaprotocol.ParseThirdPartyVideoRules(model), true
	}
	return rules, ok
}

// StudioRules keeps link-based references usable on a shared release. The
// provider is unknown until scheduling, even when both routes agree on price.
func (s VideoSources) StudioRules(model string) (mediaprotocol.ThirdPartyVideoRules, bool) {
	if s.shared[model] && s.seedance[model] != "" {
		return s.models[model], true
	}
	return s.Rules(model)
}

func multimodalVideoSources(accounts []domain.Account) VideoSources {
	var sources VideoSources
	shared := make(map[string]bool)
	allVideo := len(accounts) > 0
	for i := range accounts {
		acc := &accounts[i]
		mapping := acc.GetModelMapping()
		snapshot := modelcatalog.ReadSnapshot(acc.Extra)
		if snapshot != nil {
			addOutputs := func(name, target string) {
				if modes, ok := modelcatalog.OutputModalities(snapshot.Models[target]); ok {
					if acc.IsThirdPartyVideoProvider() {
						if slices.Contains(modes, "video") {
							modes = []string{"video"}
						} else {
							modes = nil
						}
					}
					if sources.outputs == nil {
						sources.outputs = make(map[string][]string)
					}
					if _, exists := sources.outputs[name]; !exists {
						sources.outputs[name] = []string{}
					}
					for _, mode := range modes {
						if !slices.Contains(sources.outputs[name], mode) {
							sources.outputs[name] = append(sources.outputs[name], mode)
						}
					}
				}
			}
			if len(mapping) == 0 {
				for name := range snapshot.Models {
					addOutputs(name, name)
					if acc.IsThirdPartyVideoProvider() {
						sources.addVideoRules(name, name, snapshot)
					} else {
						shared[name] = true
					}
				}
			} else {
				for name, target := range mapping {
					addOutputs(name, target)
				}
			}
		}
		if !acc.IsThirdPartyVideoProvider() {
			allVideo = false
			for name := range mapping {
				shared[name] = true
			}
			continue
		}
		if len(mapping) == 0 {
			sources.unrestricted = true
		}
		for name, target := range mapping {
			if strings.Contains(name, "*") {
				continue
			}
			sources.addVideoRules(name, target, snapshot)
		}
	}
	sources.unrestricted = sources.unrestricted && allVideo
	markShared := func(name string) {
		if _, ok := sources.models[name]; ok {
			if sources.shared == nil {
				sources.shared = make(map[string]bool)
			}
			sources.shared[name] = true
		}
	}
	for name := range shared {
		// An alias matched by a relay or Ark wildcard is just as ambiguous
		// as one explicitly declared by both providers.
		if strings.HasSuffix(name, "*") {
			for id := range sources.models {
				if domain.MatchWildcard(name, id) {
					markShared(id)
				}
			}
			continue
		}
		markShared(name)
	}
	// Without a saved snapshot the protocol still limits this account to
	// video operations. Model-family names must not expose image controls
	// that this driver cannot serve. Explicit incompatible outputs stay empty.
	for name := range sources.models {
		if sources.shared[name] {
			continue
		}
		if _, declared := sources.outputs[name]; !declared {
			if sources.outputs == nil {
				sources.outputs = make(map[string][]string)
			}
			sources.outputs[name] = []string{"video"}
		}
	}
	return sources
}

// ExplicitOnly keeps a video-only account with no mapping from claiming
// unrelated chat, image or audio IDs when aggregating several platforms.
func (s VideoSources) ExplicitOnly() VideoSources {
	s.unrestricted = false
	return s
}

func (s *VideoSources) addVideoRules(public, target string, snapshot *modelcatalog.Snapshot) {
	if s.models == nil {
		s.models = make(map[string]mediaprotocol.ThirdPartyVideoRules)
	}
	r := VideoRulesFromSnapshot(public, target, snapshot)
	if other, exists := s.models[public]; exists && other != r {
		// Studio cannot know which account will receive a task. Intersect
		// mandatory inputs, maxima and tiers without inventing a price.
		r.MinImages = max(r.MinImages, other.MinImages)
		r.MaxImages = min(r.MaxImages, other.MaxImages)
		r.MaxVideos = min(r.MaxVideos, other.MaxVideos)
		r.MaxAudios = min(r.MaxAudios, other.MaxAudios)
		r.MaxReferences = min(r.MaxReferences, other.MaxReferences, r.MaxImages+r.MaxVideos+r.MaxAudios)
		r.NoVideo = r.MaxVideos == 0
		r.MinSeconds = max(r.MinSeconds, other.MinSeconds)
		r.MaxSeconds = min(r.MaxSeconds, other.MaxSeconds)
		r.HasDurationToken = r.HasDurationToken || other.HasDurationToken
		r.Fixed = r.MinSeconds == r.MaxSeconds
		if r.SeedanceModel != other.SeedanceModel {
			r.SeedanceModel = ""
		}
		if r.Resolution == "" {
			r.Resolution = other.Resolution
		} else if other.Resolution != "" && r.Resolution != other.Resolution {
			r.Resolution = "conflict"
		}
	}
	s.models[public] = r
}

// VideoRulesFromSnapshot applies explicit input modalities without decoding
// the account's entire persisted catalog for every entry in a model picker.
func VideoRulesFromSnapshot(public, target string, snapshot *modelcatalog.Snapshot) mediaprotocol.ThirdPartyVideoRules {
	r := mediaprotocol.ThirdPartyVideoModelRules(public, target)
	var modes []string
	if snapshot == nil || json.Unmarshal(snapshot.Models[target]["input_modalities"], &modes) != nil || modes == nil {
		return r
	}
	supported := map[string]bool{}
	for _, m := range modes {
		family, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(m)), "/")
		supported[family] = true
	}
	if !supported["image"] {
		r.MaxImages = 0
	}
	if !supported["video"] {
		r.MaxVideos = 0
		r.NoVideo = true
	}
	if !supported["audio"] {
		r.MaxAudios = 0
	}
	r.MaxReferences = min(r.MaxReferences, r.MaxImages+r.MaxVideos+r.MaxAudios)
	return r
}

// ThirdPartyVideoAccountRules uses the same mapped ID as the encoder.
func ThirdPartyVideoAccountRules(account *domain.Account, public string) mediaprotocol.ThirdPartyVideoRules {
	return VideoRulesFromSnapshot(public, account.GetMappedModel(public), modelcatalog.ReadSnapshot(account.Extra))
}

// StudioVideoTargets resolves a list with one route snapshot and at most
// one account query. Keep the public key even when a route rewrites the model.
func (s *GatewayService) StudioVideoTargets(ctx context.Context, gid int64, models []string) (map[string]string, error) {
	targets := make(map[string]string, len(models))
	if s == nil || len(models) == 0 || s.compositeResolver == nil {
		return targets, nil
	}
	reader, ok := s.compositeResolver.(listingRouteReader)
	if !ok {
		for _, model := range models {
			decision, err := s.compositeResolver.Resolve(ctx, gid, model, routing.CompositeRouteEndpointVideos)
			if err != nil {
				return nil, err
			}
			if decision.Matched {
				targets[model] = decision.TargetPlatform
			}
		}
		return targets, nil
	}
	routes, err := reader.ListingRoutes(ctx, gid, routing.CompositeRouteEndpointVideos)
	if err != nil {
		return nil, err
	}
	var accounts []domain.Account
	var claims []domain.CompositeClaims
	for _, model := range models {
		if routes != nil {
			matched, _, _ := routes(model, func(platform, _ string) bool {
				targets[model] = platform
				return true
			})
			if matched {
				continue
			}
		}
		if claims == nil && s.accountRepo != nil {
			accounts, err = s.accountRepo.ListModelAvailabilityCandidates(ctx, &gid, compositeOwnershipQueryPlatforms(), false)
			if err != nil {
				return nil, err
			}
			claims = make([]domain.CompositeClaims, len(accounts))
			for i := range accounts {
				claims[i] = domain.PrepareCompositeClaims(&accounts[i])
			}
		}
		platforms := compositeAccountClaimPlatforms(accounts, claims, model)
		switch len(platforms) {
		case 0:
			targets[model], _ = domain.DetectModelPlatform(model)
		case 1:
			targets[model] = platforms[0]
		default:
			// Pools do not choose a platform until dispatch.
			targets[model] = ""
		}
	}
	return targets, nil
}
