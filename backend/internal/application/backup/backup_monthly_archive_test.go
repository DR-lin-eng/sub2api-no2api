//go:build unit

package backup

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func seedBackupRecord(t *testing.T, svc *BackupService, store *mockObjectStore, record BackupRecord) {
	t.Helper()
	record.S3Key = "backups/" + record.ID + ".sql.gz"
	store.objects[record.S3Key] = []byte("x")
	require.NoError(t, svc.saveRecord(context.Background(), &record))
}

func TestValidateBackupRetentionMonthlyArchive(t *testing.T) {
	cfg := &BackupScheduleConfig{MonthlyArchive: &BackupMonthlyArchiveConfig{Enabled: true, Days: []int{15, 1, 15}}}
	require.NoError(t, validateBackupRetention(cfg))
	require.Equal(t, []int{1, 15}, cfg.MonthlyArchive.Days)

	for _, bad := range []*BackupScheduleConfig{
		{RetainDays: -1},
		{MonthlyArchive: &BackupMonthlyArchiveConfig{Enabled: true}},
		{MonthlyArchive: &BackupMonthlyArchiveConfig{Days: []int{32}}},
		{MonthlyArchive: &BackupMonthlyArchiveConfig{RetainCount: -1}},
	} {
		require.Error(t, validateBackupRetention(bad))
	}
	require.NoError(t, validateBackupRetention(&BackupScheduleConfig{MonthlyArchive: &BackupMonthlyArchiveConfig{Enabled: true, IncludeMonthEnd: true}}))
}

func TestMonthlyArchiveDatesClampsToMonthEnd(t *testing.T) {
	at := time.Date(2026, 2, 10, 3, 0, 0, 0, time.UTC)
	dates := monthlyArchiveDates(at, &BackupMonthlyArchiveConfig{Days: []int{1, 30, 31}, IncludeMonthEnd: true})
	require.Equal(t, []string{"2026-02-01", "2026-02-28"}, dates)
}

func TestBackupServiceMarkMonthlyArchiveUsesDurableCheckpoint(t *testing.T) {
	repo := testutil.NewSettingRepositoryStub()
	store := newMockObjectStore()
	svc := newTestBackupService(repo, &mockDumper{}, store)
	ctx := context.Background()
	schedule := &BackupScheduleConfig{CronExpr: "CRON_TZ=UTC 0 2 * * *", MonthlyArchive: &BackupMonthlyArchiveConfig{Enabled: true, Days: []int{1, 5}, RetainCount: 2}}

	seedBackupRecord(t, svc, store, BackupRecord{ID: "d1", Status: "completed", TriggeredBy: "scheduled", StartedAt: "2026-12-01T02:00:00Z", ExpiresAt: "2026-12-15T02:00:00Z"})
	archive, err := svc.markMonthlyArchive(ctx, "d1", schedule)
	require.NoError(t, err)
	require.Equal(t, []string{"2026-12-01"}, archive.Dates)
	require.Equal(t, 2, archive.RetainCount)
	record, err := svc.GetBackupRecord(ctx, "d1")
	require.NoError(t, err)
	require.NotNil(t, record.MonthlyArchive)
	require.Empty(t, record.ExpiresAt)

	// A second backup the same day and a manual backup are not archived.
	seedBackupRecord(t, svc, store, BackupRecord{ID: "d1b", Status: "completed", TriggeredBy: "scheduled", StartedAt: "2026-12-01T14:00:00Z"})
	archive, err = svc.markMonthlyArchive(ctx, "d1b", schedule)
	require.NoError(t, err)
	require.Nil(t, archive)
	seedBackupRecord(t, svc, store, BackupRecord{ID: "m", Status: "completed", TriggeredBy: "manual", StartedAt: "2026-12-06T02:00:00Z"})
	archive, err = svc.markMonthlyArchive(ctx, "m", schedule)
	require.NoError(t, err)
	require.Nil(t, archive)

	// Deleting the archive must not re-archive the consumed date; a later run catches up day 5.
	require.ErrorIs(t, svc.DeleteBackup(ctx, "d1"), ErrBackupArchiveDeleteConfirmRequired)
	require.NoError(t, svc.DeleteArchivedBackup(ctx, "d1"))
	seedBackupRecord(t, svc, store, BackupRecord{ID: "d7", Status: "completed", TriggeredBy: "scheduled", StartedAt: "2026-12-07T02:00:00Z"})
	archive, err = svc.markMonthlyArchive(ctx, "d7", schedule)
	require.NoError(t, err)
	require.Equal(t, []string{"2026-12-05"}, archive.Dates)
	require.Equal(t, "2026-12-07", repo.Data[settingKeyBackupArchiveCheckpoint])

	disabled := &BackupScheduleConfig{CronExpr: schedule.CronExpr}
	archive, err = svc.markMonthlyArchive(ctx, "d1b", disabled)
	require.NoError(t, err)
	require.Nil(t, archive)
}

