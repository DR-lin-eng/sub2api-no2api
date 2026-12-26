//go:build integration

package repository

import (
	appadmin "github.com/DR-lin-eng/sub2api-no2api/internal/application/admin"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/service"
)

func (s *GroupRepoSuite) TestImageCountBillingRoundTrip() {
	group := &service.Group{Name: "per-image", Platform: service.PlatformOpenAI, Status: service.StatusActive,
		RateMultiplier: 1, SubscriptionType: service.SubscriptionTypeStandard, AllowImageGeneration: true, ImageCountBilling: true}
	s.Require().NoError(s.repo.Create(s.ctx, group))
	full, err := s.repo.GetByID(s.ctx, group.ID)
	s.Require().NoError(err)
	s.Require().True(full.ImageCountBilling)
	lite, err := s.repo.GetByIDLite(s.ctx, group.ID)
	s.Require().NoError(err)
	s.Require().True(lite.ImageCountBilling)
	full.ImageCountBilling = false
	s.Require().NoError(s.repo.Update(s.ctx, full))
	lite, err = s.repo.GetByIDLite(s.ctx, group.ID)
	s.Require().NoError(err)
	s.Require().False(lite.ImageCountBilling)
}

func (s *GroupRepoSuite) TestImageGenerationGroupRoundTrip() {
	group := &service.Group{Name: "image-generation-group", Platform: service.PlatformMultimodal, Status: service.StatusActive,
		RateMultiplier: 1, SubscriptionType: service.SubscriptionTypeStandard,
		ModelsListConfig: service.GroupModelsListConfig{ImageGenerationGroup: true}}
	s.Require().NoError(s.repo.Create(s.ctx, group))
	loaded, err := s.repo.GetByID(s.ctx, group.ID)
	s.Require().NoError(err)
	s.Require().True(loaded.IsImageGenerationGroup())
	s.Require().Equal(service.PlatformMultimodal, loaded.Platform)
	copy := appadmin.CloneGroupForDuplicate(loaded, "image-group-copy")
	s.Require().NoError(s.repo.Create(s.ctx, copy))
	loadedCopy, err := s.repo.GetByIDLite(s.ctx, copy.ID)
	s.Require().NoError(err)
	s.Require().True(loadedCopy.IsImageGenerationGroup())
	loaded.ModelsListConfig.ImageGenerationGroup = false
	s.Require().NoError(s.repo.Update(s.ctx, loaded))
	loaded, err = s.repo.GetByIDLite(s.ctx, group.ID)
	s.Require().NoError(err)
	s.Require().False(loaded.IsImageGenerationGroup())
}
