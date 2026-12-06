package testutil

import (
	"context"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/pagination"
)

type RedeemCodeRepoStub struct {
	CodesByCode map[string]*domain.RedeemCode `json:"-" yaml:"-"`
	UseCalls    []struct {
		id     int64
		userID int64
	} `json:"-" yaml:"-"`
	UpdateCalls []*domain.RedeemCode `json:"-" yaml:"-"`
}

func (s *RedeemCodeRepoStub) Create(context.Context, *domain.RedeemCode) error {
	panic("unexpected Create call")
}

func (s *RedeemCodeRepoStub) CreateBatch(context.Context, []domain.RedeemCode) error {
	panic("unexpected CreateBatch call")
}

func (s *RedeemCodeRepoStub) GetByID(context.Context, int64) (*domain.RedeemCode, error) {
	panic("unexpected GetByID call")
}

func (s *RedeemCodeRepoStub) GetByIDs(context.Context, []int64) ([]domain.RedeemCode, error) {
	panic("unexpected GetByIDs call")
}

func (s *RedeemCodeRepoStub) GetByCode(_ context.Context, code string) (*domain.RedeemCode, error) {
	if s.CodesByCode == nil {
		return nil, domain.ErrRedeemCodeNotFound
	}
	redeemCode, ok := s.CodesByCode[code]
	if !ok {
		return nil, domain.ErrRedeemCodeNotFound
	}
	cloned := *redeemCode
	return &cloned, nil
}

func (s *RedeemCodeRepoStub) Update(_ context.Context, code *domain.RedeemCode) error {
	if code == nil {
		return nil
	}
	cloned := *code
	s.UpdateCalls = append(s.UpdateCalls, &cloned)
	if s.CodesByCode == nil {
		s.CodesByCode = make(map[string]*domain.RedeemCode)
	}
	s.CodesByCode[cloned.Code] = &cloned
	return nil
}

func (s *RedeemCodeRepoStub) BatchUpdate(context.Context, []int64, domain.RedeemCodeBatchUpdateFields) (int64, error) {
	panic("unexpected BatchUpdate call")
}

func (s *RedeemCodeRepoStub) Delete(context.Context, int64) error {
	panic("unexpected Delete call")
}

func (s *RedeemCodeRepoStub) Use(_ context.Context, id, userID int64) error {
	for code, redeemCode := range s.CodesByCode {
		if redeemCode.ID != id {
			continue
		}
		now := time.Now().UTC()
		redeemCode.Status = domain.StatusUsed
		redeemCode.UsedBy = &userID
		redeemCode.UsedAt = &now
		s.CodesByCode[code] = redeemCode
		s.UseCalls = append(s.UseCalls, struct {
			id     int64
			userID int64
		}{id: id, userID: userID})
		return nil
	}
	return domain.ErrRedeemCodeNotFound
}

func (s *RedeemCodeRepoStub) List(context.Context, pagination.PaginationParams) ([]domain.RedeemCode, *pagination.PaginationResult, error) {
	panic("unexpected List call")
}

func (s *RedeemCodeRepoStub) ListWithFilters(context.Context, pagination.PaginationParams, string, string, string) ([]domain.RedeemCode, *pagination.PaginationResult, error) {
	panic("unexpected ListWithFilters call")
}

func (s *RedeemCodeRepoStub) ListByUser(context.Context, int64, int) ([]domain.RedeemCode, error) {
	panic("unexpected ListByUser call")
}

func (s *RedeemCodeRepoStub) ListByUserPaginated(context.Context, int64, pagination.PaginationParams, string) ([]domain.RedeemCode, *pagination.PaginationResult, error) {
	panic("unexpected ListByUserPaginated call")
}

func (s *RedeemCodeRepoStub) SumPositiveBalanceByUser(context.Context, int64) (float64, error) {
	panic("unexpected SumPositiveBalanceByUser call")
}
