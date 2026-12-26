//go:build unit

package handler

import (
	"bufio"
	"bytes"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/service"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func startLocalSMTPCaptureServer(t *testing.T) (host string, port int, captured <-chan string) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	msgCh := make(chan string, 16)
	t.Cleanup(func() { _ = ln.Close() })

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer func() { _ = c.Close() }()
				r := bufio.NewReader(c)
				w := bufio.NewWriter(c)
				writeLine := func(line string) {
					_, _ = w.WriteString(line + "\r\n")
					_ = w.Flush()
				}
				writeLine("220 localhost ESMTP")
				inData := false
				var dataBuf strings.Builder
				for {
					line, err := r.ReadString('\n')
					if err != nil {
						return
					}
					trimmed := strings.TrimRight(line, "\r\n")
					if inData {
						if trimmed == "." {
							inData = false
							msgCh <- dataBuf.String()
							dataBuf.Reset()
							writeLine("250 OK")
							continue
						}
						dataBuf.WriteString(line)
						continue
					}
					upper := strings.ToUpper(trimmed)
					switch {
					case strings.HasPrefix(upper, "EHLO"), strings.HasPrefix(upper, "HELO"):
						writeLine("250-localhost")
						writeLine("250 AUTH PLAIN")
					case strings.HasPrefix(upper, "AUTH"):
						writeLine("235 OK")
					case strings.HasPrefix(upper, "MAIL FROM"):
						writeLine("250 OK")
					case strings.HasPrefix(upper, "RCPT TO"):
						writeLine("250 OK")
					case upper == "DATA":
						inData = true
						writeLine("354 End data with <CR><LF>.<CR><LF>")
					case upper == "QUIT":
						writeLine("221 Bye")
						return
					default:
						writeLine("250 OK")
					}
				}
			}(conn)
		}
	}()

	tcpAddr, ok := ln.Addr().(*net.TCPAddr)
	require.True(t, ok)
	return tcpAddr.IP.String(), tcpAddr.Port, msgCh
}

func newForgotPasswordTestHandler(t *testing.T, settingValues map[string]string) (*AuthHandler, <-chan string) {
	t.Helper()
	gin.SetMode(gin.TestMode)

	smtpHost, smtpPort, captured := startLocalSMTPCaptureServer(t)
	values := map[string]string{
		domain.SettingKeyEmailVerifyEnabled:   "true",
		domain.SettingKeyPasswordResetEnabled: "true",
		domain.SettingKeySiteName:             "Sub2API",
		domain.SettingKeySMTPHost:             smtpHost,
		domain.SettingKeySMTPPort:             strconv.Itoa(smtpPort),
		domain.SettingKeySMTPUsername:         "smtp-user",
		domain.SettingKeySMTPPassword:         "smtp-pass",
		domain.SettingKeySMTPFrom:             "noreply@example.com",
		domain.SettingKeySMTPUseTLS:           "false",
	}
	for k, v := range settingValues {
		values[k] = v
	}

	settingRepo := &testutil.SettingRepositoryStub{Data: values}
	cfg := &config.Config{}
	settingSvc := service.NewSettingService(settingRepo, cfg)
	emailSvc := service.NewEmailService(settingRepo, &userHandlerEmailCacheStub{})
	emailQueue := service.NewEmailQueueService(emailSvc, 1)
	t.Cleanup(func() { emailQueue.Stop() })

	userRepo := &userHandlerRepoStub{
		user: &service.User{
			ID:     42,
			Email:  "user@example.com",
			Role:   service.RoleUser,
			Status: service.StatusActive,
		},
	}

	authSvc := service.NewAuthService(nil, userRepo, nil, nil, cfg, settingSvc, emailSvc, nil, emailQueue, nil, nil, nil, nil)
	h := NewAuthHandler(cfg, authSvc, nil, settingSvc, nil, nil, nil, nil)
	return h, captured
}

func performForgotPasswordRequest(t *testing.T, h *AuthHandler, origin, host, forwardedHost string) *httptest.ResponseRecorder {
	t.Helper()
	body, err := json.Marshal(map[string]string{"email": "user@example.com"})
	require.NoError(t, err)

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/forgot-password", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if origin != "" {
		for _, v := range strings.Split(origin, "|") {
			req.Header.Add("Origin", v)
		}
	}
	if host != "" {
		req.Host = host
	}
	if forwardedHost != "" {
		req.Header.Set("X-Forwarded-Host", forwardedHost)
	}
	c.Request = req

	h.ForgotPassword(c)
	return rec
}

