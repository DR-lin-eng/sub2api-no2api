package gateway

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	openaiws "github.com/DR-lin-eng/sub2api-no2api/internal/application/openaiws"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/gin-gonic/gin"
)

type codexContinuationOwnerKind string

const (
	codexContinuationOwnerUnknown  codexContinuationOwnerKind = "unknown"
	codexContinuationOwnerOwned    codexContinuationOwnerKind = "owned"
	codexContinuationOwnerExternal codexContinuationOwnerKind = "external"
)

type codexContinuationOwnership struct {
	kind      codexContinuationOwnerKind
	principal string
}

type codexContinuationAttempt struct {
	mode                   appsettings.CodexContinuationMode
	classification         gatewayprotocol.CodexContinuationClassification
	ownership              codexContinuationOwnership
	requireExactConnection bool
	sanitized              bool
}

type codexContinuationSchedulingAffinityKey struct{}

func withCodexContinuationSchedulingAffinity(ctx context.Context, predicate func(*domain.Account) bool) context.Context {
	if ctx == nil || predicate == nil {
		return ctx
	}
	return context.WithValue(ctx, codexContinuationSchedulingAffinityKey{}, predicate)
}

func codexContinuationSchedulingMatches(ctx context.Context, account *domain.Account) bool {
	if ctx == nil || account == nil {
		return account != nil
	}
	predicate, ok := ctx.Value(codexContinuationSchedulingAffinityKey{}).(func(*domain.Account) bool)
	return !ok || predicate == nil || predicate(account)
}

func withoutCodexContinuationSchedulingAffinity(ctx context.Context) context.Context {
	if ctx == nil {
		return nil
	}
	return context.WithValue(ctx, codexContinuationSchedulingAffinityKey{}, (func(*domain.Account) bool)(nil))
}

// codexContinuationCandidateMatches hydrates a scheduler-metadata candidate
// when the metadata predates the virtual-client namespace field. The request
// hot path still performs no database read unless an owner-affinity predicate
// is active and a scheduler snapshot is present.
func (s *OpenAIGatewayService) CodexContinuationCandidateMatches(ctx context.Context, account *domain.Account) bool {
	if codexContinuationSchedulingMatches(ctx, account) {
		return true
	}
	if !codexContinuationSchedulingAffinityActive(ctx) || s == nil || s.schedulerSnapshot == nil || account == nil || !account.IsOpenAIOAuth() {
		return false
	}
	if codexContinuationAccountHasIdentityMetadata(account) {
		return false
	}
	full, err := s.schedulerSnapshot.GetAccount(ctx, account.ID)
	return err == nil && full != nil && codexContinuationSchedulingMatches(ctx, full)
}

func codexContinuationAccountHasIdentityMetadata(account *domain.Account) bool {
	if account == nil {
		return false
	}
	if account.GetExtraString(domain.CodexVirtualClientKeyExtraKey) != "" ||
		account.GetCredential("chatgpt_account_id") != "" ||
		account.GetOpenAIDeviceID() != "" || account.ParentAccountID != nil {
		return true
	}
	for key := range account.Credentials {
		switch key {
		case "model_mapping", "compact_model_mapping", "compact_model_fallbacks", "openai_capabilities",
			"auth_mode", "openai_auth_mode", "api_key", "project_id", "oauth_type", "plan_type":
			continue
		default:
			return true
		}
	}
	return false
}

func codexContinuationSchedulingAffinityActive(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	predicate, _ := ctx.Value(codexContinuationSchedulingAffinityKey{}).(func(*domain.Account) bool)
	return predicate != nil
}

// CodexContinuationSchedulingAffinityActive reports whether this request is
// pinned to a known continuation owner. Handlers use it to avoid converting an
// enforce-mode incremental request into a cross-account recovery replay.
func CodexContinuationSchedulingAffinityActive(ctx context.Context) bool {
	return codexContinuationSchedulingAffinityActive(ctx)
}

