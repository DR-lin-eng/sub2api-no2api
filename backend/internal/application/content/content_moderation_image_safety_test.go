//go:build unit

package content

import (
	"net/http"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/stretchr/testify/require"
)

func TestImageSafetyRefusalCode(t *testing.T) {
	tests := []struct {
		name string
		err  *domain.OpenAIImagesUpstreamError
		want string
	}{
		{name: "nil", err: nil, want: ""},
		{name: "structured code", err: &domain.OpenAIImagesUpstreamError{StatusCode: http.StatusBadRequest, Code: "Content_Policy_Violation"}, want: "content_policy_violation"},
		{name: "structured code on 403", err: &domain.OpenAIImagesUpstreamError{StatusCode: http.StatusForbidden, Code: "moderation_blocked"}, want: "moderation_blocked"},
		{name: "message only 400", err: &domain.OpenAIImagesUpstreamError{StatusCode: http.StatusBadRequest, Message: "Your request was rejected by the safety system."}, want: imageSafetyMessageRefusalCode},
		{name: "chinese message", err: &domain.OpenAIImagesUpstreamError{StatusCode: http.StatusBadRequest, Message: "请求触发内容审核"}, want: imageSafetyMessageRefusalCode},
		{name: "message with param is validation", err: &domain.OpenAIImagesUpstreamError{StatusCode: http.StatusBadRequest, Param: "prompt", Message: "violates content policy"}, want: ""},
		{name: "moderation parameter rejection", err: &domain.OpenAIImagesUpstreamError{StatusCode: http.StatusBadRequest, Message: "Unrecognized request argument supplied: moderation"}, want: ""},
		{name: "parameter wording wins", err: &domain.OpenAIImagesUpstreamError{StatusCode: http.StatusBadRequest, Message: "Unknown parameter: content_filter"}, want: ""},
		{name: "message fallback is 400 only", err: &domain.OpenAIImagesUpstreamError{StatusCode: http.StatusForbidden, Message: "rejected by the safety system"}, want: ""},
		{name: "account failure", err: &domain.OpenAIImagesUpstreamError{StatusCode: http.StatusTooManyRequests, Code: "content_filter"}, want: ""},
		{name: "synthesized from model text", err: &domain.OpenAIImagesUpstreamError{StatusCode: http.StatusBadRequest, Code: "content_policy_violation", SynthesizedFromModelText: true}, want: ""},
		{name: "unrelated 400", err: &domain.OpenAIImagesUpstreamError{StatusCode: http.StatusBadRequest, Message: "size must be one of 1024x1024"}, want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, imageSafetyRefusalCode(tt.err))
		})
	}
}
