package domain

// InflightReservationResult 是一次在途预留尝试的结果。
type InflightReservationResult struct {
	Allowed    bool
	AtCapacity bool
	Inflight   float64
}
