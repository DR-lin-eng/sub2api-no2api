package protocol

import (
	"github.com/tidwall/gjson"
)

// All values borrow the current input and must be consumed synchronously.
type openAIImageAccountingView struct {
	Object                                                    gjson.Result `json:"-" yaml:"-"`
	eventType, data, Output, item, Response, usage, toolUsage gjson.Result `json:"-" yaml:"-"`
	Duplicate                                                 bool         `json:"-" yaml:"-"`
}

func ProjectOpenAIImageAccounting(root gjson.Result) openAIImageAccountingView {
	var view openAIImageAccountingView
	if !root.IsObject() {
		return view
	}
	view.Object = root
	root.ForEach(func(key, value gjson.Result) bool {
		var field *gjson.Result
		switch key.Str {
		case "type":
			field = &view.eventType
		case "data":
			field = &view.data
		case "output":
			field = &view.Output
		case "item":
			field = &view.item
		case "response":
			field = &view.Response
		case "usage":
			field = &view.usage
		case "tool_usage":
			field = &view.toolUsage
		}
		// Match gjson.Get's first-key behavior, including explicit null.
		if field != nil {
			if field.Exists() {
				view.Duplicate = true
			} else {
				*field = value
			}
		}
		return true
	})
	return view
}

func RestoreImageAccountingDuplicatePaths(view openAIImageAccountingView) openAIImageAccountingView {
	if !view.Duplicate || !view.Object.Exists() {
		return view
	}
	view.eventType = view.Object.Get("type")
	view.data = view.Object.Get("data")
	view.Output = view.Object.Get("output")
	view.item = view.Object.Get("item")
	view.Response = view.Object.Get("response")
	view.usage = view.Object.Get("usage")
	view.toolUsage = view.Object.Get("tool_usage")
	return view
}

func CountOpenAIImageUsageFromViews(root, response openAIImageAccountingView) int {
	data := ProjectOpenAIImageAccounting(root.data)
	dataResponse := ProjectOpenAIImageAccounting(data.Response)
	if root.Duplicate || response.Duplicate || data.Duplicate || dataResponse.Duplicate {
		// A missing nested value can make gjson continue at a later duplicate
		// parent. Preserve that behavior with the original full paths.
		return countOpenAIImageUsageFromObject(root.Object)
	}
	count := 0
	for _, view := range [...]openAIImageAccountingView{root, response, data, dataResponse} {
		count = max(count, max(int(view.usage.Get("images").Int()), int(view.toolUsage.Get("image_gen.images").Int())))
	}
	return count
}

func countOpenAIImageUsageFromObject(root gjson.Result) int {
	count := 0
	for _, path := range [...]string{
		"usage.images", "response.usage.images", "data.usage.images", "data.response.usage.images",
		"tool_usage.image_gen.images", "response.tool_usage.image_gen.images", "data.tool_usage.image_gen.images", "data.response.tool_usage.image_gen.images",
	} {
		count = max(count, int(root.Get(path).Int()))
	}
	return count
}