// RefreshCodexContinuationSchedulingAccount rehydrates an affinity-constrained
// selection immediately before forwarding. This closes the queue/admission
// race where the account's upstream principal changes after candidate scoring.
func (s *OpenAIGatewayService) RefreshCodexContinuationSchedulingAccount(ctx context.Context, selected *domain.Account) (*domain.Account, error) {
	if !codexContinuationSchedulingAffinityActive(ctx) {
		return selected, nil
	}
	if s == nil || selected == nil || selected.ID <= 0 {
		return nil, fmt.Errorf("%w: Codex continuation account is missing", ErrAccountSchedulingChanged)
	}

	latest := selected
	var err error
	if s.accountRepo != nil {
		latest, err = s.accountRepo.GetByID(ctx, selected.ID)
	} else if s.schedulerSnapshot != nil {
		latest, err = s.schedulerSnapshot.GetAccount(ctx, selected.ID)
	}
	if errors.Is(err, domain.ErrAccountNotFound) {
		return nil, fmt.Errorf("%w: Codex continuation account %d no longer matches its owner", ErrAccountSchedulingChanged, selected.ID)
	}
	if err != nil {
		return nil, fmt.Errorf("refresh Codex continuation account %d: %w", selected.ID, err)
	}
	if latest == nil || !latest.IsSchedulableWithContext(ctx) || !codexContinuationSchedulingMatches(ctx, latest) {
		return nil, fmt.Errorf("%w: Codex continuation account %d no longer matches its owner", ErrAccountSchedulingChanged, selected.ID)
	}
	return latest, nil
}

// CodexContinuationTerminalError is returned directly to the handler. It is
// deliberately not an UpstreamFailoverError: owner-aware scheduling first
// returns to the recorded local account, but it must never replay an incremental
// continuation on a different principal or connection.
type CodexContinuationTerminalError struct {
	HTTPStatus int
	ErrorType  string
	Message    string
	Cause      error
}

func (e *CodexContinuationTerminalError) Error() string {
	if e == nil {
		return "codex continuation rejected"
	}
	if e.Cause != nil {
		return e.Message + ": " + e.Cause.Error()
	}
	return e.Message
}

func (e *CodexContinuationTerminalError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Cause
}

func newCodexContinuationTerminalError(message string, cause error) *CodexContinuationTerminalError {
	return &CodexContinuationTerminalError{
		HTTPStatus: http.StatusConflict,
		ErrorType:  "invalid_request_error",
		Message:    message,
		Cause:      cause,
	}
}

func (s *OpenAIGatewayService) codexContinuationModeForRequest(ctx context.Context, c *gin.Context) appsettings.CodexContinuationMode {
	settings := s.codexSimulationSettingsSnapshot(ctx, c)
	if !settings.Configured() {
		return appsettings.CodexContinuationOff
	}
	return settings.InternalContinuationMode()
}

