package domain

// AccountStatusSummary holds per-status account counts under the current
// non-status filters (platform, type, group, search, privacy, OAuth quota/plan,
// Excel BPS) and caller resource scope.
type AccountStatusSummary struct {
	Total             int64 `json:"total"`
	Active            int64 `json:"active"`
	RateLimited       int64 `json:"rate_limited"`
	TempUnschedulable int64 `json:"temp_unschedulable"`
	Error             int64 `json:"error"`
	Unschedulable     int64 `json:"unschedulable"`
	Inactive          int64 `json:"inactive"`
}

// AccountStatusSummaryFilter carries the non-status list filter dimensions.
type AccountStatusSummaryFilter struct {
	Platform         string
	AccountType      string
	Search           string
	GroupID          int64
	PrivacyMode      string
	OAuthQuotaFilter string
	ExcelBPSFilter   string
	PlanTypeFilter   string
}
