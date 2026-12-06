package openaiws

import (
	"context"
	"net/http"
	"testing"
	"time"

	domain "github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/maputil"
	"github.com/stretchr/testify/require"
)

func TestOpenAIWSPoolRebuildsHandshakeWhenOAuthPrincipalChanges(t *testing.T) {
	for _, field := range []string{"chatgpt_account_id", "chatgpt_user_id", "plan_type", "chatgpt-account-id", "x-openai-fedramp"} {
		t.Run(field, func(t *testing.T) {
			cfg := &config.Config{}
			cfg.Gateway.OpenAIWS.MaxConnsPerAccount = 1
			cfg.Gateway.OpenAIWS.MaxIdlePerAccount = 1
			pool := NewOpenAIWSConnPool(cfg)
			pool.SetClientDialerForTest(&openAIWSFakeDialer{})
			t.Cleanup(pool.Close)
			account := &domain.Account{ID: 101, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth,
				Credentials: map[string]any{"chatgpt_account_id": "workspace-a", "chatgpt_user_id": "user-a", "plan_type": "team"}}
			headers := make(http.Header)
			headers.Set("Authorization", "Bearer opaque-token")
			headers.Set("chatgpt-account-id", "workspace-a")
			req := OpenAIWSAcquireRequest{Account: account,
				WSURL: "wss://chatgpt.com/backend-api/codex/responses", Headers: headers}
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			first, err := pool.Acquire(ctx, req)
			require.NoError(t, err)
			firstID := first.ConnID()
			first.Release()
			same, err := pool.Acquire(ctx, req)
			require.NoError(t, err)
			require.Equal(t, firstID, same.ConnID(), "an unchanged principal must retain its socket")
			same.Release()
			if field == "plan_type" {
				upgrade := *account
				upgrade.Credentials = maputil.ShallowCopyMap(account.Credentials)
				upgrade.Credentials["plan_type"] = "business"
				req.Account = &upgrade
				compatible, err := pool.Acquire(ctx, req)
				require.NoError(t, err)
				require.Equal(t, firstID, compatible.ConnID(), "workspace plan upgrades preserve socket compatibility")
				compatible.Release()
			}

			// Keep the local account ID, URL and opaque token unchanged. A new
			// principal or actual workspace header must still force a new dial.
			updated := *account
			updated.Credentials = maputil.ShallowCopyMap(account.Credentials)
			req.Account = &updated
			req.Headers = headers.Clone()
			switch field {
			case "plan_type":
				updated.Credentials[field] = "plus"
			case "chatgpt_account_id", "chatgpt_user_id":
				updated.Credentials[field] = "changed-principal"
			default:
				req.Headers.Set(field, "changed-header")
			}
			rebuilt, err := pool.Acquire(ctx, req)
			require.NoError(t, err)
			defer rebuilt.Release()
			require.NotEqual(t, firstID, rebuilt.ConnID())
			select {
			case <-first.conn.closedCh:
			default:
				t.Fatal("the old idle socket must be closed before replacing its principal")
			}
		})
	}
}
