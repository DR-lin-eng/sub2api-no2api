package protocol

import (
	"net/http"
)

func IsOpenAIWorkspaceDeactivatedError(statusCode int, responseBody []byte) bool {
	return statusCode == http.StatusPaymentRequired &&
		ExtractUpstreamErrorCode(responseBody) == "deactivated_workspace"
}
