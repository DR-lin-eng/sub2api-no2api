package domain

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// SchedulerBucketWriteToken fences a snapshot writer to one bucket epoch.
// Tokens must be captured before any database load or queued rebuild work.
type SchedulerBucketWriteToken struct {
	Bucket SchedulerBucket
	Epoch  int64
}

// SchedulerGroupLifecycleLease identifies one owner of a group's short-lived
// retirement/reopen critical section.
type SchedulerGroupLifecycleLease struct {
	GroupID    int64
	OwnerToken string
}

type SchedulerBucket struct {
	GroupID  int64
	Platform string
	Mode     string
}

type SchedulerCandidatePage struct {
	Accounts   []*Account
	NextOffset int64
	Done       bool
}

const (
	SchedulerModeSingle = "single"
	SchedulerModeMixed  = "mixed"
	SchedulerModeForced = "forced"

	SchedulerEngineLegacy = "legacy"
	SchedulerEngineV2     = "v2"

	SchedulerEngineStatusDisabled = "disabled"
	SchedulerEngineStatusBuilding = "building"
	SchedulerEngineStatusActive   = "active"
	SchedulerEngineStatusFailed   = "failed"

	DefaultSchedulerCandidateFetchLimit = 64
	DefaultSchedulerCandidateScanLimit  = 256
	MinSchedulerCandidateFetchLimit     = 1
	MaxSchedulerCandidateFetchLimit     = 4096
	MaxSchedulerCandidateScanLimit      = 65536
	// SchedulerCandidateIndexVersion must be incremented whenever an index-time
	// score factor or its source metadata changes. Old indexes then become cache
	// misses and are rebuilt before use.
	SchedulerCandidateIndexVersion = "3"
)

func ValidateSchedulerV2Limits(candidateLimit, scanLimit int) error {
	if candidateLimit < MinSchedulerCandidateFetchLimit || candidateLimit > MaxSchedulerCandidateFetchLimit {
		return fmt.Errorf("scheduler v2 candidate limit must be between %d and %d", MinSchedulerCandidateFetchLimit, MaxSchedulerCandidateFetchLimit)
	}
	if scanLimit < candidateLimit {
		return fmt.Errorf("scheduler v2 scan limit must be greater than or equal to candidate limit")
	}
	if scanLimit > MaxSchedulerCandidateScanLimit {
		return fmt.Errorf("scheduler v2 scan limit must not exceed %d", MaxSchedulerCandidateScanLimit)
	}
	return nil
}

type SchedulerEngineState struct {
	Engine         string
	Status         string
	LastError      string
	CandidateLimit int
	ScanLimit      int
}

func (s SchedulerEngineState) V2Enabled() bool {
	return s.Engine == SchedulerEngineV2
}

var (
	ErrSchedulerBucketRetired              = errors.New("scheduler bucket retired")
	ErrSchedulerBucketWriteFenced          = errors.New("scheduler bucket write fenced")
	ErrSchedulerGroupLifecycleLeaseInvalid = errors.New("scheduler group lifecycle lease invalid")
	ErrSchedulerGroupLifecycleLeaseLost    = errors.New("scheduler group lifecycle lease lost")
)

func (t SchedulerBucketWriteToken) ValidFor(bucket SchedulerBucket) bool {
	return t.Epoch > 0 && t.Bucket == bucket
}

func (l SchedulerGroupLifecycleLease) ValidFor(groupID int64) bool {
	return groupID > 0 && l.GroupID == groupID && l.OwnerToken != ""
}

func (b SchedulerBucket) String() string {
	return fmt.Sprintf("%d:%s:%s", b.GroupID, b.Platform, b.Mode)
}

func ParseSchedulerBucket(raw string) (SchedulerBucket, bool) {
	parts := strings.Split(raw, ":")
	if len(parts) != 3 {
		return SchedulerBucket{}, false
	}
	groupID, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return SchedulerBucket{}, false
	}
	if parts[1] == "" || parts[2] == "" {
		return SchedulerBucket{}, false
	}
	return SchedulerBucket{
		GroupID:  groupID,
		Platform: parts[1],
		Mode:     parts[2],
	}, true
}
