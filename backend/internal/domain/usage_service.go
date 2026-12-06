package domain

import (
	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
)

var (
	ErrUsageLogNotFound = infraerrors.NotFound("USAGE_LOG_NOT_FOUND", "usage log not found")
)
