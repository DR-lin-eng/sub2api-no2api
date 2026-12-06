package gateway

import (
	"context"
	"strings"
	"sync/atomic"
	"time"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/gin-gonic/gin"
)

type openAIStickyFailoverPreservationContextKey struct{}

var openAIStickyFailoverPreservationKey openAIStickyFailoverPreservationContextKey

// WithOpenAIStickyFailoverPreservation marks a request whose current attempt
// failed with a request-scoped upstream condition (for example capacity shed).
// The next account may serve this attempt, but the original sticky owner should
// remain the binding for later turns once it becomes schedulable again.
func WithOpenAIStickyFailoverPreservation(ctx context.Context) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, openAIStickyFailoverPreservationKey, true)
}

// PreserveOpenAIStickyBindingForFailover returns a context marker only when a
// sticky owner already exists and is the account that just failed. A first
// request with no binding must still bind the account that serves its fallback.
func (s *OpenAIGatewayService) PreserveOpenAIStickyBindingForFailover(ctx context.Context, groupID *int64, sessionHash string, failedAccountID int64) context.Context {
	if s == nil || s.cache == nil || strings.TrimSpace(sessionHash) == "" {
		return ctx
	}
	if ctx == nil {
		ctx = context.Background()
	}
	accountID, err := s.GetStickySessionAccountID(ctx, groupID, sessionHash)
	if err != nil || accountID <= 0 || (failedAccountID > 0 && accountID != failedAccountID) {
		return ctx
	}
	return WithOpenAIStickyFailoverPreservation(ctx)
}

func openAIStickyFailoverPreservationEnabled(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	enabled, _ := ctx.Value(openAIStickyFailoverPreservationKey).(bool)
	return enabled
}

var (
	openAIStickyLegacyReadFallbackTotal atomic.Int64
	openAIStickyLegacyReadFallbackHit   atomic.Int64
	openAIStickyLegacyDualWriteTotal    atomic.Int64
)

func openAIStickyCompatStats() (legacyReadFallbackTotal, legacyReadFallbackHit, legacyDualWriteTotal int64) {
	return openAIStickyLegacyReadFallbackTotal.Load(),
		openAIStickyLegacyReadFallbackHit.Load(),
		openAIStickyLegacyDualWriteTotal.Load()
}

func withOpenAILegacySessionHash(ctx context.Context, legacyHash string) context.Context {
	return withOpenAISessionHashMetadata(ctx, appscheduler.OpenAISessionHashMetadata{LegacyHash: legacyHash})
}

func withOpenAISessionHashMetadata(ctx context.Context, metadata appscheduler.OpenAISessionHashMetadata) context.Context {
	if ctx == nil {
		return nil
	}
	metadata.LegacyHash = strings.TrimSpace(metadata.LegacyHash)
	if metadata.LegacyHash == "" && !metadata.ContentDerived {
		return ctx
	}
	return context.WithValue(ctx, appscheduler.OpenAILegacySessionHashKey, metadata)
}

func openAILegacySessionHashFromContext(ctx context.Context) string {
	return appscheduler.OpenAISessionHashMetadataFromContext(ctx).LegacyHash
}

func openAIContentSessionRequestConcurrent(ctx context.Context) bool {
	metadata := appscheduler.OpenAISessionHashMetadataFromContext(ctx)
	return metadata.ContentDerived && metadata.ContentRequestTracked && metadata.ContentRequestConcurrent
}

func attachOpenAILegacySessionHashToGin(c *gin.Context, legacyHash string) {
	attachOpenAISessionHashMetadataToGin(c, appscheduler.OpenAISessionHashMetadata{LegacyHash: legacyHash})
}

func attachOpenAISessionHashMetadataToGin(c *gin.Context, metadata appscheduler.OpenAISessionHashMetadata) {
	if c == nil || c.Request == nil {
		return
	}
	c.Request = c.Request.WithContext(withOpenAISessionHashMetadata(c.Request.Context(), metadata))
}

func (s *OpenAIGatewayService) openAISessionHashReadOldFallbackEnabled() bool {
	if s == nil || s.cfg == nil {
		return true
	}
	return s.cfg.Gateway.OpenAIWS.SessionHashReadOldFallback
}

func (s *OpenAIGatewayService) openAISessionHashDualWriteOldEnabled() bool {
	if s == nil || s.cfg == nil {
		return true
	}
	return s.cfg.Gateway.OpenAIWS.SessionHashDualWriteOld
}

func (s *OpenAIGatewayService) openAISessionCacheKey(sessionHash string) string {
	normalized := strings.TrimSpace(sessionHash)
	if normalized == "" {
		return ""
	}
	return "openai:" + normalized
}

