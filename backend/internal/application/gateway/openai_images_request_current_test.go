//go:build unit

package gateway

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/chatgptimages"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

type chatGPTImageCurrentRepo struct {
	ports.AccountRepository
	mu      sync.Mutex
	account *domain.Account
}

func (r *chatGPTImageCurrentRepo) GetByID(context.Context, int64) (*domain.Account, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return domain.SnapshotOAuthRefreshAccount(r.account), nil
}

func TestChatGPTAppImagesRejectStalePrepare(t *testing.T) {
	for _, stage := range []string{"before_prepare", "after_prepare"} {
		t.Run(stage, func(t *testing.T) {
			account := chatGPTAppImageTestAccount()
			repo := &chatGPTImageCurrentRepo{account: domain.SnapshotOAuthRefreshAccount(account)}
			changePrincipal := func() {
				repo.mu.Lock()
				defer repo.mu.Unlock()
				repo.account.Credentials["chatgpt_account_id"] = "another-workspace"
			}
			svc, upstream := newChatGPTAppImageTestServiceWithPrepare(t, func(w http.ResponseWriter, r *http.Request) {
				require.Contains(t, r.UserAgent(), "Codex Desktop/26.1111.21308")
				if stage == "after_prepare" {
					changePrincipal()
				}
				fmt.Fprint(w, `{"token":"fixture-token"}`)
			}, func(w http.ResponseWriter, _ *http.Request) {
				t.Error("stale generation reached the upstream")
				w.WriteHeader(500)
			})
			c := newOpenAIImagesContext(t, []byte(`{"model":"gpt-image-2","prompt":"draw"}`))
			session, err := svc.newChatGPTImageSession(t.Context(), c, account)
			require.NoError(t, err)
			svc.accountRepo = repo
			if stage == "before_prepare" {
				changePrincipal()
			}
			err = session.generate(t.Context(), map[string]any{}, &chatgptimages.Decoder{})
			require.True(t, isOpenAIOAuthPrincipalChangedError(err), "%v", err)
			require.Empty(t, upstream.imageCalls())
			require.False(t, session.generationAccepted)
			upstream.mu.Lock()
			defer upstream.mu.Unlock()
			want := 0
			if stage == "after_prepare" {
				want = 1
			}
			require.Len(t, upstream.calls, want)
		})
	}
}

func TestChatGPTAppImagesCurrentCheckPreservesPrincipal(t *testing.T) {
	for _, scenario := range []string{"token_refresh", "plan_upgrade", "user_changed", "plan_category_changed", "canceled"} {
		t.Run(scenario, func(t *testing.T) {
			expected := chatGPTAppImageTestAccount()
			expected.Credentials["chatgpt_user_id"] = "fixture-user"
			current := domain.SnapshotOAuthRefreshAccount(expected)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			switch scenario {
			case "token_refresh":
				current.Credentials["access_token"] = "new-same-principal-token"
			case "plan_upgrade":
				current.Credentials["plan_type"] = "enterprise"
			case "user_changed":
				current.Credentials["chatgpt_user_id"] = "another-user"
			case "plan_category_changed":
				current.Credentials["plan_type"] = "plus"
			case "canceled":
				cancel()
			}
			session := &chatGPTImageSession{gateway: &OpenAIGatewayService{}, account: current, credential: expected, token: expected.GetOpenAIAccessToken()}
			err := session.assertCurrent(ctx)
			switch scenario {
			case "canceled":
				require.ErrorIs(t, err, context.Canceled)
			case "user_changed", "plan_category_changed":
				require.True(t, isOpenAIOAuthPrincipalChangedError(err))
			default:
				require.NoError(t, err)
			}
		})
	}
}

func TestOpenAIRequestCurrentCheckRunsAtSend(t *testing.T) {
	upstream := &testutil.HttpUpstreamRecorder{}
	svc := &OpenAIGatewayService{httpUpstream: upstream}
	expected := errors.New("request became stale")
	checked := false
	ctx := withOpenAIRequestCurrentCheck(t.Context(), func(context.Context) error {
		checked = true
		return expected
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://example.invalid/f/conversation/prepare", nil)
	require.NoError(t, err)
	_, err = svc.doAccountHTTPUpstream(req, "", &domain.Account{Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey})
	// The callback is evaluated at the common send boundary, even for a port
	// implementation that would otherwise ignore the request's context.
	require.ErrorIs(t, err, expected)
	require.True(t, checked)
	require.Empty(t, upstream.Requests)
}
