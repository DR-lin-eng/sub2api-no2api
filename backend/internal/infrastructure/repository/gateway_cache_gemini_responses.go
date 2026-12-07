package repository

import (
	"context"
	"errors"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/redis/go-redis/v9"
	"strings"
	"time"
)

func (c *gatewayCache) SetGeminiResponsesState(ctx context.Context, responseID string, payload []byte, ttl time.Duration) error {
	if c == nil || c.rdb == nil {
		return errors.New("gateway cache unavailable")
	}
	responseID = strings.TrimSpace(responseID)
	if responseID == "" || len(payload) == 0 {
		return nil
	}
	if ttl <= 0 {
		ttl = geminiResponsesStateDefaultTTL
	}
	return c.rdb.Set(ctx, geminiResponsesStatePrefix+responseID, payload, ttl).Err()
}

func (c *gatewayCache) GetGeminiResponsesState(ctx context.Context, responseID string) ([]byte, error) {
	if c == nil || c.rdb == nil {
		return nil, errors.New("gateway cache unavailable")
	}
	responseID = strings.TrimSpace(responseID)
	if responseID == "" {
		return nil, ports.ErrGeminiResponsesStateNotFound
	}
	val, err := c.rdb.Get(ctx, geminiResponsesStatePrefix+responseID).Bytes()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return nil, ports.ErrGeminiResponsesStateNotFound
		}
		return nil, err
	}
	return val, nil
}

const geminiResponsesStateDefaultTTL = 24 * time.Hour
const geminiResponsesStatePrefix = "gemini:responses:state:"
