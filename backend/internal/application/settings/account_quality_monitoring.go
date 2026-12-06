package settings

import (
	"time"
)

type AccountQualitySummary struct {
	Inspected                  int                                      `json:"inspected"`
	Passed                     int                                      `json:"passed"`
	Degraded                   int                                      `json:"degraded"`
	Uncertain                  int                                      `json:"uncertain"`
	Errors                     int                                      `json:"errors"`
	Switched                   int                                      `json:"switched"`
	ReasoningTokenDistribution AccountQualityReasoningTokenDistribution `json:"reasoning_token_distribution"`
}

type AccountQualityRunState struct {
	RunID            string                           `json:"run_id,omitempty"`
	Status           string                           `json:"status"`
	Trigger          string                           `json:"trigger,omitempty"`
	StartedAt        *time.Time                       `json:"started_at,omitempty"`
	CompletedAt      *time.Time                       `json:"completed_at,omitempty"`
	NextRunAt        *time.Time                       `json:"next_run_at,omitempty"`
	LastRunAt        *time.Time                       `json:"last_run_at,omitempty"`
	Summary          AccountQualitySummary            `json:"summary"`
	Results          []AccountInspectionAccountResult `json:"results,omitempty"`
	ResultsTruncated bool                             `json:"results_truncated,omitempty"`
	Error            string                           `json:"error,omitempty"`
	Progress         AccountQualityProgress           `json:"progress"`
}

// AccountQualityProgress is persisted while a run is active so an operator
// can see overall queue progress and the account/stage currently in flight.
type AccountQualityProgress struct {
	Total            int    `json:"total"`
	Completed        int    `json:"completed"`
	Running          int    `json:"running"`
	Queued           int    `json:"queued"`
	PendingRuns      int    `json:"pending_runs,omitempty"`
	CurrentAccountID int64  `json:"current_account_id,omitempty"`
	CurrentAccount   string `json:"current_account,omitempty"`
	CurrentStage     string `json:"current_stage,omitempty"`
}
