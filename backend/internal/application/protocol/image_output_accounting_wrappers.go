package protocol

import (
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/jsonview"
	"github.com/tidwall/gjson"
)

func CountOpenAIImageUsageFromJSONBytes(body []byte) int {
	if len(body) == 0 || !gjson.ValidBytes(body) {
		return 0
	}
	root := ProjectOpenAIImageAccounting(jsonview.ParseRaw(body))
	root = RestoreImageAccountingDuplicatePaths(root)
	response := RestoreImageAccountingDuplicatePaths(ProjectOpenAIImageAccounting(root.Response))
	if root.Duplicate {
		response.Output = root.Object.Get("response.output")
	}
	return CountOpenAIImageUsageFromViews(root, response)
}

func CountOpenAIImageOutputsFromSSEBody(body string) int {
	counter := NewOpenAIImageOutputCounter()
	counter.AddSSEBody(body)
	return counter.Count()
}

func ExtractOpenAIImagesBillableCountFromSSEBody(body string) int {
	counter := NewOpenAIImageOutputCounter()
	counter.AddSSEBody(body)
	count := counter.BillableCount()
	if count > 0 {
		return count
	}
	return ExtractOpenAIImagesBillableCountFromJSONBytes([]byte(body))
}

func CollectOpenAIImageOutputSizesFromSSEBody(body string) []string {
	counter := NewOpenAIImageOutputCounter()
	counter.AddSSEBody(body)
	return counter.Sizes()
}

func ExtractOpenAIImagesBillableCountFromJSONBytes(body []byte) int {
	counter := NewOpenAIImageOutputCounter()
	counter.AddJSONResponse(body)
	if count := counter.BillableCount(); count > 0 {
		return count
	}
	if len(body) == 0 || !gjson.ValidBytes(body) {
		return 0
	}
	eventType := strings.TrimSpace(gjson.GetBytes(body, "type").String())
	if eventType == "" || !strings.HasSuffix(eventType, ".completed") {
		return 0
	}
	if gjson.GetBytes(body, "b64_json").Exists() || gjson.GetBytes(body, "url").Exists() {
		return 1
	}
	return 0
}