// WithCodexContinuationSchedulingAffinity constrains account selection for an
// enforce-mode incremental continuation to records representing its recorded
// upstream principal and, when an existing response or process-local connection
// binding is present, its exact local account.
// The constraint is installed before account acquisition, so an expired
// response/session sticky binding cannot make the handler select another
// principal and fail with a preventable 409. Owner values remain wire-compatible
// with older nodes throughout a rolling upgrade.
func (s *OpenAIGatewayService) WithCodexContinuationSchedulingAffinity(
	ctx context.Context,
	c *gin.Context,
	body []byte,
) (context.Context, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	request, ok := codexSimulationRequestStateFromGin(c)
	if !ok || request.settings.InternalContinuationMode() != appsettings.CodexContinuationEnforce {
		return ctx, nil
	}

	classification := gatewayprotocol.ClassifyCodexContinuationBody(body)
	if classification.Kind != gatewayprotocol.CodexContinuationIncremental {
		return ctx, nil
	}
	ownership := s.lookupCodexContinuationOwnership(ctx, request, classification.PreviousResponseID)
	switch ownership.kind {
	case codexContinuationOwnerExternal:
		if classification.ParseErr != nil {
			return ctx, newCodexContinuationTerminalError(
				"Codex continuation body could not be safely sanitized for principal migration",
				classification.ParseErr,
			)
		}
		return ctx, newCodexContinuationTerminalError(
			"Codex incremental continuation cannot migrate to the selected upstream principal",
			nil,
		)
	case codexContinuationOwnerOwned:
		expectedPrincipal := strings.TrimSpace(ownership.principal)
		if expectedPrincipal == "" {
			return ctx, nil
		}
		expectedAccountID := int64(0)
		if stateStore := s.getOpenAIWSStateStore(); stateStore != nil {
			if classification.PreviousResponseID != "" {
				accountID, lookupErr := stateStore.GetResponseAccount(ctx, openaiws.GetOpenAIGroupIDFromContext(c), classification.PreviousResponseID)
				if lookupErr != nil {
					slog.WarnContext(ctx, "failed to resolve Codex continuation response account affinity", "error", lookupErr)
				} else if accountID > 0 {
					expectedAccountID = accountID
				}
			}
			if expectedAccountID <= 0 {
				connID := ""
				if classification.PreviousResponseID != "" {
					connID, _ = stateStore.GetResponseConn(classification.PreviousResponseID)
				}
				if connID == "" {
					connID, _ = stateStore.GetSessionConn(openaiws.GetOpenAIGroupIDFromContext(c), request.root.rootKey)
				}
				expectedAccountID = gatewayprotocol.CodexContinuationAccountIDFromConnID(connID)
			}
		}
		identitySecret := request.settings.IdentitySecret
		affinityCtx := withCodexContinuationSchedulingAffinity(ctx, func(account *domain.Account) bool {
			if account == nil || !account.IsOpenAIOAuth() {
				return false
			}
			if expectedAccountID > 0 && account.ID != expectedAccountID {
				return false
			}
			principal := s.codexSimulationPrincipalForAccountWithSecret(account, identitySecret)
			return principal.key == expectedPrincipal
		})
		if expectedAccountID > 0 {
			affinityCtx = appscheduler.WithSchedulerCandidatePriorityIDs(affinityCtx, []int64{expectedAccountID})
		}
		return affinityCtx, nil
	default:
		return ctx, nil
	}
}

func (s *OpenAIGatewayService) prepareCodexContinuationAttempt(
	ctx context.Context,
	c *gin.Context,
	request *codexSimulationRequestState,
	principal codexSimulationPrincipal,
	body []byte,
) (*codexContinuationAttempt, []byte, error) {
	mode := request.settings.InternalContinuationMode()
	if mode == appsettings.CodexContinuationOff {
		return &codexContinuationAttempt{mode: mode}, body, nil
	}
	classification := gatewayprotocol.ClassifyCodexContinuationBody(body)
	ownership := s.lookupCodexContinuationOwnership(ctx, request, classification.PreviousResponseID)
	attempt := &codexContinuationAttempt{
		mode:           mode,
		classification: classification,
		ownership:      ownership,
	}

	crossPrincipal := ownership.kind == codexContinuationOwnerExternal ||
		(ownership.kind == codexContinuationOwnerOwned && ownership.principal != principal.key)
	hypothetical := "allow"
	if crossPrincipal && classification.Kind == gatewayprotocol.CodexContinuationIncremental {
		hypothetical = "reject_incremental_migration"
	} else if crossPrincipal {
		hypothetical = "sanitize_full_migration"
	} else if ownership.kind == codexContinuationOwnerOwned && ownership.principal == principal.key && classification.Kind == gatewayprotocol.CodexContinuationIncremental {
		hypothetical = "require_exact_connection"
	}
	if mode == appsettings.CodexContinuationShadow {
		slog.DebugContext(ctx, "codex continuation shadow decision",
			"body_kind", classification.Kind,
			"owner_kind", ownership.kind,
			"decision", hypothetical,
			"reason_count", len(classification.Reasons),
		)
		return attempt, body, nil
	}

	if crossPrincipal && classification.ParseErr != nil {
		return attempt, body, newCodexContinuationTerminalError(
			"Codex continuation body could not be safely sanitized for principal migration",
			classification.ParseErr,
		)
	}
	if crossPrincipal && classification.Kind == gatewayprotocol.CodexContinuationIncremental {
		return attempt, body, newCodexContinuationTerminalError(
			"Codex incremental continuation cannot migrate to the selected upstream principal",
			nil,
		)
	}
	if crossPrincipal {
		sanitized, changed, err := SanitizeCodexCrossPrincipalBody(body)
		if err != nil {
			return attempt, body, newCodexContinuationTerminalError(
				"Codex continuation body could not be safely sanitized for principal migration",
				err,
			)
		}
		attempt.sanitized = changed
		body = sanitized
	}
	if ownership.kind == codexContinuationOwnerOwned && ownership.principal == principal.key &&
		classification.Kind == gatewayprotocol.CodexContinuationIncremental {
		attempt.requireExactConnection = true
	}
	return attempt, body, nil
}