func TestBackupServiceCleanupKeepsSeparateArchivePool(t *testing.T) {
	repo := testutil.NewSettingRepositoryStub()
	seedS3Config(t, repo)
	store := newMockObjectStore()
	svc := newTestBackupService(repo, &mockDumper{}, store)
	ctx := context.Background()
	now := time.Now().UTC()
	at := func(daysAgo int) string { return now.AddDate(0, 0, -daysAgo).Format(time.RFC3339) }

	for i := 1; i <= 3; i++ {
		seedBackupRecord(t, svc, store, BackupRecord{ID: fmt.Sprintf("o%d", i), Status: "completed", StartedAt: at(i)})
	}
	seedBackupRecord(t, svc, store, BackupRecord{ID: "a-old", Status: "completed", StartedAt: at(90), MonthlyArchive: &BackupMonthlyArchive{Dates: []string{"x"}, RetainCount: 5}})
	seedBackupRecord(t, svc, store, BackupRecord{ID: "a-mid", Status: "completed", StartedAt: at(60), MonthlyArchive: &BackupMonthlyArchive{Dates: []string{"y"}, RetainCount: 5}})
	seedBackupRecord(t, svc, store, BackupRecord{ID: "a-new", Status: "completed", StartedAt: at(30), MonthlyArchive: &BackupMonthlyArchive{Dates: []string{"z"}, RetainCount: 5}})
	seedBackupRecord(t, svc, store, BackupRecord{ID: "a-perm", Status: "completed", StartedAt: at(400), MonthlyArchive: &BackupMonthlyArchive{Dates: []string{"p"}}})

	schedule := &BackupScheduleConfig{RetainDays: 14, RetainCount: 1, MonthlyArchive: &BackupMonthlyArchiveConfig{Enabled: true, Days: []int{1}, RetainCount: 2}}
	require.NoError(t, svc.cleanupOldBackups(ctx, schedule))

	records, err := svc.ListBackups(ctx)
	require.NoError(t, err)
	ids := make([]string, 0, len(records))
	for _, r := range records {
		ids = append(ids, r.ID)
		if r.MonthlyArchive != nil && r.MonthlyArchive.RetainCount > 0 {
			require.Equal(t, 2, r.MonthlyArchive.RetainCount, "finite archive pool follows the enabled rule")
		}
	}
	require.ElementsMatch(t, []string{"o1", "a-new", "a-mid", "a-perm"}, ids)

	// Without monthly archive config the original single-pool behavior applies to ordinary records only.
	require.NoError(t, svc.cleanupOldBackups(ctx, &BackupScheduleConfig{RetainCount: 1}))
	records, err = svc.ListBackups(ctx)
	require.NoError(t, err)
	require.Len(t, records, 4)
}

func TestTrimBackupRecordsKeepsArchives(t *testing.T) {
	records := []BackupRecord{
		{ID: "a", MonthlyArchive: &BackupMonthlyArchive{}},
		{ID: "b"},
		{ID: "c", Status: "running"},
		{ID: "d"},
		{ID: "e"},
	}
	trimmed := trimBackupRecords(records, 3)
	ids := []string{}
	for _, r := range trimmed {
		ids = append(ids, r.ID)
	}
	require.Equal(t, []string{"a", "c", "e"}, ids)
}

func BenchmarkBackupRetentionPlan(b *testing.B) {
	now := time.Now().UTC()
	records := make([]BackupRecord, maxBackupRecords)
	for i := range records {
		records[i] = BackupRecord{ID: fmt.Sprint(i), Status: "completed", StartedAt: now.Add(-time.Duration(i) * time.Hour).Format(time.RFC3339)}
		if i%10 == 0 {
			records[i].MonthlyArchive = &BackupMonthlyArchive{RetainCount: 3}
		}
	}
	schedule := &BackupScheduleConfig{RetainDays: 2, RetainCount: 10, MonthlyArchive: &BackupMonthlyArchiveConfig{Enabled: true, Days: []int{1}, RetainCount: 5}}
	b.ReportAllocs()
	for b.Loop() {
		_, _, _ = backupRetentionPlan(records, schedule, now)
	}
}

