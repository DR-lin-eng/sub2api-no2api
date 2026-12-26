package gateway

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/accounttransport"
	appcatalog "github.com/DR-lin-eng/sub2api-no2api/internal/application/catalog"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/logger"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/responseheaders"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/upstreamerror"
	"github.com/gin-gonic/gin"
	req "github.com/imroc/req/v3"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

// openAIImagesResponsesMainModelValue selects the Responses driver independently
// of the image_generation tool model. The environment override is read per
// request so a restarted Compose container can switch drivers without a rebuild.
func OpenAIImagesResponsesMainModelValue() string {
	if model := strings.TrimSpace(os.Getenv("SUB2API_IMAGES_MAIN_MODEL")); model != "" {
		return model
	}
	return domain.OpenAIImagesResponsesMainModel
}

type OpenAIImagesRequest struct {
	Endpoint           string
	ContentType        string
	Multipart          bool
	Model              string
	ExplicitModel      bool
	Prompt             string
	Stream             bool
	N                  int
	Size               string
	ExplicitSize       bool
	SizeTier           string
	ResponseFormat     string
	Quality            string
	Complexity         string
	Background         string
	OutputFormat       string
	Moderation         string
	InputFidelity      string
	Style              string
	SafetyIdentifier   string
	User               string
	OutputCompression  *int
	PartialImages      *int
	FrameCount         *int
	FrameDurationMS    *int
	SVG                *OpenAIImagesSVGOptions
	HasMask            bool
	HasNativeOptions   bool
	RequiredCapability domain.OpenAIImagesCapability
	InputImageURLs     []string
	MaskImageURL       string
	Uploads            []domain.OpenAIImagesUpload
	MaskUpload         *domain.OpenAIImagesUpload
	MarkupImageURL     string
	MarkupUpload       *domain.OpenAIImagesUpload
	Body               []byte
	bodyHash           string
}

// Keep SVG author options separate from the image model and its complexity.
type OpenAIImagesSVGOptions struct {
	Model     string `json:"model"`
	Reasoning *struct {
		Effort string `json:"effort,omitempty"`
	} `json:"reasoning,omitempty"`
}

func (r *OpenAIImagesRequest) ModerationBody() []byte {
	if r == nil {
		return nil
	}
	payload := map[string]any{}
	if prompt := strings.TrimSpace(r.Prompt); prompt != "" {
		payload["prompt"] = prompt
	}
	images := r.moderationImages()
	if len(images) > 0 {
		payload["images"] = images
	}
	if len(payload) == 0 {
		return nil
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil
	}
	return body
}

func (r *OpenAIImagesRequest) moderationImages() []map[string]string {
	if r == nil {
		return nil
	}
	images := make([]map[string]string, 0, len(r.InputImageURLs)+len(r.Uploads)+1)
	for _, imageURL := range r.InputImageURLs {
		imageURL = strings.TrimSpace(imageURL)
		if imageURL != "" {
			images = append(images, map[string]string{"image_url": imageURL})
		}
	}
	for _, upload := range r.Uploads {
		if dataURL := upload.ModerationDataURL(); dataURL != "" {
			images = append(images, map[string]string{"image_url": dataURL})
		}
	}
	if maskURL := strings.TrimSpace(r.MaskImageURL); maskURL != "" {
		images = append(images, map[string]string{"image_url": maskURL})
	}
	if r.MaskUpload != nil {
		if dataURL := r.MaskUpload.ModerationDataURL(); dataURL != "" {
			images = append(images, map[string]string{"image_url": dataURL})
		}
	}
	if markupURL := strings.TrimSpace(r.MarkupImageURL); markupURL != "" {
		images = append(images, map[string]string{"image_url": markupURL})
	}
	if r.MarkupUpload != nil {
		if dataURL := r.MarkupUpload.ModerationDataURL(); dataURL != "" {
			images = append(images, map[string]string{"image_url": dataURL})
		}
	}
	return images
}

func (r *OpenAIImagesRequest) IsEdits() bool {
	return r != nil && r.Endpoint == domain.OpenAIImagesEditsEndpoint
}

func (r *OpenAIImagesRequest) StickySessionSeed() string {
	if r == nil {
		return ""
	}
	parts := []string{
		"openai-images",
		strings.TrimSpace(r.Endpoint),
		strings.TrimSpace(r.Model),
		strings.TrimSpace(r.Size),
		strings.TrimSpace(r.Prompt),
	}
	seed := strings.Join(parts, "|")
	if strings.TrimSpace(r.Prompt) == "" && r.bodyHash != "" {
		seed += "|body=" + r.bodyHash
	}
	return seed
}

func (s *OpenAIGatewayService) ParseOpenAIImagesRequest(c *gin.Context, body []byte) (*OpenAIImagesRequest, error) {
	if c == nil || c.Request == nil {
		return nil, fmt.Errorf("missing request context")
	}
	endpoint := normalizeOpenAIImagesEndpointPath(c.Request.URL.Path)
	if endpoint == "" {
		return nil, fmt.Errorf("unsupported images endpoint")
	}

	contentType := strings.TrimSpace(c.GetHeader("Content-Type"))
	req := &OpenAIImagesRequest{
		Endpoint:    endpoint,
		ContentType: contentType,
		N:           1,
		Body:        body,
	}
	if len(body) > 0 {
		sum := sha256.Sum256(body)
		req.bodyHash = hex.EncodeToString(sum[:8])
	}

	mediaType, _, err := mime.ParseMediaType(contentType)
	if err == nil && strings.EqualFold(mediaType, "multipart/form-data") {
		req.Multipart = true
		if parseErr := parseOpenAIImagesMultipartRequest(body, contentType, req); parseErr != nil {
			return nil, parseErr
		}
	} else {
		if len(body) == 0 {
			return nil, fmt.Errorf("request body is empty")
		}
		if !gjson.ValidBytes(body) {
			return nil, fmt.Errorf("failed to parse request body")
		}
		if parseErr := parseOpenAIImagesJSONRequest(body, req); parseErr != nil {
			return nil, parseErr
		}
	}

	applyOpenAIImagesDefaults(req)
	if platform, _ := routing.ResolvedTargetPlatformFromContext(c.Request.Context()); platform == domain.PlatformOpenAI {
		if mapped, ok := routing.ResolvedUpstreamModelFromContext(c.Request.Context()); ok && gatewayprotocol.IsGeminiImageOutputModel(mapped) {
			req.Model = mapped
		}
	}
	if err := parseAndValidateOpenAIImages26Options(req); err != nil {
		return nil, err
	}
	if !gatewayprotocol.IsGeminiImageOutputModel(req.Model) {
		if err := s.validateOpenAIImagesModel(c.Request.Context(), req.Model); err != nil {
			return nil, err
		}
	}
	if err := validateOpenAIImagesResponseFormat(req.ResponseFormat); err != nil {
		return nil, err
	}
	req.SizeTier = domain.NormalizeOpenAIImageSizeTier(req.Size)
	req.RequiredCapability = classifyOpenAIImagesCapability(req)
	return req, nil
}

