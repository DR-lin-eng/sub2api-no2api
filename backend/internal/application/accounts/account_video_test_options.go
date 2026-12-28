package accounts

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/catalog"
	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/mediaprotocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/modelcatalog"
	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/urlvalidator"
	"github.com/gin-gonic/gin"
)

type AccountVideoTestGateway interface {
	AccountVideoTestPolicy(context.Context, *domain.Account, *domain.Group, string) (string, map[string]any, error)
	AccountVideoTestChannel(context.Context, int64, int64, bool) (int64, []string, error)
	ProxyAccountVideoTest(context.Context, *gin.Context, *domain.Account, string, string) error
}

type VideoTestRequest struct {
	ChannelID     int64    `json:"channel_id,omitempty"`
	GroupID       int64    `json:"group_id"`
	Model         string   `json:"model"`
	Prompt        string   `json:"prompt"`
	Duration      int      `json:"duration"`
	Resolution    string   `json:"resolution"`
	AspectRatio   string   `json:"aspect_ratio"`
	Images        []string `json:"images,omitempty"`
	Videos        []string `json:"videos,omitempty"`
	Audios        []string `json:"audios,omitempty"`
	ConfirmCharge bool     `json:"confirm_charge"`
}

type VideoTestGroup struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}
type VideoTestModel struct {
	ID     string         `json:"id"`
	Limits map[string]any `json:"limits,omitempty"`
}
type VideoTestOptions struct {
	ChannelID int64            `json:"channel_id,omitempty"`
	GroupID   int64            `json:"group_id"`
	Groups    []VideoTestGroup `json:"groups"`
	Models    []VideoTestModel `json:"models"`
}

func invalidVideoTest(message string) error {
	return infraerrors.BadRequest("VIDEO_TEST_INVALID", message)
}
func videoTestUnavailable() error {
	return infraerrors.ServiceUnavailable("VIDEO_TEST_UNAVAILABLE", "Video generation testing is unavailable")
}

func (s *AccountTestService) videoTestAccount(ctx context.Context, id int64) (*domain.Account, error) {
	account, err := s.accountRepo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if account == nil || !account.IsMultimodal() || account.Type != domain.AccountTypeAPIKey || account.IsSyntheticUITest() {
		return nil, invalidVideoTest("Select a multimodal API-key account")
	}
	if _, err := mediaprotocol.Select(account.GetCredential("media_protocol")); err != nil {
		return nil, invalidVideoTest("Unsupported media protocol")
	}
	if s.videoTestGateway == nil {
		return nil, videoTestUnavailable()
	}
	if strings.TrimSpace(account.GetOpenAIProtocolAPIKey()) == "" {
		return nil, invalidVideoTest("The account has no API key")
	}
	if _, err := s.validateUpstreamBaseURL(account.GetMultimodalBaseURL()); err != nil {
		return nil, invalidVideoTest("Invalid video provider base URL")
	}
	return account, nil
}

func videoTestGroups(account *domain.Account) []VideoTestGroup {
	list := []VideoTestGroup{}
	for _, g := range account.Groups {
		if g != nil && g.IsActive() && (g.Platform == domain.PlatformMultimodal || g.Platform == domain.PlatformComposite) {
			list = append(list, VideoTestGroup{ID: g.ID, Name: g.Name})
		}
	}
	return list
}

func videoTestGroup(account *domain.Account, id int64) (*domain.Group, error) {
	if id == 0 && len(account.Groups) == 0 && len(account.GroupIDs) == 0 && len(account.AccountGroups) == 0 {
		return nil, nil
	}
	for _, g := range account.Groups {
		if g != nil && g.ID == id && g.IsActive() && account.MatchesSchedulingGroup(&id) &&
			(g.Platform == domain.PlatformMultimodal || g.Platform == domain.PlatformComposite) {
			return g, nil
		}
	}
	return nil, invalidVideoTest("Select an active group bound to this video account")
}

