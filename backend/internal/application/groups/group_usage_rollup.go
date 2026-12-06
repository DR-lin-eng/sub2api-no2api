package groups

import (
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/timezone"
)

const groupUsageDateFormat = "2006-01-02"

// GroupUsageTimezoneName returns the configured server timezone.
func GroupUsageTimezoneName() string {
	return timezone.Location().String()
}

// GroupUsageTodayStart returns the UTC instant for the configured timezone's
// local start of day containing at.
func GroupUsageTodayStart(at time.Time) time.Time {
	return timezone.StartOfDay(at).UTC()
}

// GroupUsageYesterdayStart returns the UTC instant for the prior local
// calendar day's start. AddDate preserves DST-aware calendar semantics.
func GroupUsageYesterdayStart(at time.Time) time.Time {
	return timezone.StartOfDay(at).AddDate(0, 0, -1).UTC()
}

// GroupUsageDate formats at as a local calendar date in the server timezone.
func GroupUsageDate(at time.Time) string {
	return at.In(timezone.Location()).Format(groupUsageDateFormat)
}

// ParseGroupUsageDate parses a local calendar date in the server timezone.
func ParseGroupUsageDate(value string) (time.Time, error) {
	return timezone.ParseInLocation(groupUsageDateFormat, value)
}