func parseOpenAIImagesJSONRequest(body []byte, req *OpenAIImagesRequest) error {
	if modelResult := gjson.GetBytes(body, "model"); modelResult.Exists() {
		req.Model = strings.TrimSpace(modelResult.String())
		req.ExplicitModel = req.Model != ""
	}
	req.Prompt = strings.TrimSpace(gjson.GetBytes(body, "prompt").String())

	if streamResult := gjson.GetBytes(body, "stream"); streamResult.Exists() {
		if streamResult.Type != gjson.True && streamResult.Type != gjson.False {
			return fmt.Errorf("invalid stream field type")
		}
		req.Stream = streamResult.Bool()
	}

	if nResult := gjson.GetBytes(body, "n"); nResult.Exists() {
		if nResult.Type != gjson.Number {
			return fmt.Errorf("invalid n field type")
		}
		req.N = int(nResult.Int())
		if req.N <= 0 {
			return fmt.Errorf("n must be greater than 0")
		}
	}

	if sizeResult := gjson.GetBytes(body, "size"); sizeResult.Exists() {
		req.Size = strings.TrimSpace(sizeResult.String())
		req.ExplicitSize = req.Size != ""
	}
	req.ResponseFormat = strings.ToLower(strings.TrimSpace(gjson.GetBytes(body, "response_format").String()))
	req.Quality = strings.TrimSpace(gjson.GetBytes(body, "quality").String())
	req.Complexity = strings.TrimSpace(gjson.GetBytes(body, "complexity").String())
	req.Background = strings.TrimSpace(gjson.GetBytes(body, "background").String())
	req.OutputFormat = strings.TrimSpace(gjson.GetBytes(body, "output_format").String())
	req.Moderation = strings.TrimSpace(gjson.GetBytes(body, "moderation").String())
	req.InputFidelity = strings.TrimSpace(gjson.GetBytes(body, "input_fidelity").String())
	req.Style = strings.TrimSpace(gjson.GetBytes(body, "style").String())
	if outputCompression := gjson.GetBytes(body, "output_compression"); outputCompression.Exists() {
		if outputCompression.Type != gjson.Number {
			return fmt.Errorf("invalid output_compression field type")
		}
		v := int(outputCompression.Int())
		req.OutputCompression = &v
	}
	if partialImages := gjson.GetBytes(body, "partial_images"); partialImages.Exists() {
		if partialImages.Type != gjson.Number {
			return fmt.Errorf("invalid partial_images field type")
		}
		v := int(partialImages.Int())
		req.PartialImages = &v
	}
	for _, field := range []struct {
		name string
		dest any
	}{
		{"frame_count", &req.FrameCount},
		{"frame_duration_ms", &req.FrameDurationMS},
		{"svg", &req.SVG},
	} {
		if value := gjson.GetBytes(body, field.name); value.Exists() {
			if err := json.Unmarshal([]byte(value.Raw), field.dest); err != nil {
				return fmt.Errorf("invalid %s field: %w", field.name, err)
			}
		}
	}
	hasExplicitImagesField := false
	if images := gjson.GetBytes(body, "images"); images.Exists() && images.Type != gjson.Null {
		hasExplicitImagesField = true
		if !images.IsArray() {
			return fmt.Errorf("invalid images field type")
		}
		for _, item := range images.Array() {
			imageURL, err := extractOpenAIImagesJSONInputURL(item, "images[]")
			if err != nil {
				return err
			}
			if imageURL != "" {
				req.InputImageURLs = append(req.InputImageURLs, imageURL)
			}
		}
	}
	if singleImage := gjson.GetBytes(body, "image"); singleImage.Exists() && singleImage.Type != gjson.Null {
		hasExplicitImagesField = true
		switch {
		case singleImage.IsArray():
			for _, item := range singleImage.Array() {
				imageURL, err := extractOpenAIImagesJSONInputURL(item, "image[]")
				if err != nil {
					return err
				}
				if imageURL != "" {
					req.InputImageURLs = append(req.InputImageURLs, imageURL)
				}
			}
		default:
			imageURL, err := extractOpenAIImagesJSONInputURL(singleImage, "image")
			if err != nil {
				return err
			}
			if imageURL != "" {
				req.InputImageURLs = append(req.InputImageURLs, imageURL)
			}
		}
	}
	if mask := gjson.GetBytes(body, "mask"); mask.Exists() && mask.Type != gjson.Null {
		maskImageURL, err := extractOpenAIImagesJSONInputURL(mask, "mask")
		if err != nil {
			return err
		}
		if maskImageURL != "" {
			req.MaskImageURL = maskImageURL
			req.HasMask = true
		}
	}
	if markup := gjson.GetBytes(body, "markup"); markup.Exists() && markup.Type != gjson.Null {
		if !markup.IsObject() {
			return fmt.Errorf("invalid markup field type")
		}
		if markup.Get("file_id").Exists() {
			return fmt.Errorf("markup.file_id is not supported (use markup.image_url instead)")
		}
		req.MarkupImageURL = strings.TrimSpace(markup.Get("image_url").String())
		if req.MarkupImageURL == "" {
			req.MarkupImageURL = strings.TrimSpace(markup.Get("url").String())
		}
		if req.MarkupImageURL == "" {
			return fmt.Errorf("markup.image_url is required")
		}
	}
	if (req.IsEdits() || hasExplicitImagesField || req.MaskImageURL != "" || req.MarkupImageURL != "") && len(req.InputImageURLs) == 0 {
		return fmt.Errorf("images[].image_url is required")
	}
	req.HasNativeOptions = hasOpenAINativeImageOptions(func(path string) bool {
		v := gjson.GetBytes(body, path)
		return v.Exists() && v.Type != gjson.Null
	})
	return nil
}

func extractOpenAIImagesJSONInputURL(value gjson.Result, field string) (string, error) {
	if !value.Exists() || value.Type == gjson.Null {
		return "", nil
	}
	if value.Type == gjson.String {
		trimmed := strings.TrimSpace(value.String())
		if trimmed == "" {
			return "", fmt.Errorf("%s.image_url is required", field)
		}
		return trimmed, nil
	}
	if !value.IsObject() {
		return "", fmt.Errorf("invalid %s field type", field)
	}
	if value.Get("file_id").Exists() {
		return "", fmt.Errorf("%s.file_id is not supported (use %s.image_url instead)", field, field)
	}
	if imageURL := strings.TrimSpace(value.Get("image_url").String()); imageURL != "" {
		return imageURL, nil
	}
	if imageURL := strings.TrimSpace(value.Get("url").String()); imageURL != "" {
		return imageURL, nil
	}
	return "", fmt.Errorf("%s.image_url is required", field)
}

func parseOpenAIImagesMultipartRequest(body []byte, contentType string, req *OpenAIImagesRequest) error {
	_, params, err := mime.ParseMediaType(contentType)
	if err != nil {
		return fmt.Errorf("invalid multipart content-type: %w", err)
	}
	boundary := strings.TrimSpace(params["boundary"])
	if boundary == "" {
		return fmt.Errorf("multipart boundary is required")
	}

	reader := multipart.NewReader(bytes.NewReader(body), boundary)
	partCount := 0
	for {
		part, err := reader.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("read multipart body: %w", err)
		}
		partCount++
		if partCount > domain.OpenAIImageMaxMultipartParts {
			_ = part.Close()
			return fmt.Errorf("multipart request exceeds %d parts", domain.OpenAIImageMaxMultipartParts)
		}
		name := strings.TrimSpace(part.FormName())
		if name == "" {
			_ = part.Close()
			continue
		}

		data, err := gatewayprotocol.ReadOpenAIImageMultipartPart(part, name)
		_ = part.Close()
		if err != nil {
			return err
		}

		fileName := strings.TrimSpace(part.FileName())
		if fileName != "" {
			partContentType := strings.TrimSpace(part.Header.Get("Content-Type"))
			if (name == "mask" || name == "markup") && len(data) > 0 {
				width, height := parseOpenAIImageDimensions(part.Header)
				upload := domain.OpenAIImagesUpload{
					FieldName:   name,
					FileName:    fileName,
					ContentType: partContentType,
					Data:        data,
					Width:       width,
					Height:      height,
				}
				if name == "mask" {
					req.HasMask = true
					req.MaskUpload = &upload
				} else {
					req.HasNativeOptions = true
					req.MarkupUpload = &upload
				}
			}
			if name == "image" || strings.HasPrefix(name, "image[") {
				width, height := parseOpenAIImageDimensions(part.Header)
				req.Uploads = append(req.Uploads, domain.OpenAIImagesUpload{
					FieldName:   name,
					FileName:    fileName,
					ContentType: partContentType,
					Data:        data,
					Width:       width,
					Height:      height,
				})
			}
			continue
		}

		value := strings.TrimSpace(string(data))
		switch name {
		case "model":
			req.Model = value
			req.ExplicitModel = value != ""
		case "prompt":
			req.Prompt = value
		case "size":
			req.Size = value
			req.ExplicitSize = value != ""
		case "response_format":
			req.ResponseFormat = strings.ToLower(value)
		case "stream":
			parsed, err := strconv.ParseBool(value)
			if err != nil {
				return fmt.Errorf("invalid stream field value")
			}
			req.Stream = parsed
		case "n":
			n, err := strconv.Atoi(value)
			if err != nil || n <= 0 {
				return fmt.Errorf("n must be a positive integer")
			}
			req.N = n
		case "quality":
			req.Quality = value
			req.HasNativeOptions = true
		case "complexity":
			req.Complexity = value
			req.HasNativeOptions = true
		case "background":
			req.Background = value
			req.HasNativeOptions = true
		case "output_format":
			req.OutputFormat = value
			req.HasNativeOptions = true
		case "moderation":
			req.Moderation = value
			req.HasNativeOptions = true
		case "input_fidelity":
			req.InputFidelity = value
			req.HasNativeOptions = true
		case "style":
			req.Style = value
			req.HasNativeOptions = true
		case "safety_identifier":
			req.SafetyIdentifier = value
		case "user":
			req.User = value
		case "output_compression":
			n, err := strconv.Atoi(value)
			if err != nil {
				return fmt.Errorf("invalid output_compression field value")
			}
			req.OutputCompression = &n
			req.HasNativeOptions = true
		case "partial_images":
			n, err := strconv.Atoi(value)
			if err != nil {
				return fmt.Errorf("invalid partial_images field value")
			}
			req.PartialImages = &n
			req.HasNativeOptions = true
		case "frame_count", "frame_duration_ms":
			n, err := strconv.Atoi(value)
			if err != nil {
				return fmt.Errorf("invalid %s field value", name)
			}
			if name == "frame_count" {
				req.FrameCount = &n
			} else {
				req.FrameDurationMS = &n
			}
			req.HasNativeOptions = true
		case "svg":
			if err := json.Unmarshal(data, &req.SVG); err != nil {
				return fmt.Errorf("invalid svg field: %w", err)
			}
			req.HasNativeOptions = true
		default:
			if isOpenAINativeImageOption(name) && value != "" {
				req.HasNativeOptions = true
			}
		}
	}

	if len(req.Uploads) == 0 && req.IsEdits() {
		return fmt.Errorf("image file is required")
	}
	return nil
}

func parseOpenAIImageDimensions(_ textproto.MIMEHeader) (int, int) {
	return 0, 0
}

func applyOpenAIImagesDefaults(req *OpenAIImagesRequest) {
	if req == nil {
		return
	}
	if req.N <= 0 {
		req.N = 1
	}
	if strings.TrimSpace(req.Model) != "" {
		req.Model = strings.TrimSpace(req.Model)
		return
	}
	req.Model = "gpt-image-2"
}

