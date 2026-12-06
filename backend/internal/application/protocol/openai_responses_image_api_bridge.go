package protocol

func FirstOptionalString(values []string) string {
	if len(values) == 0 {
		return ""
	}
	return values[0]
}
