package repository

import (
	"context"
	"encoding/json"
	"strconv"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/service"
)

func schedulerMemoBenchmarkAccounts(count int) []service.Account {
	accounts := schedulerBenchmarkAccounts(count)
	for i := range accounts {
		accounts[i].Credentials = map[string]any{
			"model_mapping":      map[string]any{"gpt-5": "gpt-5-codex", "gpt-5-mini": "gpt-5-mini"},
			"chatgpt_account_id": "acct-" + strconv.Itoa(i),
		}
		accounts[i].Extra = map[string]any{"privacy_mode": "training_off"}
		accounts[i].GroupIDs = []int64{1562}
		accounts[i].AccountGroups = []service.AccountGroup{{AccountID: accounts[i].ID, GroupID: 1562, Priority: 1}}
	}
	return accounts
}

// BenchmarkSchedulerSnapshotDecode isolates metadata decoding: "before" is the
// per-read json.Unmarshal path, "after" is the payload-checked memo copy.
func BenchmarkSchedulerSnapshotDecode(b *testing.B) {
	accounts := schedulerMemoBenchmarkAccounts(schedulerBenchmarkLargeGroupSize)
	payloads := make([]string, len(accounts))
	ids := make([]int64, len(accounts))
	for i := range accounts {
		raw, err := json.Marshal(buildSchedulerMetadataAccount(accounts[i]))
		if err != nil {
			b.Fatal(err)
		}
		payloads[i] = string(raw)
		ids[i] = accounts[i].ID
	}
	b.ReportMetric(float64(len(accounts)), "group_accounts")
	run := func(b *testing.B, memo *schedulerDecodeMemo) {
		out := make([]service.Account, len(payloads))
		if err := memo.decodeInto(out, payloads, ids); err != nil {
			b.Fatal(err)
		}
		b.ReportAllocs()
		b.ResetTimer()
		for range b.N {
			if err := memo.decodeInto(out, payloads, ids); err != nil {
				b.Fatal(err)
			}
		}
	}
	b.Run("before_json_decode", func(b *testing.B) { run(b, nil) })
	b.Run("after_memo_copy", func(b *testing.B) { run(b, newSchedulerDecodeMemo(defaultSchedulerDecodeMemoMaxBytes)) })
}

// BenchmarkSchedulerSnapshotReadMemo measures the full legacy GetSnapshot path
// against miniredis with the decode memo disabled and enabled.
func BenchmarkSchedulerSnapshotReadMemo(b *testing.B) {
	ctx := context.Background()
	cache, cleanup := newSchedulerBenchmarkCache(b)
	defer cleanup()
	bucket := service.SchedulerBucket{GroupID: 1562, Platform: service.PlatformOpenAI, Mode: service.SchedulerModeSingle}
	accounts := schedulerMemoBenchmarkAccounts(schedulerBenchmarkLargeGroupSize)
	token, err := cache.CaptureBucketWriteToken(ctx, bucket)
	if err != nil {
		b.Fatal(err)
	}
	if err := cache.SetSnapshot(ctx, bucket, token, accounts); err != nil {
		b.Fatal(err)
	}
	b.ReportMetric(float64(len(accounts)), "group_accounts")
	run := func(b *testing.B, memo *schedulerDecodeMemo) {
		cache.decodeMemo = memo
		if _, _, err := cache.GetSnapshot(ctx, bucket); err != nil {
			b.Fatal(err)
		}
		b.ReportAllocs()
		b.ResetTimer()
		for range b.N {
			result, hit, err := cache.GetSnapshot(ctx, bucket)
			if err != nil || !hit || len(result) != len(accounts) {
				b.Fatalf("read: count=%d hit=%v err=%v", len(result), hit, err)
			}
		}
	}
	b.Run("before_no_memo", func(b *testing.B) { run(b, nil) })
	b.Run("after_memo", func(b *testing.B) { run(b, newSchedulerDecodeMemo(defaultSchedulerDecodeMemoMaxBytes)) })
}
