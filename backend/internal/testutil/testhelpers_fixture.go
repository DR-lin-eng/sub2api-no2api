package testutil

// testPtrFloat64 returns a pointer to the given float64 value.
func TestPtrFloat64(v float64) *float64 { return &v }

// testPtrInt returns a pointer to the given int value.
func TestPtrInt(v int) *int { return &v }
