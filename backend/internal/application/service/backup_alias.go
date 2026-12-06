package service

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/backup"
)

// Compatibility names retain the pre-migration application API.
type BackupDownloadPart = backup.BackupDownloadPart

type BackupDownloadResponse = backup.BackupDownloadResponse

type BackupMonthlyArchive = backup.BackupMonthlyArchive

type BackupMonthlyArchiveConfig = backup.BackupMonthlyArchiveConfig

type BackupObjectStore = backup.BackupObjectStore

type BackupObjectStoreFactory = backup.BackupObjectStoreFactory

type BackupPart = backup.BackupPart

type BackupRecord = backup.BackupRecord

type BackupS3Config = backup.BackupS3Config

type BackupScheduleConfig = backup.BackupScheduleConfig

type BackupService = backup.BackupService

type DBDumper = backup.DBDumper

var ErrBackupArchiveDeleteConfirmRequired = backup.ErrBackupArchiveDeleteConfirmRequired

var ErrBackupInProgress = backup.ErrBackupInProgress

var ErrBackupNotFound = backup.ErrBackupNotFound

var ErrBackupRecordsCorrupt = backup.ErrBackupRecordsCorrupt

var ErrBackupS3ConfigCorrupt = backup.ErrBackupS3ConfigCorrupt

var ErrBackupS3NotConfigured = backup.ErrBackupS3NotConfigured

var ErrRestoreInProgress = backup.ErrRestoreInProgress

var ErrSecretEncryptionKeyNotConfigured = backup.ErrSecretEncryptionKeyNotConfigured

var NewBackupService = backup.NewBackupService

var ProvideBackupService = backup.ProvideBackupService
