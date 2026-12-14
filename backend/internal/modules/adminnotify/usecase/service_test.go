package usecase

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	notify "github.com/DR-lin-eng/sub2api-no2api/internal/modules/adminnotify"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/stretchr/testify/require"
)

type testSettings struct {
	ports.SettingRepository
	raw         string
	monitorFlag string
	err         error
}

func (s *testSettings) GetValue(context.Context, string) (string, error) {
	if s.err != nil {
		return "", s.err
	}
	if s.raw == "" {
		return "", domain.ErrSettingNotFound
	}
	return s.raw, nil
}
func (s *testSettings) Set(_ context.Context, _ string, value string) error {
	s.raw = value
	return nil
}
func (s *testSettings) GetMultiple(context.Context, []string) (map[string]string, error) {
	return map[string]string{domain.SettingKeyChannelMonitorEnabled: s.monitorFlag}, nil
}

type testCipher struct{}

func (testCipher) Encrypt(v string) (string, error) {
	return base64.StdEncoding.EncodeToString([]byte(v)), nil
}
func (testCipher) Decrypt(v string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(v)
	return string(raw), err
}

type testStore struct {
	mu sync.Mutex
	notify.Snapshot
	states  map[notify.Provider]notify.State
	signals map[int64]int64
}

func (s *testStore) Channels(context.Context, []int64) ([]notify.Channel, error) {
	return s.Snapshot.Channels, nil
}
func (s *testStore) Monitors(context.Context, []int64, time.Time) ([]notify.Monitor, error) {
	return append([]notify.Monitor{}, s.Snapshot.Monitors...), nil
}
func (s *testStore) Debts(context.Context, []int64, int64) ([]notify.Debt, error) {
	return s.Snapshot.Debts, nil
}
func (s *testStore) LoadState(_ context.Context, p notify.Provider) (notify.State, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.states[p], nil
}
func (s *testStore) SaveState(_ context.Context, p notify.Provider, state notify.State) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.states[p] = state
	return nil
}
func (s *testStore) RecordDebts(_ context.Context, ids map[int64]int64) error {
	for id, v := range ids {
		s.signals[id] = v
	}
	return nil
}

type testSender struct {
	mu   sync.Mutex
	fail notify.Provider
	sent map[notify.Provider][]string
}

func (s *testSender) Push(_ context.Context, p notify.Provider, key string, msg notify.Message) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sent[p] = append(s.sent[p], key+" "+msg.Body)
	if s.fail == p {
		return errors.New("error containing " + key)
	}
	return nil
}
func (s *testSender) SendEmail(ctx context.Context, to, title, body string) error {
	return s.Push(ctx, notify.Email, to, notify.Message{Title: title, Body: body})
}

func newTestService() (*Service, *testSettings, *testStore, *testSender) {
	settings := &testSettings{}
	store := &testStore{states: map[notify.Provider]notify.State{}, signals: map[int64]int64{}}
	store.Snapshot.Channels = []notify.Channel{{ID: 1, Name: "main", Active: true}}
	sender := &testSender{sent: map[notify.Provider][]string{}}
	return &Service{settings: settings, secrets: testCipher{}, store: store, mail: sender, push: sender, signals: make(chan int64, 4)}, settings, store, sender
}

func testInput() Input {
	p := notify.DefaultPolicy()
	p.Enabled = true
	return Input{Policy: p, Targets: map[notify.Provider]TargetInput{
		notify.Email:      {Enabled: true, Secret: "ops@example.test"},
		notify.Bark:       {Enabled: true, Secret: "device-key"},
		notify.ServerChan: {}, notify.PushPlus: {},
	}}
}

func TestSaveMasksAndRetainsKeysOnlyUntilExplicitlyCleared(t *testing.T) {
	svc, repo, _, sender := newTestService()
	ctx := t.Context()
	initial, err := svc.Get(ctx)
	require.NoError(t, err)
	require.False(t, initial.Enabled)
	require.True(t, initial.Hourly)
	require.Zero(t, initial.Minute)
	input := testInput()
	saved, err := svc.Save(ctx, input)
	require.NoError(t, err)
	require.True(t, svc.BalanceAlertsEnabled())
	require.True(t, saved.Targets[notify.Bark].Configured)
	view, err := json.Marshal(saved)
	require.NoError(t, err)
	for _, value := range []string{"device-key", "ops@example.test"} {
		require.NotContains(t, repo.raw, value)
		require.NotContains(t, string(view), value)
	}
	require.NotContains(t, string(view), "encrypted")
	require.NotContains(t, string(view), "secret")
	input.Targets[notify.Bark] = TargetInput{Enabled: true}
	_, err = svc.Save(ctx, input)
	require.NoError(t, err)
	persisted := repo.raw
	require.NoError(t, svc.Test(ctx, notify.Bark, "new-draft", "en"))
	require.NoError(t, svc.Test(ctx, notify.Bark, "", "zh"))
	require.Equal(t, persisted, repo.raw)
	require.Contains(t, sender.sent[notify.Bark][0], "new-draft")
	require.Contains(t, sender.sent[notify.Bark][1], "device-key")
	sender.fail = notify.Bark
	require.ErrorIs(t, svc.Test(ctx, notify.Bark, "", "en"), errDelivery)
	input.Targets[notify.Bark] = TargetInput{Clear: true}
	saved, err = svc.Save(ctx, input)
	require.NoError(t, err)
	require.False(t, saved.Targets[notify.Bark].Configured)
	require.ErrorIs(t, svc.Test(ctx, notify.Bark, "", "zh"), errTarget)
}

