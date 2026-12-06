package domain

type APIKeyAuthBloomHealth struct {
	Enabled   bool   `json:"enabled"`
	Rejected  uint64 `json:"rejected"`
	Fallbacks uint64 `json:"fallbacks"`
	Rebuilds  uint64 `json:"rebuilds"`
	Failures  uint64 `json:"failures"`
}