func validateOpenAIImagesModel(model string) error {
	model = strings.TrimSpace(model)
	if domain.IsOpenAIImageGenerationModel(model) {
		return nil
	}
	if model == "" {
		return fmt.Errorf("images endpoint requires an image model")
	}
	return fmt.Errorf("images endpoint requires an image model, got %q", model)
}

func (s *OpenAIGatewayService) validateOpenAIImagesModel(ctx context.Context, model string) error {
	if err := validateOpenAIImagesModel(model); err == nil {
		return nil
	}
	configured, err := s.hasCustomModelCapability(ctx, model, "image")
	if err != nil {
		return fmt.Errorf("failed to resolve custom model capabilities: %w", err)
	}
	if configured {
		return nil
	}
	return validateOpenAIImagesModel(model)
}

func (s *OpenAIGatewayService) validateOpenAIImagesMappedModel(
	ctx context.Context,
	upstreamModel string,
	configuredModels ...string,
) error {
	if err := validateOpenAIImagesModel(upstreamModel); err == nil {
		return nil
	}
	for _, model := range append(configuredModels, upstreamModel) {
		configured, err := s.hasCustomModelCapability(ctx, model, "image")
		if err != nil {
			return fmt.Errorf("failed to resolve custom model capabilities: %w", err)
		}
		if configured {
			return nil
		}
	}
	return validateOpenAIImagesModel(upstreamModel)
}

func (s *OpenAIGatewayService) hasCustomModelCapability(
	ctx context.Context,
	model string,
	capability string,
) (bool, error) {
	if s == nil || s.customModelCapabilities == nil {
		return false, nil
	}
	return s.customModelCapabilities.HasCapability(ctx, model, capability)
}

func (s *OpenAIGatewayService) resolveCustomModelRequestAdapter(
	ctx context.Context,
	models ...string,
) (map[string]any, bool, error) {
	if s == nil || s.customModelCapabilities == nil {
		return nil, false, nil
	}
	seen := make(map[string]struct{}, len(models))
	for _, model := range models {
		key := strings.ToLower(strings.TrimSpace(model))
		if key == "" {
			continue
		}
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		adapter, configured, err := s.customModelCapabilities.ResolveRequestAdapter(ctx, model)
		if err != nil {
			return nil, false, err
		}
		if configured {
			return adapter, true, nil
		}
	}
	return nil, false, nil
}

func validateOpenAIImagesResponseFormat(responseFormat string) error {
	switch strings.ToLower(strings.TrimSpace(responseFormat)) {
	case "", "b64_json", "url":
		return nil
	default:
		return fmt.Errorf("response_format must be one of b64_json or url")
	}
}

func normalizeOpenAIImagesEndpointPath(path string) string {
	trimmed := strings.TrimSpace(path)
	switch {
	case strings.Contains(trimmed, "/images/generations"):
		return domain.OpenAIImagesGenerationsEndpoint
	case strings.Contains(trimmed, "/images/edits"):
		return domain.OpenAIImagesEditsEndpoint
	default:
		return ""
	}
}

func (req *OpenAIImagesRequest) RequiredCapabilityForModel(model string) domain.OpenAIImagesCapability {
	if gatewayprotocol.IsGeminiImageOutputModel(model) {
		return domain.OpenAIImagesCapabilityAPIKey
	}
	return req.RequiredCapability
}

func classifyOpenAIImagesCapability(req *OpenAIImagesRequest) domain.OpenAIImagesCapability {
	if req != nil && gatewayprotocol.IsGeminiImageOutputModel(req.Model) {
		return domain.OpenAIImagesCapabilityAPIKey
	}
	if req == nil {
		return domain.OpenAIImagesCapabilityNative
	}
	if req.ExplicitModel || req.ExplicitSize {
		return domain.OpenAIImagesCapabilityNative
	}
	model := strings.ToLower(strings.TrimSpace(req.Model))
	if !strings.HasPrefix(model, "gpt-image-") {
		return domain.OpenAIImagesCapabilityNative
	}
	if req.Stream || req.N != 1 || req.HasMask || req.HasNativeOptions {
		return domain.OpenAIImagesCapabilityNative
	}
	if req.IsEdits() && !req.Multipart {
		return domain.OpenAIImagesCapabilityNative
	}
	if req.ResponseFormat != "" && req.ResponseFormat != "b64_json" {
		return domain.OpenAIImagesCapabilityNative
	}
	return domain.OpenAIImagesCapabilityBasic
}

func hasOpenAINativeImageOptions(exists func(path string) bool) bool {
	for _, path := range []string{
		"background",
		"quality",
		"complexity",
		"style",
		"output_format",
		"output_compression",
		"moderation",
		"input_fidelity",
		"partial_images",
		"frame_count",
		"frame_duration_ms",
		"svg",
		"markup",
	} {
		if exists(path) {
			return true
		}
	}
	return false
}

func isOpenAINativeImageOption(name string) bool {
	switch strings.TrimSpace(strings.ToLower(name)) {
	case "background", "quality", "complexity", "style", "output_format", "output_compression", "moderation", "input_fidelity", "partial_images", "frame_count", "frame_duration_ms", "svg", "markup":
		return true
	default:
		return false
	}
}

func (s *OpenAIGatewayService) ForwardImages(
	ctx context.Context,
	c *gin.Context,
	account *domain.Account,
	body []byte,
	parsed *OpenAIImagesRequest,
	channelMappedModel string,
) (*domain.OpenAIForwardResult, error) {
	if err := s.openAIAccountRuntimeBlockedFailover(account); err != nil {
		return nil, err
	}
	if parsed == nil {
		return nil, fmt.Errorf("parsed images request is required")
	}
	if account.Type != domain.AccountTypeAPIKey {
		model := gatewayprotocol.FirstNonEmptyString(channelMappedModel, parsed.Model)
		if gatewayprotocol.IsGeminiImageOutputModel(parsed.Model) || gatewayprotocol.IsGeminiImageOutputModel(model) || gatewayprotocol.IsGeminiImageOutputModel(account.GetMappedModel(model)) {
			return nil, fmt.Errorf("images endpoint requires an image model compatible with this account")
		}
	}
	switch account.Type {
	case domain.AccountTypeAPIKey:
		return s.forwardOpenAIImagesAPIKey(ctx, c, account, body, parsed, channelMappedModel)
	case domain.AccountTypeOAuth:
		credentialAccount, err := gatewayprotocol.ResolveCredentialAccount(ctx, s.accountRepo, account)
		if err != nil {
			return nil, err
		}
		if credentialAccount.IsOpenAISIWC() {
			return s.forwardOpenAIImagesAPIKey(ctx, c, account, body, parsed, channelMappedModel)
		}
		if s.useChatGPTAppImages(ctx, c, credentialAccount) && !openAIImagesRequiresNativeProtocol(parsed) {
			return s.forwardChatGPTAppImages(ctx, c, account, parsed, channelMappedModel)
		}
		return s.forwardOpenAIImagesOAuth(ctx, c, account, parsed, channelMappedModel)
	default:
		return nil, fmt.Errorf("unsupported account type: %s", account.Type)
	}
}