func waitCapturedEmail(t *testing.T, ch <-chan string) string {
	t.Helper()
	select {
	case msg := <-ch:
		return msg
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for password reset email")
		return ""
	}
}

func TestAuthHandlerForgotPassword_MultiDomainAllowlistResolution(t *testing.T) {
	tests := []struct {
		name            string
		settings        map[string]string
		origin          string
		host            string
		forwardedHost   string
		wantResetPrefix string
	}{
		{
			name: "allowlisted origin uses configured allowlist URL",
			settings: map[string]string{
				domain.SettingKeyFrontendURL:          "https://main.example.com",
				domain.SettingKeyFrontendURLAllowlist: `["https://mirror.example.com","https://alt.example.com/portal"]`,
			},
			origin:          "https://mirror.example.com",
			host:            "evil-host.example.com",
			forwardedHost:   "evil-forwarded.example.com",
			wantResetPrefix: "https://mirror.example.com/reset-password?",
		},
		{
			name: "allowlisted origin with subpath entry uses configured subpath URL",
			settings: map[string]string{
				domain.SettingKeyFrontendURL:          "https://main.example.com",
				domain.SettingKeyFrontendURLAllowlist: `["https://alt.example.com/portal"]`,
			},
			origin:          "HTTPS://ALT.EXAMPLE.COM:443",
			wantResetPrefix: "https://alt.example.com/portal/reset-password?",
		},
		{
			name: "non-allowlisted origin silently falls back to default frontend_url",
			settings: map[string]string{
				domain.SettingKeyFrontendURL:          "https://main.example.com",
				domain.SettingKeyFrontendURLAllowlist: `["https://mirror.example.com"]`,
			},
			origin:          "https://evil.example.com",
			host:            "evil-host.example.com",
			forwardedHost:   "evil-forwarded.example.com",
			wantResetPrefix: "https://main.example.com/reset-password?",
		},
		{
			name: "spoofed Host and X-Forwarded-Host without Origin fall back to default frontend_url",
			settings: map[string]string{
				domain.SettingKeyFrontendURL:          "https://main.example.com",
				domain.SettingKeyFrontendURLAllowlist: `["https://mirror.example.com"]`,
			},
			origin:          "",
			host:            "mirror.example.com",
			forwardedHost:   "mirror.example.com",
			wantResetPrefix: "https://main.example.com/reset-password?",
		},
		{
			name:            "multiple origins fall back",
			settings:        map[string]string{domain.SettingKeyFrontendURL: "https://main.example.com", domain.SettingKeyFrontendURLAllowlist: `["https://mirror.example.com"]`},
			origin:          "https://mirror.example.com|https://example.net",
			wantResetPrefix: "https://main.example.com/reset-password?",
		}, {
			name: "empty allowlist falls back to default frontend_url",
			settings: map[string]string{
				domain.SettingKeyFrontendURL:          "https://main.example.com",
				domain.SettingKeyFrontendURLAllowlist: `[]`,
			},
			origin:          "https://mirror.example.com",
			wantResetPrefix: "https://main.example.com/reset-password?",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h, captured := newForgotPasswordTestHandler(t, tc.settings)
			rec := performForgotPasswordRequest(t, h, tc.origin, tc.host, tc.forwardedHost)
			require.Equal(t, http.StatusOK, rec.Code)

			rawEmail := waitCapturedEmail(t, captured)
			require.True(t, strings.Contains(rawEmail, tc.wantResetPrefix), "expected configured prefix %s", tc.wantResetPrefix)
			require.NotContains(t, rawEmail, "evil.example.com")
			require.NotContains(t, rawEmail, "evil-host.example.com")
			require.NotContains(t, rawEmail, "evil-forwarded.example.com")
		})
	}
}

func TestAuthHandlerForgotPassword_ReturnsInternalErrorWhenNoFrontendURLConfigured(t *testing.T) {
	h, _ := newForgotPasswordTestHandler(t, map[string]string{
		domain.SettingKeyFrontendURL:          "",
		domain.SettingKeyFrontendURLAllowlist: `[]`,
	})
	rec := performForgotPasswordRequest(t, h, "https://mirror.example.com", "", "")
	require.Equal(t, http.StatusInternalServerError, rec.Code)
}
