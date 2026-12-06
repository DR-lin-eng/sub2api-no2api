package openai

import (
	"net/http"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

func IsOpenAIOAuthGatewayModelRequest(req *http.Request, account *domain.Account) bool {
	if req == nil || req.URL == nil || account == nil || !account.IsOpenAIOAuth() || req.Method != http.MethodPost {
		return false
	}
	path := strings.TrimSpace(req.URL.Path)
	const responsesRoot = "/backend-api/codex/responses"
	return path == responsesRoot ||
		strings.HasPrefix(path, responsesRoot+"/") ||
		path == "/backend-api/f/conversation" || path == "/backend-api/f/conversation/resume" ||
		path == "/v1/responses/input_tokens" ||
		path == "/backend-api/codex/alpha/search" ||
		path == "/backend-api/codex/realtime/calls"
}
