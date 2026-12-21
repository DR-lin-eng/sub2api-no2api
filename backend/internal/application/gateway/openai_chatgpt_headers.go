package gateway

import (
	"context"
	"errors"
	"net/http"
	"strings"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	openaiupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/openai"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
)

func SetOpenAIChatGPTAccountHeaders(headers http.Header, account *domain.Account) {
	if headers == nil || account == nil || !account.UsesOpenAICodexProtocol() {
		return
	}
	deleteOpenAIHeaderEqualFold(headers, "chatgpt-account-id")
	deleteOpenAIHeaderEqualFold(headers, "x-openai-fedramp")
	if chatgptAccountID := strings.TrimSpace(account.GetChatGPTAccountID()); chatgptAccountID != "" {
		headers.Set("chatgpt-account-id", chatgptAccountID)
	}
	if account.IsChatGPTAccountFedRAMP() {
		headers.Set("x-openai-fedramp", "true")
	} else {
		headers.Del("x-openai-fedramp")
	}
}

// resolveAndSetOpenAIChatGPTAccountHeaders 解析 spark 影子账号至其母账号（凭据透传），
// 再调用 setOpenAIChatGPTAccountHeaders 写入 chatgpt-account-id / x-openai-fedramp 头。
// 普通账号（非影子）为直通，行为与直接调用 setOpenAIChatGPTAccountHeaders 一致。
func resolveAndSetOpenAIChatGPTAccountHeaders(ctx context.Context, repo ports.AccountRepository, headers http.Header, account *domain.Account) error {
	credAccount, err := gatewayprotocol.ResolveCredentialAccount(ctx, repo, account)
	if err != nil {
		return err
	}
	// Validate against the credential owner, including Spark shadow accounts.
	// This boundary also applies when workspace discovery is off or a trusted
	// relay supplies the endpoint. Never include either principal in the error.
	if headers != nil {
		if scheme, token, ok := strings.Cut(headers.Get("Authorization"), " "); ok && strings.EqualFold(scheme, "Bearer") {
			if err := openaiupstream.ValidateOpenAIOAuthRequestPrincipal(credAccount, token); err != nil {
				return err
			}
		}
	}
	SetOpenAIChatGPTAccountHeaders(headers, credAccount)
	return nil
}

func isOpenAIOAuthPrincipalChangedError(err error) bool {
	var failover *domain.UpstreamFailoverError
	return errors.As(err, &failover) && failover != nil && failover.Reason == "openai_oauth_account_changed"
}
