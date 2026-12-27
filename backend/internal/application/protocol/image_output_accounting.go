package protocol

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/jsonview"
	"github.com/tidwall/gjson"
)

type OpenAIImageOutputCounter struct {
	seen          map[string]struct{}
	seenSizes     map[string]string
	seenOrder     []string
	dataSizes     []string
	count         int
	maxDataCount  int
	reportedCount int
}

func NewOpenAIImageOutputCounter() *OpenAIImageOutputCounter {
	return &OpenAIImageOutputCounter{
		seen:      make(map[string]struct{}),
		seenSizes: make(map[string]string),
	}
}

func (c *OpenAIImageOutputCounter) Count() int {
	if c == nil {
		return 0
	}
	if c.maxDataCount > c.count {
		return c.maxDataCount
	}
	return c.count
}

// BillableCount includes provider-reported image counts for Responses image
// generation events whose output array is intentionally empty. The ordinary
// Count method remains output-item-only for callers that need that distinction.
func (c *OpenAIImageOutputCounter) BillableCount() int {
	if c == nil {
		return 0
	}
	count := c.Count()
	if c.reportedCount > count {
		return c.reportedCount
	}
	return count
}

func (c *OpenAIImageOutputCounter) Sizes() []string {
	if c == nil {
		return nil
	}
	sizes := make([]string, 0, len(c.seenOrder)+len(c.dataSizes))
	for _, key := range c.seenOrder {
		if size := strings.TrimSpace(c.seenSizes[key]); size != "" {
			sizes = append(sizes, size)
		}
	}
	if len(sizes) == 0 && len(c.dataSizes) > 0 {
		sizes = append(sizes, c.dataSizes...)
	}
	if len(sizes) == 0 {
		return nil
	}
	return sizes
}

func (c *OpenAIImageOutputCounter) AddJSONResponse(body []byte) {
	if c == nil || len(body) == 0 || !gjson.ValidBytes(body) {
		return
	}
	root := ProjectOpenAIImageAccounting(jsonview.ParseRaw(body))
	root = RestoreImageAccountingDuplicatePaths(root)
	response := ProjectOpenAIImageAccounting(root.Response)
	response = RestoreImageAccountingDuplicatePaths(response)
	if root.Duplicate {
		response.Output = root.Object.Get("response.output")
	}
	c.AddDataArray(root.data)
	c.AddOutputArray(root.Output)
	c.AddOutputArray(response.Output)
	c.addReportedImageCount(root, response)
}

func (c *OpenAIImageOutputCounter) AddSSEData(data []byte) {
	c.AddSSEPayload(RequestJSONReadOnlyString(data))
}

// AddSSEPayload also accepts a scanner's string without copying an image into
// a new byte slice. Only the extracted metadata may outlive this call.
func (c *OpenAIImageOutputCounter) AddSSEPayload(data string) {
	if c == nil || len(data) == 0 || strings.TrimSpace(data) == "[DONE]" || !gjson.Valid(data) {
		return
	}
	// Borrow the immutable payload only during this call. Projection visits each
	// object once, without copying or scanning large text once per usage path.
	parsed := gjson.Parse(data)
	root := ProjectOpenAIImageAccounting(parsed)
	root = RestoreImageAccountingDuplicatePaths(root)
	response := ProjectOpenAIImageAccounting(root.Response)
	response = RestoreImageAccountingDuplicatePaths(response)
	if root.Duplicate {
		response.Output = root.Object.Get("response.output")
	}
	c.AddDataArray(root.data)
	c.addReportedImageCount(root, response)
	eventType := strings.TrimSpace(root.eventType.String())
	switch eventType {
	case "response.output_item.done":
		c.AddImageOutputItem(root.item)
	case "response.completed", "response.done":
		c.AddOutputArray(response.Output)
	case "image_generation.completed", "image_edit.completed":
		if item := root.item; item.Exists() {
			c.AddImageOutputItem(item)
			return
		}
		if output := root.Output; output.Exists() {
			c.AddImageOutputItem(output)
			return
		}
		c.AddImageOutputItem(parsed)
	}
}

