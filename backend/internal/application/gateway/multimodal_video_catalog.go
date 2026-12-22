package gateway

import (
	"maps"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/mediaprotocol"
)

const ThirdPartyVideoSource = "第三方视频供应商"

// VideoSources is derived from the same schedulable accounts as the public
// model list. Never cache or return upstream aliases, credentials or URLs.
type VideoSources struct {
	seedance     map[string]string
	models       map[string]mediaprotocol.ThirdPartyVideoRules
	shared       map[string]bool
	unrestricted bool
}

func (s VideoSources) SeedanceModels() map[string]string { return maps.Clone(s.seedance) }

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
			if sources.models == nil {
				sources.models = make(map[string]mediaprotocol.ThirdPartyVideoRules)
			}
			rules := mediaprotocol.ThirdPartyVideoModelRules(name, target)
			if previous, ok := sources.models[name]; ok && previous != rules {
				// The exact profile is unknown until the account is scheduled.
				rules = mediaprotocol.ParseThirdPartyVideoRules("")
			}
			sources.models[name] = rules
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
	return sources
}

// ExplicitOnly keeps a video-only account with no mapping from claiming
// unrelated chat, image or audio IDs when aggregating several platforms.
func (s VideoSources) ExplicitOnly() VideoSources {
	s.unrestricted = false
	return s
}