func (s *OpenAIGatewayService) forwardOpenAIImagesAPIKey(
	ctx context.Context,
	c *gin.Context,
	account *domain.Account,
	body []byte,
	parsed *OpenAIImagesRequest,
	channelMappedModel string,
) (*domain.OpenAIForwardResult, error) {
	startTime := time.Now()
	clientModel := strings.TrimSpace(parsed.Model)
	requestModel := clientModel
	if mapped := strings.TrimSpace(channelMappedModel); mapped != "" {
		requestModel = mapped
	}
	if !gatewayprotocol.IsGeminiImageOutputModel(clientModel) {
		if err := s.validateOpenAIImagesModel(ctx, clientModel); err != nil {
			return nil, err
		}
	}
	upstreamModel := account.GetMappedModel(requestModel)
	if !gatewayprotocol.IsGeminiImageOutputModel(upstreamModel) {
		if err := s.validateOpenAIImagesMappedModel(ctx, upstreamModel, clientModel, requestModel); err != nil {
			return nil, err
		}
	}
	if err := validateOpenAIImages26Options(parsed, upstreamModel); err != nil {
		return nil, err
	}
	logger.LegacyPrintf(
		"service.openai_gateway",
		"[OpenAI] Images request routing request_model=%s upstream_model=%s endpoint=%s account_type=%s",
		strings.TrimSpace(parsed.Model),
		upstreamModel,
		parsed.Endpoint,
		account.Type,
	)
	forwardBody, forwardContentType, err := rewriteOpenAIImagesModel(body, parsed.ContentType, upstreamModel)
	if err != nil {
		return nil, err
	}
	if s.customModelCapabilities != nil {
		forwardBody, err = appcatalog.ApplyModelAttributes(
			ctx,
			s.customModelCapabilities,
			clientModel,
			"image",
			openAIImagesAttributeValues(parsed),
			forwardBody,
			forwardContentType,
		)
		if err != nil {
			return nil, err
		}
	}
	forwardEndpoint := parsed.Endpoint
	var adapterHeaders map[string]string
	if s.customModelCapabilities != nil {
		requestAdapter, configured, resolveErr := s.resolveCustomModelRequestAdapter(
			ctx, clientModel, requestModel, upstreamModel,
		)
		if resolveErr != nil {
			return nil, resolveErr
		}
		if configured {
			adapted, adaptErr := applyOpenAIImagesRequestAdapter(
				forwardBody,
				forwardContentType,
				parsed,
				upstreamModel,
				requestAdapter,
			)
			if adaptErr != nil {
				return nil, adaptErr
			}
			forwardBody = adapted.Body
			forwardContentType = adapted.ContentType
			forwardEndpoint = adapted.Endpoint
			adapterHeaders = adapted.Headers
		}
	}
	// Image generation may already incur upstream cost before the client disconnects.
	// Keep draining the bounded upstream request so the generated result can still be billed.
	upstreamCtx, releaseUpstreamCtx := detachUpstreamContext(ctx)
	defer releaseUpstreamCtx()

	token, _, err := s.GetAccessToken(upstreamCtx, account)
	if err != nil {
		return nil, err
	}
	upstreamReq, err := s.buildOpenAIImagesRequest(
		upstreamCtx,
		c,
		account,
		forwardBody,
		forwardContentType,
		token,
		forwardEndpoint,
		adapterHeaders,
	)
	if err != nil {
		return nil, err
	}

	proxyURL := ""
	if account.ProxyID != nil && account.Proxy != nil {
		proxyURL = account.Proxy.URL()
	}
	upstreamStart := time.Now()
	resp, err := s.doAccountHTTPUpstream(upstreamReq, proxyURL, account)
	ops.SetOpsLatencyMs(c, domain.OpsUpstreamLatencyMsKey, time.Since(upstreamStart).Milliseconds())
	if err != nil {
		return nil, s.handleOpenAIUpstreamTransportError(ctx, c, account, err, false)
	}
	if resp.StatusCode >= 400 {
		respBody := s.readUpstreamErrorBody(resp)
		_ = resp.Body.Close()
		respBody = s.redactAgentIdentitySensitiveBody(upstreamCtx, account, respBody)
		resp.Body = io.NopCloser(bytes.NewReader(respBody))
		upstreamMsg := strings.TrimSpace(upstreamerror.InternalExtractUpstreamErrorMessage(respBody))
		upstreamMsg = upstreamerror.SanitizeUpstreamErrorMessage(upstreamMsg)
		if gatewayprotocol.IsUpstreamInsufficientBalanceError(resp.StatusCode, respBody) {
			ops.AppendOpsUpstreamError(c, domain.OpsUpstreamErrorEvent{
				Platform:           account.Platform,
				AccountID:          account.ID,
				AccountName:        account.Name,
				UpstreamStatusCode: resp.StatusCode,
				UpstreamRequestID:  resp.Header.Get("x-request-id"),
				UpstreamURL:        ops.SafeUpstreamURL(upstreamReq.URL.String()),
				Kind:               "failover",
				Message:            domain.OpenAIImagesInsufficientBalanceMessage,
			})
			if !s.autoDisableOnUpstreamInsufficientBalance(upstreamCtx, account, resp.StatusCode, respBody) {
				s.coolOpenAIImagesInsufficientBalance(upstreamCtx, account)
			}
			return nil, newOpenAIImagesInsufficientBalanceFailoverError(resp.StatusCode, resp.Header, respBody)
		}
		if s.shouldFailoverOpenAIUpstreamResponse(resp.StatusCode, upstreamMsg, respBody) {
			ops.AppendOpsUpstreamError(c, domain.OpsUpstreamErrorEvent{
				Platform:           account.Platform,
				AccountID:          account.ID,
				AccountName:        account.Name,
				UpstreamStatusCode: resp.StatusCode,
				UpstreamRequestID:  resp.Header.Get("x-request-id"),
				UpstreamURL:        ops.SafeUpstreamURL(upstreamReq.URL.String()),
				Kind:               "failover",
				Message:            upstreamMsg,
			})
			shouldDisable := s.handleFailoverSideEffects(upstreamCtx, resp, account, respBody, upstreamModel)
			return nil, gatewayprotocol.NewOpenAIUpstreamFailoverError(
				resp.StatusCode,
				resp.Header,
				respBody,
				upstreamMsg,
				!shouldDisable && account.IsPoolMode() && account.IsPoolModeRetryableStatus(resp.StatusCode),
			)
		}
		return s.handleOpenAIImagesErrorResponse(upstreamCtx, resp, c, account, upstreamModel)
	}
	defer func() { _ = resp.Body.Close() }()

	var usage domain.OpenAIUsage
	var imageCount int
	var firstTokenMs *int
	if parsed.Stream && isEventStreamResponse(resp.Header) {
		streamUsage, streamCount, streamSizes, ttft, err := s.handleOpenAIImagesStreamingResponse(resp, c, startTime, parsed.ResponseFormat)
		if err != nil {
			if streamCount > 0 {
				return &domain.OpenAIForwardResult{
					RequestID:        resp.Header.Get("x-request-id"),
					Usage:            streamUsage,
					Model:            requestModel,
					UpstreamModel:    upstreamModel,
					Stream:           parsed.Stream,
					ResponseHeaders:  resp.Header.Clone(),
					Duration:         time.Since(startTime),
					FirstTokenMs:     ttft,
					ImageEndpoint:    true,
					ImageCount:       streamCount,
					ImageSize:        parsed.SizeTier,
					ImageInputSize:   parsed.Size,
					ImageOutputSizes: streamSizes,
				}, err
			}
			return nil, err
		}
		usage = streamUsage
		imageCount = ResolveBillableImageCount(streamCount, 0, imageCountBillingEnabled(gatewayprotocol.GetAPIKeyFromContext(c)))
		imageOutputSizes := streamSizes
		firstTokenMs = ttft
		return &domain.OpenAIForwardResult{
			RequestID:        resp.Header.Get("x-request-id"),
			Usage:            usage,
			Model:            requestModel,
			UpstreamModel:    upstreamModel,
			Stream:           parsed.Stream,
			ResponseHeaders:  resp.Header.Clone(),
			Duration:         time.Since(startTime),
			FirstTokenMs:     firstTokenMs,
			ImageEndpoint:    true,
			ImageCount:       imageCount,
			ImageSize:        parsed.SizeTier,
			ImageInputSize:   parsed.Size,
			ImageOutputSizes: imageOutputSizes,
		}, nil
	} else {
		var nonStreamUsage domain.OpenAIUsage
		var nonStreamCount int
		var nonStreamSizes []string
		if parsed.Stream {
			nonStreamUsage, nonStreamCount, nonStreamSizes, err = s.handleOpenAIImagesPseudoStreamingResponse(resp, c, parsed.ResponseFormat)
		} else {
			nonStreamUsage, nonStreamCount, nonStreamSizes, err = s.handleOpenAIImagesNonStreamingResponse(resp, c, parsed)
		}
		if err != nil {
			return nil, err
		}
		usage = nonStreamUsage
		imageCount = ResolveBillableImageCount(nonStreamCount, parsed.N, imageCountBillingEnabled(gatewayprotocol.GetAPIKeyFromContext(c)))
		return &domain.OpenAIForwardResult{
			RequestID:        resp.Header.Get("x-request-id"),
			Usage:            usage,
			Model:            requestModel,
			UpstreamModel:    upstreamModel,
			Stream:           parsed.Stream,
			ResponseHeaders:  resp.Header.Clone(),
			Duration:         time.Since(startTime),
			FirstTokenMs:     firstTokenMs,
			ImageEndpoint:    true,
			ImageCount:       imageCount,
			ImageSize:        parsed.SizeTier,
			ImageInputSize:   parsed.Size,
			ImageOutputSizes: nonStreamSizes,
		}, nil
	}
}

func (s *OpenAIGatewayService) buildOpenAIImagesRequest(
	ctx context.Context,
	c *gin.Context,
	account *domain.Account,
	body []byte,
	contentType string,
	token string,
	endpoint string,
	adapterHeaders map[string]string,
) (*http.Request, error) {
	return s.buildOpenAIImagesRequestReader(
		ctx,
		c,
		account,
		bytes.NewReader(body),
		contentType,
		token,
		endpoint,
		adapterHeaders,
	)
}

