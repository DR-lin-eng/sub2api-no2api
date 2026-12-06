package gateway

import (
	"context"
	"fmt"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/chatgptimages"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/upstreamerror"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type ChatGPTAppImageTestDependencies struct {
	Gateway     *OpenAIGatewayService     `json:"-" yaml:"-"`
	Config      *config.Config            `json:"-" yaml:"-"`
	Upstream    ports.HTTPUpstream        `json:"-" yaml:"-"`
	Accounts    ports.AccountRepository   `json:"-" yaml:"-"`
	Settings    GatewaySettingsReader     `json:"-" yaml:"-"`
	TLSProfiles GatewayTLSProfileResolver `json:"-" yaml:"-"`
}

// RunChatGPTAppImageTest retains the image session lifecycle and emitted probe events.
func RunChatGPTAppImageTest(c *gin.Context, ctx context.Context, account *domain.Account, model, prompt string, deps ChatGPTAppImageTestDependencies, emit func(*gin.Context, domain.TestEvent), fail func(*gin.Context, string) error) error {

	parsed, err := BuildAccountImageTestRequest(ctx, account, model, prompt)
	if err != nil {
		return fail(c, err.Error())
	}
	c.Writer.Header().Set("Content-Type", "text/event-stream")
	c.Writer.Header().Set("Cache-Control", "no-cache")
	c.Writer.Header().Set("X-Accel-Buffering", "no")
	c.Writer.Flush()
	emit(c, domain.TestEvent{Type: "test_start", Model: model})
	emit(c, domain.TestEvent{Type: "content", Text: "Calling ChatGPT App image generation...\n"})
	gateway := deps.Gateway
	if gateway == nil {
		gateway = &OpenAIGatewayService{cfg: deps.Config, httpUpstream: deps.Upstream, accountRepo: deps.Accounts, settingService: nilcontract.Normalize[GatewaySettingsReader](deps.Settings), tlsFPProfileService: nilcontract.Normalize[GatewayTLSProfileResolver](deps.TLSProfiles)}
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Minute)
	defer cancel()
	session, err := gateway.newChatGPTImageSession(ctx, c, account)
	if err != nil {
		return fail(c, upstreamerror.SanitizeUpstreamErrorMessage(err.Error()))
	}
	session.model = model
	timezone := "UTC"
	if enabled, configured := gatewaySettings(deps.Settings).GetOpenAIRequestTimezoneSettings(ctx); enabled {
		timezone = configured
	}
	prompt = chatGPTAppImagePrompt(parsed, prompt)
	payload := chatgptimages.Conversation(prompt, OpenAIImagesResponsesMainModelValue(), uuid.NewString(), uuid.NewString(), uuid.NewString(), timezone, nil)
	decoder := &chatgptimages.Decoder{}
	if err = session.generate(ctx, payload, decoder); err != nil {
		return fail(c, upstreamerror.SanitizeUpstreamErrorMessage(err.Error()))
	}
	images, err := session.materialize(ctx, decoder)
	if err != nil || len(images) == 0 {
		return fail(c, "ChatGPT App image test returned no complete image")
	}
	for _, item := range images {
		if err := validateChatGPTAppImageOutput(parsed, item); err != nil {
			return fail(c, err.Error())
		}
		mimeType := OpenAIImageOutputMIMEType(item.OutputFormat)
		emit(c, domain.TestEvent{Type: "image", ImageURL: fmt.Sprintf("data:%s;base64,%s", mimeType, item.Result), MimeType: mimeType})
	}
	emit(c, domain.TestEvent{Type: "test_complete", Success: true})
	return nil

}

// RunChatGPTAppImageTest reuses this gateway's existing session and runtime state.
func (s *OpenAIGatewayService) RunChatGPTAppImageTest(c *gin.Context, ctx context.Context, account *domain.Account, model, prompt string, deps ChatGPTAppImageTestDependencies, emit func(*gin.Context, domain.TestEvent), fail func(*gin.Context, string) error) error {
	deps.Gateway = s
	return RunChatGPTAppImageTest(c, ctx, account, model, prompt, deps, emit, fail)
}
