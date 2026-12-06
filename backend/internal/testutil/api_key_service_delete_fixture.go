package testutil

import (
	"context"
	"strings"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/pagination"
)

// apiKeyRepoStub 是 APIKeyRepository 接口的测试桩实现。
// 用于隔离测试 APIKeyService.Delete 方法，避免依赖真实数据库。
//
// 设计说明：
//   - apiKey/getByIDErr: 模拟 GetKeyAndOwnerID 返回的记录与错误
//   - deleteErr: 模拟 Delete 返回的错误
//   - deletedIDs: 记录被调用删除的 API Key ID，用于断言验证
type ApiKeyRepoStub struct {
	ApiKey                 *domain.APIKey  `json:"-" yaml:"-"` // GetKeyAndOwnerID 的返回值
	GetByIDErr             error           `json:"-" yaml:"-"` // GetKeyAndOwnerID 的错误返回值
	DeleteErr              error           `json:"-" yaml:"-"` // Delete 的错误返回值
	updateErr              error           // Update 的错误返回值
	DeletedIDs             []int64         `json:"-" yaml:"-"` // 记录已删除的 API Key ID 列表
	UpdatedKeys            []domain.APIKey `json:"-" yaml:"-"`
	AllowListByUserID      bool            `json:"-" yaml:"-"`
	ListByUserIDKeys       []domain.APIKey `json:"-" yaml:"-"`
	listByUserIDErr        error
	ListByUserIDCalls      []int64 `json:"-" yaml:"-"`
	listByUserIDParams     []pagination.PaginationParams
	listByUserIDFilters    []domain.APIKeyListFilters
	AllowListAllByUserID   bool            `json:"-" yaml:"-"`
	ListAllByUserIDKeys    []domain.APIKey `json:"-" yaml:"-"`
	listAllByUserIDErr     error
	ListAllByUserIDCalls   []int64                                                     `json:"-" yaml:"-"`
	ListAllByUserIDFilters []domain.APIKeyListFilters                                  `json:"-" yaml:"-"`
	InternalUpdateLastUsed func(ctx context.Context, id int64, usedAt time.Time) error `json:"-" yaml:"-"`
	TouchedIDs             []int64                                                     `json:"-" yaml:"-"`
	TouchedUsedAts         []time.Time                                                 `json:"-" yaml:"-"`
}

func (s *ApiKeyRepoStub) Create(ctx context.Context, key *domain.APIKey) error {
	panic("unexpected Create call")
}

func (s *ApiKeyRepoStub) GetByID(ctx context.Context, id int64) (*domain.APIKey, error) {
	if s.GetByIDErr != nil {
		return nil, s.GetByIDErr
	}
	if s.ApiKey != nil {
		clone := *s.ApiKey
		return &clone, nil
	}
	panic("unexpected GetByID call")
}

func (s *ApiKeyRepoStub) GetKeyAndOwnerID(ctx context.Context, id int64) (string, int64, error) {
	if s.GetByIDErr != nil {
		return "", 0, s.GetByIDErr
	}
	if s.ApiKey != nil {
		return s.ApiKey.Key, s.ApiKey.UserID, nil
	}
	return "", 0, domain.ErrAPIKeyNotFound
}

func (s *ApiKeyRepoStub) GetByKey(ctx context.Context, key string) (*domain.APIKey, error) {
	panic("unexpected GetByKey call")
}

func (s *ApiKeyRepoStub) GetByKeyForAuth(ctx context.Context, key string) (*domain.APIKey, error) {
	panic("unexpected GetByKeyForAuth call")
}

func (s *ApiKeyRepoStub) Update(ctx context.Context, key *domain.APIKey, _ domain.APIKeyUpdateFields) error {
	if key != nil {
		s.UpdatedKeys = append(s.UpdatedKeys, *key)
	}
	return s.updateErr
}

// Delete 记录被删除的 API Key ID 并返回预设的错误。
// 通过 deletedIDs 可以验证删除操作是否被正确调用。
func (s *ApiKeyRepoStub) Delete(ctx context.Context, id int64) error {
	s.DeletedIDs = append(s.DeletedIDs, id)
	return s.DeleteErr
}

// DeleteWithAudit 与 Delete 一样记录被删除的 ID,供 service 测试断言。
func (s *ApiKeyRepoStub) DeleteWithAudit(ctx context.Context, id int64) error {
	s.DeletedIDs = append(s.DeletedIDs, id)
	return s.DeleteErr
}

func (s *ApiKeyRepoStub) ListByUserID(ctx context.Context, userID int64, params pagination.PaginationParams, filters domain.APIKeyListFilters) ([]domain.APIKey, *pagination.PaginationResult, error) {
	if !s.AllowListByUserID {
		panic("unexpected ListByUserID call")
	}
	s.ListByUserIDCalls = append(s.ListByUserIDCalls, userID)
	s.listByUserIDParams = append(s.listByUserIDParams, params)
	s.listByUserIDFilters = append(s.listByUserIDFilters, filters)
	if s.listByUserIDErr != nil {
		return nil, nil, s.listByUserIDErr
	}
	keys := append([]domain.APIKey(nil), s.ListByUserIDKeys...)
	return keys, &pagination.PaginationResult{
		Total:    int64(len(keys)),
		Page:     params.Page,
		PageSize: params.PageSize,
		Pages:    1,
	}, nil
}

