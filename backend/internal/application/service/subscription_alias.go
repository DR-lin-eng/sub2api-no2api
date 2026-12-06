package service

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/subscription"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// Compatibility names retain the pre-migration application API.
type AssignSubscriptionInput = domain.AssignSubscriptionInput

type BulkAssignResult = subscription.BulkAssignResult

type BulkAssignSubscriptionInput = subscription.BulkAssignSubscriptionInput

const BulkSubscriptionActionExtend = subscription.BulkSubscriptionActionExtend

type BulkSubscriptionActionInput = subscription.BulkSubscriptionActionInput

type BulkSubscriptionActionItemResult = subscription.BulkSubscriptionActionItemResult

const BulkSubscriptionActionResetQuota = subscription.BulkSubscriptionActionResetQuota

const BulkSubscriptionActionRestore = subscription.BulkSubscriptionActionRestore

type BulkSubscriptionActionResult = subscription.BulkSubscriptionActionResult

const BulkSubscriptionActionRevoke = subscription.BulkSubscriptionActionRevoke

const MaxBulkSubscriptionActions = subscription.MaxBulkSubscriptionActions

var MaxExpiresAt = subscription.MaxExpiresAt

var NewSubscriptionMaintenanceQueue = subscription.NewSubscriptionMaintenanceQueue

var NewSubscriptionService = subscription.NewSubscriptionService

var NewSubscriptionServiceWithClock = subscription.NewSubscriptionServiceWithClock

type SubscriptionMaintenanceQueue = subscription.SubscriptionMaintenanceQueue

type SubscriptionProgress = subscription.SubscriptionProgress

type SubscriptionService = subscription.SubscriptionService

type UsageWindowProgress = subscription.UsageWindowProgress

var NewSubscriptionExpiryService = subscription.NewSubscriptionExpiryService

var ProvideSubscriptionExpiryService = subscription.ProvideSubscriptionExpiryService

type SubscriptionExpiryNotifier = subscription.SubscriptionExpiryNotifier

type SubscriptionExpiryService = subscription.SubscriptionExpiryService
