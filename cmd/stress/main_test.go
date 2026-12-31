package main

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

func inputs(t *testing.T) ([]byte, []byte) {
	t.Helper()
	wasm, err := os.ReadFile("../../" + module)
	if err != nil {
		t.Fatal("run make verify:", err)
	}
	rules, err := os.ReadFile("../../specs/stress.md")
	if err != nil {
		t.Fatal(err)
	}
	return wasm, rules
}

func rows(b []byte) []byte {
	_, rest, _ := bytes.Cut(b, []byte{'\n'})
	return rest
}

func TestPlanReplaysExactly(t *testing.T) {
	wasm, rules := inputs(t)
	c := config{42, 2, 32, limit}
	data, err := plan(t.Context(), c, wasm, rules)
	if err != nil {
		t.Fatal(err)
	}
	if err := replay(t.Context(), data, wasm, rules); err != nil {
		t.Fatal(err)
	}
	// The connected tests use this frozen plan.
	frozen, err := os.ReadFile("../../domain/stress.jsonl")
	if err != nil || !bytes.Equal(rows(frozen), rows(data)) {
		t.Fatal("frozen plan differs", err)
	}
	other := c
	other.Seed++
	if next, err := plan(t.Context(), other, wasm, rules); err != nil || bytes.Equal(rows(next), rows(data)) {
		t.Fatal("seed ignored", err)
	}
	for _, bad := range [][]byte{
		nil,
		data[:len(data)-1],
		append(bytes.Clone(data), ' '),
		bytes.Replace(data, []byte(`"conflict"`), []byte(`"accepted"`), 1),
		bytes.Replace(data, []byte(`"amount":"100"`), []byte(`"amount":"101"`), 1),
	} {
		if replay(t.Context(), bad, wasm, rules) == nil {
			t.Fatal("changed plan accepted")
		}
	}
	if replay(t.Context(), data, wasm, append(bytes.Clone(rules), ' ')) == nil {
		t.Fatal("changed rules accepted")
	}
}

func TestPlanBounds(t *testing.T) {
	wasm, rules := inputs(t)
	for _, c := range []config{{1, 1, 1, limit}, {1, 9, 1, limit}, {1, 2, 0, limit}, {1, 2, 201, limit}, {1, 2, 1, limit + 1}} {
		if _, err := plan(t.Context(), c, wasm, rules); err == nil {
			t.Fatal("accepted", c)
		}
	}
	for _, seed := range []uint64{0, 1 << 32, 1 << 63} {
		if _, err := plan(t.Context(), config{seed, 2, 1, limit}, wasm, rules); err != nil {
			t.Fatal(seed, err)
		}
	}
	data, err := plan(t.Context(), config{^uint64(0), 8, 200, limit}, wasm, rules)
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := summary(&out, data); err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		if strings.HasSuffix(line, " 0") {
			t.Fatal("never planned:", line)
		}
	}
}
