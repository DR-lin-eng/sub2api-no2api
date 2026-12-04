package pgsql

import (
	"fmt"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestArrayValue(t *testing.T) {
	type platform string
	tests := []struct {
		name string
		in   any
		want any
	}{
		{name: "int64", in: []int64{1, -2, 3}, want: "{1,-2,3}"},
		{name: "int", in: []int{7, 8}, want: "{7,8}"},
		{name: "string quoting", in: []string{"a", "b c", `d"e`, `f\g`, "", "NULL", "h,i"}, want: `{a,"b c","d\"e","f\\g","","NULL","h,i"}`},
		{name: "named string", in: []platform{"openai"}, want: "{openai}"},
		{name: "float", in: []float64{1.5, 2}, want: "{1.5,2}"},
		{name: "bool", in: []bool{true, false}, want: "{t,f}"},
		{name: "empty", in: []int64{}, want: "{}"},
		{name: "nil slice", in: []int64(nil), want: nil},
		{name: "nil", in: nil, want: nil},
		{name: "pointer", in: &[]string{"x"}, want: "{x}"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Array(tt.in).Value()
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		})
	}

	_, err := Array(42).Value()
	require.Error(t, err)
	_, err = Array([]struct{}{{}}).Value()
	require.Error(t, err)
}

func TestArrayScan(t *testing.T) {
	var ids []int64
	require.NoError(t, Array(&ids).Scan("{1,2,3}"))
	require.Equal(t, []int64{1, 2, 3}, ids)

	require.NoError(t, Array(&ids).Scan([]byte("{}")))
	require.Empty(t, ids)

	require.NoError(t, Array(&ids).Scan(nil))
	require.Nil(t, ids)

	var names []string
	require.NoError(t, Array(&names).Scan(`{a,"b c","d\"e","f\\g","","NULL","h,i"}`))
	require.Equal(t, []string{"a", "b c", `d"e`, `f\g`, "", "NULL", "h,i"}, names)

	var rates []float64
	require.NoError(t, Array(&rates).Scan("{1.5,2}"))
	require.Equal(t, []float64{1.5, 2}, rates)

	require.Error(t, Array(ids).Scan("{1}"))
	require.Error(t, Array(&ids).Scan(42))
	require.Error(t, Array(&ids).Scan("{a}"))
}

func TestQuote(t *testing.T) {
	require.Equal(t, `"users"`, QuoteIdentifier("users"))
	require.Equal(t, `"we""ird"`, QuoteIdentifier(`we"ird`))
	require.Equal(t, `'plain'`, QuoteLiteral("plain"))
	require.Equal(t, `'it''s'`, QuoteLiteral("it's"))
	require.Equal(t, ` E'a\\b''c'`, QuoteLiteral(`a\b'c`))
}

func TestErrorHelpers(t *testing.T) {
	wrapped := fmt.Errorf("wrapped: %w", &Error{Code: "23505"})
	pgErr, ok := AsError(wrapped)
	require.True(t, ok)
	require.Equal(t, "23505", pgErr.Code)
	require.Equal(t, "23505", ErrorCode(wrapped))

	var typedNil *Error
	_, ok = AsError(typedNil)
	require.False(t, ok)
	require.Empty(t, ErrorCode(fmt.Errorf("plain")))
	require.Empty(t, ErrorCode(nil))
}

func TestNewConnector(t *testing.T) {
	connector, err := NewConnector("host=127.0.0.1 port=5432 user=postgres dbname=x sslmode=disable TimeZone=Asia/Shanghai")
	require.NoError(t, err)
	require.NotNil(t, connector.Driver())

	_, err = NewConnector("host=127.0.0.1 sslmode=bogus")
	require.Error(t, err)
}

func TestNewConnectorQueryExecMode(t *testing.T) {
	_, err := NewConnector("host=localhost port=5432 user=u dbname=d sslmode=disable default_query_exec_mode=cache_describe")
	if err != nil {
		t.Fatalf("valid query exec mode rejected: %v", err)
	}
	if _, err := NewConnector("host=localhost dbname=d default_query_exec_mode=bogus"); err == nil {
		t.Fatal("invalid query exec mode accepted")
	}
}

func TestArrayConcurrentUse(t *testing.T) {
	var wg sync.WaitGroup
	for range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 200 {
				if _, err := Array([]int64{1, 2}).Value(); err != nil {
					t.Error(err)
					return
				}
				var out []string
				if err := Array(&out).Scan(`{a,b}`); err != nil || len(out) != 2 {
					t.Errorf("scan: %v %v", out, err)
					return
				}
			}
		}()
	}
	wg.Wait()
}
