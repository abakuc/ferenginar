package main

import (
	"bytes"
	"context"
	"math"
	"strings"
	"testing"
)

func TestUnits(t *testing.T) {
	for n, want := range map[int64]string{0: "0", 1: "0.0000001", -10: "-0.000001", 1000000000: "100", 12003000: "1.2003", math.MinInt64: "-922337203685.4775808"} {
		if got := units(n); got != want {
			t.Errorf("%d formatted as %q, want %q", n, got, want)
		}
	}
}
func TestSummary(t *testing.T) {
	ctx := context.Background()
	wasm := moduleBytes(t)
	data, err := simulate(ctx, Config{42, 4, 500}, wasm, nil)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := humanSummary(&out, data); err != nil {
		t.Fatal(err)
	}
	fields := strings.Join(strings.Fields(out.String()), " ")
	for _, want := range []string{"1 4 363 130 3", "2 4 257 118 121", "1 -280 90 90 65 35 0", "4 -280 275 5 0 0 0", "1 P2 P1 P4 P3"} {
		if !strings.Contains(fields, want) {
			t.Fatalf("missing %s in %s", want, fields)
		}
	}
	if err := replay(ctx, data, wasm, nil); err != nil {
		t.Fatal(err)
	}
	old := bytes.Replace(data, []byte(`"source":"unrecorded"`), []byte(`"source":"previous"`), 1)
	if replay(ctx, old, wasm, nil) == nil {
		t.Fatal("strict replay accepted different revision")
	}
	if err := compareTrace(ctx, old, wasm, nil, true); err != nil {
		t.Fatal(err)
	}
	if compareTrace(ctx, old, wasm, []byte("changed"), true) == nil {
		t.Fatal("changed rules accepted")
	}
	old[len(old)-2] = '!'
	if compareTrace(ctx, old, wasm, nil, true) == nil {
		t.Fatal("changed trace accepted")
	}
}