func (s *AccountTestService) AccountVideoTestOptions(ctx context.Context, id, gid, channelID int64) (*VideoTestOptions, error) {
	account, err := s.videoTestAccount(ctx, id)
	if err != nil {
		return nil, err
	}
	result := &VideoTestOptions{Groups: videoTestGroups(account), Models: []VideoTestModel{}}
	if gid == 0 && len(result.Groups) > 0 {
		gid = result.Groups[0].ID
	}
	group, err := videoTestGroup(account, gid)
	if err != nil {
		return nil, err
	}
	result.GroupID = gid
	bound, candidates, err := s.videoTestGateway.AccountVideoTestChannel(ctx, gid, channelID, true)
	if err != nil {
		return nil, err
	}
	result.ChannelID = bound
	snapshot := modelcatalog.ReadSnapshot(account.Extra)
	ids := gatewaycore.MultimodalAccountModelIDs(account)
	if len(ids) == 0 && !account.IsArkMediaAccount() {
		// A missing model-list endpoint must not prevent an operator from
		// explicitly testing a model on a legacy provider.
		discovery, cancel := context.WithTimeout(ctx, 8*time.Second)
		defer cancel()
		if remote, err := s.FetchUpstreamModelCatalog(discovery, account); err == nil && remote != nil {
			ids = remote.Models
			snapshot = &modelcatalog.Snapshot{Models: remote.Metadata}
		} else if ctx.Err() != nil {
			return nil, ctx.Err()
		}
	}
	ids = append(ids, candidates...)
	slices.Sort(ids)
	ids = slices.Compact(ids)
	for _, id := range ids {
		_, limits, err := s.videoTestModel(ctx, account, group, id, snapshot)
		if err != nil && infraerrors.Code(err) >= 500 {
			return nil, err
		}
		if err == nil {
			result.Models = append(result.Models, VideoTestModel{ID: id, Limits: limits})
		}
	}
	return result, nil
}

func (s *AccountTestService) videoTestModel(ctx context.Context, account *domain.Account, group *domain.Group, model string, snapshot *modelcatalog.Snapshot) (string, map[string]any, error) {
	if !modelcatalog.ValidMediaID(model) {
		return "", nil, invalidVideoTest("Select an exact video model")
	}
	if group != nil && !group.ModelAllowlist.Allows(model) {
		return "", nil, invalidVideoTest("The group does not allow this model")
	}
	routed, limits, err := s.videoTestGateway.AccountVideoTestPolicy(ctx, account, group, model)
	if err != nil {
		return "", nil, err
	}
	if !account.IsModelSupported(routed) {
		return "", nil, invalidVideoTest("The account does not support this model")
	}
	target := account.GetMappedModel(routed)
	descriptor := modelcatalog.KnownFallback(target)
	if snapshot != nil {
		if d, ok := snapshot.Models[target]; ok {
			descriptor = d
		}
	}
	if modes, declared := modelcatalog.OutputModalities(descriptor); declared && !slices.Contains(modes, "video") {
		return "", nil, invalidVideoTest("This model does not declare video output")
	}
	limits = maps.Clone(limits)
	if limits == nil {
		limits = map[string]any{}
	}
	// Manual generation accepts public reference URLs. No file is uploaded to
	// a third-party host on behalf of the administrator.
	var provider map[string]any
	if account.IsArkMediaAccount() {
		release := gatewaycore.SeedanceModelForAccount(account, routed)
		if release == "" {
			release = target
		}
		refs := mediaprotocol.SeedanceReferenceLimits(release)
		maximum := mediaprotocol.SeedanceMaxSeconds(release)
		if maximum == 0 {
			maximum = 30
		}
		provider = map[string]any{"reference_urls_only": false, "min_images": 0, "no_video_reference": false,
			"min_duration": 4, "max_duration": maximum, "resolution": "", "max_images": refs.MaxImages,
			"max_videos": refs.MaxVideos, "max_audios": refs.MaxAudios, "max_total_files": refs.MaxReferences,
			"max_prompt_chars": refs.MaxPromptChars, "audio_requires_visual": refs.AudioRequiresVisual,
			"resolutions": mediaprotocol.SeedanceResolutions(release)}
	} else {
		r := catalog.ApplyVideoDuration(limits, gatewaycore.VideoRulesFromSnapshot(routed, target, snapshot))
		provider = map[string]any{"reference_urls_only": true, "min_images": r.MinImages, "no_video_reference": r.NoVideo,
			"min_duration": r.MinSeconds, "max_duration": r.MaxSeconds, "resolution": r.Resolution, "max_images": r.MaxImages,
			"max_videos": r.MaxVideos, "max_audios": r.MaxAudios, "max_total_files": r.MaxReferences, "max_prompt_chars": r.MaxPromptChars}
	}
	limits["video_provider"] = provider
	return routed, limits, nil
}