func (s *OpenAIGatewayService) buildOpenAIImagesRequestReader(
	ctx context.Context,
	c *gin.Context,
	account *domain.Account,
	body io.Reader,
	contentType string,
	token string,
	endpoint string,
	adapterHeaders map[string]string,
) (*http.Request, error) {
	targetURL := domain.OpenAIImagesGenerationsURL
	if endpoint == domain.OpenAIImagesEditsEndpoint {
		targetURL = domain.OpenAIImagesEditsURL
	}
	baseURL := account.GetOpenAIBaseURL()
	credentialAccount, err := gatewayprotocol.ResolveCredentialAccount(ctx, s.accountRepo, account)
	if err != nil {
		return nil, err
	}
	if credentialAccount.IsOpenAISIWC() {
		baseURL, _, err = ResolveOpenAIOAuthCodexBaseURL(ctx, s.settingService, s.cfg, credentialAccount)
		if err != nil {
			return nil, err
		}
	}
	if baseURL != "" {
		validatedURL, err := s.ValidateUpstreamBaseURL(baseURL)
		if err != nil {
			return nil, err
		}
		targetURL = BuildOpenAIImagesURL(validatedURL, endpoint)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, targetURL, body)
	if err != nil {
		return nil, err
	}
	// Images may legitimately spend several minutes generating before returning
	// response headers. Downstream pseudo-stream heartbeats keep the client alive,
	// so do not apply the short API-key stream header timeout here.
	req = req.WithContext(accounttransport.WithHTTPUpstreamProfile(req.Context(), accounttransport.HTTPUpstreamProfileOpenAI))
	authHeaders, err := s.buildOpenAIAuthenticationHeaders(ctx, account, token)
	if err != nil {
		return nil, fmt.Errorf("build openai authentication headers: %w", err)
	}
	for key, values := range authHeaders {
		for _, value := range values {
			req.Header.Add(key, value)
		}
	}
	for key, values := range c.Request.Header {
		if !openaiPassthroughAllowedHeaders[strings.ToLower(key)] {
			continue
		}
		for _, value := range values {
			req.Header.Add(key, value)
		}
	}
	customUA := account.GetOpenAIUserAgent()
	if customUA != "" {
		req.Header.Set("User-Agent", customUA)
	}
	if strings.TrimSpace(contentType) != "" {
		req.Header.Set("Content-Type", contentType)
	}
	for name, value := range adapterHeaders {
		req.Header.Set(domain.ResolveWireCasing(name), value)
	}
	// 账号级请求头覆写（仅 openai api_key 账号启用时生效；OAuth 路径 no-op）
	account.ApplyHeaderOverridesWithContext(ctx, req.Header)
	if credentialAccount.IsOpenAISIWC() {
		ApplyOpenAISIWCHeaders(req.Header)
	}
	s.applyOpenAILocationHeader(ctx, req.Header, account)
	return req, nil
}

func BuildOpenAIImagesURL(base string, endpoint string) string {
	return gatewayprotocol.BuildOpenAIEndpointURL(base, endpoint)
}

func rewriteOpenAIImagesModel(body []byte, contentType string, model string) ([]byte, string, error) {
	model = strings.TrimSpace(model)
	if model == "" {
		return body, contentType, nil
	}
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err == nil && strings.EqualFold(mediaType, "multipart/form-data") {
		rewrittenBody, rewrittenType, rewriteErr := rewriteOpenAIImagesMultipartModel(body, contentType, model)
		return rewrittenBody, rewrittenType, rewriteErr
	}
	rewritten, err := sjson.SetBytes(body, "model", model)
	if err != nil {
		return nil, "", fmt.Errorf("rewrite image request model: %w", err)
	}
	return rewritten, contentType, nil
}

func rewriteOpenAIImagesMultipartModel(body []byte, contentType string, model string) ([]byte, string, error) {
	_, params, err := mime.ParseMediaType(contentType)
	if err != nil {
		return nil, "", fmt.Errorf("parse multipart content-type: %w", err)
	}
	boundary := strings.TrimSpace(params["boundary"])
	if boundary == "" {
		return nil, "", fmt.Errorf("multipart boundary is required")
	}

	reader := multipart.NewReader(bytes.NewReader(body), boundary)
	var buffer bytes.Buffer
	writer := multipart.NewWriter(&buffer)
	modelWritten := false

	for {
		part, err := reader.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, "", fmt.Errorf("read multipart body: %w", err)
		}

		formName := strings.TrimSpace(part.FormName())
		partHeader := cloneMultipartHeader(part.Header)
		target, err := writer.CreatePart(partHeader)
		if err != nil {
			_ = part.Close()
			return nil, "", fmt.Errorf("create multipart part: %w", err)
		}

		if formName == "model" && part.FileName() == "" {
			if _, err := target.Write([]byte(model)); err != nil {
				_ = part.Close()
				return nil, "", fmt.Errorf("rewrite multipart model: %w", err)
			}
			modelWritten = true
			_ = part.Close()
			continue
		}
		if _, err := io.Copy(target, part); err != nil {
			_ = part.Close()
			return nil, "", fmt.Errorf("copy multipart part: %w", err)
		}
		_ = part.Close()
	}

	if !modelWritten {
		if err := writer.WriteField("model", model); err != nil {
			return nil, "", fmt.Errorf("append multipart model field: %w", err)
		}
	}
	if err := writer.Close(); err != nil {
		return nil, "", fmt.Errorf("finalize multipart body: %w", err)
	}
	return buffer.Bytes(), writer.FormDataContentType(), nil
}

func cloneMultipartHeader(src textproto.MIMEHeader) textproto.MIMEHeader {
	dst := make(textproto.MIMEHeader, len(src))
	for key, values := range src {
		copied := make([]string, len(values))
		copy(copied, values)
		dst[key] = copied
	}
	return dst
}

func (s *OpenAIGatewayService) handleOpenAIImagesNonStreamingResponse(resp *http.Response, c *gin.Context, options ...*OpenAIImagesRequest) (domain.OpenAIUsage, int, []string, error) {
	body, err := gatewayprotocol.ReadUpstreamResponseBody(resp.Body, s.cfg, c, gatewayprotocol.OpenAITooLargeError)
	if err != nil {
		return domain.OpenAIUsage{}, 0, nil, err
	}
	body = stripOpenAIImagesEmptySSEKeepalives(body)
	var parsed *OpenAIImagesRequest
	if len(options) > 0 {
		parsed = options[0]
	}
	if parsed != nil && (parsed.OutputFormat == "gif" || parsed.OutputFormat == "svg") && extractOpenAIImageCountFromJSONBytes(body) == 0 {
		return domain.OpenAIUsage{}, 0, nil, &domain.OpenAIImagesUpstreamError{StatusCode: 502, ErrorType: "upstream_error", Message: "Images API returned no image file"}
	}
	if parsed != nil && strings.EqualFold(strings.TrimSpace(parsed.ResponseFormat), "url") {
		body, err = s.rewriteOpenAIImagesResponseURLsStrict(c, body)
		if err != nil {
			return domain.OpenAIUsage{}, 0, nil, err
		}
	} else {
		body, err = s.rewriteOpenAIImagesResponseURLsAsBase64(c, body)
		if err != nil {
			return domain.OpenAIUsage{}, 0, nil, err
		}
	}
	body, err = normalizeOpenAIImagesResponseFiles(body, parsed)
	if err != nil {
		return domain.OpenAIUsage{}, 0, nil, err
	}
	responseheaders.WriteFilteredHeaders(c.Writer.Header(), resp.Header, s.responseHeaderFilter)
	contentType := "application/json"
	if s.cfg != nil && !s.cfg.Security.ResponseHeaders.Enabled {
		if upstreamType := resp.Header.Get("Content-Type"); upstreamType != "" {
			contentType = upstreamType
		}
	}
	c.Data(resp.StatusCode, contentType, body)

	usage, _ := CodexDirectImagesUsage(body)
	count, sizes := openAIImagesBillableOutputs(body, parsed, extractOpenAIImageCountFromJSONBytes(body), gatewayprotocol.CollectOpenAIResponseImageOutputSizesFromJSONBytes(body), imageCountBillingEnabled(gatewayprotocol.GetAPIKeyFromContext(c)))
	return usage, count, sizes, nil
}

func (s *OpenAIGatewayService) handleOpenAIImagesPseudoStreamingResponse(resp *http.Response, c *gin.Context, responseFormat ...string) (domain.OpenAIUsage, int, []string, error) {
	body, err := gatewayprotocol.ReadUpstreamResponseBody(resp.Body, s.cfg, c, gatewayprotocol.OpenAITooLargeError)
	if err != nil {
		return domain.OpenAIUsage{}, 0, nil, err
	}
	body = stripOpenAIImagesEmptySSEKeepalives(body)
	if strings.EqualFold(strings.TrimSpace(gatewayprotocol.FirstOptionalString(responseFormat)), "url") {
		body, err = s.rewriteOpenAIImagesResponseURLsStrict(c, body)
		if err != nil {
			return domain.OpenAIUsage{}, 0, nil, err
		}
	} else {
		body, err = s.rewriteOpenAIImagesResponseURLsAsBase64(c, body)
		if err != nil {
			return domain.OpenAIUsage{}, 0, nil, err
		}
	}
	if err := s.writeMediaJSONAsSSE(c, resp, body); err != nil {
		return domain.OpenAIUsage{}, 0, nil, err
	}
	usage, _ := CodexDirectImagesUsage(body)
	return usage, extractOpenAIImageCountFromJSONBytes(body), gatewayprotocol.CollectOpenAIResponseImageOutputSizesFromJSONBytes(body), nil
}

func (s *OpenAIGatewayService) handleOpenAIImagesStreamingResponse(
	resp *http.Response,
	c *gin.Context,
	startTime time.Time,
	responseFormat ...string,
) (domain.OpenAIUsage, int, []string, *int, error) {
	return s.HandleOpenAIImagesStreamingResponseWithDirect(resp, c, startTime, gatewayprotocol.FirstOptionalString(responseFormat), nil)
}

