package domain

import (
	"strings"
)

// IsMediaStudioAPIKeyName reports whether name is the reserved managed Media Studio key name.
func IsMediaStudioAPIKeyName(name string) bool {
	return strings.EqualFold(strings.TrimSpace(name), MediaStudioAPIKeyName)
}

func InternalIsMediaStudioAPIKeyName(name string) bool {
	return IsMediaStudioAPIKeyName(name)
}
