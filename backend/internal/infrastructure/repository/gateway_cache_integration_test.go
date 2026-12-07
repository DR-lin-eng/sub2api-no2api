//go:build integration

package repository

import (
	"errors"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/service"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"
)

type GatewayCacheSuite struct {
	IntegrationRedisSuite
	cache service.GatewayCache
}

func (s *GatewayCacheSuite) SetupTest() {
	s.IntegrationRedisSuite.SetupTest()
	s.cache = NewGatewayCache(s.rdb)
}

func (s *GatewayCacheSuite) TestGetSessionAccountID_Missing() {
	_, err := s.cache.GetSessionAccountID(s.ctx, 1, "nonexistent")
	require.ErrorIs(s.T(), err, service.ErrStickySessionNotFound, "expected service sentinel for missing session")
}

func (s *GatewayCacheSuite) TestSetAndGetSessionAccountID() {
	sessionID := "s1"
	accountID := int64(99)
	groupID := int64(1)
	sessionTTL := 1 * time.Minute

	require.NoError(s.T(), s.cache.SetSessionAccountID(s.ctx, groupID, sessionID, accountID, sessionTTL), "SetSessionAccountID")

	sid, err := s.cache.GetSessionAccountID(s.ctx, groupID, sessionID)
	require.NoError(s.T(), err, "GetSessionAccountID")
	require.Equal(s.T(), accountID, sid, "session id mismatch")
}

func (s *GatewayCacheSuite) TestSessionAccountID_TTL() {
	sessionID := "s2"
	accountID := int64(100)
	groupID := int64(1)
	sessionTTL := 1 * time.Minute

	require.NoError(s.T(), s.cache.SetSessionAccountID(s.ctx, groupID, sessionID, accountID, sessionTTL), "SetSessionAccountID")

	sessionKey := buildSessionKey(groupID, sessionID)
	ttl, err := s.rdb.TTL(s.ctx, sessionKey).Result()
	require.NoError(s.T(), err, "TTL sessionKey after Set")
	s.AssertTTLWithin(ttl, 1*time.Second, sessionTTL)
}

func (s *GatewayCacheSuite) TestRefreshSessionTTL() {
	sessionID := "s3"
	accountID := int64(101)
	groupID := int64(1)
	initialTTL := 1 * time.Minute
	refreshTTL := 3 * time.Minute

	require.NoError(s.T(), s.cache.SetSessionAccountID(s.ctx, groupID, sessionID, accountID, initialTTL), "SetSessionAccountID")

	require.NoError(s.T(), s.cache.RefreshSessionTTL(s.ctx, groupID, sessionID, refreshTTL), "RefreshSessionTTL")

	sessionKey := buildSessionKey(groupID, sessionID)
	ttl, err := s.rdb.TTL(s.ctx, sessionKey).Result()
	require.NoError(s.T(), err, "TTL after Refresh")
	s.AssertTTLWithin(ttl, 1*time.Second, refreshTTL)
}

func (s *GatewayCacheSuite) TestRefreshSessionTTL_MissingKey() {
	// RefreshSessionTTL on a missing key should not error (no-op)
	err := s.cache.RefreshSessionTTL(s.ctx, 1, "missing-session", 1*time.Minute)
	require.NoError(s.T(), err, "RefreshSessionTTL on missing key should not error")
}

func (s *GatewayCacheSuite) TestDeleteSessionAccountID() {
	sessionID := "openai:s4"
	accountID := int64(102)
	groupID := int64(1)
	sessionTTL := 1 * time.Minute

	require.NoError(s.T(), s.cache.SetSessionAccountID(s.ctx, groupID, sessionID, accountID, sessionTTL), "SetSessionAccountID")
	require.NoError(s.T(), s.cache.DeleteSessionAccountID(s.ctx, groupID, sessionID), "DeleteSessionAccountID")

	_, err := s.cache.GetSessionAccountID(s.ctx, groupID, sessionID)
	require.ErrorIs(s.T(), err, service.ErrStickySessionNotFound, "expected service sentinel after delete")
}

