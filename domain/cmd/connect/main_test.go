package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strconv"
	"testing"

	l "github.com/abakuc/latinum/sdk/go/latinum"
)

type observed struct {
	rows         []l.Instruction
	fail         bool
	observations int
}

func (o *observed) Submit(_ context.Context, v l.Instruction) error {
	o.rows = append(o.rows, v)
	if o.fail {
		return l.ErrUnknown
	}
	return nil
}
func (o *observed) Statement(_ context.Context, _ uint32, offset, end int) (l.Page, error) {
	return l.Page{Entries: o.rows, Next: len(o.rows), End: len(o.rows)}, nil
}
func (o *observed) Reconcile(_ context.Context, id uint32) (l.Snapshot, error) {
	o.observations++
	s := l.Snapshot{Status: "matched", Definition: l.Definition{Ledger: id, Asset: "LAT", Scale: 7}}
	if o.fail {
		return s, l.ErrUnknown
	}
	for i := 0; i < 5; i++ {
		d, c := "300000000", "1000000000"
		if i == 0 {
			d, c = "4000000000", "1200000000"
		}
		s.Accounts = append(s.Accounts, l.Balance{Account: account(i), Normal: o.rows[i+1].Normal, DebitsPosted: d, CreditsPosted: c, DebitsPending: "0", CreditsPending: "0"})
	}
	return s, nil
}
func TestEffects(t *testing.T) {
	raw, e := os.ReadFile("../../package.yaml")
	if e != nil {
		t.Fatal(e)
	}
	events, e := os.ReadFile("../../journal.jsonl")
	if e != nil {
		t.Fatal(e)
	}
	trace := append([]byte("{\"mode\":\"model\",\"scale\":7,\"config\":{\"seed\":\"42\",\"games\":1,\"turns\":4}}\n"), events...)
	trace = append(trace, []byte(`{"game":1,"positions":["-2800000000","700000000","700000000","700000000","700000000"]}`)...)
	g, e := plans(trace)
	if e != nil {
		t.Fatal(e)
	}
	if len(g) != 1 || len(g[0].Terms) != 18 {
		t.Fatal("wrong intent count")
	}
	seen := map[string]bool{}
	for _, v := range g[0].Terms {
		if seen[v.Request] || v.Kind == "post" && !seen[v.Pending] {
			t.Fatal("unstable reference")
		}
		seen[v.Request] = true
		if v.Amount != "" {
			if _, err := strconv.ParseUint(v.Amount, 10, 64); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, fail := range []bool{true, false} {
		o := &observed{fail: fail}
		err := execute(t.Context(), o, g[0], "synthetic-1", raw, json.NewEncoder(io.Discard))
		if fail && (!errors.Is(err, l.ErrUnknown) || len(o.rows) != 1) || !fail && err != nil || o.observations != 1 {
			t.Fatal(fail, err)
		}
	}
}
func TestExternalLifecycle(t *testing.T) {
	t.Setenv("LATINUM_URL", "https://lab.invalid")
	t.Setenv("LATINUM_ALLOWED_ORIGIN", "https://lab.invalid")
	t.Setenv("LATINUM_TOKENS_FILE", "never-open")
	for _, result := range []error{nil, context.Canceled, l.ErrUnknown} {
		called := false
		err := selectTarget(t.Context(), "aws", 1, nil, func(v target) error {
			called = true
			if v.dir != "" || v.url != "https://lab.invalid" {
				t.Fatal(v)
			}
			return result
		})
		if !called || err != result {
			t.Fatal(err)
		}
	}
	t.Setenv("LATINUM_ALLOWED_ORIGIN", "https://other.invalid")
	if selectTarget(t.Context(), "aws", 1, nil, nil) == nil {
		t.Fatal("wrong origin")
	}
	t.Setenv("LATINUM_URL", "")
	if selectTarget(t.Context(), "aws", 1, nil, nil) == nil {
		t.Fatal("ambiguous ownership")
	}
}
