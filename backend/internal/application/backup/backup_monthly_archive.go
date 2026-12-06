package backup

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
	"github.com/robfig/cron/v3"
)

// settingKeyBackupArchiveCheckpoint stores the last processed archive date
// (YYYY-MM-DD). It only advances together with the backup records so a date is
// archived once even when the archive record is deleted later.
const settingKeyBackupArchiveCheckpoint = "backup_monthly_archive_checkpoint"

var ErrBackupArchiveDeleteConfirmRequired = infraerrors.Conflict(
	"BACKUP_ARCHIVE_DELETE_CONFIRM_REQUIRED",
	"this backup is a monthly archive; confirm deleting the archived backup explicitly",
)

// BackupMonthlyArchiveConfig marks the first completed scheduled backup on or
// after each selected day of the month as an archive with its own retention.
// Nil or disabled keeps the original single retention pool.
type BackupMonthlyArchiveConfig struct {
	Enabled         bool  `json:"enabled"`
	Days            []int `json:"days"`              // 1..31; days beyond the month end use the last day
	IncludeMonthEnd bool  `json:"include_month_end"` // also archive the last day of every month
	RetainCount     int   `json:"retain_count"`      // 0 = keep archives permanently
}

// BackupMonthlyArchive is persisted on an archived backup record. Archives are
// excluded from ordinary retention and need explicit confirmation to delete.
type BackupMonthlyArchive struct {
	Dates       []string `json:"dates"`        // archive dates covered by this backup
	RetainCount int      `json:"retain_count"` // policy at archive time; 0 is permanent
}

func validateBackupRetention(cfg *BackupScheduleConfig) error {
	if cfg.RetainDays < 0 || cfg.RetainCount < 0 {
		return infraerrors.BadRequest("INVALID_BACKUP_RETENTION", "backup retention must not be negative")
	}
	archive := cfg.MonthlyArchive
	if archive == nil {
		return nil
	}
	if archive.RetainCount < 0 || len(archive.Days) > 31 {
		return infraerrors.BadRequest("INVALID_MONTHLY_ARCHIVE", "invalid archive retention or dates")
	}
	seen := make(map[int]bool, len(archive.Days))
	days := make([]int, 0, len(archive.Days))
	for _, day := range archive.Days {
		if day < 1 || day > 31 {
			return infraerrors.BadRequest("INVALID_MONTHLY_ARCHIVE", "archive dates must be between 1 and 31")
		}
		if !seen[day] {
			days = append(days, day)
			seen[day] = true
		}
	}
	sort.Ints(days)
	archive.Days = days
	if archive.Enabled && len(days) == 0 && !archive.IncludeMonthEnd {
		return infraerrors.BadRequest("INVALID_MONTHLY_ARCHIVE", "select at least one archive date")
	}
	return nil
}

func monthlyArchiveEnabled(schedule *BackupScheduleConfig) bool {
	return schedule != nil && schedule.MonthlyArchive != nil && schedule.MonthlyArchive.Enabled
}

// markMonthlyArchive runs after a scheduled backup completed. The scheduled
// leader lock serializes callers across instances; recordsMu serializes this
// instance's record writers. Dates between the checkpoint and today that are
// due are attached to the record, so a weekly cron still archives a missed day.
func (s *BackupService) markMonthlyArchive(ctx context.Context, backupID string, schedule *BackupScheduleConfig) (*BackupMonthlyArchive, error) {
	if !monthlyArchiveEnabled(schedule) {
		return nil, nil
	}
	cfg := *schedule
	archiveCfg := *schedule.MonthlyArchive
	cfg.MonthlyArchive = &archiveCfg
	if err := validateBackupRetention(&cfg); err != nil {
		return nil, err
	}

	s.recordsMu.Lock()
	defer s.recordsMu.Unlock()

	records, err := s.loadRecordsLocked(ctx)
	if err != nil {
		return nil, err
	}
	idx := -1
	for i := range records {
		if records[i].ID == backupID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return nil, ErrBackupNotFound
	}
	record := &records[idx]
	if record.Status != "completed" || record.TriggeredBy != "scheduled" || record.MonthlyArchive != nil {
		return record.MonthlyArchive, nil
	}
	startedAt, err := time.Parse(time.RFC3339, record.StartedAt)
	if err != nil {
		return nil, fmt.Errorf("parse archive backup start: %w", err)
	}
	startedAt = startedAt.In(backupScheduleLocation(cfg.CronExpr))
	today := startedAt.Format(time.DateOnly)

	checkpoint, err := s.settingRepo.GetValue(ctx, settingKeyBackupArchiveCheckpoint)
	if err != nil && !errors.Is(err, domain.ErrSettingNotFound) {
		return nil, fmt.Errorf("load archive checkpoint: %w", err)
	}
	if checkpoint != "" {
		if _, err := time.Parse(time.DateOnly, checkpoint); err != nil {
			return nil, infraerrors.InternalServer("BACKUP_ARCHIVE_CHECKPOINT_CORRUPT", "archive checkpoint data is corrupted")
		}
		if checkpoint >= today {
			return nil, nil
		}
	}
	var due []string
	for _, month := range monthlyArchiveScanMonths(checkpoint, startedAt) {
		for _, date := range monthlyArchiveDates(month, cfg.MonthlyArchive) {
			if date > checkpoint && date <= today {
				due = append(due, date)
			}
		}
	}
	if len(due) > 0 {
		record.MonthlyArchive = &BackupMonthlyArchive{Dates: due, RetainCount: cfg.MonthlyArchive.RetainCount}
		record.ExpiresAt = ""
	}
	data, err := json.Marshal(records)
	if err != nil {
		return nil, err
	}
	if err := s.settingRepo.SetMultiple(ctx, map[string]string{
		settingKeyBackupRecords:           string(data),
		settingKeyBackupArchiveCheckpoint: today,
	}); err != nil {
		return nil, fmt.Errorf("save monthly archive: %w", err)
	}
	return record.MonthlyArchive, nil
}