func (s *OpenAIGatewayService) HandleOpenAIImagesStreamingResponseWithDirect(resp *http.Response, c *gin.Context, startTime time.Time, format string, direct *OpenAIImagesRequest) (domain.OpenAIUsage, int, []string, *int, error) {
	responseFormat := []string{format}
	responseheaders.WriteFilteredHeaders(c.Writer.Header(), resp.Header, s.responseHeaderFilter)
	contentType := strings.TrimSpace(resp.Header.Get("Content-Type"))
	if direct != nil || contentType == "" {
		contentType = "text/event-stream"
	}
	c.Status(resp.StatusCode)
	c.Header("Content-Type", contentType)

	flusher, ok := c.Writer.(http.Flusher)
	if !ok {
		return domain.OpenAIUsage{}, 0, nil, nil, fmt.Errorf("streaming is not supported by response writer")
	}

	usage := domain.OpenAIUsage{}
	imageCounter := gatewayprotocol.NewOpenAIImageOutputCounter()
	var firstTokenMs *int
	clientDisconnected := false
	lastDownstreamWriteAt := time.Now()
	syntheticKeepaliveEnabled := true
	var fallbackBody bytes.Buffer
	fallbackBytes := int64(0)
	fallbackLimit := gatewayprotocol.ResolveUpstreamResponseReadLimit(s.cfg)
	seenSSEData := false
	fallbackTooLarge := false
	var sseData gatewayprotocol.OpenAISSEDataAccumulator

	var responseRewriteErr error
	processSSEData := func(dataBytes []byte) {
		seenSSEData = true
		fallbackBody.Reset()
		fallbackBytes = 0
		if direct != nil {
			if upstreamErr := openAIImagesUpstreamErrorFromSSEPayload(dataBytes); upstreamErr != nil {
				responseRewriteErr = upstreamErr
			}
		}
		if parsedUsage, ok := CodexDirectImagesUsage(dataBytes); ok {
			mergeCodexDirectImagesUsage(&usage, parsedUsage)
		}
		imageCounter.AddSSEData(dataBytes)
	}

	flushSSEEvent := func() {
		sseData.Flush(processSSEData)
	}

	processLine := func(line []byte) {
		if len(line) == 0 {
			return
		}
		var rewriteErr error
		if strings.EqualFold(strings.TrimSpace(gatewayprotocol.FirstOptionalString(responseFormat)), "url") {
			line, rewriteErr = s.rewriteOpenAIImagesSSELineStrict(c, line)
		} else {
			line, rewriteErr = s.rewriteOpenAIImagesSSELineAsBase64(c, line)
		}
		if rewriteErr != nil {
			responseRewriteErr = rewriteErr
			return
		}
		trimmedLine := strings.TrimSpace(string(line))
		data, isDataLine := gatewayprotocol.ExtractOpenAISSEDataLine(trimmedLine)
		realEventLine := trimmedLine != "" && (!isDataLine || !isOpenAIImagesEmptySSEData(data))
		if realEventLine {
			syntheticKeepaliveEnabled = false
		}
		if realEventLine && firstTokenMs == nil {
			ms := int(time.Since(startTime).Milliseconds())
			firstTokenMs = &ms
		}
		if !clientDisconnected && (direct == nil || seenSSEData || isDataLine || strings.HasPrefix(trimmedLine, "event:") || strings.HasPrefix(trimmedLine, ":")) {
			if _, writeErr := c.Writer.Write(line); writeErr != nil {
				clientDisconnected = true
				logger.LegacyPrintf("service.openai_gateway", "[OpenAI] Images stream client disconnected, continue draining upstream for billing")
			} else {
				flusher.Flush()
				lastDownstreamWriteAt = time.Now()
			}
		}

		accumulatorLine := strings.TrimRight(string(line), "\r\n")
		if _, ok := gatewayprotocol.ExtractOpenAISSEDataLine(accumulatorLine); ok || strings.TrimSpace(accumulatorLine) == "" {
			sseData.AddLine(accumulatorLine, processSSEData)
			return
		}
		if !seenSSEData && !fallbackTooLarge {
			fallbackBytes += int64(len(line))
			if fallbackBytes <= fallbackLimit {
				_, _ = fallbackBody.Write(line)
			} else {
				fallbackTooLarge = true
				fallbackBody.Reset()
			}
		}
	}

	finalizeFallbackBody := func() {
		if seenSSEData || fallbackBody.Len() == 0 {
			return
		}
		body := bytes.TrimSpace(fallbackBody.Bytes())
		if len(body) == 0 {
			return
		}
		if direct != nil {
			// Codex edits can return a complete JSON image despite stream=true.
			// Deliver it as completion events before marking it successful, so a
			// paid image is neither discarded nor retried on another account.
			results, err := ParseCodexDirectImagesResponse(body)
			if err != nil {
				responseRewriteErr = err
				return
			}
			createdAt := gjson.GetBytes(body, "created").Int()
			usageRaw := []byte(gjson.GetBytes(body, "usage").Raw)
			for i, result := range results {
				var eventUsage []byte
				if i == len(results)-1 {
					eventUsage = usageRaw
				}
				payload := buildOpenAIImagesStreamCompletedPayload(openAIImagesStreamPrefix(direct)+".completed", result, direct.ResponseFormat, createdAt, eventUsage)
				processSSEData(payload)
				if !clientDisconnected {
					if _, writeErr := fmt.Fprintf(c.Writer, "event: %s.completed\ndata: %s\n\n", openAIImagesStreamPrefix(direct), payload); writeErr != nil {
						clientDisconnected = true
					} else {
						flusher.Flush()
					}
				}
			}
			return
		}
		if parsedUsage, ok := CodexDirectImagesUsage(body); ok {
			mergeCodexDirectImagesUsage(&usage, parsedUsage)
		}
		imageCounter.AddJSONResponse(body)
	}

	streamInterval := s.openAIImageStreamDataInterval()
	keepaliveInterval := s.openAIImageStreamKeepaliveInterval()
	upstreamBlankLineFilter := gatewayprotocol.NewSSENoopBlankLineFilter()
	if streamInterval <= 0 && keepaliveInterval <= 0 {
		reader := bufio.NewReader(resp.Body)
		for {
			line, err := reader.ReadBytes('\n')
			if len(line) > 0 && !upstreamBlankLineFilter.KeepLine(line) {
				line = nil
			}
			processLine(line)
			if responseRewriteErr != nil {
				return usage, imageCounter.Count(), imageCounter.Sizes(), firstTokenMs, responseRewriteErr
			}
			if err == io.EOF {
				break
			}
			if err != nil {
				flushSSEEvent()
				return usage, imageCounter.Count(), imageCounter.Sizes(), firstTokenMs, err
			}
		}
		flushSSEEvent()
		finalizeFallbackBody()
		if direct != nil && imageCounter.Count() == 0 && responseRewriteErr == nil {
			responseRewriteErr = fmt.Errorf("native Images response returned no image output")
		}
		if direct != nil && fallbackTooLarge {
			return usage, imageCounter.Count(), imageCounter.Sizes(), firstTokenMs, fmt.Errorf("native Images response exceeds limit")
		}
		return usage, imageCounter.Count(), imageCounter.Sizes(), firstTokenMs, responseRewriteErr
	}

	type readEvent struct {
		line []byte
		err  error
	}
	events := make(chan readEvent, 16)
	done := make(chan struct{})
	sendEvent := func(ev readEvent) bool {
		select {
		case events <- ev:
			return true
		case <-done:
			return false
		}
	}
	var lastReadAt int64
	atomic.StoreInt64(&lastReadAt, time.Now().UnixNano())
	go func() {
		defer close(events)
		reader := bufio.NewReader(resp.Body)
		for {
			line, err := reader.ReadBytes('\n')
			if len(line) > 0 {
				atomic.StoreInt64(&lastReadAt, time.Now().UnixNano())
			}
			keepLine := len(line) > 0 && upstreamBlankLineFilter.KeepLine(line)
			if keepLine && !sendEvent(readEvent{line: line}) {
				return
			}
			if err == io.EOF {
				return
			}
			if err != nil {
				_ = sendEvent(readEvent{err: err})
				return
			}
		}
	}()
	defer close(done)

	var intervalTicker *time.Ticker
	if streamInterval > 0 {
		intervalTicker = time.NewTicker(streamInterval)
		defer intervalTicker.Stop()
	}
	var intervalCh <-chan time.Time
	if intervalTicker != nil {
		intervalCh = intervalTicker.C
	}

	var keepaliveTicker *time.Ticker
	if keepaliveInterval > 0 {
		keepaliveTicker = time.NewTicker(keepaliveInterval)
		defer keepaliveTicker.Stop()
	}
	var keepaliveCh <-chan time.Time
	if keepaliveTicker != nil {
		keepaliveCh = keepaliveTicker.C
	}

	for {
		select {
		case ev, ok := <-events:
			if !ok {
				flushSSEEvent()
				finalizeFallbackBody()
				if direct != nil && imageCounter.Count() == 0 && responseRewriteErr == nil {
					responseRewriteErr = fmt.Errorf("native Images response returned no image output")
				}
				if direct != nil && fallbackTooLarge {
					return usage, imageCounter.Count(), imageCounter.Sizes(), firstTokenMs, fmt.Errorf("native Images response exceeds limit")
				}
				return usage, imageCounter.Count(), imageCounter.Sizes(), firstTokenMs, responseRewriteErr
			}
			if ev.err != nil {
				flushSSEEvent()
				return usage, imageCounter.Count(), imageCounter.Sizes(), firstTokenMs, ev.err
			}
			processLine(ev.line)
			if responseRewriteErr != nil {
				return usage, imageCounter.Count(), imageCounter.Sizes(), firstTokenMs, responseRewriteErr
			}
		case <-intervalCh:
			lastRead := time.Unix(0, atomic.LoadInt64(&lastReadAt))
			if time.Since(lastRead) < streamInterval {
				continue
			}
			if clientDisconnected {
				return usage, imageCounter.Count(), imageCounter.Sizes(), firstTokenMs, fmt.Errorf("image stream incomplete after timeout")
			}
			logger.LegacyPrintf("service.openai_gateway", "[OpenAI] Images stream data interval timeout: interval=%s", streamInterval)
			_ = s.writeOpenAIImagesStreamEvent(c, flusher, "proxy_error", buildOpenAIImagesStreamErrorBody(fmt.Sprintf("upstream image stream idle for %s", streamInterval)))
			return usage, imageCounter.Count(), imageCounter.Sizes(), firstTokenMs, fmt.Errorf("image stream data interval timeout")
		case <-keepaliveCh:
			if !syntheticKeepaliveEnabled || clientDisconnected || time.Since(lastDownstreamWriteAt) < keepaliveInterval {
				continue
			}
			if _, writeErr := io.WriteString(c.Writer, "data: {}\n\n"); writeErr != nil {
				clientDisconnected = true
				logger.LegacyPrintf("service.openai_gateway", "[OpenAI] Images stream client disconnected during keepalive, continue draining upstream for billing")
				continue
			}
			flusher.Flush()
			lastDownstreamWriteAt = time.Now()
		}
	}
}

