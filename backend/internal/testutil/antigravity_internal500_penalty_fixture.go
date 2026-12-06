package testutil

import (
	"time"
)

type TempUnschedCall struct {
	AccountID int64     `json:"-" yaml:"-"`
	Until     time.Time `json:"-" yaml:"-"`
	Reason    string    `json:"-" yaml:"-"`
}
