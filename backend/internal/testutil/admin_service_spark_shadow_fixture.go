package testutil

import (
	"context"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/pagination"
)

// sparkShadowRepoStub 是 AccountRepository 的内存测试桩，
// 专为 CreateShadow 单元测试设计。
// 嵌入 mockAccountRepoForGemini（由 gemini_multiplatform_test.go 提供所有 stub 方法），
// 并覆盖测试所需的核心方法。
type SparkShadowRepoStub struct {
	MockAccountRepoForGemini
	NextID   int64                     `json:"-" yaml:"-"`
	Accounts map[int64]*domain.Account `json:"-" yaml:"-"`
	GroupsOf map[int64][]int64         `json:"-" yaml:"-"` // accountID → []groupIDs
}

func NewSparkShadowRepoStub() *SparkShadowRepoStub {
	return &SparkShadowRepoStub{
		NextID:   0,
		Accounts: make(map[int64]*domain.Account),
		GroupsOf: make(map[int64][]int64),
		MockAccountRepoForGemini: MockAccountRepoForGemini{
			AccountsByID: make(map[int64]*domain.Account),
		},
	}
}

func (s *SparkShadowRepoStub) Create(_ context.Context, account *domain.Account) error {
	s.NextID++
	account.ID = s.NextID
	cp := *account
	s.Accounts[account.ID] = &cp
	s.AccountsByID[account.ID] = &cp
	return nil
}

func (s *SparkShadowRepoStub) GetByID(_ context.Context, id int64) (*domain.Account, error) {
	acc, ok := s.Accounts[id]
	if !ok {
		return nil, domain.ErrAccountNotFound
	}
	return acc, nil
}

func (s *SparkShadowRepoStub) ListShadowsByParent(_ context.Context, parentID int64) ([]*domain.Account, error) {
	var result []*domain.Account
	for _, acc := range s.Accounts {
		if acc.ParentAccountID != nil && *acc.ParentAccountID == parentID && acc.QuotaDimension == domain.QuotaDimensionSpark {
			cp := *acc
			result = append(result, &cp)
		}
	}
	return result, nil
}

func (s *SparkShadowRepoStub) BindGroups(_ context.Context, accountID int64, groupIDs []int64) error {
	s.GroupsOf[accountID] = append(s.GroupsOf[accountID], groupIDs...)
	return nil
}

func (s *SparkShadowRepoStub) ListSchedulableByGroupID(_ context.Context, groupID int64) ([]domain.Account, error) {
	var result []domain.Account
	for accID, groups := range s.GroupsOf {
		for _, gid := range groups {
			if gid == groupID {
				if acc, ok := s.Accounts[accID]; ok {
					result = append(result, *acc)
				}
				break
			}
		}
	}
	return result, nil
}

// ── 追加 stub（AccountRepository に必要な残りのメソッド）──────────────────
func (s *SparkShadowRepoStub) ExistsByID(_ context.Context, id int64) (bool, error) {
	_, ok := s.Accounts[id]
	return ok, nil
}

func (s *SparkShadowRepoStub) Update(_ context.Context, account *domain.Account) error {
	if _, ok := s.Accounts[account.ID]; !ok {
		return domain.ErrAccountNotFound
	}
	cp := *account
	s.Accounts[account.ID] = &cp
	s.AccountsByID[account.ID] = &cp
	return nil
}

func (s *SparkShadowRepoStub) Delete(_ context.Context, id int64) error {
	delete(s.Accounts, id)
	delete(s.AccountsByID, id)
	return nil
}

func (s *SparkShadowRepoStub) BatchUpdateLastUsed(_ context.Context, _ map[int64]time.Time) error {
	return nil
}

func (s *SparkShadowRepoStub) ListByGroup(_ context.Context, _ int64) ([]domain.Account, error) {
	return nil, nil
}

func (s *SparkShadowRepoStub) ListWithFilters(_ context.Context, _ pagination.PaginationParams, _, _, _, _ string, _ int64, _ string) ([]domain.Account, *pagination.PaginationResult, error) {
	return nil, nil, nil
}
