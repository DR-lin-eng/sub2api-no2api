package domain

type OpenAISessionIDRateSnapshot struct {
	Counts         map[int64]int64
	TotalPerMinute int64
	MaxPerMinute   int64
	MaxAccountID   int64
}

func (s *OpenAISessionIDRateSnapshot) Add(accountID, count int64) {
	if s == nil {
		return
	}
	s.Counts[accountID] = count
	s.TotalPerMinute += count
	if count > s.MaxPerMinute {
		s.MaxPerMinute = count
		s.MaxAccountID = accountID
	}
}
