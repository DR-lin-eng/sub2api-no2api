package nilcontract

import "reflect"

// Normalize preserves pointer nil semantics when a dependency becomes an interface.
func Normalize[T any](value T) T {
	if v := reflect.ValueOf(value); v.IsValid() {
		switch v.Kind() {
		case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
			if v.IsNil() {
				var zero T
				return zero
			}
		}
	}
	return value
}
