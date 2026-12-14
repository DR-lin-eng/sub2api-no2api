package repository

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	notify "github.com/DR-lin-eng/sub2api-no2api/internal/modules/adminnotify"
	notifyapp "github.com/DR-lin-eng/sub2api-no2api/internal/modules/adminnotify/usecase"
)

// The providers use fixed HTTPS hosts. Do not forward a key on redirects, to
// environment proxies, or through errors containing request URLs.
type adminPushClient struct{ client *http.Client }

func NewAdminPushClient() notifyapp.PushSender {
	return &adminPushClient{client: &http.Client{
		Timeout:       10 * time.Second,
		Transport:     &http.Transport{MaxIdleConns: 8, IdleConnTimeout: time.Minute, TLSHandshakeTimeout: 5 * time.Second},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

var errPushFailed = errors.New("notification provider did not accept message")

func (c *adminPushClient) Push(ctx context.Context, p notify.Provider, key string, msg notify.Message) error {
	if !p.Accepts(key) {
		return errPushFailed
	}
	url := ""
	success := 200
	payload := map[string]string{"title": msg.Title}
	switch p {
	case notify.Bark:
		url = "https://api.day.app/push"
		payload["device_key"], payload["body"], payload["group"] = key, msg.Body, "Sub2API"
	case notify.ServerChan:
		url = notify.ServerChanURL(key)
		payload["desp"] = msg.Body
		success = 0
	case notify.PushPlus:
		url = "https://www.pushplus.plus/send"
		payload["token"], payload["content"], payload["template"] = key, msg.Body, "txt"
	default:
		return errPushFailed
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return errPushFailed
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(data))
	if err != nil {
		return errPushFailed
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	resp, err := c.client.Do(req)
	if err != nil {
		return errPushFailed
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return errPushFailed
	}
	const limit = 32 << 10
	raw, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	var result struct {
		Code *int `json:"code"`
	}
	if err != nil || len(raw) > limit || json.Unmarshal(raw, &result) != nil || result.Code == nil || *result.Code != success {
		return errPushFailed
	}
	return nil
}