func (s *OpenAIGatewayService) openAILegacySessionCacheKey(ctx context.Context, sessionHash string) string {
	legacyHash := openAILegacySessionHashFromContext(ctx)
	if legacyHash == "" {
		return ""
	}
	legacyKey := "openai:" + legacyHash
	if legacyKey == s.openAISessionCacheKey(sessionHash) {
		return ""
	}
	return legacyKey
}

func (s *OpenAIGatewayService) openAIStickyLegacyTTL(ttl time.Duration) time.Duration {
	legacyTTL := ttl
	if legacyTTL <= 0 {
		legacyTTL = appsettings.OpenaiStickySessionTTL
	}
	if legacyTTL > 10*time.Minute {
		return 10 * time.Minute
	}
	return legacyTTL
}

func (s *OpenAIGatewayService) GetStickySessionAccountID(ctx context.Context, groupID *int64, sessionHash string) (int64, error) {
	if s == nil || s.cache == nil {
		return 0, nil
	}

	primaryKey := s.openAISessionCacheKey(sessionHash)
	if primaryKey == "" {
		return 0, nil
	}

	accountID, err := s.cache.GetSessionAccountID(ctx, gatewayprotocol.DerefGroupID(groupID), primaryKey)
	if err == nil && accountID > 0 {
		return accountID, nil
	}
	if !s.openAISessionHashReadOldFallbackEnabled() {
		return accountID, err
	}

	legacyKey := s.openAILegacySessionCacheKey(ctx, sessionHash)
	if legacyKey == "" {
		return accountID, err
	}

	openAIStickyLegacyReadFallbackTotal.Add(1)
	legacyAccountID, legacyErr := s.cache.GetSessionAccountID(ctx, gatewayprotocol.DerefGroupID(groupID), legacyKey)
	if legacyErr == nil && legacyAccountID > 0 {
		openAIStickyLegacyReadFallbackHit.Add(1)
		return legacyAccountID, nil
	}
	return accountID, err
}

func (s *OpenAIGatewayService) setStickySessionAccountID(ctx context.Context, groupID *int64, sessionHash string, accountID int64, ttl time.Duration) error {
	if s == nil || s.cache == nil || accountID <= 0 {
		return nil
	}
	primaryKey := s.openAISessionCacheKey(sessionHash)
	if primaryKey == "" {
		return nil
	}

	if err := s.cache.SetSessionAccountID(ctx, gatewayprotocol.DerefGroupID(groupID), primaryKey, accountID, ttl); err != nil {
		return err
	}

	if !s.openAISessionHashDualWriteOldEnabled() {
		return nil
	}
	legacyKey := s.openAILegacySessionCacheKey(ctx, sessionHash)
	if legacyKey == "" {
		return nil
	}
	if err := s.cache.SetSessionAccountID(ctx, gatewayprotocol.DerefGroupID(groupID), legacyKey, accountID, s.openAIStickyLegacyTTL(ttl)); err != nil {
		return err
	}
	openAIStickyLegacyDualWriteTotal.Add(1)
	return nil
}

func (s *OpenAIGatewayService) RefreshStickySessionTTL(ctx context.Context, groupID *int64, sessionHash string, ttl time.Duration) error {
	if s == nil || s.cache == nil {
		return nil
	}
	primaryKey := s.openAISessionCacheKey(sessionHash)
	if primaryKey == "" {
		return nil
	}

	err := s.cache.RefreshSessionTTL(ctx, gatewayprotocol.DerefGroupID(groupID), primaryKey, ttl)
	if !s.openAISessionHashReadOldFallbackEnabled() && !s.openAISessionHashDualWriteOldEnabled() {
		return err
	}

	legacyKey := s.openAILegacySessionCacheKey(ctx, sessionHash)
	if legacyKey != "" {
		_ = s.cache.RefreshSessionTTL(ctx, gatewayprotocol.DerefGroupID(groupID), legacyKey, s.openAIStickyLegacyTTL(ttl))
	}
	return err
}

func (s *OpenAIGatewayService) DeleteStickySessionAccountID(ctx context.Context, groupID *int64, sessionHash string) error {
	if s == nil || s.cache == nil {
		return nil
	}
	primaryKey := s.openAISessionCacheKey(sessionHash)
	if primaryKey == "" {
		return nil
	}

	err := s.cache.DeleteSessionAccountID(ctx, gatewayprotocol.DerefGroupID(groupID), primaryKey)
	if !s.openAISessionHashReadOldFallbackEnabled() && !s.openAISessionHashDualWriteOldEnabled() {
		return err
	}

	legacyKey := s.openAILegacySessionCacheKey(ctx, sessionHash)
	if legacyKey != "" {
		_ = s.cache.DeleteSessionAccountID(ctx, gatewayprotocol.DerefGroupID(groupID), legacyKey)
	}
	return err
}