func (s *OpenAIGatewayService) lookupCodexContinuationOwnership(
	ctx context.Context,
	request *codexSimulationRequestState,
	previousResponseID string,
) codexContinuationOwnership {
	store := s.getCodexSimulationStateStore()
	if store == nil || request == nil {
		return codexContinuationOwnership{kind: codexContinuationOwnerUnknown}
	}
	if previousResponseID != "" {
		if owner, found := s.readCodexContinuationOwner(ctx, store, s.codexResponseOwnerStateKeyForRequest(request, previousResponseID), request.settings.StateTTL()); found {
			return owner
		}
	}
	if owner, found := s.readCodexContinuationOwner(ctx, store, codexRootOwnerStateKey(request.root.rootKey), request.settings.StateTTL()); found {
		return owner
	}
	return codexContinuationOwnership{kind: codexContinuationOwnerUnknown}
}

func (s *OpenAIGatewayService) readCodexContinuationOwner(
	ctx context.Context,
	store *codexSimulationStateStore,
	key string,
	ttl time.Duration,
) (codexContinuationOwnership, bool) {
	value, found, err := store.getWithTTL(ctx, key, ttl)
	if err != nil {
		slog.WarnContext(ctx, "failed to read Codex continuation owner state", "error", err)
	}
	if !found {
		return codexContinuationOwnership{}, false
	}
	value = strings.TrimSpace(value)
	if value == "external" {
		return codexContinuationOwnership{kind: codexContinuationOwnerExternal}, true
	}
	if principal, ok := strings.CutPrefix(value, "owned:"); ok && principal != "" {
		return codexContinuationOwnership{kind: codexContinuationOwnerOwned, principal: principal}, true
	}
	return codexContinuationOwnership{}, false
}

func codexRootOwnerStateKey(rootKey string) string {
	if rootKey == "" {
		return ""
	}
	return appsettings.CodexSimulationStatePrefix + "owner:root:" + rootKey
}

func (s *OpenAIGatewayService) codexResponseOwnerStateKey(responseID string) string {
	settings := s.codexSimulationSettingsSnapshot(context.Background(), nil)
	return codexResponseOwnerStateKeyWithSecret(settings.IdentitySecret, responseID)
}

func (s *OpenAIGatewayService) codexResponseOwnerStateKeyForRequest(request *codexSimulationRequestState, responseID string) string {
	responseID = strings.TrimSpace(responseID)
	if request == nil || responseID == "" {
		return ""
	}
	return codexResponseOwnerStateKeyWithSecret(request.settings.IdentitySecret, responseID)
}

