package repository

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	notify "github.com/DR-lin-eng/sub2api-no2api/internal/modules/adminnotify"
	"github.com/stretchr/testify/require"
)

type notificationTransport func(*http.Request) (*http.Response, error)

func (f notificationTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestAdminNotificationProviderRequests(t *testing.T) {
	msg := notify.Message{Title: "Notice", Body: "Model alert"}
	tests := []struct {
		provider          notify.Provider
		key, url, receipt string
		fields            map[string]string
	}{
		{notify.Bark, "exampleBark", "https://api.day.app/push", `{"code":200}`, map[string]string{"device_key": "exampleBark", "title": msg.Title, "body": msg.Body, "group": "Sub2API"}},
		{notify.ServerChan, "SCTtestKey", "https://sctapi.ftqq.com/SCTtestKey.send", `{"code":0}`, map[string]string{"title": msg.Title, "desp": msg.Body}},
		{notify.PushPlus, "examplePush", "https://www.pushplus.plus/send", `{"code":200}`, map[string]string{"title": msg.Title, "content": msg.Body, "token": "examplePush", "template": "txt"}},
	}
	for _, tt := range tests {
		t.Run(string(tt.provider), func(t *testing.T) {
			c, ok := NewAdminPushClient().(*adminPushClient)
			require.True(t, ok)
			c.client.Transport = notificationTransport(func(req *http.Request) (*http.Response, error) {
				require.Equal(t, http.MethodPost, req.Method)
				require.Equal(t, tt.url, req.URL.String())
				require.Contains(t, req.Header.Get("Content-Type"), "application/json")
				var data map[string]string
				require.NoError(t, json.NewDecoder(req.Body).Decode(&data))
				require.Equal(t, tt.fields, data)
				rec := httptest.NewRecorder()
				_, _ = io.WriteString(rec, tt.receipt)
				return rec.Result(), nil
			})
			require.NoError(t, c.Push(t.Context(), tt.provider, tt.key, msg))
		})
	}
}

func TestAdminNotificationDoesNotFollowRedirectOrDiscloseProviderErrors(t *testing.T) {
	for _, tc := range []struct {
		code int
		body string
	}{
		{200, "{}"}, {200, `{"code":400}`}, {200, `{"code":0}` + strings.Repeat(" ", 33000)},
		{200, "invalid"}, {401, `{"code":0}`}, {307, "redirect"}, {0, "timeout"},
	} {
		calls := 0
		c, ok := NewAdminPushClient().(*adminPushClient)
		require.True(t, ok)
		c.client.Transport = notificationTransport(func(req *http.Request) (*http.Response, error) {
			calls++
			if tc.code == 0 {
				return nil, errors.New(req.URL.String())
			}
			rec := httptest.NewRecorder()
			rec.Header().Set("Location", "https://example.test/other")
			rec.WriteHeader(tc.code)
			_, _ = io.WriteString(rec, tc.body)
			return rec.Result(), nil
		})
		err := c.Push(t.Context(), notify.ServerChan, "SCTsecret", notify.Message{})
		require.ErrorIs(t, err, errPushFailed)
		require.NotContains(t, err.Error(), "SCTsecret")
		require.Equal(t, 1, calls)
	}
}
