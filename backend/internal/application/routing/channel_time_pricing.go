package routing

import (
	"fmt"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// ValidateChannelTimePricing validates a channel's optional recurring pricing
// schedule. Empty/nil schedules intentionally mean disabled for compatibility.
func ValidateChannelTimePricing(config *domain.ChannelTimePricing) error {
	if config == nil || len(config.Periods) == 0 {
		return nil
	}
	if _, err := domain.LoadChannelTimePricingLocation(config.Timezone); err != nil {
		return fmt.Errorf("timezone: %w", err)
	}
	_, err := domain.ParseChannelTimePeriods(config.Periods)
	return err
}