func codexResponseOwnerStateKeyWithSecret(secret, responseID string) string {
	responseID = strings.TrimSpace(responseID)
	if responseID == "" {
		return ""
	}
	digest := codexSimulationHMAC(secret, "response-owner-key:v1", responseID)
	return appsettings.CodexSimulationStatePrefix + "owner:response:" + hex.EncodeToString(digest[:])
}

// SanitizeCodexCrossPrincipalBody produces a self-contained migration body.
// It never mutates the caller's byte slice.
func SanitizeCodexCrossPrincipalBody(body []byte) ([]byte, bool, error) {
	var decoded map[string]any
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	if err := decoder.Decode(&decoded); err != nil {
		return body, false, fmt.Errorf("decode Codex migration body: %w", err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err == nil {
			err = fmt.Errorf("multiple JSON values")
		}
		return body, false, fmt.Errorf("decode Codex migration body: %w", err)
	}

	changed := false
	for _, key := range []string{"previous_response_id", "turn_state"} {
		if _, exists := decoded[key]; exists {
			delete(decoded, key)
			changed = true
		}
	}
	if metadata, ok := decoded["client_metadata"].(map[string]any); ok {
		for _, key := range []string{"previous_response_id", "turn_state", "x-codex-turn-state"} {
			if _, exists := metadata[key]; exists {
				delete(metadata, key)
				changed = true
			}
		}
	}

	inputValue, hasInput := decoded["input"]
	items := gatewayprotocol.CodexContinuationInputItems(inputValue)
	if hasInput && len(items) > 0 {
		callIDs := make(map[gatewayprotocol.ToolPairKey]struct{})
		outputIDs := make(map[gatewayprotocol.ToolPairKey]struct{})
		for _, item := range items {
			itemMap, ok := item.(map[string]any)
			if !ok || shouldDropCodexAccountBoundItem(itemMap) {
				continue
			}
			itemType := strings.TrimSpace(gatewayprotocol.FirstNonEmptyString(itemMap["type"]))
			callID := strings.TrimSpace(gatewayprotocol.FirstNonEmptyString(itemMap["call_id"]))
			switch {
			case gatewayprotocol.IsCodexToolCallContextItemType(itemType) && callID != "":
				callIDs[gatewayprotocol.ToolPair(itemType, callID)] = struct{}{}
			case gatewayprotocol.IsCodexToolCallOutputItemType(itemType) && callID != "":
				outputIDs[gatewayprotocol.ToolPair(itemType, callID)] = struct{}{}
			}
		}

		completeCalls := make(map[gatewayprotocol.ToolPairKey]struct{})
		for callID := range callIDs {
			if _, ok := outputIDs[callID]; ok {
				completeCalls[callID] = struct{}{}
			}
		}
		provableIDs := make(map[string]struct{})
		for _, item := range items {
			itemMap, ok := item.(map[string]any)
			if !ok || shouldDropCodexAccountBoundItem(itemMap) || !codexMigrationItemHasCompletePair(itemMap, completeCalls) {
				continue
			}
			itemType := strings.TrimSpace(gatewayprotocol.FirstNonEmptyString(itemMap["type"]))
			id := strings.TrimSpace(gatewayprotocol.FirstNonEmptyString(itemMap["id"]))
			if itemType != "item_reference" && id != "" && !isCodexAccountBoundItemID(id) {
				provableIDs[id] = struct{}{}
			}
		}

		filtered := make([]any, 0, len(items))
		for _, item := range items {
			itemMap, ok := item.(map[string]any)
			if !ok {
				filtered = append(filtered, item)
				continue
			}
			if shouldDropCodexAccountBoundItem(itemMap) || !codexMigrationItemHasCompletePair(itemMap, completeCalls) {
				changed = true
				continue
			}
			itemType := strings.TrimSpace(gatewayprotocol.FirstNonEmptyString(itemMap["type"]))
			if itemType == "item_reference" {
				id := strings.TrimSpace(gatewayprotocol.FirstNonEmptyString(itemMap["id"]))
				if _, ok := provableIDs[id]; id == "" || !ok {
					changed = true
					continue
				}
			}
			if id := strings.TrimSpace(gatewayprotocol.FirstNonEmptyString(itemMap["id"])); isCodexAccountBoundItemID(id) {
				delete(itemMap, "id")
				changed = true
			}
			filtered = append(filtered, itemMap)
		}
		if _, wasArray := inputValue.([]any); wasArray {
			decoded["input"] = filtered
		} else if len(filtered) == 1 {
			decoded["input"] = filtered[0]
		} else if len(filtered) == 0 {
			delete(decoded, "input")
		} else {
			decoded["input"] = filtered
		}
	}

	if !changed {
		return body, false, nil
	}
	rebuilt, err := gatewayprotocol.MarshalOpenAIUpstreamJSON(decoded)
	if err != nil {
		return body, false, fmt.Errorf("serialize Codex migration body: %w", err)
	}
	return rebuilt, true, nil
}

func shouldDropCodexAccountBoundItem(item map[string]any) bool {
	if item == nil {
		return false
	}
	itemType := strings.ToLower(strings.TrimSpace(gatewayprotocol.FirstNonEmptyString(item["type"])))
	switch itemType {
	case "compaction", "compaction_summary", "compaction-summary":
		return true
	case "reasoning":
		_, encrypted := item["encrypted_content"]
		return encrypted
	default:
		return false
	}
}

func codexMigrationItemHasCompletePair(item map[string]any, completeCalls map[gatewayprotocol.ToolPairKey]struct{}) bool {
	itemType := strings.TrimSpace(gatewayprotocol.FirstNonEmptyString(item["type"]))
	if !gatewayprotocol.IsCodexToolCallContextItemType(itemType) && !gatewayprotocol.IsCodexToolCallOutputItemType(itemType) {
		return true
	}
	callID := strings.TrimSpace(gatewayprotocol.FirstNonEmptyString(item["call_id"]))
	_, ok := completeCalls[gatewayprotocol.ToolPair(itemType, callID)]
	return callID != "" && ok
}

func isCodexAccountBoundItemID(id string) bool {
	id = strings.ToLower(strings.TrimSpace(id))
	return strings.HasPrefix(id, "rs_") || strings.HasPrefix(id, "msg_") || strings.HasPrefix(id, "fc_")
}

func codexContinuationAttemptFromGin(c *gin.Context) (*codexContinuationAttempt, bool) {
	attempt, ok := codexSimulationAttemptFromGin(c)
	if !ok || attempt.continuation == nil {
		return nil, false
	}
	return attempt.continuation, true
}

func codexContinuationRecoveryForbidden(c *gin.Context) bool {
	attempt, ok := codexContinuationAttemptFromGin(c)
	return ok && attempt.mode == appsettings.CodexContinuationEnforce &&
		attempt.classification.Kind == gatewayprotocol.CodexContinuationIncremental
}

func codexContinuationRequiresExactConnection(c *gin.Context) bool {
	attempt, ok := codexContinuationAttemptFromGin(c)
	return ok && attempt.mode == appsettings.CodexContinuationEnforce && attempt.requireExactConnection
}

func (s *OpenAIGatewayService) codexContinuationPreferredConnection(
	c *gin.Context,
	stateStore ports.OpenAIWSStateStore,
	previousResponseID string,
) string {
	if !codexContinuationRequiresExactConnection(c) || stateStore == nil {
		return ""
	}
	if previousResponseID != "" {
		if connID, ok := stateStore.GetResponseConn(previousResponseID); ok {
			return connID
		}
	}
	attempt, ok := codexSimulationAttemptFromGin(c)
	if !ok || attempt.request == nil {
		return ""
	}
	if connID, found := stateStore.GetSessionConn(openaiws.GetOpenAIGroupIDFromContext(c), attempt.request.root.rootKey); found {
		return connID
	}
	return ""
}

func (s *OpenAIGatewayService) markCodexContinuationExternalOnInvalidEncryptedContent(ctx context.Context, c *gin.Context) {
	attempt, ok := codexSimulationAttemptFromGin(c)
	if !ok || attempt.request == nil || attempt.continuation == nil ||
		attempt.continuation.mode != appsettings.CodexContinuationEnforce ||
		attempt.continuation.ownership.kind != codexContinuationOwnerUnknown {
		return
	}
	store := s.getCodexSimulationStateStore()
	if store == nil {
		return
	}
	if responseID := attempt.continuation.classification.PreviousResponseID; responseID != "" {
		if err := store.setWithTTL(ctx, s.codexResponseOwnerStateKeyForRequest(attempt.request, responseID), "external", attempt.request.settings.StateTTL()); err != nil {
			slog.WarnContext(ctx, "failed to persist Codex external response tombstone", "error", err)
		}
	}
	if err := store.setWithTTL(ctx, codexRootOwnerStateKey(attempt.request.root.rootKey), "external", attempt.request.settings.StateTTL()); err != nil {
		slog.WarnContext(ctx, "failed to persist Codex external root tombstone", "error", err)
	}
}

func (s *OpenAIGatewayService) completeCodexSimulationSuccess(
	ctx context.Context,
	c *gin.Context,
	account *domain.Account,
	responseID string,
	connID string,
) {
	attempt, ok := codexSimulationAttemptFromGin(c)
	if !ok || attempt.request == nil || attempt.principal.key == "" || account == nil || !account.IsOpenAIOAuth() {
		return
	}
	if principal := s.codexSimulationPrincipalForAccountWithSecret(account, attempt.request.settings.IdentitySecret); principal.key != attempt.principal.key {
		return
	}
	store := s.getCodexSimulationStateStore()
	if store == nil {
		return
	}
	if attempt.continuation != nil && attempt.continuation.mode == appsettings.CodexContinuationEnforce {
		ownerValue := "owned:" + attempt.principal.key
		if err := store.setWithTTL(ctx, codexRootOwnerStateKey(attempt.request.root.rootKey), ownerValue, attempt.request.settings.StateTTL()); err != nil {
			slog.WarnContext(ctx, "failed to persist Codex root owner", "error", err)
		}
		if strings.TrimSpace(responseID) != "" {
			if err := store.setWithTTL(ctx, s.codexResponseOwnerStateKeyForRequest(attempt.request, responseID), ownerValue, attempt.request.settings.StateTTL()); err != nil {
				slog.WarnContext(ctx, "failed to persist Codex response owner", "error", err)
			}
		}
	}
	if attempt.fingerprint != nil && attempt.fingerprint.fullSimulation &&
		(gatewayprotocol.InternalIsOpenAIResponsesCompactPath(c) || isOpenAINativeCompactionV2(c)) {
		expectedGeneration := attempt.fingerprint.generation
		nextGeneration := expectedGeneration + 1
		key := codexSimulationGenerationStateKey(attempt.request.root.rootKey, attempt.principal.key)
		if err := store.advanceGenerationWithTTL(ctx, key, expectedGeneration, nextGeneration, attempt.request.settings.StateTTL()); err != nil {
			// A lost acknowledgement can drift window metadata but must not turn a
			// successful upstream response into a client-visible failure.
			slog.WarnContext(ctx, "failed to persist Codex window generation", "error", err)
		}
	}
	if connID != "" && attempt.continuation != nil && attempt.continuation.mode == appsettings.CodexContinuationEnforce {
		wsState := s.getOpenAIWSStateStore()
		if wsState != nil {
			ttl := attempt.request.settings.StateTTL()
			wsState.BindSessionConn(openaiws.GetOpenAIGroupIDFromContext(c), attempt.request.root.rootKey, connID, ttl)
			if responseID != "" {
				wsState.BindResponseConn(responseID, connID, ttl)
			}
		}
	}
}
