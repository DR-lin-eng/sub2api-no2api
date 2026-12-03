package jsonx

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"
)

func TestUnmarshalErrorsMatchEncodingJSONState(t *testing.T) {
	for _, doc := range []string{
		`{"candidates":[{"content":{"parts":[{"text":"partial"}]}}]} trailing`,
		`{"a":1}{"b":2}`,
		`{"a":1E700,"b":"kept"}`,
		`1E700`,
		`{"a":"x",`,
	} {
		wantMap, gotMap := map[string]any(nil), map[string]any(nil)
		wantErr := json.Unmarshal([]byte(doc), &wantMap)
		gotErr := Unmarshal([]byte(doc), &gotMap)
		if wantErr == nil || !reflect.DeepEqual(wantErr, gotErr) {
			t.Fatalf("%q: errors differ: std=%T (%v) jsonx=%T (%v)", doc, wantErr, wantErr, gotErr, gotErr)
		}
		if !reflect.DeepEqual(wantMap, gotMap) {
			t.Fatalf("%q: state differs: std=%#v jsonx=%#v", doc, wantMap, gotMap)
		}
		var wantAny, gotAny any
		_ = json.Unmarshal([]byte(doc), &wantAny)
		_ = Unmarshal([]byte(doc), &gotAny)
		if !reflect.DeepEqual(wantAny, gotAny) {
			t.Fatalf("%q: any state differs: std=%#v jsonx=%#v", doc, wantAny, gotAny)
		}
	}
	var syntaxErr *json.SyntaxError
	var m map[string]any
	if err := Unmarshal([]byte(`{} x`), &m); !errors.As(err, &syntaxErr) {
		t.Fatalf("want *json.SyntaxError, got %T", err)
	}
}

func TestUnmarshalTopLevelKindMismatchLeavesTargetZero(t *testing.T) {
	type block struct{ Text string }
	for _, tc := range []struct {
		doc    string
		target func() any
	}{
		{`[{"Text":"a"}]`, func() any { return new(string) }},
		{`"text"`, func() any { return new([]block) }},
		{`{"Text":"a"}`, func() any { return new([]block) }},
		{`[1,2]`, func() any { return new(block) }},
		{`true`, func() any { return new(int) }},
		{`[{"Text":1}]`, func() any { return new([]block) }},
	} {
		want, got := tc.target(), tc.target()
		wantErr := json.Unmarshal([]byte(tc.doc), want)
		gotErr := Unmarshal([]byte(tc.doc), got)
		if wantErr == nil || !reflect.DeepEqual(wantErr, gotErr) {
			t.Fatalf("%q: errors differ: std=%T (%v) jsonx=%T (%v)", tc.doc, wantErr, wantErr, gotErr, gotErr)
		}
		if !reflect.DeepEqual(want, got) {
			t.Fatalf("%q: state differs: std=%#v jsonx=%#v", tc.doc, want, got)
		}
	}
}

func TestUnmarshalMergesIntoPopulatedTarget(t *testing.T) {
	got := map[string]any{"keep": true}
	if err := Unmarshal([]byte(`{"add":1}`), &got); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, map[string]any{"keep": true, "add": float64(1)}) {
		t.Fatalf("merge lost: %#v", got)
	}
}

func TestUnmarshalTypeErrorMergesIntoPopulatedTarget(t *testing.T) {
	type payload struct {
		Usage int
		Parts map[string]int
	}
	want := payload{Usage: 42, Parts: map[string]int{"existing": 1}}
	got := payload{Usage: 42, Parts: map[string]int{"existing": 1}}
	data := []byte(`{"Usage":"unknown","Parts":{"added":2}}`)
	wantErr := json.Unmarshal(data, &want)
	gotErr := Unmarshal(data, &got)
	if wantErr == nil || !reflect.DeepEqual(wantErr, gotErr) {
		t.Fatalf("errors differ: std=%T (%v) jsonx=%T (%v)", wantErr, wantErr, gotErr, gotErr)
	}
	if !reflect.DeepEqual(want, got) {
		t.Fatalf("state differs: std=%#v jsonx=%#v", want, got)
	}
}
