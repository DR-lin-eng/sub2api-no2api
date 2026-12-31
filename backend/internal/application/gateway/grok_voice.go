package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/accounttransport"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/grok"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/xai"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/tidwall/gjson"
)

const GrokVoiceSelectionModel = xai.DefaultTextModel

var ErrGrokVoiceNotFound = errors.New("voice not found")
var voiceIdentifier = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

type grokVoiceStore interface {
	SaveGrokVoice(context.Context, int64, int64, int64, int64, string, []byte) error
	DeleteGrokVoice(context.Context, int64, int64, int64, int64, string) error
	GrokVoiceOwner(context.Context, int64, int64, int64, string) (int64, error)
	ListGrokVoices(context.Context, int64, int64, int64, string, int) ([]json.RawMessage, error)
}

// GrokVoiceRequest holds the normalized operation. The routing model is
// independent of the endpoint used to meter characters or audio duration.
type GrokVoiceRequest struct {
	Endpoint, ID, Text string
	Audio              bool
	Units              float64
}

func ParseGrokVoiceRequest(endpoint, id string, audio bool, body []byte) (GrokVoiceRequest, error) {
	v := GrokVoiceRequest{Endpoint: endpoint, ID: id, Audio: audio}
	switch endpoint {
	case "tts":
		// Reject ambiguous duplicates before authorization, auditing or billing.
		dec := json.NewDecoder(bytes.NewReader(body))
		tok, err := dec.Token()
		if err != nil || tok != json.Delim('{') || !json.Valid(body) {
			return v, errors.New("invalid text to speech body")
		}
		seen := make(map[string]bool)
		for dec.More() {
			token, err := dec.Token()
			key, ok := token.(string)
			if err != nil || !ok || seen[key] || strings.ToLower(key) != key || len(seen) >= 128 {
				return v, errors.New("invalid or duplicate TTS field")
			}
			seen[key] = true
			switch key {
			case "text", "input", "prompt":
				if v.Text != "" || dec.Decode(&v.Text) != nil || strings.TrimSpace(v.Text) == "" {
					return v, errors.New("a single nonempty text field is required")
				}
			case "voice_id", "voice":
				if v.ID != "" || dec.Decode(&v.ID) != nil || !voiceIdentifier.MatchString(v.ID) {
					return v, errors.New("invalid voice ID")
				}
			default:
				if dec.Decode(new(json.RawMessage)) != nil {
					return v, errors.New("invalid TTS field")
				}
			}
		}
		if v.Text == "" {
			return v, errors.New("text is required")
		}
		characters := utf8.RuneCountInString(v.Text)
		if characters > 60000 {
			return v, errors.New("text exceeds 60000 characters")
		}
		v.Units = float64(characters) / 1e6
		// Provider built-in voices have short names. Custom IDs require a local binding.
		switch strings.ToLower(v.ID) {
		case "eve", "ara", "rex", "sal", "leo":
			v.ID = ""
		}
	case "stt":
		if len(body) == 0 {
			return v, errors.New("audio is required")
		}
		v.Units = float64(len(body)) / (16000 * 3600)
	case "custom-voices":
		if id != "" && !voiceIdentifier.MatchString(id) {
			return v, ErrGrokVoiceNotFound
		}
	default:
		return v, errors.New("unsupported voice operation")
	}
	return v, nil
}

func (s *OpenAIGatewayService) ListGrokVoices(ctx context.Context, key *domain.APIKey, after string, limit int) ([]json.RawMessage, error) {
	store, ok := s.accountRepo.(grokVoiceStore)
	if !ok {
		return nil, errors.New("voice store unavailable")
	}
	return store.ListGrokVoices(ctx, key.UserID, key.ID, *key.GroupID, after, limit)
}

func (s *OpenAIGatewayService) SelectGrokVoiceAccount(ctx context.Context, key *domain.APIKey, v GrokVoiceRequest, excluded map[int64]struct{}) (*scheduler.AccountSelectionResult, error) {
	if v.ID != "" && s.checkChannelPricingRestriction(ctx, key.GroupID, GrokVoiceSelectionModel) {
		return nil, domain.ChannelModelRestrictedError(GrokVoiceSelectionModel)
	}
	if v.ID == "" {
		sel, _, err := s.SelectAccountWithSchedulerForCapability(ctx, key.GroupID, "", "", GrokVoiceSelectionModel, excluded, domain.OpenAIUpstreamTransportHTTPSSE, domain.OpenAIEndpointCapabilityChatCompletions, false, false, false, domain.PlatformGrok)
		return sel, err
	}
	store, ok := s.accountRepo.(grokVoiceStore)
	if !ok {
		return nil, errors.New("voice store unavailable")
	}
	owner, err := store.GrokVoiceOwner(ctx, key.UserID, key.ID, *key.GroupID, v.ID)
	if err != nil {
		return nil, err
	}
	if owner == 0 {
		return nil, ErrGrokVoiceNotFound
	}
	// Reuse owner-only media admission. A resource must never spill into
	// another provider account when the owner is busy or disabled.
	if s.NeedsUpstreamChannelRestrictionCheck(ctx, key.GroupID) {
		account, err := s.GetSchedulableAccount(ctx, owner)
		if err != nil || account == nil || !s.OpenAIAccountMatchesSchedulingGroup(account, key.GroupID) {
			return nil, ErrGrokVoiceNotFound
		}
		if s.IsUpstreamModelRestrictedByChannel(ctx, *key.GroupID, account, GrokVoiceSelectionModel, false) {
			return nil, domain.ChannelModelRestrictedError(GrokVoiceSelectionModel)
		}
	}
	sel, _, err := s.SelectGrokMediaVideoRequestAccount(ctx, key.GroupID, "voice:"+v.ID, owner, GrokVoiceSelectionModel)
	return sel, err
}

