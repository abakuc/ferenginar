package main

import (
	"bytes"
	"context"
	"fmt"
	"github.com/tetratelabs/wazero"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func moduleBytes(t *testing.T) []byte {
	t.Helper()
	b, err := read(filepath.Join("../..", module))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestFrozenDecisions(t *testing.T) {
	ctx := context.Background()
	r := wazero.NewRuntime(ctx)
	defer r.Close(ctx)
	e, err := load(ctx, r, moduleBytes(t))
	if err != nil {
		t.Fatal(err)
	}
	var actual strings.Builder
	for _, trial := range [][2]uint64{{42, 1}, {0, 2}, {math.MaxUint64, 64}} {
		if _, err := e.start.Call(ctx, trial[0], trial[1]); err != nil {
			t.Fatal(err)
		}
		count := uint64(36)
		if trial[1] == 1 {
			count = 284
		}
		for i := uint64(0); i < count; i++ {
			w, err := e.next.Call(ctx, i)
			if err != nil {
				t.Fatal(err)
			}
			fmt.Fprintf(&actual, "%016x\n", w[0])
			duplicate, err := e.next.Call(ctx, i)
			if err != nil || duplicate[0] != 0 {
				t.Fatal("duplicate admitted")
			}
		}
	}
	expected, err := os.ReadFile("../../scenarios/first.trace")
	if err != nil || string(expected) != actual.String() {
		t.Fatal("Wasm diverged from frozen native trace")
	}
}
func TestReplay(t *testing.T) {
	ctx := context.Background()
	wasm := moduleBytes(t)
	rules := []byte("test rules")
	data, err := simulate(ctx, Config{42, 2, 32}, wasm, rules)
	if err != nil {
		t.Fatal(err)
	}
	if err := replay(ctx, data, wasm, rules); err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(data, []byte(`"positions":["-2800000000","700000000","600000000","850000000","650000000"],"owners":[2,1,4,3]`)) {
		t.Fatal("first game differs")
	}
	if bytes.Count(data, []byte(`"kind":"issue"`)) != 8 {
		t.Fatal("wrong funding count")
	}
	for _, bad := range [][]byte{nil, data[:len(data)-1], append(bytes.Clone(data), ' '), bytes.Replace(data, []byte("1000000000"), []byte("1000000001"), 1), bytes.Replace(data, []byte(`"seed":"42"`), []byte(`"seed":"41"`), 1)} {
		if replay(ctx, bad, wasm, rules) == nil {
			t.Fatal("accepted changed trace")
		}
	}
	if replay(ctx, data, wasm, []byte("changed")) == nil || replay(ctx, data, wasm[:8], rules) == nil {
		t.Fatal("identity drift")
	}
	path := filepath.Join(t.TempDir(), "history")
	if save(path, data) != nil || save(path, []byte("other")) == nil {
		t.Fatal("history overwrite")
	}
}
func TestLimits(t *testing.T) {
	for _, c := range []Config{{0, 0, 10}, {0, 1, 0}, {0, 65, 1}, {0, 1, 10001}, {42, 64, 10000}} {
		if c.valid() {
			t.Fatal(c)
		}
	}
}
