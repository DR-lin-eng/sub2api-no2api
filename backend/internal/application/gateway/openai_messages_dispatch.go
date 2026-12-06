package gateway

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

func SanitizeGroupMessagesDispatchFields(g *domain.Group) {
	if g == nil || g.Platform == domain.PlatformOpenAI || g.Platform == domain.PlatformComposite {
		return
	}
	g.AllowMessagesDispatch = false
	g.DefaultMappedModel = ""
	g.MessagesDispatchModelConfig = domain.OpenAIMessagesDispatchModelConfig{}
}
