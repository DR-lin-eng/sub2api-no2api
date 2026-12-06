package sqlresult

import (
	"database/sql"
	"errors"
	"strings"
)

func IsSQLNoRowsError(err error) bool {
	if err == nil {
		return false
	}
	return errors.Is(err, sql.ErrNoRows) || strings.Contains(err.Error(), "no rows in result set")
}