func (s *GatewayCacheSuite) TestOpenAIWSSharedState() {
	shared, ok := s.cache.(service.OpenAIWSSharedStateCache)
	require.True(s.T(), ok)

	key := "turn:v1:1:test"
	ttl := time.Minute
	require.NoError(s.T(), shared.SetOpenAIWSState(s.ctx, key, "turn-state", ttl))

	value, found, err := shared.GetOpenAIWSState(s.ctx, key)
	require.NoError(s.T(), err)
	require.True(s.T(), found)
	require.Equal(s.T(), "turn-state", value)

	redisTTL, err := s.rdb.TTL(s.ctx, buildOpenAIWSSharedStateKey(key)).Result()
	require.NoError(s.T(), err)
	s.AssertTTLWithin(redisTTL, time.Second, ttl)

	require.NoError(s.T(), shared.DeleteOpenAIWSState(s.ctx, key))
	_, found, err = shared.GetOpenAIWSState(s.ctx, key)
	require.NoError(s.T(), err)
	require.False(s.T(), found)
}

func (s *GatewayCacheSuite) TestGeminiResponsesStateSharedAcrossInstancesAndExpires() {
	first := &gatewayCache{rdb: s.rdb}
	second := &gatewayCache{rdb: s.rdb}
	payload := []byte(`{"user_id":7,"api_key_id":11,"items":[{"role":"user","content":"hello"}]}`)
	const responseID = "resp_shared_gemini"
	require.NoError(s.T(), first.SetGeminiResponsesState(s.ctx, responseID, payload, 0))
	got, err := second.GetGeminiResponsesState(s.ctx, responseID)
	require.NoError(s.T(), err)
	require.Equal(s.T(), payload, got)
	ttl, err := s.rdb.TTL(s.ctx, geminiResponsesStatePrefix+responseID).Result()
	require.NoError(s.T(), err)
	s.AssertTTLWithin(ttl, 23*time.Hour, 24*time.Hour)
	// Expire at the server so this check does not depend on timer scheduling.
	require.NoError(s.T(), s.rdb.PExpire(s.ctx, geminiResponsesStatePrefix+responseID, -time.Second).Err())
	_, err = second.GetGeminiResponsesState(s.ctx, responseID)
	require.ErrorIs(s.T(), err, ports.ErrGeminiResponsesStateNotFound)
}

func (s *GatewayCacheSuite) TestOpenAIWSGenerationAdvanceIsAtomicAndIdempotent() {
	shared, ok := s.cache.(service.OpenAIWSAtomicGenerationCache)
	require.True(s.T(), ok)
	key := "generation:test:atomic"
	ttl := time.Minute

	value, err := shared.AdvanceOpenAIWSGeneration(s.ctx, key, 0, 1, ttl)
	require.NoError(s.T(), err)
	require.Equal(s.T(), uint64(1), value)

	value, err = shared.AdvanceOpenAIWSGeneration(s.ctx, key, 0, 1, ttl)
	require.NoError(s.T(), err)
	require.Equal(s.T(), uint64(1), value, "replaying one Compact completion must not advance twice")

	value, err = shared.AdvanceOpenAIWSGeneration(s.ctx, key, 1, 2, ttl)
	require.NoError(s.T(), err)
	require.Equal(s.T(), uint64(2), value)

	value, err = shared.AdvanceOpenAIWSGeneration(s.ctx, key, 0, 1, ttl)
	require.NoError(s.T(), err)
	require.Equal(s.T(), uint64(2), value, "stale completion must not move generation backwards")
}

func (s *GatewayCacheSuite) TestGetSessionAccountID_CorruptedValue() {
	sessionID := "corrupted"
	groupID := int64(1)
	sessionKey := buildSessionKey(groupID, sessionID)

	// Set a non-integer value
	require.NoError(s.T(), s.rdb.Set(s.ctx, sessionKey, "not-a-number", 1*time.Minute).Err(), "Set invalid value")

	_, err := s.cache.GetSessionAccountID(s.ctx, groupID, sessionID)
	require.Error(s.T(), err, "expected error for corrupted value")
	require.False(s.T(), errors.Is(err, redis.Nil), "expected parsing error, not redis.Nil")
}

func TestGatewayCacheSuite(t *testing.T) {
	suite.Run(t, new(GatewayCacheSuite))
}
