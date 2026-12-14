package usecase

import (
	"context"
	"log/slog"
	"maps"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/notification"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	notify "github.com/DR-lin-eng/sub2api-no2api/internal/modules/adminnotify"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/leaderlock"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/timezone"
	"github.com/google/uuid"
)

const signalCapacity = 1024

func ProvideService(settings ports.SettingRepository, secrets ports.SecretEncryptor, store Store, locks leaderlock.LeaderLockCache, mail *notification.EmailService, push PushSender, cfg *config.Config) *Service {
	ctx, cancel := context.WithCancel(context.Background())
	s := &Service{settings: settings, secrets: secrets, store: store, locks: locks, mail: mail, push: push, cancel: cancel, signals: make(chan int64, signalCapacity)}
	// Gateway-only instances still collect billing signals for the shared worker.
	s.wg.Go(func() { s.collect(ctx) })
	s.wg.Go(func() {
		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()
		for {
			s.tick(ctx, cfg.Deployment.WorkerEnabledResolved())
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	})
	return s
}

func (s *Service) Stop() {
	s.capture.Store(false)
	s.cancel()
	s.wg.Wait()
}

func (s *Service) BalanceAlertsEnabled() bool { return s.capture.Load() }

// No I/O and no request data crosses from upstream error handling to the notification worker.
func (s *Service) NotifyBalance(accountID int64) {
	if !s.capture.Load() || accountID <= 0 {
		return
	}
	select {
	case s.signals <- accountID:
	default:
		s.dropped.Add(1)
	}
}

func (s *Service) collect(ctx context.Context) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	batch := make(map[int64]int64)
	flush := func() {
		if n := s.dropped.Swap(0); n != 0 {
			slog.Warn("admin_notification_queue_full", "dropped", n)
		}
		if len(batch) == 0 {
			return
		}
		writeCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if err := s.store.RecordDebts(writeCtx, batch); err != nil {
			slog.Warn("admin_notification_signal_store_failed", "count", len(batch))
			return
		}
		clear(batch)
	}
	add := func(id int64) {
		if _, ok := batch[id]; !ok && len(batch) >= signalCapacity {
			s.dropped.Add(1)
			return
		}
		batch[id] = time.Now().Unix()
	}
	for {
		select {
		case <-ctx.Done():
			for n := len(s.signals); n > 0; n-- {
				add(<-s.signals)
			}
			flush()
			return
		case id := <-s.signals:
			add(id)
		case <-ticker.C:
			flush()
		}
	}
}

func (s *Service) tick(parent context.Context, worker bool) {
	ctx, cancel := context.WithTimeout(parent, 60*time.Second)
	defer cancel()
	cfg, err := s.read(ctx)
	if err != nil {
		slog.Warn("admin_notification_policy_read_failed")
		return
	}
	s.capture.Store(cfg.Enabled && cfg.Balance)
	if !worker || !cfg.Enabled {
		return
	}

	release, ok := leaderlock.TryAcquireSingletonLeaderLock(ctx, s.locks, nil, "notify:admin:worker", uuid.NewString(), 2*time.Minute)
	if !ok {
		return
	}
	defer release()
	now := timezone.Now()
	snap, err := s.snapshot(ctx, cfg, now)
	if err != nil {
		slog.Warn("admin_notification_snapshot_failed")
		return
	}
	var wg sync.WaitGroup
	for _, p := range notify.Providers() {
		if cfg.Targets[p].Enabled {
			wg.Go(func() { s.dispatch(ctx, p, cfg, now, snap) })
		}
	}
	wg.Wait()
}

func (s *Service) snapshot(ctx context.Context, cfg storedPolicy, now time.Time) (notify.Snapshot, error) {
	var data notify.Snapshot
	var err error
	data.Channels, err = s.store.Channels(ctx, cfg.ChannelIDs)
	if err != nil {
		return data, err
	}
	flags, err := s.settings.GetMultiple(ctx, []string{domain.SettingKeyChannelMonitorEnabled})
	if err != nil {
		return data, err
	}
	if !settings.IsFalseSettingValue(flags[domain.SettingKeyChannelMonitorEnabled]) {
		data.Monitors, err = s.store.Monitors(ctx, cfg.ChannelIDs, now)
		if err != nil {
			return data, err
		}
	}
	if cfg.Balance {
		for i := range data.Monitors {
			m := &data.Monitors[i]
			if strings.HasPrefix(m.Failure, "upstream HTTP ") && m.CheckedAt.After(now.Add(-time.Hour)) {
				raw, body, _ := strings.Cut(strings.TrimPrefix(m.Failure, "upstream HTTP "), ": ")
				code, _ := strconv.Atoi(raw)
				_, m.Billing = protocol.ClassifyUpstreamBillingError(code, []byte(body))
			}
			m.Failure = ""
		}
		data.Debts, err = s.store.Debts(ctx, cfg.ChannelIDs, max(cfg.BalanceSince, now.Add(-time.Hour).Unix()))
	}
	return data, err
}

func (s *Service) dispatch(ctx context.Context, p notify.Provider, cfg storedPolicy, now time.Time, snap notify.Snapshot) {
	prev, err := s.store.LoadState(ctx, p)
	if err != nil {
		slog.Warn("admin_notification_state_read_failed", "provider", p)
		return
	}
	if id := cfg.Targets[p].fingerprint(); prev.Destination != id {
		prev = notify.State{Destination: id}
	}
	if now.Unix() < prev.RetryAt {
		return
	}
	next, msg := cfg.Plan(now, cfg.Since, prev, snap)
	if msg.Title != "" {
		secret, err := s.secrets.Decrypt(cfg.Targets[p].Encrypted)
		if err == nil {
			err = s.deliver(ctx, p, secret, msg)
		}
		if err != nil {
			next = prev
			next.Failures++
			delay := []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute}[min(next.Failures-1, 2)]
			next.Receipt = notify.Receipt{Attempt: now.Unix(), RetryAt: now.Add(delay).Unix()}
			slog.Warn("admin_notification_delivery_failed", "provider", p, "retry_after", delay)
		} else {
			next.Receipt = notify.Receipt{Attempt: now.Unix(), Success: true}
		}
	} else if maps.Equal(prev.Status, next.Status) && maps.Equal(prev.LastDebt, next.LastDebt) && prev.Failures == 0 && now.Unix()-prev.SavedAt < 86400 {
		return
	}
	next.SavedAt = now.Unix()
	if err := s.store.SaveState(ctx, p, next); err != nil {
		slog.Warn("admin_notification_state_save_failed", "provider", p)
	}
}
