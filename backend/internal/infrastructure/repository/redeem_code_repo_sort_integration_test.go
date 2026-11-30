//go:build integration

package repository

import (
	"fmt"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/service"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/pagination"
)

func (s *RedeemCodeRepoSuite) TestListWithFilters_SortByValueAsc() {
	s.Require().NoError(s.repo.Create(s.ctx, &service.RedeemCode{Code: "VALUE-20", Type: service.RedeemTypeBalance, Value: 20, Status: service.StatusUnused}))
	s.Require().NoError(s.repo.Create(s.ctx, &service.RedeemCode{Code: "VALUE-10", Type: service.RedeemTypeBalance, Value: 10, Status: service.StatusUnused}))

	codes, _, err := s.repo.ListWithFilters(s.ctx, pagination.PaginationParams{
		Page:      1,
		PageSize:  10,
		SortBy:    "value",
		SortOrder: "asc",
	}, "", "", "")
	s.Require().NoError(err)
	s.Require().Len(codes, 2)
	s.Require().Equal("VALUE-10", codes[0].Code)
	s.Require().Equal("VALUE-20", codes[1].Code)
}

func (s *RedeemCodeRepoSuite) TestListByUserPaginatedMergesUsageAndLegacyRows() {
	user := s.createUser(uniqueTestValue(s.T(), "histpage") + "@example.com")
	base := time.Date(2025, 2, 1, 12, 0, 0, 0, time.UTC)
	multi, err := s.client.RedeemCode.Create().SetCode("HPAGE-MULTI").SetType(service.RedeemTypeBalance).
		SetStatus(service.StatusUnused).SetValue(5).SetNotes("").SetMaxUses(10).Save(s.ctx)
	s.Require().NoError(err)
	for i := 0; i < 3; i++ {
		_, err = s.client.RedeemCodeUsage.Create().SetRedeemCodeID(multi.ID).SetUserID(user.ID).
			SetValue(float64(i + 1)).SetUsedAt(base.Add(time.Duration(2*i) * time.Hour)).Save(s.ctx)
		s.Require().NoError(err)
	}
	for i := 0; i < 2; i++ {
		_, err = s.client.RedeemCode.Create().SetCode(fmt.Sprintf("HPAGE-LEG-%d", i)).SetType("admin_balance").
			SetStatus(service.StatusUsed).SetValue(float64(10 + i)).SetNotes("").SetUsedBy(user.ID).
			SetUsedAt(base.Add(time.Duration(2*i+1) * time.Hour)).Save(s.ctx)
		s.Require().NoError(err)
	}
	var values []float64
	for page := 1; page <= 3; page++ {
		codes, result, err := s.repo.ListByUserPaginated(s.ctx, user.ID, pagination.PaginationParams{Page: page, PageSize: 2}, "")
		s.Require().NoError(err)
		s.Require().EqualValues(5, result.Total)
		for _, code := range codes {
			values = append(values, code.Value)
		}
	}
	s.Require().Equal([]float64{3, 11, 2, 10, 1}, values)

	codes, result, err := s.repo.ListByUserPaginated(s.ctx, user.ID, pagination.PaginationParams{Page: 1, PageSize: 10}, "admin_balance")
	s.Require().NoError(err)
	s.Require().EqualValues(2, result.Total)
	s.Require().Len(codes, 2)

	codes, result, err = s.repo.ListByUserPaginated(s.ctx, user.ID, pagination.PaginationParams{Page: 9, PageSize: 2}, "")
	s.Require().NoError(err)
	s.Require().EqualValues(5, result.Total)
	s.Require().Empty(codes)
}
