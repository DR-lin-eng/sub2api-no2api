package protocol

import (
	"slices"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

// geminiImageModalityEnum 是 proto JSON 中 Modality.IMAGE 的整数枚举值。
const geminiImageModalityEnum = 2

// GeminiImageGenerationDenied 判断 Gemini 系请求是否因分组关闭生图而必须拒绝。
// 门禁只作用于后台展示该开关的 Gemini 系分组（gemini / antigravity / composite）；
// 无分组的 Key 与其他平台分组不受影响。models 中任一名字属于生图模型，
// 或请求体要求输出 IMAGE 模态，即视为生图请求。
func GeminiImageGenerationDenied(group *domain.Group, geminiBody []byte, models ...string) bool {
	if group == nil || group.AllowImageGeneration {
		return false
	}
	switch group.Platform {
	case domain.PlatformGemini, domain.PlatformAntigravity, domain.PlatformComposite:
	default:
		return false
	}
	return IsGeminiImageGenerationIntent(geminiBody, models...)
}

// geminiImageGenerationDenied 是转发层在账号模型映射之后的门禁：models 传入
// 转发时可见的模型名（入参模型名与账号映射后的上游模型名）。命中时把请求标记为
// 本地功能门禁，调用方负责按各自协议写出 400。
func InternalGeminiImageGenerationDenied(c *gin.Context, geminiBody []byte, models ...string) bool {
	if c == nil {
		return false
	}
	key := GetAPIKeyFromContext(c)
	if GroupAllowsMediaStudioGeneration(key, "image") || !GeminiImageGenerationDenied(ApiKeyGroup(key), geminiBody, models...) {
		return false
	}
	ops.MarkOpsClientBusinessLimited(c, ops.OpsClientBusinessLimitedReasonLocalFeatureGate)
	return true
}

func IsGeminiImageGenerationIntent(geminiBody []byte, models ...string) bool {
	return slices.ContainsFunc(models, IsGeminiImageOutputModel) || geminiRequestAsksForImageOutput(geminiBody)
}

// isGeminiImageOutputModel 匹配以图片为输出的 Gemini 模型名，与图片接口共用
// isGeminiCompatibleImageModel 判定。
func IsGeminiImageOutputModel(model string) bool {
	model = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(model)), "models/")
	return model == "gemini-nano-banana-3" || strings.HasPrefix(model, "gemini-nano-banana-3-") || strings.HasPrefix(model, "gemini-") && (strings.HasSuffix(model, "-image") || strings.Contains(model, "-image-"))
}

// geminiRequestAsksForImageOutput 判断请求是否显式要求图片输出：
//   - generationConfig.responseModalities（或顶层 response_modalities）包含 IMAGE；
//   - generationConfig.imageConfig / generation_config.image_config 配置了非空生图参数；
//   - Interactions response_format / responseFormat 显式声明图片模态或图片尺寸。
//
// 同时接受 camelCase 与 snake_case 字段名、字符串与整数枚举，重复出现的键逐个检查。
func geminiRequestAsksForImageOutput(body []byte) bool {
	if len(body) == 0 || !gjson.ValidBytes(body) {
		return false
	}
	found := false
	gjson.Parse(RequestJSONReadOnlyString(body)).ForEach(func(key, value gjson.Result) bool {
		switch key.Str {
		case "generationConfig", "generation_config":
			found = geminiGenerationConfigAsksForImage(value)
		case "responseModalities", "response_modalities":
			found = geminiModalitiesContainImage(value)
		case "imageConfig", "image_config":
			found = geminiImageConfigHasFields(value)
		case "responseFormat", "response_format":
			found = geminiResponseFormatAsksForImage(value)
		}
		return !found
	})
	return found
}

func geminiGenerationConfigAsksForImage(config gjson.Result) bool {
	if !config.IsObject() {
		return false
	}
	found := false
	config.ForEach(func(key, value gjson.Result) bool {
		switch key.Str {
		case "responseModalities", "response_modalities":
			found = geminiModalitiesContainImage(value)
		case "imageConfig", "image_config":
			found = geminiImageConfigHasFields(value)
		case "responseFormat", "response_format":
			found = geminiResponseFormatAsksForImage(value)
		}
		return !found
	})
	return found
}

