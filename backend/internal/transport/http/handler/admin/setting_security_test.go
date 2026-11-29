package admin

import (
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/service"
	"github.com/DR-lin-eng/sub2api-no2api/internal/transport/http/server/middleware"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestRejectDelegatedSMTPEndpointChange(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Set(string(middleware.ContextKeyUserRole), "settings_staff")
	previous := &service.SystemSettings{SMTPHost: "smtp.example.com", SMTPPort: 587, SMTPUsername: "mailer", SMTPUseTLS: true}

	require.False(t, rejectDelegatedSMTPEndpointChange(c, previous, &UpdateSettingsRequest{
		SMTPHost: "smtp.example.com", SMTPPort: 587, SMTPUsername: "mailer", SMTPUseTLS: true,
	}, map[string]json.RawMessage{
		"smtp_host":     json.RawMessage(`"smtp.example.com"`),
		"smtp_port":     json.RawMessage(`587`),
		"smtp_username": json.RawMessage(`"mailer"`),
		"smtp_use_tls":  json.RawMessage(`true`),
	}))

	require.True(t, rejectDelegatedSMTPEndpointChange(c, previous, &UpdateSettingsRequest{
		SMTPHost: "attacker.example.com", SMTPPort: 587, SMTPUsername: "mailer", SMTPUseTLS: true,
	}, map[string]json.RawMessage{
		"smtp_host": json.RawMessage(`"attacker.example.com"`),
	}))
	require.Equal(t, 403, recorder.Code)
}

func TestRejectDelegatedSMTPPasswordChange(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Set(string(middleware.ContextKeyUserRole), "settings_staff")
	previous := &service.SystemSettings{SMTPHost: "smtp.example.com", SMTPPort: 587, SMTPUsername: "mailer", SMTPUseTLS: true}

	require.True(t, rejectDelegatedSMTPEndpointChange(c, previous, &UpdateSettingsRequest{
		SMTPHost: "smtp.example.com", SMTPPort: 587, SMTPUsername: "mailer", SMTPPassword: "new-secret", SMTPUseTLS: true,
	}, map[string]json.RawMessage{
		"smtp_password": json.RawMessage(`"new-secret"`),
	}))
	require.Equal(t, 403, recorder.Code)
}
