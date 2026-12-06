package identity

import (
	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
)

var ErrEmailBlocked = infraerrors.BadRequest("EMAIL_BLOCKED", "this email address is not allowed")
