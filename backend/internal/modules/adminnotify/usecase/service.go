package usecase

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"html"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	notify "github.com/DR-lin-eng/sub2api-no2api/internal/modules/adminnotify"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/leaderlock"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/timezone"
)

const adminNotificationKey = "admin_channel_notifications_v1"

var (
	errPolicy   = infraerrors.BadRequest("INVALID_NOTIFICATION_POLICY", "Invalid notification policy or channel selection")
	errTarget   = infraerrors.BadRequest("INVALID_NOTIFICATION_TARGET", "Check the selected notification destination")
	errDelivery = infraerrors.New(502, "NOTIFICATION_DELIVERY_FAILED", "Delivery failed. Check the destination, provider or SMTP configuration")
	errStorage  = infraerrors.ServiceUnavailable("NOTIFICATION_SETTINGS_UNAVAILABLE", "Notification settings unavailable")
)

type Store interface {
	Channels(context.Context, []int64) ([]notify.Channel, error)
	Monitors(context.Context, []int64, time.Time) ([]notify.Monitor, error)
	RecordDebts(context.Context, map[int64]int64) error
	Debts(context.Context, []int64, int64) ([]notify.Debt, error)
	LoadState(context.Context, notify.Provider) (notify.State, error)
	SaveState(context.Context, notify.Provider, notify.State) error
}

type PushSender interface {
	Push(context.Context, notify.Provider, string, notify.Message) error
}

type adminMailer interface {
	SendEmail(context.Context, string, string, string) error
}

type Service struct {
	settings ports.SettingRepository
	secrets  ports.SecretEncryptor
	store    Store
	locks    leaderlock.LeaderLockCache
	mail     adminMailer
	push     PushSender
	cancel   context.CancelFunc
	wg       sync.WaitGroup
	capture  atomic.Bool
	signals  chan int64
	dropped  atomic.Uint64
}

type destination struct {
	Enabled   bool   `json:"enabled"`
	Encrypted string `json:"encrypted"`
}

func (d destination) fingerprint() string {
	digest := sha256.Sum256([]byte(d.Encrypted))
	return hex.EncodeToString(digest[:12])
}

type storedPolicy struct {
	notify.Policy
	Since        int64                           `json:"since"`
	BalanceSince int64                           `json:"balance_since"`
	Targets      map[notify.Provider]destination `json:"targets"`
}

type TargetInput struct {
	Enabled bool   `json:"enabled"`
	Secret  string `json:"secret"`
	Clear   bool   `json:"clear"`
}

type Input struct {
	notify.Policy
	Targets map[notify.Provider]TargetInput `json:"targets"`
}

type TargetView struct {
	Enabled    bool            `json:"enabled"`
	Configured bool            `json:"configured"`
	Last       *notify.Receipt `json:"last,omitempty"`
}

type View struct {
	notify.Policy
	Timezone string                         `json:"timezone"`
	Channels []notify.Channel               `json:"channels"`
	Targets  map[notify.Provider]TargetView `json:"targets"`
}

func (s *Service) read(ctx context.Context) (storedPolicy, error) {
	raw, err := s.settings.GetValue(ctx, adminNotificationKey)
	if errors.Is(err, domain.ErrSettingNotFound) {
		return storedPolicy{Policy: notify.DefaultPolicy(), Targets: map[notify.Provider]destination{}}, nil
	}
	var cfg storedPolicy
	if err != nil || json.Unmarshal([]byte(raw), &cfg) != nil || !cfg.Valid() || cfg.Targets == nil {
		return storedPolicy{}, errStorage
	}
	return cfg, nil
}

func (s *Service) view(ctx context.Context, cfg storedPolicy, channels []notify.Channel) View {
	out := View{Policy: cfg.Policy, Timezone: timezone.Name(), Channels: channels, Targets: map[notify.Provider]TargetView{}}
	for _, p := range notify.Providers() {
		target := cfg.Targets[p]
		item := TargetView{Enabled: target.Enabled, Configured: target.Encrypted != ""}
		if item.Configured {
			if st, err := s.store.LoadState(ctx, p); err == nil && st.Attempt > 0 && st.Destination == target.fingerprint() {
				item.Last = &st.Receipt
			}
		}
		out.Targets[p] = item
	}
	return out
}

