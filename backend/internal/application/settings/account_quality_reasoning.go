package settings

type AccountQualityReasoningTokenBucket struct {
	Key   string `json:"key"`
	Min   int64  `json:"min"`
	Max   *int64 `json:"max,omitempty"`
	Count int    `json:"count"`
}

type AccountQualityReasoningTokenDistribution struct {
	AverageTokens    *float64                             `json:"average_tokens,omitempty"`
	MeasuredAccounts int                                  `json:"measured_accounts"`
	UnknownAccounts  int                                  `json:"unknown_accounts"`
	Buckets          []AccountQualityReasoningTokenBucket `json:"buckets"`
}
