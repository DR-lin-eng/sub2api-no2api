package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/redis/go-redis/v9"
)

const (
	redisSystemLogKey   = "ops:system_logs:recent:v1"
	redisSystemLogIDKey = "ops:system_logs:recent:id:v1"
	redisSystemLogLimit = 500
)

func (s *opsRuntimeCache) AppendRecentLogs(ctx context.Context, inputs []*domain.OpsInsertSystemLogInput) (int, error) {
	if s == nil || s.rdb == nil {
		return 0, fmt.Errorf("redis system log store is not configured")
	}
	validInputs := make([]*domain.OpsInsertSystemLogInput, 0, len(inputs))
	for _, input := range inputs {
		if input != nil {
			validInputs = append(validInputs, input)
		}
	}
	if len(validInputs) == 0 {
		return 0, nil
	}
	lastID, err := s.rdb.IncrBy(ctx, redisSystemLogIDKey, int64(len(validInputs))).Result()
	if err != nil {
		return 0, err
	}
	firstID := lastID - int64(len(validInputs)) + 1
	values := make([]any, 0, len(validInputs))
	for index, input := range validInputs {
		item := &domain.OpsSystemLog{
			ID:              firstID + int64(index),
			CreatedAt:       input.CreatedAt.UTC(),
			Host:            input.Host,
			Level:           input.Level,
			Component:       input.Component,
			Message:         input.Message,
			RequestID:       input.RequestID,
			ClientRequestID: input.ClientRequestID,
			UserID:          input.UserID,
			APIKeyID:        input.APIKeyID,
			AccountID:       input.AccountID,
			Platform:        input.Platform,
			Model:           input.Model,
		}
		if extra := strings.TrimSpace(input.ExtraJSON); extra != "" && extra != "{}" && extra != "null" {
			_ = json.Unmarshal([]byte(extra), &item.Extra)
		}
		raw, err := json.Marshal(item)
		if err != nil {
			return 0, err
		}
		values = append(values, raw)
	}
	_, err = s.rdb.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
		pipe.LPush(ctx, redisSystemLogKey, values...)
		pipe.LTrim(ctx, redisSystemLogKey, 0, redisSystemLogLimit-1)
		return nil
	})
	if err != nil {
		return 0, err
	}
	return len(values), nil
}

// Keep the original encoded value alongside the projection. Removal must
// match that exact list element even when a newer log has arrived since LRANGE.
func (s *opsRuntimeCache) visitRecentLogs(ctx context.Context, visit func(*domain.OpsSystemLog, string)) error {
	items, err := s.rdb.LRange(ctx, redisSystemLogKey, 0, redisSystemLogLimit-1).Result()
	if err != nil {
		return err
	}
	for _, raw := range items {
		var item domain.OpsSystemLog
		if json.Unmarshal([]byte(raw), &item) == nil {
			visit(&item, raw)
		}
	}
	return nil
}

func (s *opsRuntimeCache) RecentLogs(ctx context.Context) ([]*domain.OpsSystemLog, error) {
	var logs []*domain.OpsSystemLog
	err := s.visitRecentLogs(ctx, func(item *domain.OpsSystemLog, _ string) {
		logs = append(logs, item)
	})
	return logs, err
}

func (s *opsRuntimeCache) RemoveRecentLogs(ctx context.Context, matches func(*domain.OpsSystemLog) bool) (int64, error) {
	var toDelete []string
	err := s.visitRecentLogs(ctx, func(item *domain.OpsSystemLog, raw string) {
		if matches(item) {
			toDelete = append(toDelete, raw)
		}
	})
	if err != nil {
		return 0, err
	}
	if len(toDelete) == 0 {
		return 0, nil
	}

	commands := make([]*redis.IntCmd, 0, len(toDelete))
	_, err = s.rdb.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
		for _, raw := range toDelete {
			commands = append(commands, pipe.LRem(ctx, redisSystemLogKey, 1, raw))
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	var deleted int64
	for _, command := range commands {
		deleted += command.Val()
	}
	return deleted, nil
}
