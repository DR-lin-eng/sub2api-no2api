package pgsql

import (
	"context"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

var (
	bigintType      = &pgtype.Type{Name: "int8", OID: pgtype.Int8OID, Codec: pgtype.Int8Codec{}}
	bigintArrayType = &pgtype.Type{
		Name: "_int8", OID: pgtype.Int8ArrayOID,
		Codec: bigintArrayCodec{ArrayCodec: &pgtype.ArrayCodec{ElementType: bigintType}},
	}
)

// registerCompatTypes keeps the value conventions the codebase relied on with
// the previous lib/pq driver, so switching drivers does not change behavior:
//
//   - timestamptz values are returned in the session TimeZone location (pgx
//     defaults to time.Local);
//   - Go integers, floats and booleans may be bound to text parameters and are
//     sent in their decimal/"true"/"false" form (pgx rejects them by default).
func registerCompatTypes(_ context.Context, conn *pgx.Conn) error {
	typeMap := conn.TypeMap()
	typeMap.RegisterType(bigintArrayType)
	if name := conn.PgConn().ParameterStatus("TimeZone"); name != "" {
		if loc, err := time.LoadLocation(name); err == nil {
			typeMap.RegisterType(&pgtype.Type{
				Name:  "timestamptz",
				OID:   pgtype.TimestamptzOID,
				Codec: &pgtype.TimestamptzCodec{ScanLocation: loc},
			})
		}
	}
	for _, textType := range []struct {
		name string
		oid  uint32
	}{
		{"text", pgtype.TextOID},
		{"varchar", pgtype.VarcharOID},
		{"bpchar", pgtype.BPCharOID},
	} {
		typeMap.RegisterType(&pgtype.Type{Name: textType.name, OID: textType.oid, Codec: lenientTextCodec{}})
	}
	return nil
}

type lenientTextCodec struct {
	pgtype.TextCodec
}

func (c lenientTextCodec) PlanEncode(m *pgtype.Map, oid uint32, format int16, value any) pgtype.EncodePlan {
	if plan := c.TextCodec.PlanEncode(m, oid, format, value); plan != nil {
		return plan
	}
	// Named types reach this point again after pgx unwraps them to their
	// underlying builtin kind, so only builtin types are matched here.
	switch value.(type) {
	case int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64, float32, float64, bool:
		return scalarAsTextEncodePlan{}
	}
	return nil
}

type scalarAsTextEncodePlan struct{}

func (scalarAsTextEncodePlan) Encode(value any, buf []byte) ([]byte, error) {
	switch v := value.(type) {
	case int:
		return strconv.AppendInt(buf, int64(v), 10), nil
	case int8:
		return strconv.AppendInt(buf, int64(v), 10), nil
	case int16:
		return strconv.AppendInt(buf, int64(v), 10), nil
	case int32:
		return strconv.AppendInt(buf, int64(v), 10), nil
	case int64:
		return strconv.AppendInt(buf, v, 10), nil
	case uint:
		return strconv.AppendUint(buf, uint64(v), 10), nil
	case uint8:
		return strconv.AppendUint(buf, uint64(v), 10), nil
	case uint16:
		return strconv.AppendUint(buf, uint64(v), 10), nil
	case uint32:
		return strconv.AppendUint(buf, uint64(v), 10), nil
	case uint64:
		return strconv.AppendUint(buf, v, 10), nil
	case float32:
		return strconv.AppendFloat(buf, float64(v), 'f', -1, 32), nil
	case float64:
		return strconv.AppendFloat(buf, v, 'f', -1, 64), nil
	case bool:
		return strconv.AppendBool(buf, v), nil
	}
	return nil, strconv.ErrSyntax
}