func (s *Service) Get(ctx context.Context) (View, error) {
	cfg, err := s.read(ctx)
	if err != nil {
		return View{}, err
	}
	channels, err := s.store.Channels(ctx, nil)
	if err != nil {
		return View{}, errStorage
	}
	return s.view(ctx, cfg, channels), nil
}

func (s *Service) Save(ctx context.Context, in Input) (View, error) {
	var empty View
	if !in.Valid() || in.ChannelIDs == nil || len(in.Targets) != len(notify.Providers()) {
		return empty, errPolicy
	}
	cfg, err := s.read(ctx)
	if err != nil {
		return empty, err
	}
	channels, err := s.store.Channels(ctx, nil)
	if err != nil {
		return empty, errStorage
	}
	for _, id := range in.ChannelIDs {
		if !slices.ContainsFunc(channels, func(ch notify.Channel) bool { return ch.ID == id }) {
			return empty, errPolicy
		}
	}
	enabled := false
	for _, p := range notify.Providers() {
		input, ok := in.Targets[p]
		secret := strings.TrimSpace(input.Secret)
		if !ok || (input.Clear && secret != "") {
			return empty, errTarget
		}
		d := cfg.Targets[p]
		d.Enabled = input.Enabled
		if input.Clear {
			d.Encrypted = ""
		}
		if secret != "" {
			if !p.Accepts(secret) {
				return empty, errTarget
			}
			d.Encrypted, err = s.secrets.Encrypt(secret)
			if err != nil {
				return empty, errStorage
			}
		}
		if d.Enabled && d.Encrypted == "" {
			return empty, errTarget
		}
		enabled = enabled || d.Enabled
		cfg.Targets[p] = d
	}
	if in.Enabled && !enabled {
		return empty, errTarget
	}
	if !cfg.Enabled || !cfg.Hourly && in.Hourly || cfg.Minute != in.Minute {
		cfg.Since = time.Now().Unix()
	}
	if !cfg.Enabled || !cfg.Balance && in.Balance {
		cfg.BalanceSince = time.Now().Unix()
	}
	cfg.Policy = in.Policy
	data, err := json.Marshal(cfg)
	if err != nil || s.settings.Set(ctx, adminNotificationKey, string(data)) != nil {
		return empty, errStorage
	}
	s.capture.Store(cfg.Enabled && cfg.Balance)
	return s.view(ctx, cfg, channels), nil
}

// Test uses the draft value if present and never persists it or changes automatic delivery state.
func (s *Service) Test(ctx context.Context, p notify.Provider, secret, language string) error {
	if !slices.Contains(notify.Providers(), p) {
		return errTarget
	}
	secret = strings.TrimSpace(secret)
	if secret == "" {
		cfg, err := s.read(ctx)
		if err != nil {
			return err
		}
		secret, err = s.secrets.Decrypt(cfg.Targets[p].Encrypted)
		if err != nil {
			return errTarget
		}
	}
	return s.deliver(ctx, p, secret, notify.Policy{Language: language}.TestMessage())
}

func (s *Service) deliver(ctx context.Context, p notify.Provider, secret string, msg notify.Message) error {
	if !p.Accepts(secret) {
		return errTarget
	}
	var err error
	if p == notify.Email {
		err = s.mail.SendEmail(ctx, secret, msg.Title, "<pre style=\"white-space:pre-wrap\">"+html.EscapeString(msg.Body)+"</pre>")
	} else {
		err = s.push.Push(ctx, p, secret, msg)
	}
	// Do not propagate client errors: a request URL can contain the SendKey.
	if err != nil {
		return errDelivery
	}
	return nil
}