func (s *ApiKeyRepoStub) ListAllByUserID(ctx context.Context, userID int64, filters domain.APIKeyListFilters) ([]domain.APIKey, error) {
	if !s.AllowListAllByUserID {
		panic("unexpected ListAllByUserID call")
	}
	s.ListAllByUserIDCalls = append(s.ListAllByUserIDCalls, userID)
	s.ListAllByUserIDFilters = append(s.ListAllByUserIDFilters, filters)
	if s.listAllByUserIDErr != nil {
		return nil, s.listAllByUserIDErr
	}
	source := s.ListByUserIDKeys
	if s.ListAllByUserIDKeys != nil {
		source = s.ListAllByUserIDKeys
	}
	return filterAPIKeyStubKeys(userID, source, filters), nil
}

func filterAPIKeyStubKeys(userID int64, keys []domain.APIKey, filters domain.APIKeyListFilters) []domain.APIKey {
	result := make([]domain.APIKey, 0, len(keys))
	search := strings.ToLower(filters.Search)
	for _, key := range keys {
		if key.UserID != userID {
			continue
		}
		if search != "" &&
			!strings.Contains(strings.ToLower(key.Name), search) &&
			!strings.Contains(strings.ToLower(key.Key), search) {
			continue
		}
		if filters.Status != "" && key.Status != filters.Status {
			continue
		}
		if filters.GroupID != nil {
			if *filters.GroupID == 0 {
				if key.GroupID != nil {
					continue
				}
			} else if key.GroupID == nil || *key.GroupID != *filters.GroupID {
				continue
			}
		}
		result = append(result, key)
	}
	return result
}

func (s *ApiKeyRepoStub) VerifyOwnership(ctx context.Context, userID int64, apiKeyIDs []int64) ([]int64, error) {
	panic("unexpected VerifyOwnership call")
}

func (s *ApiKeyRepoStub) CountByUserID(ctx context.Context, userID int64) (int64, error) {
	panic("unexpected CountByUserID call")
}

func (s *ApiKeyRepoStub) ExistsByKey(ctx context.Context, key string) (bool, error) {
	panic("unexpected ExistsByKey call")
}

func (s *ApiKeyRepoStub) ListByGroupID(ctx context.Context, groupID int64, params pagination.PaginationParams) ([]domain.APIKey, *pagination.PaginationResult, error) {
	panic("unexpected ListByGroupID call")
}

func (s *ApiKeyRepoStub) SearchAPIKeys(ctx context.Context, userID int64, keyword string, limit int) ([]domain.APIKey, error) {
	panic("unexpected SearchAPIKeys call")
}

func (s *ApiKeyRepoStub) ClearGroupIDByGroupID(ctx context.Context, groupID int64) (int64, error) {
	panic("unexpected ClearGroupIDByGroupID call")
}

func (s *ApiKeyRepoStub) UpdateGroupIDByUserAndGroup(ctx context.Context, userID, oldGroupID, newGroupID int64) (int64, error) {
	panic("unexpected UpdateGroupIDByUserAndGroup call")
}

func (s *ApiKeyRepoStub) CountByGroupID(ctx context.Context, groupID int64) (int64, error) {
	panic("unexpected CountByGroupID call")
}

func (s *ApiKeyRepoStub) ListKeysByUserID(ctx context.Context, userID int64) ([]string, error) {
	panic("unexpected ListKeysByUserID call")
}

func (s *ApiKeyRepoStub) ListKeysByGroupID(ctx context.Context, groupID int64) ([]string, error) {
	panic("unexpected ListKeysByGroupID call")
}

func (s *ApiKeyRepoStub) IncrementQuotaUsed(ctx context.Context, id int64, amount float64) (float64, error) {
	panic("unexpected IncrementQuotaUsed call")
}

func (s *ApiKeyRepoStub) UpdateLastUsed(ctx context.Context, id int64, usedAt time.Time) error {
	s.TouchedIDs = append(s.TouchedIDs, id)
	s.TouchedUsedAts = append(s.TouchedUsedAts, usedAt)
	if s.InternalUpdateLastUsed != nil {
		return s.InternalUpdateLastUsed(ctx, id, usedAt)
	}
	return nil
}

func (s *ApiKeyRepoStub) IncrementRateLimitUsage(ctx context.Context, id int64, cost float64) error {
	panic("unexpected IncrementRateLimitUsage call")
}

func (s *ApiKeyRepoStub) ResetRateLimitWindows(ctx context.Context, id int64) error {
	panic("unexpected ResetRateLimitWindows call")
}

func (s *ApiKeyRepoStub) GetRateLimitData(ctx context.Context, id int64) (*domain.APIKeyRateLimitData, error) {
	panic("unexpected GetRateLimitData call")
}