func TestInvalidUpdatesCannotOverwriteSettings(t *testing.T) {
	svc, repo, _, _ := newTestService()
	_, err := svc.Save(t.Context(), testInput())
	require.NoError(t, err)
	saved := repo.raw
	for _, mutate := range []func(*Input){
		func(i *Input) { i.Minute = 60 },
		func(i *Input) { i.Cooldown = 0 },
		func(i *Input) { i.ChannelIDs = []int64{1, 1} },
		func(i *Input) { i.ChannelIDs = []int64{2} },
		func(i *Input) { i.ChannelIDs = nil },
		func(i *Input) { i.Status = false; i.Balance = false; i.Hourly = false },
		func(i *Input) { i.Targets[notify.Bark] = TargetInput{Secret: "https://example.com"} },
		func(i *Input) { i.Targets[notify.Bark] = TargetInput{Enabled: true, Clear: true} },
		func(i *Input) { i.Targets[notify.Email] = TargetInput{}; i.Targets[notify.Bark] = TargetInput{} },
		func(i *Input) { delete(i.Targets, notify.PushPlus) },
	} {
		in := testInput()
		mutate(&in)
		_, err = svc.Save(t.Context(), in)
		require.Error(t, err)
		require.Equal(t, saved, repo.raw)
	}
	repo.err = errors.New("unavailable")
	_, err = svc.Save(t.Context(), testInput())
	require.ErrorIs(t, err, errStorage)
	require.Equal(t, saved, repo.raw)
}

func TestWorkerRetriesOnlyFailedProvidersAndSkipsDisabledMonitors(t *testing.T) {
	ctx := t.Context()
	svc, repo, store, sender := newTestService()
	now := time.Now()
	in := testInput()
	in.Hourly = false
	_, err := svc.Save(ctx, in)
	require.NoError(t, err)
	store.Snapshot.Monitors = []notify.Monitor{{ID: 4, Name: "primary", Model: "m", Status: "failed", CheckedAt: now, Failure: "upstream HTTP 402: private-data"}}
	svc.tick(ctx, false)
	require.Empty(t, sender.sent)
	repo.monitorFlag = "false"
	svc.tick(ctx, true)
	require.Empty(t, sender.sent)
	repo.monitorFlag = "true"
	sender.fail = notify.Bark
	svc.tick(ctx, true)
	require.Len(t, sender.sent[notify.Email], 1)
	require.Contains(t, sender.sent[notify.Email][0], "余额不足")
	require.NotContains(t, sender.sent[notify.Email][0], "private-data")
	require.False(t, store.states[notify.Bark].Success)
	require.True(t, store.states[notify.Email].Success)
	svc.tick(ctx, true)
	require.Len(t, sender.sent[notify.Bark], 1)
	cfg, err := svc.read(ctx)
	require.NoError(t, err)
	snap, err := svc.snapshot(ctx, cfg, now)
	require.NoError(t, err)
	sender.fail = ""
	for _, p := range []notify.Provider{notify.Email, notify.Bark} {
		svc.dispatch(ctx, p, cfg, now.Add(2*time.Minute), snap)
	}
	require.Len(t, sender.sent[notify.Email], 1)
	require.Len(t, sender.sent[notify.Bark], 2)
	require.True(t, store.states[notify.Bark].Success)
	require.Zero(t, store.states[notify.Bark].Failures)
	require.NoError(t, svc.deliver(ctx, notify.Email, "ops@example.test", notify.Message{Body: "<example>"}))
	require.True(t, strings.Contains(sender.sent[notify.Email][1], "&lt;example&gt;"))
}

func TestSignalQueueBoundedAndFlushedOnStop(t *testing.T) {
	svc, _, store, _ := newTestService()
	svc.NotifyBalance(8)
	require.Empty(t, svc.signals)
	svc.capture.Store(true)
	for i := 0; i < 6; i++ {
		svc.NotifyBalance(3)
	}
	require.EqualValues(t, 2, svc.dropped.Load())
	ctx, cancel := context.WithCancel(context.Background())
	svc.cancel = cancel
	svc.wg.Go(func() { svc.collect(ctx) })
	svc.Stop()
	require.Len(t, store.signals, 1)
	require.Positive(t, store.signals[3])
	require.False(t, svc.BalanceAlertsEnabled())
}