func geminiResponseFormatAsksForImage(rf gjson.Result) bool {
	if rf.IsObject() {
		if strings.EqualFold(strings.TrimSpace(rf.Get("type").String()), "image") {
			return true
		}
		for _, mimeKey := range []string{"mime_type", "mimeType"} {
			mime := strings.ToLower(strings.TrimSpace(rf.Get(mimeKey).String()))
			if strings.HasPrefix(mime, "image/") {
				return true
			}
		}
		for _, sizeKey := range []string{"image_size", "imageSize", "resolution"} {
			if strings.TrimSpace(rf.Get(sizeKey).String()) != "" {
				return true
			}
		}
		return false
	}
	if rf.IsArray() {
		found := false
		rf.ForEach(func(_, item gjson.Result) bool {
			found = item.IsArray() || geminiResponseFormatAsksForImage(item)
			return !found
		})
		return found
	}
	return false
}

func geminiImageConfigHasFields(cfg gjson.Result) bool {
	if !cfg.IsObject() {
		return false
	}
	hasField := false
	cfg.ForEach(func(_, value gjson.Result) bool {
		if value.Type == gjson.Null {
			return true
		}
		if value.Type == gjson.String && strings.TrimSpace(value.Str) == "" {
			return true
		}
		hasField = true
		return false
	})
	return hasField
}

func geminiModalitiesContainImage(modalities gjson.Result) bool {
	found := false
	modalities.ForEach(func(_, modality gjson.Result) bool {
		switch modality.Type {
		case gjson.String:
			found = strings.EqualFold(strings.TrimSpace(modality.Str), "IMAGE")
		case gjson.Number:
			found = modality.Num == geminiImageModalityEnum
		}
		return !found
	})
	return found
}

func ExtractGeminiImageInputSize(body []byte) string {
	if len(body) == 0 || !gjson.ValidBytes(body) {
		return ""
	}
	root := gjson.Parse(RequestJSONReadOnlyString(body))
	extractFromImageConfig := func(img gjson.Result) string {
		if !img.IsObject() {
			return ""
		}
		for _, sizeKey := range []string{"imageSize", "image_size", "resolution"} {
			if val := strings.TrimSpace(img.Get(sizeKey).String()); val != "" {
				return val
			}
		}
		return ""
	}
	extractFromResponseFormat := func(rf gjson.Result) string {
		if rf.IsObject() {
			return extractFromImageConfig(rf)
		}
		if rf.IsArray() {
			fallback := ""
			found := ""
			rf.ForEach(func(_, item gjson.Result) bool {
				val := extractFromImageConfig(item)
				if val == "" {
					return true
				}
				if strings.EqualFold(strings.TrimSpace(item.Get("type").String()), "image") {
					found = val
					return false
				}
				if fallback == "" {
					fallback = val
				}
				return true
			})
			if found != "" {
				return found
			}
			return fallback
		}
		return ""
	}
	for _, genKey := range []string{"generationConfig", "generation_config"} {
		gen := root.Get(genKey)
		if !gen.IsObject() {
			continue
		}
		for _, imgKey := range []string{"imageConfig", "image_config"} {
			if val := extractFromImageConfig(gen.Get(imgKey)); val != "" {
				return strings.Clone(val)
			}
		}
		for _, rfKey := range []string{"responseFormat", "response_format"} {
			if val := extractFromResponseFormat(gen.Get(rfKey)); val != "" {
				return strings.Clone(val)
			}
		}
	}
	for _, imgKey := range []string{"imageConfig", "image_config"} {
		if val := extractFromImageConfig(root.Get(imgKey)); val != "" {
			return strings.Clone(val)
		}
	}
	for _, rfKey := range []string{"responseFormat", "response_format"} {
		if val := extractFromResponseFormat(root.Get(rfKey)); val != "" {
			return strings.Clone(val)
		}
	}
	return ""
}
