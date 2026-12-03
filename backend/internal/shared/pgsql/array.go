package pgsql

import (
	"database/sql"
	"database/sql/driver"
	"fmt"
	"reflect"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

var (
	// pgtype.Map memoizes plans without locking, so it is never shared
	// between goroutines.
	arrayTypeMaps = sync.Pool{New: func() any { return pgtype.NewMap() }}
	timeType      = reflect.TypeFor[time.Time]()
)

func acquireArrayTypeMap() *pgtype.Map {
	if typeMap, ok := arrayTypeMaps.Get().(*pgtype.Map); ok {
		return typeMap
	}
	return pgtype.NewMap()
}

// ArrayValue adapts a Go slice (or pointer to slice) to a PostgreSQL array
// query argument and scan destination.
type ArrayValue interface {
	driver.Valuer
	sql.Scanner
}

// Array wraps a slice of strings, integers, floats, booleans or time.Time so it can be
// passed as a PostgreSQL array argument, or a pointer to such a slice so an
// array column can be scanned into it. A nil slice is sent as NULL and NULL is
// scanned as a nil slice.
func Array(v any) ArrayValue {
	return arrayValue{v: v}
}

type arrayValue struct {
	v any
}

func arrayOID(sliceType reflect.Type) (uint32, error) {
	if sliceType.Kind() != reflect.Slice {
		return 0, fmt.Errorf("pgsql: unsupported array type %s", sliceType)
	}
	if sliceType.Elem() == timeType {
		return pgtype.TimestamptzArrayOID, nil
	}
	switch sliceType.Elem().Kind() {
	case reflect.String:
		return pgtype.TextArrayOID, nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return pgtype.Int8ArrayOID, nil
	case reflect.Float32, reflect.Float64:
		return pgtype.Float8ArrayOID, nil
	case reflect.Bool:
		return pgtype.BoolArrayOID, nil
	default:
		return 0, fmt.Errorf("pgsql: unsupported array type %s", sliceType)
	}
}

func (a arrayValue) Value() (driver.Value, error) {
	if a.v == nil {
		return nil, nil
	}
	rv := reflect.ValueOf(a.v)
	for rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			return nil, nil
		}
		rv = rv.Elem()
	}
	oid, err := arrayOID(rv.Type())
	if err != nil {
		return nil, err
	}
	if rv.IsNil() {
		return nil, nil
	}
	typeMap := acquireArrayTypeMap()
	defer arrayTypeMaps.Put(typeMap)
	buf, err := typeMap.Encode(oid, pgtype.TextFormatCode, rv.Interface(), nil)
	if err != nil {
		return nil, err
	}
	if buf == nil {
		return nil, nil
	}
	return string(buf), nil
}

func (a arrayValue) Scan(src any) error {
	rv := reflect.ValueOf(a.v)
	if rv.Kind() != reflect.Pointer || rv.IsNil() {
		return fmt.Errorf("pgsql: array scan destination must be a non-nil pointer to a slice, got %T", a.v)
	}
	oid, err := arrayOID(rv.Elem().Type())
	if err != nil {
		return err
	}
	var text []byte
	switch value := src.(type) {
	case nil:
		rv.Elem().SetZero()
		return nil
	case string:
		text = []byte(value)
	case []byte:
		text = value
	default:
		return fmt.Errorf("pgsql: cannot scan %T into %T", src, a.v)
	}
	typeMap := acquireArrayTypeMap()
	defer arrayTypeMaps.Put(typeMap)
	return typeMap.Scan(oid, pgtype.TextFormatCode, text, a.v)
}
