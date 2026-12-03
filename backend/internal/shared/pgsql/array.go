package pgsql

import (
	"database/sql"
	"database/sql/driver"
	"encoding/binary"
	"fmt"
	"math"
	"reflect"
	"slices"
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
	switch values := v.(type) {
	case []int64:
		return newArrayParameter(values)
	case []int:
		return newArrayParameter(values)
	case []string:
		return newArrayParameter(values)
	case []float64:
		return newArrayParameter(values)
	case []time.Time:
		return newArrayParameter(values)
	default:
		return arrayValue{v: v}
	}
}

// pgx can encode these slices with the server's array type directly. Keep
// driver.Valuer for database/sql consumers that expect a textual value.
type arrayParameter[T any] struct {
	pgtype.FlatArray[T]
}

func newArrayParameter[T any](values []T) arrayParameter[T] {
	return arrayParameter[T]{FlatArray: values}
}

func (a arrayParameter[T]) Value() (driver.Value, error) {
	return arrayValue{v: []T(a.FlatArray)}.Value()
}

func (a arrayParameter[T]) Scan(src any) error {
	return arrayValue{v: []T(a.FlatArray)}.Scan(src)
}

type bigintArrayCodec struct {
	*pgtype.ArrayCodec
}

func (c bigintArrayCodec) PlanEncode(m *pgtype.Map, oid uint32, format int16, value any) pgtype.EncodePlan {
	if format == pgtype.BinaryFormatCode {
		if _, ok := value.(arrayParameter[int64]); ok {
			return bigintArrayEncodePlan{}
		}
	}
	return c.ArrayCodec.PlanEncode(m, oid, format, value)
}

type bigintArrayEncodePlan struct{}

func (bigintArrayEncodePlan) Encode(value any, buf []byte) ([]byte, error) {
	parameter, ok := value.(arrayParameter[int64])
	if !ok {
		return nil, fmt.Errorf("pgsql: expected bigint array parameter, got %T", value)
	}
	values := parameter.FlatArray
	if values == nil {
		return nil, nil
	}
	if len(values) > math.MaxInt32 {
		return nil, fmt.Errorf("pgsql: bigint array too large")
	}
	// PostgreSQL binary arrays use an int32 dimension count, null flag and
	// element OID, then a length and lower bound for each dimension.
	dimensions := uint32(0)
	if len(values) != 0 {
		dimensions = 1
	}
	buf = slices.Grow(buf, 12+int(dimensions)*8+len(values)*12)
	buf = binary.BigEndian.AppendUint32(buf, dimensions)
	buf = binary.BigEndian.AppendUint32(buf, 0)
	buf = binary.BigEndian.AppendUint32(buf, pgtype.Int8OID)
	if dimensions != 0 {
		buf = binary.BigEndian.AppendUint32(buf, uint32(len(values)))
		buf = binary.BigEndian.AppendUint32(buf, 1)
	}
	for _, v := range values {
		buf = binary.BigEndian.AppendUint32(buf, 8)
		buf = binary.BigEndian.AppendUint64(buf, uint64(v))
	}
	return buf, nil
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
