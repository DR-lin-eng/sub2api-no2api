package service

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/idempotency"
)

// Compatibility names retain the pre-migration application API.
var BuildIdempotencyFingerprint = idempotency.BuildIdempotencyFingerprint

var DefaultIdempotencyConfig = idempotency.DefaultIdempotencyConfig

var DefaultIdempotencyCoordinator = idempotency.DefaultIdempotencyCoordinator

var DefaultSystemOperationIdempotencyTTL = idempotency.DefaultSystemOperationIdempotencyTTL

var DefaultWriteIdempotencyTTL = idempotency.DefaultWriteIdempotencyTTL

var ErrSystemOperationBusy = idempotency.ErrSystemOperationBusy

var GetIdempotencyMetricsSnapshot = idempotency.GetIdempotencyMetricsSnapshot

var HashIdempotencyKey = idempotency.HashIdempotencyKey

type IdempotencyCleanupService = idempotency.IdempotencyCleanupService

type IdempotencyConfig = idempotency.IdempotencyConfig

type IdempotencyCoordinator = idempotency.IdempotencyCoordinator

type IdempotencyExecuteOptions = idempotency.IdempotencyExecuteOptions

type IdempotencyExecuteResult = idempotency.IdempotencyExecuteResult

type IdempotencyMetricsSnapshot = idempotency.IdempotencyMetricsSnapshot

const IdempotencyStatusFailedRetryable = idempotency.IdempotencyStatusFailedRetryable

const IdempotencyStatusProcessing = idempotency.IdempotencyStatusProcessing

const IdempotencyStatusSucceeded = idempotency.IdempotencyStatusSucceeded

var NewIdempotencyCleanupService = idempotency.NewIdempotencyCleanupService

var NewIdempotencyCoordinator = idempotency.NewIdempotencyCoordinator

var NewSystemOperationLockService = idempotency.NewSystemOperationLockService

var NormalizeIdempotencyKey = idempotency.NormalizeIdempotencyKey

var ProvideIdempotencyCleanupService = idempotency.ProvideIdempotencyCleanupService

var ProvideIdempotencyCoordinator = idempotency.ProvideIdempotencyCoordinator

var ProvideSystemOperationLockService = idempotency.ProvideSystemOperationLockService

var RecordIdempotencyStoreUnavailable = idempotency.RecordIdempotencyStoreUnavailable

var RetryAfterSecondsFromError = idempotency.RetryAfterSecondsFromError

var SetDefaultIdempotencyCoordinator = idempotency.SetDefaultIdempotencyCoordinator

type SystemOperationLock = idempotency.SystemOperationLock

type SystemOperationLockService = idempotency.SystemOperationLockService