func (c *OpenAIImageOutputCounter) AddSSEBody(body string) {
	if c == nil || strings.TrimSpace(body) == "" {
		return
	}
	ForEachOpenAISSEDataPayload(body, c.AddSSEData)
}

func (c *OpenAIImageOutputCounter) AddDataArray(data gjson.Result) {
	if !data.IsArray() {
		return
	}
	items := data.Array()
	imageCount := 0
	sizes := make([]string, 0, len(items))
	for _, item := range items {
		if !item.IsObject() {
			continue
		}
		hasImageOutput := strings.TrimSpace(item.Get("url").String()) != "" ||
			strings.TrimSpace(item.Get("b64_json").String()) != ""
		if !hasImageOutput {
			continue
		}
		imageCount++
		if size := strings.TrimSpace(item.Get("size").String()); size != "" {
			sizes = append(sizes, strings.Clone(size))
		}
	}
	if imageCount > c.maxDataCount {
		c.maxDataCount = imageCount
	}
	if len(sizes) > 0 {
		c.dataSizes = sizes
	}
}

func (c *OpenAIImageOutputCounter) addReportedImageCount(root, response openAIImageAccountingView) {
	if c == nil {
		return
	}
	if count := CountOpenAIImageUsageFromViews(root, response); count > c.reportedCount {
		c.reportedCount = count
	}
}

func (c *OpenAIImageOutputCounter) AddOutputArray(output gjson.Result) {
	if !output.IsArray() {
		return
	}
	output.ForEach(func(_, item gjson.Result) bool {
		c.AddImageOutputItem(item)
		return true
	})
}

func (c *OpenAIImageOutputCounter) AddImageOutputItem(item gjson.Result) {
	if !item.Exists() || !item.IsObject() {
		return
	}
	itemType := strings.TrimSpace(item.Get("type").String())
	if itemType != "" && itemType != "image_generation_call" && itemType != "image_generation.completed" && itemType != "image_edit.completed" {
		return
	}
	switch strings.ToLower(strings.TrimSpace(item.Get("status").Str)) {
	case "partial_image", "in_progress", "generating":
		return
	}
	if item.Get("partial_image_b64").Exists() || item.Get("partial_image_index").Exists() {
		return
	}
	result := strings.TrimSpace(item.Get("result").String())
	if result == "" {
		result = strings.TrimSpace(item.Get("b64_json").String())
	}
	if result == "" {
		result = strings.TrimSpace(item.Get("url").String())
	}
	if result == "" {
		return
	}
	key := strings.TrimSpace(item.Get("id").String())
	if key == "" {
		key = strings.TrimSpace(item.Get("call_id").String())
	}
	if key == "" {
		key = HashOpenAIImageOutputResult(result)
	}
	if key == "" {
		return
	}
	size := strings.TrimSpace(item.Get("size").String())
	if _, exists := c.seen[key]; exists {
		if size != "" && strings.TrimSpace(c.seenSizes[key]) == "" {
			c.seenSizes[strings.Clone(key)] = strings.Clone(size)
		}
		return
	}
	// The projection borrows the read buffer; retain only independent metadata.
	key = strings.Clone(key)
	c.seen[key] = struct{}{}
	c.seenOrder = append(c.seenOrder, key)
	if size != "" {
		c.seenSizes[key] = strings.Clone(size)
	}
	c.count++
}

func HashOpenAIImageOutputResult(result string) string {
	result = strings.TrimSpace(result)
	if result == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(result))
	return hex.EncodeToString(sum[:])
}

func CountOpenAIResponseImageOutputsFromJSONBytes(body []byte) int {
	counter := NewOpenAIImageOutputCounter()
	counter.AddJSONResponse(body)
	return counter.Count()
}

func CollectOpenAIResponseImageOutputSizesFromJSONBytes(body []byte) []string {
	counter := NewOpenAIImageOutputCounter()
	counter.AddJSONResponse(body)
	return counter.Sizes()
}
