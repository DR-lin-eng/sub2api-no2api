package gemini

import (
	"strings"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

const geminiImageOutputCounterKey = "gemini_image_output_counter"

// geminiImageOutputCounter keeps the largest image count seen in one payload.
// Gemini streams may repeat cumulative content, so summing chunks can overbill.
type geminiImageOutputCounter struct {
	count int
}

func beginGeminiImageOutputObservation(c *gin.Context) *geminiImageOutputCounter {
	if c == nil {
		return nil
	}
	counter := &geminiImageOutputCounter{}
	c.Set(geminiImageOutputCounterKey, counter)
	return counter
}

func geminiImageOutputCounterFromContext(c *gin.Context) *geminiImageOutputCounter {
	if c == nil {
		return nil
	}
	value, ok := c.Get(geminiImageOutputCounterKey)
	if !ok {
		return nil
	}
	counter, _ := value.(*geminiImageOutputCounter)
	return counter
}

func observeGeminiImageOutputs(c *gin.Context, payload []byte) {
	counter := geminiImageOutputCounterFromContext(c)
	if counter == nil {
		return
	}
	if count := countGeminiImageOutputs(payload); count > counter.count {
		counter.count = count
	}
}

func observedGeminiImageOutputs(c *gin.Context) int {
	counter := geminiImageOutputCounterFromContext(c)
	if counter == nil {
		return 0
	}
	return counter.count
}

func resolveGeminiImageCount(c *gin.Context, originalModel, mappedModel string) int {
	if observed := observedGeminiImageOutputs(c); observed > 0 {
		return observed
	}
	if gatewayprotocol.IsImageGenerationModel(originalModel) || gatewayprotocol.IsImageGenerationModel(mappedModel) {
		return 1
	}
	return 0
}

func countGeminiImageOutputs(payload []byte) int {
	if len(payload) == 0 || !gjson.ValidBytes(payload) {
		return 0
	}
	return countGeminiCandidates(gjson.Get(gatewayprotocol.RequestJSONReadOnlyString(payload), "candidates"))
}
func countGeminiCandidates(candidates gjson.Result) int {
	count := 0
	candidates.ForEach(func(_, candidate gjson.Result) bool {
		rasterCount := 0
		svgCount := 0
		candidate.Get("content.parts").ForEach(func(_, part gjson.Result) bool {
			if part.Get("thought").Bool() {
				return true
			}
			switch geminiPartImageKind(part) {
			case geminiImagePartRaster:
				rasterCount++
			case geminiImagePartSVG:
				svgCount++
			}
			return true
		})
		count += max(rasterCount, svgCount)
		return true
	})
	return count
}

type geminiImagePartKind uint8

const (
	geminiImagePartNone geminiImagePartKind = iota
	geminiImagePartRaster
	geminiImagePartSVG
)

func geminiPartImageKind(part gjson.Result) geminiImagePartKind {
	found := geminiImagePartNone
	// Scan the part once so ordinary text does not need four key lookups.
	part.ForEach(func(key, image gjson.Result) bool {
		var dataKey string
		switch key.Str {
		case "inlineData", "inline_data":
			dataKey = "data"
		case "fileData", "file_data":
			dataKey = "fileUri"
		default:
			return true
		}
		mimeType := image.Get("mimeType")
		if !mimeType.Exists() {
			mimeType = image.Get("mime_type")
		}
		kind := geminiImageKindForMIME(strings.ToLower(strings.TrimSpace(mimeType.String())))
		if kind == geminiImagePartNone {
			return true
		}
		data := image.Get(dataKey)
		if dataKey == "fileUri" && !data.Exists() {
			data = image.Get("file_uri")
		}
		if data.Type == gjson.String && strings.TrimSpace(data.Str) != "" {
			found = kind
		}
		return found == geminiImagePartNone // One part contributes at most one image; never fetch its URI.
	})
	return found
}

func geminiImageKindForMIME(mimeType string) geminiImagePartKind {
	if isGeminiInlineImageMIMEType(mimeType) {
		return geminiImagePartRaster
	}
	if mimeType == "image/svg+xml" {
		return geminiImagePartSVG
	}
	return geminiImagePartNone
}