func TestBackupServiceMarkMonthlyArchiveCatchesUpPreviousMonthEnd(t *testing.T) {
	repo := testutil.NewSettingRepositoryStub()
	store := newMockObjectStore()
	svc := newTestBackupService(repo, &mockDumper{}, store)
	ctx := context.Background()
	schedule := &BackupScheduleConfig{CronExpr: "CRON_TZ=UTC 0 2 * * *", MonthlyArchive: &BackupMonthlyArchiveConfig{Enabled: true, IncludeMonthEnd: true, RetainCount: 2}}
	repo.Data[settingKeyBackupArchiveCheckpoint] = "2026-11-29"

	seedBackupRecord(t, svc, store, BackupRecord{ID: "dec2", Status: "completed", TriggeredBy: "scheduled", StartedAt: "2026-12-02T02:00:00Z"})
	archive, err := svc.markMonthlyArchive(ctx, "dec2", schedule)
	require.NoError(t, err)
	require.NotNil(t, archive)
	require.Equal(t, []string{"2026-11-30"}, archive.Dates)
	require.Equal(t, "2026-12-02", repo.Data[settingKeyBackupArchiveCheckpoint])
}

func TestTrimBackupRecordsKeepsNewestWhenArchivesFillLimit(t *testing.T) {
	records := []BackupRecord{
		{ID: "a1", MonthlyArchive: &BackupMonthlyArchive{}},
		{ID: "a2", MonthlyArchive: &BackupMonthlyArchive{}},
		{ID: "new"},
	}
	trimmed := trimBackupRecords(records, 2)
	require.Len(t, trimmed, 3)
	require.Equal(t, "new", trimmed[2].ID)
}

func TestUpdateScheduleEnablingArchiveSkipsEarlierDates(t *testing.T) {
	repo := testutil.NewSettingRepositoryStub()
	svc := newTestBackupService(repo, &mockDumper{}, newMockObjectStore())
	ctx := context.Background()
	repo.Data[settingKeyBackupArchiveCheckpoint] = "2020-01-01"
	cfg := BackupScheduleConfig{CronExpr: "CRON_TZ=UTC 0 2 * * *", MonthlyArchive: &BackupMonthlyArchiveConfig{Enabled: true, IncludeMonthEnd: true, RetainCount: 1}}

	_, err := svc.UpdateSchedule(ctx, cfg)
	require.NoError(t, err)
	yesterday := time.Now().UTC().AddDate(0, 0, -1).Format(time.DateOnly)
	require.Equal(t, yesterday, repo.Data[settingKeyBackupArchiveCheckpoint])

	// Saving again while already enabled keeps the checkpoint.
	repo.Data[settingKeyBackupArchiveCheckpoint] = "2020-01-02"
	_, err = svc.UpdateSchedule(ctx, cfg)
	require.NoError(t, err)
	require.Equal(t, "2020-01-02", repo.Data[settingKeyBackupArchiveCheckpoint])

	// Re-enabling after a non-archive backup today keeps today eligible.
	today := time.Now().UTC().Format(time.DateOnly)
	repo.Data[settingKeyBackupArchiveCheckpoint] = today
	_, err = svc.UpdateSchedule(ctx, BackupScheduleConfig{CronExpr: cfg.CronExpr})
	require.NoError(t, err)
	_, err = svc.UpdateSchedule(ctx, cfg)
	require.NoError(t, err)
	require.Equal(t, yesterday, repo.Data[settingKeyBackupArchiveCheckpoint])

	// Re-enabling after today was archived never reopens today.
	store := newMockObjectStore()
	seedBackupRecord(t, svc, store, BackupRecord{ID: "today", Status: "completed", TriggeredBy: "scheduled", StartedAt: time.Now().UTC().Format(time.RFC3339), MonthlyArchive: &BackupMonthlyArchive{Dates: []string{today}, RetainCount: 1}})
	_, err = svc.UpdateSchedule(ctx, BackupScheduleConfig{CronExpr: cfg.CronExpr})
	require.NoError(t, err)
	_, err = svc.UpdateSchedule(ctx, cfg)
	require.NoError(t, err)
	require.Equal(t, today, repo.Data[settingKeyBackupArchiveCheckpoint])
}
