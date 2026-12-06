package catalog

func mediaStudioLimitFileType(limits map[string]any, kind string) (bool, bool) {
	switch list := limits["file_types"].(type) {
	case []string:
		for _, item := range list {
			if item == kind {
				return true, true
			}
		}
		return false, true
	case []any:
		for _, item := range list {
			if value, ok := item.(string); ok && value == kind {
				return true, true
			}
		}
		return false, true
	default:
		return false, false
	}
}

func mediaStudioLimitCount(limits map[string]any, key, kind string) (int, bool) {
	switch raw := limits[key].(type) {
	case map[string]any:
		value, ok := raw[kind]
		if !ok {
			return 0, false
		}
		return customModelJSONInt(value)
	case map[string]int:
		count, ok := raw[kind]
		return count, ok
	default:
		return 0, false
	}
}
