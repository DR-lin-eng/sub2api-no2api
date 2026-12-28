package gateway

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/accounttransport"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/catalog"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/mediaprotocol"
	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
	"github.com/gin-gonic/gin"
)

// AccountVideoTestPolicy reads saved channel rules without scheduling, issuing
// a user API key or charging a user's balance. The account is explicitly pinned.
func (s *OpenAIGatewayService) AccountVideoTestPolicy(ctx context.Context, account *domain.Account, group *domain.Group, public string) (string, map[string]any, error) {
	ctx = routing.WithResolvedTargetPlatform(ctx, domain.PlatformMultimodal)
	key := &domain.APIKey{Group: &domain.Group{Platform: domain.PlatformMultimodal}}
	routed := public
	if group != nil {
		key.Group, key.GroupID = group, &group.ID
		mapping := s.ResolveChannelMapping(ctx, group.ID, public)
		routed = mapping.MappedModel
		billingModel := billingModelForRestriction(mapping.BillingModelSource, public, routed)
		if mapping.BillingModelSource == domain.BillingModelSourceUpstream {
			billingModel = account.GetMappedModel(routed)
		}
		if s.IsModelRestricted(ctx, group.ID, billingModel) {
			return "", nil, infraerrors.BadRequest("VIDEO_TEST_MODEL_RESTRICTED", "The channel does not allow this model")
		}
	}
	limits, err := s.VideoInputLimits(ctx, key, public, domain.PlatformMultimodal)
	if err != nil {
		return "", nil, err
	}
	if routed != public && s.customModelCapabilities != nil {
		extra, _, err := s.customModelCapabilities.ResolveMediaLimits(ctx, routed)
		if err != nil {
			return "", nil, err
		}
		limits = catalog.IntersectVideoLimits(extra, limits)
	}
	return routed, limits, nil
}

// AccountVideoTestChannel reads the channel once for the entire model picker.
// A supplied ID pins the saved channel, including after a group reassignment.
func (s *OpenAIGatewayService) AccountVideoTestChannel(ctx context.Context, groupID, expectedID int64, list bool) (int64, []string, error) {
	var ch *domain.Channel
	if groupID > 0 && s.channelService != nil {
		var err error
		ch, err = s.channelService.GetChannelForGroup(ctx, groupID)
		if err != nil {
			return 0, nil, err
		}
	}
	if expectedID < 0 || (expectedID != 0 && (ch == nil || ch.ID != expectedID || !ch.IsActive())) {
		return 0, nil, infraerrors.Conflict("VIDEO_TEST_CHANNEL_CHANGED", "The selected channel is no longer active for this group. Reload the channel.")
	}
	if ch == nil || !ch.IsActive() {
		return 0, nil, nil
	}
	if !list {
		return ch.ID, nil, nil
	}
	set := map[string]struct{}{}
	add := func(id string) {
		if id != "" && !strings.Contains(id, "*") {
			set[id] = struct{}{}
		}
	}
	for id := range ch.ModelMapping[domain.PlatformMultimodal] {
		add(id)
	}
	for _, price := range ch.ModelPricing {
		if price.Platform == domain.PlatformMultimodal {
			for _, id := range price.Models {
				add(id)
			}
		}
	}
	return ch.ID, slices.Sorted(maps.Keys(set)), nil
}

// Called only after the manual-test service has loaded its actor/account-bound
// receipt and freshly verified completion with that original provider.
func (s *OpenAIGatewayService) ProxyAccountVideoTest(ctx context.Context, c *gin.Context, account *domain.Account, taskID, artifact string) error {
	ctx, cancel := context.WithTimeout(ctx, accounttransport.PublicVideoDownloadTimeout)
	defer cancel()
	if artifact != "" {
		return s.proxyGeneratedVideo(ctx, c, account, artifact)
	}
	target, err := buildMultimodalMediaURL(account, mediaprotocol.VideoContent, taskID)
	if err != nil {
		return err
	}
	ctx = accounttransport.WithAccountEgressContext(ctx, account, s.cfg)
	req, err := http.NewRequestWithContext(accounttransport.WithHTTPUpstreamRedirectsDisabled(ctx), http.MethodGet, target, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+account.GetOpenAIProtocolAPIKey())
	req.Header.Set("Accept", "video/*, application/octet-stream")
	if span := strings.TrimSpace(c.GetHeader("Range")); span != "" {
		if !validVideoRange(span) {
			c.AbortWithStatus(http.StatusRequestedRangeNotSatisfiable)
			return nil
		}
		req.Header.Set("Range", span)
	}
	account.ApplyHeaderOverridesWithContext(ctx, req.Header)
	resp, err := accounttransport.DoAccountHTTPUpstream(s.httpUpstream, req, "", account)
	if err != nil {
		return errors.New("video test content unavailable")
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		next, err := req.URL.Parse(resp.Header.Get("Location"))
		if err != nil || resp.Header.Get("Location") == "" || (req.URL.Scheme == "https" && next.Scheme != "https") {
			return errVideoArtifact
		}
		return s.proxyGeneratedVideo(ctx, c, account, next.String())
	}
	return writeGeneratedVideo(c, resp, strings.TrimSpace(c.GetHeader("Range")))
}
