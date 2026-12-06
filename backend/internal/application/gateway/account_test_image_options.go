package gateway

import (
	"context"
	"fmt"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

type AccountImageTestOptions struct {
	OutputFormat    string                  `json:"output_format,omitempty"`
	FrameCount      *int                    `json:"frame_count,omitempty"`
	FrameDurationMS *int                    `json:"frame_duration_ms,omitempty"`
	SVG             *OpenAIImagesSVGOptions `json:"svg,omitempty"`
}

type AccountImageTestOptionsKey struct{}

func accountImageTestOptions(ctx context.Context) AccountImageTestOptions {
	options, _ := ctx.Value(AccountImageTestOptionsKey{}).(AccountImageTestOptions)
	return options
}

func BuildAccountImageTestRequest(ctx context.Context, account *domain.Account, model, prompt string) (*OpenAIImagesRequest, error) {
	options := accountImageTestOptions(ctx)
	format := strings.ToLower(strings.TrimSpace(options.OutputFormat))
	if !UsesCodexDirectImages(model) && (format == "svg" || format == "gif" || options.FrameCount != nil || options.FrameDurationMS != nil || options.SVG != nil) {
		return nil, fmt.Errorf("SVG and GIF tests require a GPT Image 2.6 model")
	}
	parsed := &OpenAIImagesRequest{
		Endpoint: domain.OpenAIImagesGenerationsEndpoint, Model: strings.TrimSpace(model), Prompt: prompt,
		Size: account.OpenAIImageTestSize(), OutputFormat: format,
		FrameCount: options.FrameCount, FrameDurationMS: options.FrameDurationMS, SVG: options.SVG,
	}
	if format == "gif" && parsed.Size == "" {
		parsed.Size = "auto"
	}
	parsed.ExplicitSize = parsed.Size != ""
	applyOpenAIImagesDefaults(parsed)
	if err := validateOpenAIImages26Options(parsed, parsed.Model); err != nil {
		return nil, err
	}
	return parsed, nil
}