func (s *OpenAIGatewayService) openAIImageStreamDataInterval() time.Duration {
	if s == nil || s.cfg == nil || s.cfg.Gateway.ImageStreamDataIntervalTimeout <= 0 {
		return 0
	}
	return time.Duration(s.cfg.Gateway.ImageStreamDataIntervalTimeout) * time.Second
}

func (s *OpenAIGatewayService) openAIImageStreamKeepaliveInterval() time.Duration {
	if s == nil || s.cfg == nil || s.cfg.Gateway.ImageStreamKeepaliveInterval <= 0 {
		return 0
	}
	return time.Duration(s.cfg.Gateway.ImageStreamKeepaliveInterval) * time.Second
}

func mergeOpenAIUsage(dst *domain.OpenAIUsage, body []byte) {
	if dst == nil {
		return
	}
	if parsed, ok := gatewayprotocol.ExtractOpenAIUsageFromJSONBytes(body); ok {
		if parsed.InputTokens > 0 {
			dst.InputTokens = parsed.InputTokens
		}
		if parsed.OutputTokens > 0 {
			dst.OutputTokens = parsed.OutputTokens
		}
		if parsed.CacheReadInputTokens > 0 {
			dst.CacheReadInputTokens = parsed.CacheReadInputTokens
		}
		if parsed.ImageInputTokens > 0 {
			dst.ImageInputTokens = parsed.ImageInputTokens
		}
		if parsed.ImageOutputTokens > 0 {
			dst.ImageOutputTokens = parsed.ImageOutputTokens
		}
	}
}

func extractOpenAIImageCountFromJSONBytes(body []byte) int {
	return gatewayprotocol.CountOpenAIResponseImageOutputsFromJSONBytes(body)
}

type openAIImagePointerInfo struct {
	Pointer     string
	DownloadURL string
	B64JSON     string
	MimeType    string
	Prompt      string
}

func collectOpenAIImagePointers(body []byte) []openAIImagePointerInfo {
	if len(body) == 0 {
		return nil
	}
	prompt := ""
	for _, path := range []string{
		"message.metadata.dalle.prompt",
		"metadata.dalle.prompt",
		"revised_prompt",
	} {
		if value := strings.TrimSpace(gjson.GetBytes(body, path).String()); value != "" {
			prompt = value
			break
		}
	}
	matches := openAIImagePointerMatches(body)
	out := make([]openAIImagePointerInfo, 0, len(matches))
	for _, pointer := range matches {
		out = append(out, openAIImagePointerInfo{Pointer: pointer, Prompt: prompt})
	}
	return mergeOpenAIImagePointerInfos(out, collectOpenAIImageInlineAssets(body, prompt))
}

func openAIImagePointerMatches(body []byte) []string {
	raw := string(body)
	matches := make([]string, 0, 4)
	for _, prefix := range []string{"file-service://", "sediment://"} {
		start := 0
		for {
			idx := strings.Index(raw[start:], prefix)
			if idx < 0 {
				break
			}
			idx += start
			end := idx + len(prefix)
			for end < len(raw) {
				ch := raw[end]
				if ch != '-' && ch != '_' &&
					(ch < '0' || ch > '9') &&
					(ch < 'a' || ch > 'z') &&
					(ch < 'A' || ch > 'Z') {
					break
				}
				end++
			}
			matches = append(matches, raw[idx:end])
			start = end
		}
	}
	return dedupeStrings(matches)
}

func mergeOpenAIImagePointerInfos(existing []openAIImagePointerInfo, next []openAIImagePointerInfo) []openAIImagePointerInfo {
	if len(next) == 0 {
		return existing
	}
	seen := make(map[string]openAIImagePointerInfo, len(existing)+len(next))
	out := make([]openAIImagePointerInfo, 0, len(existing)+len(next))
	for _, item := range existing {
		if key := item.identityKey(); key != "" {
			seen[key] = item
		}
		out = append(out, item)
	}
	for _, item := range next {
		key := item.identityKey()
		if key == "" {
			continue
		}
		if existingItem, ok := seen[key]; ok {
			merged := mergeOpenAIImagePointerInfo(existingItem, item)
			if merged != existingItem {
				for i := range out {
					if out[i].identityKey() == key {
						out[i] = merged
						break
					}
				}
				seen[key] = merged
			}
			continue
		}
		seen[key] = item
		out = append(out, item)
	}
	return out
}

func (i openAIImagePointerInfo) identityKey() string {
	switch {
	case strings.TrimSpace(i.Pointer) != "":
		return "pointer:" + strings.TrimSpace(i.Pointer)
	case strings.TrimSpace(i.DownloadURL) != "":
		return "download:" + strings.TrimSpace(i.DownloadURL)
	case strings.TrimSpace(i.B64JSON) != "":
		b64 := strings.TrimSpace(i.B64JSON)
		if len(b64) > 64 {
			b64 = b64[:64]
		}
		return "b64:" + b64
	default:
		return ""
	}
}

func mergeOpenAIImagePointerInfo(existing, next openAIImagePointerInfo) openAIImagePointerInfo {
	merged := existing
	if strings.TrimSpace(merged.Pointer) == "" {
		merged.Pointer = next.Pointer
	}
	if strings.TrimSpace(merged.DownloadURL) == "" {
		merged.DownloadURL = next.DownloadURL
	}
	if strings.TrimSpace(merged.B64JSON) == "" {
		merged.B64JSON = next.B64JSON
	}
	if strings.TrimSpace(merged.MimeType) == "" {
		merged.MimeType = next.MimeType
	}
	if strings.TrimSpace(merged.Prompt) == "" {
		merged.Prompt = next.Prompt
	}
	return merged
}

func resolveOpenAIImageBytes(
	ctx context.Context,
	client *req.Client,
	headers http.Header,
	conversationID string,
	pointer openAIImagePointerInfo,
	errorBodyReadLimit int64,
) ([]byte, error) {
	if normalized := normalizeOpenAIImageBase64(pointer.B64JSON); normalized != "" {
		return base64.StdEncoding.DecodeString(normalized)
	}
	if downloadURL := strings.TrimSpace(pointer.DownloadURL); downloadURL != "" {
		return downloadOpenAIImageBytes(ctx, client, headers, downloadURL, errorBodyReadLimit)
	}
	if strings.TrimSpace(pointer.Pointer) == "" {
		return nil, fmt.Errorf("image asset is missing pointer, url, and base64 data")
	}
	downloadURL, err := fetchOpenAIImageDownloadURL(ctx, client, headers, conversationID, pointer.Pointer, errorBodyReadLimit)
	if err != nil {
		return nil, err
	}
	return downloadOpenAIImageBytes(ctx, client, headers, downloadURL, errorBodyReadLimit)
}

func normalizeOpenAIImageBase64(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if strings.HasPrefix(strings.ToLower(raw), "data:") {
		if idx := strings.Index(raw, ","); idx >= 0 && idx+1 < len(raw) {
			raw = raw[idx+1:]
		}
	}
	raw = strings.TrimSpace(raw)
	raw = strings.TrimRight(raw, "=")
	raw += strings.Repeat("=", (4-len(raw)%4)%4)
	if raw == "" {
		return ""
	}
	if _, err := base64.StdEncoding.DecodeString(raw); err != nil {
		return ""
	}
	return raw
}

func collectOpenAIImageInlineAssets(body []byte, fallbackPrompt string) []openAIImagePointerInfo {
	if len(body) == 0 || !gjson.ValidBytes(body) {
		return nil
	}
	var decoded any
	if err := json.Unmarshal(body, &decoded); err != nil {
		return nil
	}
	var out []openAIImagePointerInfo
	walkOpenAIImageInlineAssets(decoded, strings.TrimSpace(fallbackPrompt), &out)
	return out
}

