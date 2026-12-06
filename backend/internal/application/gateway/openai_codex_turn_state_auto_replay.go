package gateway

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	openaiws "github.com/DR-lin-eng/sub2api-no2api/internal/application/openaiws"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/logger"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"go.uber.org/zap"
	"golang.org/x/net/http/httpguts"
)

var openAICodexAutoTurnStateWriteSlots = make(chan struct{}, 128)

type openAICodexAutoTurnStateBinding struct {
	State      string    `json:"state"`
	CapturedAt time.Time `json:"captured_at"`
	ExpiresAt  time.Time `json:"expires_at"`
}

func openAICodexTurnStateCharacterCount(state string) int {
	return utf8.RuneCountInString(strings.TrimSpace(state))
}

func (s *OpenAIGatewayService) codexAutoTurnStateTargetLength(ctx context.Context) int {
	if s != nil && s.settingService != nil {
		if length := gatewaySettings(s.settingService).CodexSimulationSettingsSnapshot(ctx).TurnStateTargetLength; length > 0 {
			return length
		}
	}
	return appsettings.OpenAICodexDefaultTurnStateCharacters
}

func captureOpenAICodexTurnStateMetadata(headers http.Header, payload []byte) string {
	if headers == nil || len(payload) == 0 || strings.TrimSpace(gjson.GetBytes(payload, "type").String()) != "codex.response.metadata" {
		return ""
	}
	state := strings.TrimSpace(gjson.GetBytes(payload, "headers.x-codex-turn-state").String())
	if state != "" && len(state) <= appsettings.CodexTurnStateMaxValueBytes && httpguts.ValidHeaderFieldValue(state) {
		headers.Set(gatewayprotocol.OpenAICodexTurnStateHeader, state)
	} else {
		return ""
	}
	return state
}

func captureOpenAICodexTurnStateFromSSE(headers http.Header, body string) string {
	state := ""
	gatewayprotocol.ForEachOpenAISSEDataPayload(body, func(payload []byte) {
		if captured := captureOpenAICodexTurnStateMetadata(headers, payload); captured != "" {
			state = captured
		}
	})
	return state
}

func openAICodexAutoTurnStateKey(account *domain.Account, model string) string {
	if account == nil || !account.IsOpenAIOAuth() {
		return ""
	}
	model = strings.ToLower(strings.TrimSpace(model))
	if account.ID <= 0 || model == "" {
		return ""
	}
	return "auto-replay:v2:" + strconv.FormatInt(account.ID, 10) + "\x00" + model
}

func stageOpenAICodexTurnStateModel(c *gin.Context, model string) {
	if c == nil {
		return
	}
	if model = strings.TrimSpace(model); model != "" {
		c.Set(appsettings.OpenAICodexTurnStateModelContextKey, model)
	}
}

func openAICodexTurnStateModel(c *gin.Context) string {
	if c == nil {
		return ""
	}
	value, ok := c.Get(appsettings.OpenAICodexTurnStateModelContextKey)
	if !ok {
		return ""
	}
	model, _ := value.(string)
	return strings.TrimSpace(model)
}

func (s *OpenAIGatewayService) codexAutoTurnStateModelIsWatched(ctx context.Context, model string) bool {
	if s == nil || s.settingService == nil {
		return false
	}
	settings := gatewaySettings(s.settingService).CodexSimulationSettingsSnapshot(ctx)
	return settings.TurnStateAutoReplayEnabled && appsettings.CodexTurnStateModelIsWatched(settings, model)
}