func (s *OpenAIGatewayService) ForwardGrokVoice(ctx context.Context, c *gin.Context, key *domain.APIKey, account *domain.Account, v GrokVoiceRequest, body []byte) (*domain.OpenAIForwardResult, error) {
	if account == nil || !account.IsGrok() {
		return nil, errors.New("grok account required")
	}
	endpoint := v.Endpoint
	store, _ := s.accountRepo.(grokVoiceStore)
	switch endpoint {
	case "tts", "stt":
	case "custom-voices":
		if store == nil {
			return nil, errors.New("voice store unavailable")
		}
		if v.ID != "" {
			if !voiceIdentifier.MatchString(v.ID) {
				return nil, ErrGrokVoiceNotFound
			}
			endpoint += "/" + v.ID
			if v.Audio {
				endpoint += "/audio"
			}
		} else if c.Request.Method != http.MethodPost {
			return nil, ErrGrokVoiceNotFound
		}
	default:
		return nil, errors.New("invalid voice endpoint")
	}
	validator, err := grok.GrokBaseURLValidator(account, s.cfg)
	if err != nil {
		return nil, err
	}
	base, err := validator(account.GetGrokMediaBaseURL())
	if err != nil {
		return nil, err
	}
	token, _, err := s.InternalGetRequestCredential(ctx, c, account)
	if err != nil {
		return nil, err
	}
	upCtx, cancel := detachUpstreamContext(ctx)
	defer cancel()
	req, err := http.NewRequestWithContext(upCtx, c.Request.Method, strings.TrimRight(base, "/")+"/"+endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json, audio/*")
	contentType := c.GetHeader("Content-Type")
	if contentType == "" {
		contentType = "application/json"
	}
	req.Header.Set("Content-Type", contentType)
	account.ApplyHeaderOverridesWithContext(ctx, req.Header)
	proxy := ""
	if account.ProxyID != nil && account.Proxy != nil {
		proxy = account.Proxy.URL()
	}
	start := time.Now()
	resp, err := accounttransport.DoAccountHTTPUpstream(s.httpUpstream, req, proxy, account)
	ops.SetOpsLatencyMs(c, domain.OpsUpstreamLatencyMsKey, time.Since(start).Milliseconds())
	if err != nil {
		return nil, s.handleOpenAIUpstreamTransportError(ctx, c, account, err, false)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 400 {
		return s.handleGrokMediaErrorResponse(ctx, resp, c, account, resp.Header.Get("x-request-id"), v.Endpoint)
	}
	data, err := gatewayprotocol.ReadUpstreamResponseBody(resp.Body, s.cfg, c, gatewayprotocol.OpenAITooLargeError)
	if err != nil {
		return nil, err
	}
	if v.Endpoint == "custom-voices" {
		if !v.Audio {
			persistCtx, stop := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			defer stop()
			switch c.Request.Method {
			case http.MethodDelete:
				err = store.DeleteGrokVoice(persistCtx, key.UserID, key.ID, *key.GroupID, account.ID, v.ID)
			case http.MethodPost, http.MethodPatch:
				id := gjson.GetBytes(data, "voice_id").Str
				if !voiceIdentifier.MatchString(id) || (v.ID != "" && id != v.ID) || len(data) > 64<<10 || !json.Valid(data) {
					return nil, errors.New("invalid upstream voice metadata")
				}
				err = store.SaveGrokVoice(persistCtx, key.UserID, key.ID, *key.GroupID, account.ID, id, data)
			}
			if err != nil {
				return nil, err
			}
		}
		grok.WriteGrokMediaResponse(c, resp, data, s.responseHeaderFilter)
		return nil, nil
	}
	if v.Endpoint == "stt" {
		for _, path := range []string{"duration", "duration_seconds", "audio_duration", "usage.seconds"} {
			duration := gjson.GetBytes(data, path)
			if seconds := duration.Float(); duration.Type == gjson.Number && seconds > 0 && !math.IsInf(seconds, 0) && !math.IsNaN(seconds) {
				v.Units = seconds / 3600
				break
			}
		}
	}
	grok.WriteGrokMediaResponse(c, resp, data, s.responseHeaderFilter)
	return &domain.OpenAIForwardResult{RequestID: "grok-voice:" + uuid.NewString(), Model: v.Endpoint, UpstreamModel: v.Endpoint, UpstreamEndpoint: "/v1/" + v.Endpoint, ResponseHeaders: resp.Header.Clone(), Duration: time.Since(start), GrokVoiceUnits: v.Units}, nil
}
