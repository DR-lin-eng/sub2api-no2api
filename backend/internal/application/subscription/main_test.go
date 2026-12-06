package subscription

import (
	"os"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/timezone"
)

func TestMain(m *testing.M) {
	// The original service tests initialize UTC in group_peak_rate_test.go.
	// Keep the same clock environment when this suite runs independently.
	if err := timezone.Init("UTC"); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}
