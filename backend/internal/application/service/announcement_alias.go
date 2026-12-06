package service

import (
	appannouncement "github.com/DR-lin-eng/sub2api-no2api/internal/application/announcement"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// Compatibility names retain the pre-migration application API.
type AnnouncementService = appannouncement.AnnouncementService

type AnnouncementUserReadStatus = appannouncement.AnnouncementUserReadStatus

type CreateAnnouncementInput = appannouncement.CreateAnnouncementInput

var ErrAnnouncementContentRequired = appannouncement.ErrAnnouncementContentRequired

var ErrAnnouncementInvalidNotifyMode = appannouncement.ErrAnnouncementInvalidNotifyMode

var ErrAnnouncementInvalidSchedule = appannouncement.ErrAnnouncementInvalidSchedule

var ErrAnnouncementInvalidStatus = appannouncement.ErrAnnouncementInvalidStatus

var ErrAnnouncementInvalidTarget = appannouncement.ErrAnnouncementInvalidTarget

var ErrAnnouncementInvalidTitle = appannouncement.ErrAnnouncementInvalidTitle

var ErrAnnouncementNilInput = appannouncement.ErrAnnouncementNilInput

var ErrAnnouncementNotFound = appannouncement.ErrAnnouncementNotFound

var NewAnnouncementService = appannouncement.NewAnnouncementService

type UpdateAnnouncementInput = appannouncement.UpdateAnnouncementInput

type UserAnnouncement = appannouncement.UserAnnouncement

const (
	AnnouncementStatusDraft    = domain.AnnouncementStatusDraft
	AnnouncementStatusActive   = domain.AnnouncementStatusActive
	AnnouncementStatusArchived = domain.AnnouncementStatusArchived
)

const (
	AnnouncementNotifyModeSilent = domain.AnnouncementNotifyModeSilent
	AnnouncementNotifyModePopup  = domain.AnnouncementNotifyModePopup
)

const (
	AnnouncementConditionTypeSubscription = domain.AnnouncementConditionTypeSubscription
	AnnouncementConditionTypeBalance      = domain.AnnouncementConditionTypeBalance
)

const (
	AnnouncementOperatorIn  = domain.AnnouncementOperatorIn
	AnnouncementOperatorGT  = domain.AnnouncementOperatorGT
	AnnouncementOperatorGTE = domain.AnnouncementOperatorGTE
	AnnouncementOperatorLT  = domain.AnnouncementOperatorLT
	AnnouncementOperatorLTE = domain.AnnouncementOperatorLTE
	AnnouncementOperatorEQ  = domain.AnnouncementOperatorEQ
)

type AnnouncementTargeting = domain.AnnouncementTargeting

type AnnouncementConditionGroup = domain.AnnouncementConditionGroup

type AnnouncementCondition = domain.AnnouncementCondition

type Announcement = domain.Announcement
