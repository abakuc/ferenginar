package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"reflect"
	"testing"

	"github.com/tetratelabs/wazero"
)

func load(t *testing.T) ([]byte, []byte) {
	t.Helper()
	data, err := os.ReadFile("../../specs/ev-01.json")
	if err != nil {
		t.Fatal(err)
	}
	wasm, err := os.ReadFile("../../target/wasm32-unknown-unknown/release/energy.wasm")
	if err != nil {
		t.Fatal(err)
	}
	return data, wasm
}

func TestComparedTrace(t *testing.T) {
	raw, wasm := load(t)
	got, err := compare(raw, wasm)
	if err != nil || got.CreditStatus != "conditional" || len(got.Postings) != 2 {
		t.Fatal(got, err)
	}
	if _, err = compare(bytes.Replace(raw, []byte("23100000"), []byte("23100001"), 1), wasm); err == nil {
		t.Fatal("altered expectation accepted")
	}
	if _, err = compare(raw, nil); err == nil {
		t.Fatal("missing runtime accepted")
	}
}
func TestObservationControls(t *testing.T) {
	raw, wasm := load(t)
	ctx := context.Background()
	rt := wazero.NewRuntime(ctx)
	defer rt.Close(ctx)
	m, err := rt.Instantiate(ctx, wasm)
	if err != nil {
		t.Fatal(err)
	}
	base, err := compare(raw, wasm)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		change func(*fixture)
		status string
		count  int
	}{
		{"single close", func(f *fixture) { f.Order = f.Order[:2] }, "conditional", 2},
		{"missing close", func(f *fixture) { f.Order = f.Order[:1] }, "", 0},
		{"conflicting close", func(f *fixture) { r := f.Observations[1]; r.Wh = "133001"; f.Observations = append(f.Observations, r) }, "", 0},
		{"register", func(f *fixture) { f.Register = "other" }, "", 0},
		{"sequence", func(f *fixture) { f.Observations[1].Sequence++ }, "", 0},
		{"time", func(f *fixture) { f.Observations[1].At = f.Observations[0].At }, "", 0},
		{"reset", func(f *fixture) { f.Observations[1].Wh = "99" }, "", 0},
		{"zero", func(f *fixture) { f.Observations[1].Wh = "100000" }, "zero", 0},
		{"missing rate", func(f *fixture) { f.Tariff.Rate = "" }, "unresolved", 1},
		{"inexact", func(f *fixture) { f.Tariff.Rate = "1"; f.Observations[1].Wh = "100001" }, "unresolved", 1},
		{"ambiguous", func(f *fixture) { f.Assignment.Eligible = nil }, "unresolved", 1},
		{"excluded", func(f *fixture) { *f.Assignment.Eligible = false }, "excluded", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var f fixture
			if err := json.Unmarshal(raw, &f); err != nil {
				t.Fatal(err)
			}
			tc.change(&f)
			got, err := simulate(ctx, m, f)
			if (err != nil) != (tc.status == "") || got.CreditStatus != tc.status || len(got.Postings) != tc.count {
				t.Fatal(got, err)
			}
			if tc.count == 2 && !reflect.DeepEqual(base, got) {
				t.Fatal("duplicate changed trace")
			}
		})
	}
}
