package accounts

import (
	context "context"
	fmt "fmt"

	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	domain "github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	gin "github.com/gin-gonic/gin"
)

type accountTestForceLegacyImagesKey struct{}

func WithAccountImageTestOptions(ctx context.Context, options gatewaycore.AccountImageTestOptions) context.Context {
	return context.WithValue(ctx, gatewaycore.AccountImageTestOptionsKey{}, options)
}

func withAccountTestForceLegacyImages(ctx context.Context) context.Context {
	return context.WithValue(ctx, accountTestForceLegacyImagesKey{}, true)
}

func accountTestForceLegacyImages(ctx context.Context) bool {
	forced, _ := ctx.Value(accountTestForceLegacyImagesKey{}).(bool)
	return forced
}

func (s *AccountTestService) sendAccountImageTestResult(c *gin.Context, parsed *gatewaycore.OpenAIImagesRequest, image, format, revised string) error {
	if revised != "" {
		s.sendEvent(c, domain.TestEvent{Type: "content", Text: revised})
	}
	if format == "" {
		format = parsed.OutputFormat
	}
	if parsed.OutputFormat == "gif" || parsed.OutputFormat == "svg" {
		format = parsed.OutputFormat
	}
	mimeType := gatewaycore.OpenAIImageOutputMIMEType(format)
	normalized, err := gatewaycore.NormalizeOpenAIImageOutput(image, format)
	if err != nil {
		return s.sendErrorAndEnd(c, fmt.Sprintf("upstream returned invalid %s image data: %s", format, err))
	}
	if format == "gif" {
		if err := gatewaycore.ValidateAccountImageTestOutput(normalized, "gif"); err != nil {
			return s.sendErrorAndEnd(c, err.Error())
		}
	}
	s.sendEvent(c, domain.TestEvent{Type: "image", ImageURL: "data:" + mimeType + ";base64," + normalized, MimeType: mimeType})
	return nil
}