func (s *OpenAIGatewayService) observeOpenAICodexTurnState(
	ctx context.Context,
	c *gin.Context,
	account *domain.Account,
	model string,
	state string,
) {
	if s == nil || account == nil || !account.IsOpenAIOAuth() || !s.codexAutoTurnStateModelIsWatched(ctx, model) {
		return
	}
	model = strings.TrimSpace(model)
	if model == "" {
		return
	}
	state = strings.TrimSpace(state)
	s.observeCodexTurnStateMetadata(ctx, c, account, model, state, "response")
	observedAt := time.Now()
	stateMetadata := parseOpenAICodexTurnState(state, observedAt)
	characters := openAICodexTurnStateCharacterCount(state)
	lengthMatch := characters == s.codexAutoTurnStateTargetLength(ctx) && len(state) <= appsettings.CodexTurnStateMaxValueBytes && httpguts.ValidHeaderFieldValue(state) && (!stateMetadata.Valid || !stateMetadata.Expired)
	previousState := s.loadOpenAICodexAutoTurnState(ctx, account, model)
	previousCapturedAt := s.openAICodexAutoTurnStateCapturedAt(account, model)
	isNew := lengthMatch && state != previousState && !s.openAICodexAutoProbeStateSeen(account, model, state)
	logger.L().Info("codex turn state observed",
		zap.Int64("account_id", account.ID),
		zap.String("upstream_model", model),
		zap.Int("state_characters", characters),
		zap.Bool("healthy_length", lengthMatch),
		zap.Bool("new_state", isNew),
		zap.Bool("proxy_enabled", account.ProxyID != nil && account.Proxy != nil),
	)
	if !lengthMatch {
		s.noteOpenAICodexAutoProbeInvalidObservation(account, model, observedAt)
		return
	}
	if !isNew {
		if lengthMatch {
			if s.noteOpenAICodexAutoProbeRecoveryHealthyObservation(account, model, observedAt) {
				return
			}
			if previousCapturedAt.IsZero() {
				previousCapturedAt = observedAt
			}
			s.noteOpenAICodexAutoProbeObservation(account, model, false, previousCapturedAt)
			return
		}
		if previousCapturedAt.IsZero() {
			previousCapturedAt = observedAt
		}
		s.noteOpenAICodexAutoProbeObservation(account, model, false, previousCapturedAt)
		return
	}
	s.storeOpenAICodexAutoTurnState(ctx, account, model, state)
	s.noteOpenAICodexAutoProbeNewState(account, model, state, observedAt)
}

func (s *OpenAIGatewayService) openAICodexAutoTurnStateCapturedAt(account *domain.Account, model string) time.Time {
	key := openAICodexAutoTurnStateKey(account, model)
	if s == nil || key == "" {
		return time.Time{}
	}
	s.codexAutoTurnStateMu.RLock()
	binding := s.codexAutoTurnStates[key]
	s.codexAutoTurnStateMu.RUnlock()
	return binding.CapturedAt
}

func (s *OpenAIGatewayService) storeOpenAICodexAutoTurnState(ctx context.Context, account *domain.Account, model, state string) {
	key := openAICodexAutoTurnStateKey(account, model)
	if key == "" || openAICodexTurnStateCharacterCount(state) != s.codexAutoTurnStateTargetLength(ctx) ||
		len(state) > appsettings.CodexTurnStateMaxValueBytes || !httpguts.ValidHeaderFieldValue(state) {
		return
	}
	now := time.Now()
	stateMetadata := parseOpenAICodexTurnState(state, now)
	if stateMetadata.Valid && stateMetadata.Expired {
		return
	}
	expiresAt := now.Add(appsettings.OpenAICodexAutoTurnStateTTL)
	if stateMetadata.Valid && stateMetadata.EstimatedExpiresAt != nil {
		expiresAt = *stateMetadata.EstimatedExpiresAt
	}
	binding := openAICodexAutoTurnStateBinding{
		State:      strings.TrimSpace(state),
		CapturedAt: now,
		ExpiresAt:  expiresAt,
	}
	s.codexAutoTurnStateMu.Lock()
	if s.codexAutoTurnStates == nil {
		s.codexAutoTurnStates = make(map[string]openAICodexAutoTurnStateBinding, 64)
	}
	openaiws.EnsureBindingCapacity(s.codexAutoTurnStates, key, appsettings.OpenAICodexAutoTurnStateMaxEntries)
	s.codexAutoTurnStates[key] = binding
	s.codexAutoTurnStateMu.Unlock()

	store := s.getOpenAIWSStateStore()
	if store == nil {
		return
	}
	encoded, err := json.Marshal(binding)
	if err != nil {
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	storeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), appsettings.OpenAICodexAutoTurnStateStoreTimeout)
	select {
	case openAICodexAutoTurnStateWriteSlots <- struct{}{}:
	default:
		cancel()
		return
	}
	go func() {
		defer func() { <-openAICodexAutoTurnStateWriteSlots }()
		defer cancel()
		cacheTTL := time.Until(expiresAt)
		if cacheTTL <= 0 {
			return
		}
		if err := store.BindSessionTurnState(storeCtx, 0, key, string(encoded), cacheTTL); err != nil {
			logger.L().Warn("codex automatic turn state cache write failed", zap.Error(err))
		}
	}()
}

