package gateway

// BulkUpdateAccountsInput describes the payload for bulk updating accounts.
type BulkUpdateAccountsInput struct {
	AccountIDs      []int64
	Filters         *BulkUpdateAccountFilters
	Name            string
	ProxyID         *int64
	Concurrency     *int
	Priority        *int
	RateMultiplier  *float64 // 账号计费倍率（>=0，允许 0）
	LoadFactor      *int
	Status          string
	Schedulable     *bool
	GroupIDs        *[]int64
	Credentials     map[string]any
	Extra           map[string]any
	ProbeEnabled    *bool
	ExcelBPSEnabled *bool
	// SkipMixedChannelCheck skips the mixed channel risk check when binding groups.
	// This should only be set when the caller has explicitly confirmed the risk.
	SkipMixedChannelCheck bool
}

type BulkUpdateAccountFilters struct {
	Platform    string
	Type        string
	Status      string
	OAuthQuota  string
	ExcelBPS    string
	Group       string
	Search      string
	PrivacyMode string
}
