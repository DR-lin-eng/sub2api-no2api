package domain

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"strings"
)

type OpenAIImagesCapability string

const (
	OpenAIImagesCapabilityAPIKey    OpenAIImagesCapability = "images-apikey"
	OpenAIImagesCapabilityBasic     OpenAIImagesCapability = "images-basic"
	OpenAIImagesCapabilityNative    OpenAIImagesCapability = "images-native"
	OpenAIImagesCapabilityForcedAPI OpenAIImagesCapability = "images-forced-api"
)

func IsGeminiImageOutputModel(model string) bool {
	model = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(model)), "models/")
	return model == "gemini-nano-banana-3" || strings.HasPrefix(model, "gemini-nano-banana-3-") || strings.HasPrefix(model, "gemini-") && (strings.HasSuffix(model, "-image") || strings.Contains(model, "-image-"))
}

// IsImageGenerationSafetyModel only classifies safety evidence. This does
// not authorize an image model or change provider routing.
func IsImageGenerationSafetyModel(model string) bool {
	m := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(model)), "models/")
	return IsOpenAIImageGenerationModel(m) || m == "grok-imagine-1" || IsGeminiImageOutputModel(m) ||
		strings.HasPrefix(m, "dall-e-") || strings.HasPrefix(m, "chatgpt-image-") ||
		strings.HasPrefix(m, "imagen-") || (strings.HasPrefix(m, "grok-") && strings.Contains(m, "-image"))
}

func IsOpenAIImageGenerationModel(model string) bool {
	return IsGPTImageGenerationModel(model) || IsGrokImageGenerationModel(model)
}

// IsGPTImageGenerationModel identifies the GPT native image-generation model family.
func IsGPTImageGenerationModel(model string) bool {
	model = strings.ToLower(strings.TrimSpace(model))
	return strings.HasPrefix(model, "gpt-image-")
}

func IsGrokImageGenerationModel(model string) bool {
	model = strings.ToLower(strings.TrimSpace(model))
	return model == "grok-imagine" ||
		model == "grok-imagine-edit" ||
		strings.HasPrefix(model, "grok-imagine-image")
}

const (
	OpenAIImagesGenerationsEndpoint = "/v1/images/generations"
	OpenAIImagesEditsEndpoint       = "/v1/images/edits"

	OpenAIImagesGenerationsURL = "https://api.openai.com/v1/images/generations"
	OpenAIImagesEditsURL       = "https://api.openai.com/v1/images/edits"

	OpenAIChatGPTStartURL                  = "https://chatgpt.com/"
	OpenAIChatGPTFilesURL                  = "https://chatgpt.com/backend-api/files"
	OpenAIImageBackendUserAgent            = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
	OpenAIImageMaxDownloadBytes            = 50 << 20 // 50 MiB per image download
	OpenAIImageMaxUploadPartSize           = 50 << 20 // GPT image edits: maximum bytes per multipart part
	OpenAIImageMaxMultipartParts           = 64
	OpenAIImagesResponsesMainModel         = "gpt-5.6-luna"
	OpenAIImagesVerbatimPromptInstructions = "When invoking the image_generation tool, use the user's image prompt verbatim. Do not rewrite, expand, summarize, embellish, translate, normalize punctuation, or add or remove visual details or constraints. Preserve the original language, wording, capitalization, quotes, and punctuation exactly."
)

type OpenAIImagesUpload struct {
	FieldName   string
	FileName    string
	ContentType string
	Data        []byte
	Width       int
	Height      int
}

func (u OpenAIImagesUpload) ModerationDataURL() string {
	if len(u.Data) == 0 {
		return ""
	}
	contentType := strings.TrimSpace(u.ContentType)
	if contentType == "" {
		contentType = http.DetectContentType(u.Data)
	}
	if !strings.HasPrefix(strings.ToLower(contentType), "image/") {
		return ""
	}
	return fmt.Sprintf("data:%s;base64,%s", contentType, base64.StdEncoding.EncodeToString(u.Data))
}

func NormalizeOpenAIImageSizeTier(size string) string {
	return NormalizeImageBillingTierOrDefault(size)
}
