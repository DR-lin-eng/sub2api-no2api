package repository

import (
	"context"

	dbaccount "github.com/DR-lin-eng/sub2api-no2api/ent/account"
	dbpredicate "github.com/DR-lin-eng/sub2api-no2api/ent/predicate"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// Image scheduling ignores only the persistent switch. Keep the active-status
// predicate even on this branch so error and disabled accounts never enter it.
func accountSchedulingSwitchPredicate(ctx context.Context) dbpredicate.Account {
	if domain.ImageIndependentSchedulingFromContext(ctx) {
		return dbaccount.StatusEQ(domain.StatusActive)
	}
	return dbaccount.SchedulableEQ(true)
}
