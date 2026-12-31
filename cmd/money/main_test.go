package main

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

func inputs(t *testing.T) (wasm, rules []byte) {
	t.Helper()
	wasm, err := os.ReadFile("../../" + module)
	if err != nil {
		t.Fatal("run make money-build first:", err)
	}
	if rules, err = os.ReadFile("../../specs/money.md"); err != nil {
		t.Fatal(err)
	}
	return wasm, rules
}

// Everything after the header, which names the revision and digests.
func rows(plan []byte) []byte {
	_, rest, _ := bytes.Cut(plan, []byte{'\n'})
	return rest
}

func TestPlansReplayExactly(t *testing.T) {
	wasm, rules := inputs(t)
	for name, c := range map[string]config{"reserve": {"reserve", 42, 20, limit}, "modern": {"modern", 2047, 12, limit}} {
		data, err := plan(t.Context(), c, wasm, rules)
		if err != nil {
			t.Fatal(err)
		}
		if err := replay(t.Context(), data, wasm, rules); err != nil {
			t.Fatal(err)
		}
		// The connected tests use these frozen plans.
		frozen, err := os.ReadFile("../../domain/money-" + name + ".jsonl")
		if err != nil || !bytes.Equal(rows(frozen), rows(data)) {
			t.Fatal("frozen plan differs", name, err)
		}
		for _, bad := range [][]byte{
			nil,
			data[:len(data)-1],
			bytes.Replace(data, []byte(`"refused"`), []byte(`"accepted"`), 1),
			bytes.Replace(data, []byte(`exceeds_debits`), []byte(`exceeds_credits`), 1),
			bytes.Replace(data, []byte(`"amount":"10000000000"`), []byte(`"amount":"10000000001"`), 1),
		} {
			if replay(t.Context(), bad, wasm, rules) == nil {
				t.Fatal("changed plan accepted")
			}
		}
		if replay(t.Context(), data, wasm, append(bytes.Clone(rules), ' ')) == nil {
			t.Fatal("changed rules accepted")
		}
	}
}

func TestPlanBounds(t *testing.T) {
	wasm, rules := inputs(t)
	for _, c := range []config{{"reserve", 1, 0, limit}, {"reserve", 1, 301, limit}, {"modern", 1, 61, limit}, {"gold", 1, 1, limit}, {"reserve", 1, 1, limit + 1}} {
		if _, err := plan(t.Context(), c, wasm, rules); err == nil {
			t.Fatal("accepted", c)
		}
	}
	for _, c := range []config{{"reserve", 0, 300, limit}, {"modern", ^uint64(0), 60, limit}} {
		data, err := plan(t.Context(), c, wasm, rules)
		if err != nil {
			t.Fatal(c, err)
		}
		var out strings.Builder
		if err := summary(&out, data); err != nil || !strings.Contains(out.String(), "excess-sale        1\n") {
			t.Fatal(err, out.String())
		}
	}
}