func (s *AccountTestService) prepareVideoTest(ctx context.Context, account *domain.Account, req VideoTestRequest) ([]byte, error) {
	if !req.ConfirmCharge || req.Prompt == "" || utf8.RuneCountInString(req.Prompt) > mediaprotocol.MaxVideoPromptChars {
		return nil, invalidVideoTest("Confirm the supplier charge and enter a video prompt")
	}
	group, err := videoTestGroup(account, req.GroupID)
	if err != nil {
		return nil, err
	}
	if _, _, err = s.videoTestGateway.AccountVideoTestChannel(ctx, req.GroupID, req.ChannelID, false); err != nil {
		return nil, err
	}
	snapshot := modelcatalog.ReadSnapshot(account.Extra)
	routed, limits, err := s.videoTestModel(ctx, account, group, req.Model, snapshot)
	if err != nil {
		return nil, err
	}
	target := account.GetMappedModel(routed)
	// Provider-only hints must not enter the shared input validator.
	validation := maps.Clone(limits)
	delete(validation, "video_provider")
	if req.Duration <= 0 || req.Duration > mediaprotocol.ThirdPartyVideoMaxSeconds {
		return nil, invalidVideoTest("Supply a duration between 1 and 45 seconds")
	}
	if !slices.Contains([]string{"16:9", "9:16", "1:1", "4:3", "3:4", "21:9", "9:21"}, req.AspectRatio) {
		return nil, invalidVideoTest("Invalid aspect ratio")
	}
	for _, list := range [][]string{req.Images, req.Videos, req.Audios} {
		for _, ref := range list {
			if _, err := urlvalidator.ValidatePublicHTTPURL(ref, true); err != nil || strings.ContainsAny(ref, "#\\") {
				return nil, invalidVideoTest("References require public HTTP(S) file URLs")
			}
		}
	}
	raw, err := json.Marshal(req)
	if err != nil {
		return nil, invalidVideoTest("Invalid video request")
	}
	if err = catalog.ValidateVideoInput(validation, raw, "application/json"); err != nil {
		return nil, err
	}
	if err = catalog.ValidateVideoDimensions(validation, req.Duration, req.Resolution, req.AspectRatio); err != nil {
		return nil, err
	}
	fields := map[string]any{"model": target, "prompt": req.Prompt, "duration": req.Duration, "resolution": req.Resolution, "aspect_ratio": req.AspectRatio}
	if len(req.Images) > 0 {
		fields["images"] = req.Images
	}
	if len(req.Videos) > 0 {
		fields["videos"] = req.Videos
	}
	if len(req.Audios) > 0 {
		fields["audios"] = req.Audios
	}
	driver, err := mediaprotocol.Select(account.GetCredential("media_protocol"))
	if err != nil {
		return nil, invalidVideoTest("Unsupported media protocol")
	}
	if account.IsArkMediaAccount() {
		release := gatewaycore.SeedanceModelForAccount(account, routed)
		if release == "" && (req.Duration < 4 || req.Duration > 30 || !slices.Contains([]string{"480p", "720p", "1080p", "4k"}, req.Resolution)) {
			return nil, invalidVideoTest("Unsupported Ark duration or resolution")
		}
		if err := mediaprotocol.ValidateSeedanceSettings(release, req.Duration, req.Resolution); err != nil {
			return nil, invalidVideoTest("Unsupported Seedance duration or resolution")
		}
		raw, err = driver.Encode(mediaprotocol.VideoGenerate, fields)
	} else {
		r := catalog.ApplyVideoDuration(validation, gatewaycore.VideoRulesFromSnapshot(routed, target, snapshot))
		seconds, tier, e := r.Settings(req.Duration, req.Resolution)
		if e != nil || seconds != req.Duration || tier != req.Resolution {
			return nil, invalidVideoTest("Duration and resolution must match this provider model")
		}
		// Counts and prompt limits share the actual mapped provider profile.
		if _, e = r.PricedInput(raw); e != nil {
			return nil, invalidVideoTest(e.Error())
		}
		if account.IsThirdPartyVideoProvider() {
			if req.Duration > 30 {
				raw, err = mediaprotocol.EncodeLongVideo(fields)
			} else {
				raw, err = driver.Encode(mediaprotocol.VideoGenerate, fields)
			}
		} else {
			raw, err = json.Marshal(fields)
		}
	}
	if err != nil {
		return nil, invalidVideoTest(err.Error())
	}
	return raw, nil
}