func (s *OpenAIGatewayService) loadOpenAICodexAutoTurnState(ctx context.Context, account *domain.Account, model string) string {
	key := openAICodexAutoTurnStateKey(account, model)
	if s == nil || key == "" {
		return ""
	}
	now := time.Now()
	s.codexAutoTurnStateMu.RLock()
	binding, ok := s.codexAutoTurnStates[key]
	s.codexAutoTurnStateMu.RUnlock()
	if ok && now.Before(binding.ExpiresAt) {
		if s.codexAutoTurnStateBindingUsable(ctx, binding, now) {
			return binding.State
		}
	}
	if ok {
		s.codexAutoTurnStateMu.Lock()
		delete(s.codexAutoTurnStates, key)
		s.codexAutoTurnStateMu.Unlock()
	}

	store := s.getOpenAIWSStateStore()
	if store == nil {
		return ""
	}
	if ctx == nil {
		ctx = context.Background()
	}
	readCtx, cancel := context.WithTimeout(ctx, appsettings.OpenAICodexAutoTurnStateStoreTimeout)
	defer cancel()
	encoded, found, err := store.GetSessionTurnState(readCtx, 0, key)
	if err != nil || !found {
		s.cacheOpenAICodexAutoTurnStateMiss(key, now)
		return ""
	}
	if err := json.Unmarshal([]byte(encoded), &binding); err != nil || !s.codexAutoTurnStateBindingUsable(ctx, binding, now) {
		return ""
	}
	s.codexAutoTurnStateMu.Lock()
	if s.codexAutoTurnStates == nil {
		s.codexAutoTurnStates = make(map[string]openAICodexAutoTurnStateBinding, 64)
	}
	openaiws.EnsureBindingCapacity(s.codexAutoTurnStates, key, appsettings.OpenAICodexAutoTurnStateMaxEntries)
	s.codexAutoTurnStates[key] = binding
	s.codexAutoTurnStateMu.Unlock()
	return binding.State
}

func (s *OpenAIGatewayService) codexAutoTurnStateBindingUsable(ctx context.Context, binding openAICodexAutoTurnStateBinding, now time.Time) bool {
	if s == nil || binding.State == "" || !now.Before(binding.ExpiresAt) ||
		openAICodexTurnStateCharacterCount(binding.State) != s.codexAutoTurnStateTargetLength(ctx) ||
		len(binding.State) > appsettings.CodexTurnStateMaxValueBytes || !httpguts.ValidHeaderFieldValue(binding.State) {
		return false
	}
	metadata := parseOpenAICodexTurnState(binding.State, now)
	return !metadata.Valid || !metadata.Expired
}

func (s *OpenAIGatewayService) cacheOpenAICodexAutoTurnStateMiss(key string, now time.Time) {
	if s == nil || key == "" {
		return
	}
	s.codexAutoTurnStateMu.Lock()
	defer s.codexAutoTurnStateMu.Unlock()
	if s.codexAutoTurnStates == nil {
		s.codexAutoTurnStates = make(map[string]openAICodexAutoTurnStateBinding, 64)
	}
	openaiws.EnsureBindingCapacity(s.codexAutoTurnStates, key, appsettings.OpenAICodexAutoTurnStateMaxEntries)
	s.codexAutoTurnStates[key] = openAICodexAutoTurnStateBinding{ExpiresAt: now.Add(appsettings.OpenAICodexAutoTurnStateMissTTL)}
}

func (s *OpenAIGatewayService) resolveCodexTurnStateReplay(c *gin.Context, account *domain.Account, model, current string) string {
	if s == nil || s.settingService == nil || account == nil || !account.IsOpenAIOAuth() {
		return strings.TrimSpace(current)
	}
	ctx := context.Background()
	if c != nil && c.Request != nil {
		ctx = c.Request.Context()
	}
	settings := gatewaySettings(s.settingService).CodexSimulationSettingsSnapshot(ctx)
	if settings.TurnStateAutoReplayEnabled && appsettings.CodexTurnStateModelIsWatched(settings, model) {
		return s.loadOpenAICodexAutoTurnState(ctx, account, model)
	}
	if settings.TurnStateReplayEnabled {
		if state := appsettings.RandomCodexTurnStateForAccount(settings, account.ID); state != "" {
			return state
		}
	}
	return strings.TrimSpace(current)
}
