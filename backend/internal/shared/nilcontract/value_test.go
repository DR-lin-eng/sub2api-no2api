package nilcontract

import "testing"

type optionalDependency interface{ Ready() bool }
type dependency struct{}

func (*dependency) Ready() bool { return true }

func TestNormalizeOptionalDependency(t *testing.T) {
	var pointer *dependency
	var value optionalDependency = pointer
	if Normalize(value) != nil {
		t.Fatal("a typed nil must retain the original optional pointer semantics")
	}
	pointer = &dependency{}
	value = pointer
	if Normalize(value) != value {
		t.Fatal("a configured dependency must retain its identity")
	}
}