func backupScheduleLocation(cronExpr string) *time.Location {
	parser := cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)
	if spec, err := parser.Parse(cronExpr); err == nil {
		if parsed, ok := spec.(*cron.SpecSchedule); ok && parsed.Location != nil {
			return parsed.Location
		}
	}
	return time.Local
}

// monthlyArchiveMaxScanMonths bounds the catch-up scan after a long gap.
const monthlyArchiveMaxScanMonths = 12

// monthlyArchiveScanMonths lists the months from the checkpoint's month through
// at's month, so archive dates missed before a month boundary are still due.
func monthlyArchiveScanMonths(checkpoint string, at time.Time) []time.Time {
	current := time.Date(at.Year(), at.Month(), 1, 0, 0, 0, 0, at.Location())
	first := current
	if cp, err := time.ParseInLocation(time.DateOnly, checkpoint, at.Location()); err == nil {
		first = time.Date(cp.Year(), cp.Month(), 1, 0, 0, 0, 0, at.Location())
	}
	if oldest := current.AddDate(0, -(monthlyArchiveMaxScanMonths - 1), 0); first.Before(oldest) {
		first = oldest
	}
	var months []time.Time
	for m := first; !m.After(current); m = m.AddDate(0, 1, 0) {
		months = append(months, m)
	}
	return months
}

func monthlyArchiveDates(at time.Time, cfg *BackupMonthlyArchiveConfig) []string {
	lastDay := time.Date(at.Year(), at.Month()+1, 0, 0, 0, 0, 0, at.Location()).Day()
	unique := make(map[int]bool, len(cfg.Days)+1)
	for _, day := range cfg.Days {
		unique[min(day, lastDay)] = true
	}
	if cfg.IncludeMonthEnd {
		unique[lastDay] = true
	}
	dates := make([]string, 0, len(unique))
	for day := range unique {
		dates = append(dates, time.Date(at.Year(), at.Month(), day, 0, 0, 0, 0, at.Location()).Format(time.DateOnly))
	}
	sort.Strings(dates)
	return dates
}

// trimBackupRecords bounds the record list (oldest first) by dropping the
// oldest ordinary records first; archive records are never dropped implicitly
// because they still own retained objects, and the newest record is always
// kept so a fresh backup stays restorable when archives fill the limit.
func trimBackupRecords(records []BackupRecord, limit int) []BackupRecord {
	excess := len(records) - limit
	if excess <= 0 {
		return records
	}
	kept := make([]BackupRecord, 0, len(records)-excess)
	for i, record := range records {
		if excess > 0 && i < len(records)-1 && record.MonthlyArchive == nil && record.Status != "running" {
			excess--
			continue
		}
		kept = append(kept, record)
	}
	return kept
}

// backupRetentionPlan splits records (newest first) into delete and keep sets.
// Ordinary backups follow RetainCount/RetainDays; archives follow their own
// pool where a finite limit is refreshed from the enabled rule and 0 keeps
// archives permanently. metadataChanged reports refreshed archive limits.
func backupRetentionPlan(records []BackupRecord, schedule *BackupScheduleConfig, now time.Time) (toDelete, toKeep []BackupRecord, metadataChanged bool) {
	ordinaryCount, archiveCount := 0, 0
	for _, r := range records {
		if r.Status != "completed" || r.RestoreStatus == "running" {
			toKeep = append(toKeep, r)
			continue
		}
		shouldDelete := false
		if r.MonthlyArchive != nil {
			if r.MonthlyArchive.RetainCount > 0 {
				archiveCount++
				if cfg := schedule.MonthlyArchive; cfg != nil && cfg.Enabled && cfg.RetainCount > 0 && cfg.RetainCount != r.MonthlyArchive.RetainCount {
					archive := *r.MonthlyArchive
					archive.RetainCount = cfg.RetainCount
					r.MonthlyArchive = &archive
					metadataChanged = true
				}
				shouldDelete = archiveCount > r.MonthlyArchive.RetainCount
			}
		} else {
			ordinaryCount++
			if schedule.RetainCount > 0 && ordinaryCount > schedule.RetainCount {
				shouldDelete = true
			}
			if schedule.RetainDays > 0 && r.StartedAt != "" {
				startedAt, err := time.Parse(time.RFC3339, r.StartedAt)
				if err == nil && now.Sub(startedAt) > time.Duration(schedule.RetainDays)*24*time.Hour {
					shouldDelete = true
				}
			}
		}
		if shouldDelete {
			toDelete = append(toDelete, r)
		} else {
			toKeep = append(toKeep, r)
		}
	}
	return toDelete, toKeep, metadataChanged
}
