package idempotency

import "github.com/DR-lin-eng/sub2api-no2api/internal/ports"

// Repository exposes the shared persistence contract for coordinated fence operations.
func (c *IdempotencyCoordinator) Repository() ports.IdempotencyRepository { return c.repo }