func walkOpenAIImageInlineAssets(node any, prompt string, out *[]openAIImagePointerInfo) {
	switch value := node.(type) {
	case map[string]any:
		localPrompt := prompt
		for _, key := range []string{"revised_prompt", "image_gen_title", "prompt"} {
			if v, ok := value[key].(string); ok && strings.TrimSpace(v) != "" {
				localPrompt = strings.TrimSpace(v)
				break
			}
		}
		item := openAIImagePointerInfo{
			Prompt:      localPrompt,
			Pointer:     gatewayprotocol.FirstNonEmptyString(value["asset_pointer"], value["pointer"]),
			DownloadURL: gatewayprotocol.FirstNonEmptyString(value["download_url"], value["url"], value["image_url"]),
			B64JSON:     gatewayprotocol.FirstNonEmptyString(value["b64_json"], value["base64"], value["image_base64"]),
			MimeType:    gatewayprotocol.FirstNonEmptyString(value["mime_type"], value["mimeType"], value["content_type"]),
		}
		switch {
		case strings.HasPrefix(strings.TrimSpace(item.Pointer), "file-service://"),
			strings.HasPrefix(strings.TrimSpace(item.Pointer), "sediment://"),
			isLikelyOpenAIImageDownloadURL(item.DownloadURL),
			normalizeOpenAIImageBase64(item.B64JSON) != "":
			*out = append(*out, item)
		}
		for _, child := range value {
			walkOpenAIImageInlineAssets(child, localPrompt, out)
		}
	case []any:
		for _, child := range value {
			walkOpenAIImageInlineAssets(child, prompt, out)
		}
	}
}

func isLikelyOpenAIImageDownloadURL(raw string) bool {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return false
	}
	if strings.HasPrefix(strings.ToLower(raw), "data:image/") {
		return true
	}
	if !strings.HasPrefix(strings.ToLower(raw), "http://") && !strings.HasPrefix(strings.ToLower(raw), "https://") {
		return false
	}
	lower := strings.ToLower(raw)
	return strings.Contains(lower, "/download") ||
		strings.Contains(lower, ".png") ||
		strings.Contains(lower, ".jpg") ||
		strings.Contains(lower, ".jpeg") ||
		strings.Contains(lower, ".webp")
}

func fetchOpenAIImageDownloadURL(
	ctx context.Context,
	client *req.Client,
	headers http.Header,
	conversationID string,
	pointer string,
	errorBodyReadLimit int64,
) (string, error) {
	url := ""
	allowConversationRetry := false
	switch {
	case strings.HasPrefix(pointer, "file-service://"):
		fileID := strings.TrimPrefix(pointer, "file-service://")
		url = fmt.Sprintf("%s/%s/download", domain.OpenAIChatGPTFilesURL, fileID)
	case strings.HasPrefix(pointer, "sediment://"):
		attachmentID := strings.TrimPrefix(pointer, "sediment://")
		url = fmt.Sprintf("https://chatgpt.com/backend-api/conversation/%s/attachment/%s/download", conversationID, attachmentID)
		allowConversationRetry = true
	default:
		return "", fmt.Errorf("unsupported image pointer: %s", pointer)
	}

	var lastErr error
	for attempt := 0; attempt < 8; attempt++ {
		var result struct {
			DownloadURL string `json:"download_url"`
		}
		resp, err := client.R().
			SetContext(ctx).
			SetHeaders(headerToMap(headers)).
			SetSuccessResult(&result).
			Get(url)
		if err != nil {
			lastErr = err
		} else if resp.IsSuccessState() && strings.TrimSpace(result.DownloadURL) != "" {
			return strings.TrimSpace(result.DownloadURL), nil
		} else {
			statusErr := newOpenAIImageStatusError(resp, "fetch image download url failed", errorBodyReadLimit)
			if !allowConversationRetry || !isOpenAIImageTransientConversationNotFoundError(statusErr) {
				return "", statusErr
			}
			lastErr = statusErr
		}
		if attempt == 7 {
			break
		}
		timer := time.NewTimer(750 * time.Millisecond)
		select {
		case <-ctx.Done():
			if !timer.Stop() {
				<-timer.C
			}
			return "", ctx.Err()
		case <-timer.C:
		}
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("fetch image download url failed")
	}
	return "", lastErr
}

func downloadOpenAIImageBytes(ctx context.Context, client *req.Client, headers http.Header, downloadURL string, errorBodyReadLimit int64) ([]byte, error) {
	request := client.R().
		SetContext(ctx).
		DisableAutoReadResponse()

	if strings.HasPrefix(downloadURL, domain.OpenAIChatGPTStartURL) {
		downloadHeaders := cloneHTTPHeader(headers)
		downloadHeaders.Set("Accept", "image/*,*/*;q=0.8")
		downloadHeaders.Del("Content-Type")
		request.SetHeaders(headerToMap(downloadHeaders))
	} else {
		userAgent := strings.TrimSpace(headers.Get("User-Agent"))
		if userAgent == "" {
			userAgent = domain.OpenAIImageBackendUserAgent
		}
		request.SetHeader("User-Agent", userAgent)
	}

	resp, err := request.Get(downloadURL)
	if err != nil {
		return nil, err
	}
	defer func() {
		if resp != nil && resp.Body != nil {
			_ = resp.Body.Close()
		}
	}()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, newOpenAIImageStatusError(resp, "download image bytes failed", errorBodyReadLimit)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, domain.OpenAIImageMaxDownloadBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > domain.OpenAIImageMaxDownloadBytes {
		return nil, fmt.Errorf("downloaded image exceeds %d bytes", domain.OpenAIImageMaxDownloadBytes)
	}
	return data, nil
}

type openAIImageStatusError struct {
	StatusCode      int
	Message         string
	ResponseBody    []byte
	ResponseHeaders http.Header
	RequestID       string
	URL             string
}

func (e *openAIImageStatusError) Error() string {
	if e == nil {
		return "openai image backend request failed"
	}
	if e.Message != "" {
		return e.Message
	}
	if e.StatusCode > 0 {
		return fmt.Sprintf("openai image backend request failed: status %d", e.StatusCode)
	}
	return "openai image backend request failed"
}

func newOpenAIImageStatusError(resp *req.Response, fallback string, errorBodyReadLimit int64) error {
	if resp == nil {
		if strings.TrimSpace(fallback) == "" {
			fallback = "openai image backend request failed"
		}
		return fmt.Errorf("%s", fallback)
	}

	statusCode := resp.StatusCode
	headers := http.Header(nil)
	requestID := ""
	requestURL := ""
	body := []byte(nil)

	if resp.Response != nil {
		headers = resp.Header.Clone()
		requestID = strings.TrimSpace(resp.Header.Get("x-request-id"))
		if resp.Request != nil && resp.Request.URL != nil {
			requestURL = resp.Request.URL.String()
		}
		if resp.Body != nil {
			if errorBodyReadLimit <= 0 {
				errorBodyReadLimit = appsettings.OpenAIUpstreamErrorBodyReadLimit
			}
			body, _ = io.ReadAll(io.LimitReader(resp.Body, errorBodyReadLimit))
			_ = resp.Body.Close()
		}
	}

	message := upstreamerror.SanitizeUpstreamErrorMessage(upstreamerror.InternalExtractUpstreamErrorMessage(body))
	if message == "" {
		prefix := strings.TrimSpace(fallback)
		if prefix == "" {
			prefix = "openai image backend request failed"
		}
		message = fmt.Sprintf("%s: status %d", prefix, statusCode)
	}

	return &openAIImageStatusError{
		StatusCode:      statusCode,
		Message:         message,
		ResponseBody:    body,
		ResponseHeaders: headers,
		RequestID:       requestID,
		URL:             requestURL,
	}
}

func isOpenAIImageTransientConversationNotFoundError(err error) bool {
	statusErr, ok := err.(*openAIImageStatusError)
	if !ok || statusErr == nil || statusErr.StatusCode != http.StatusNotFound {
		return false
	}
	msg := strings.ToLower(strings.TrimSpace(statusErr.Message))
	if strings.Contains(msg, "conversation_not_found") {
		return true
	}
	if strings.Contains(msg, "conversation") && strings.Contains(msg, "not found") {
		return true
	}
	bodyMsg := strings.ToLower(strings.TrimSpace(upstreamerror.InternalExtractUpstreamErrorMessage(statusErr.ResponseBody)))
	if strings.Contains(bodyMsg, "conversation_not_found") {
		return true
	}
	return strings.Contains(bodyMsg, "conversation") && strings.Contains(bodyMsg, "not found")
}

func cloneHTTPHeader(src http.Header) http.Header {
	dst := make(http.Header, len(src))
	for key, values := range src {
		copied := make([]string, len(values))
		copy(copied, values)
		dst[key] = copied
	}
	return dst
}

func headerToMap(header http.Header) map[string]string {
	if len(header) == 0 {
		return nil
	}
	result := make(map[string]string, len(header))
	for key, values := range header {
		if len(values) == 0 {
			continue
		}
		result[key] = values[0]
	}
	return result
}

func dedupeStrings(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(values))
	out := make([]string, 0, len(values))
	for _, value := range values {
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	return out
}

func (r *OpenAIImagesRequest) HasImageInputs() bool {
	return r != nil && (len(r.InputImageURLs) > 0 ||
		len(r.Uploads) > 0 ||
		strings.TrimSpace(r.MaskImageURL) != "" ||
		r.MaskUpload != nil ||
		strings.TrimSpace(r.MarkupImageURL) != "" ||
		r.MarkupUpload != nil)
}
