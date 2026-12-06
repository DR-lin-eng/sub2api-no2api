package settings

import (
	"time"
)

const (
	OpsCleanupDefaultSchedule  = "0 2 * * *"
	OpsCleanupBatchSize        = 5000
	OpsCleanupCronStopTimeout  = 3 * time.Second
	OpsCleanupRunTimeout       = 30 * time.Minute
	OpsCleanupHeartbeatTimeout = 2 * time.Second
)
