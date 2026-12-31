package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"math/big"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	l "github.com/abakuc/latinum/sdk/go/latinum"
)

// A rival serves both senders from one test ledger. The arbiter decides which
// of a pair is handled first and plants the faults that need a pair.
type arbiter struct {
	mu      sync.Mutex
	fault   string
	second  bool
	waiting int
	arrived *sync.Cond
}
type rival struct {
	desk
	a      *arbiter
	sender int
}

func (r rival) Submit(ctx context.Context, v l.Instruction) error {
	r.a.mu.Lock()
	defer r.a.mu.Unlock()
	if r.sender < 0 {
		return r.desk.Submit(ctx, v)
	}
	// Both arrive before either is handled, then the chosen one goes first.
	r.a.waiting++
	if r.a.waiting%2 == 0 {
		r.a.second = !r.a.second
		r.a.arrived.Broadcast()
	}
	round := (r.a.waiting + 1) / 2
	for r.a.waiting < round*2 {
		r.a.arrived.Wait()
	}
	first := 0
	if r.a.second {
		first = 1
	}
	if r.sender != first {
		// Give the other sender its turn.
		r.a.mu.Unlock()
		time.Sleep(200 * time.Microsecond)
		r.a.mu.Lock()
	}
	b := r.w.books[r.tenant]
	purchase := strings.HasPrefix(tail(v.Request), "purchases-")
	switch {
	case r.a.fault == "refuses both" && purchase:
		b.refused = append(b.refused, l.Refusal{Instruction: v, Codes: []string{"exceeds_credits"}})
		return l.ErrRefused
	case r.a.fault == "names the wrong winner" && purchase && b.funds(v.Debit).Cmp(whole(v.Amount)) >= 0:
		other := v
		other.Credit = account(5 - number(v.Credit))
		return r.desk.Submit(ctx, other)
	}
	err := r.desk.Submit(ctx, v)
	if r.a.fault == "leaves the loser held" && errors.Is(err, l.ErrRefused) {
		b.move(2, v.Debit, v.Credit, big.NewInt(200))
	}
	return err
}

// tail drops the plan's hash from a request ID.
func tail(request string) string { _, rest, _ := strings.Cut(request, "-"); return rest }

func competeWorld(fault string) (*competition, *world) {
	w, _ := newWorld(fault, "synthetic-1", "synthetic-2")
	a := &arbiter{fault: fault}
	a.arrived = sync.NewCond(&a.mu)
	seat := func(tenant string, sender int) refusing { return rival{desk{w, tenant}, a, sender} }
	clients := []refusing{seat("synthetic-1", -1), seat("synthetic-2", -1)}
	c := newCompetition(competeScope(), clients, [2]refusing{seat("synthetic-1", 0), seat("synthetic-1", 1)}, 0, json.NewEncoder(io.Discard))
	return c, w
}

func TestCompetingPairsHaveOneResult(t *testing.T) {
	c, w := competeWorld("")
	results, err := c.run(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 5 {
		t.Fatal(results)
	}
	for _, r := range results {
		if r.Overlaps < trialsWanted || r.Name != "same" && slices.Contains(r.Results, 0) {
			t.Error("a result was never seen", r)
		}
	}
	// Money is only ever moved, and the buyer always ends with nothing.
	b := w.books["synthetic-1"]
	if b.funds(account(1)).Sign() != 0 || len(b.rows) > 600 {
		t.Fatal(b.funds(account(1)), len(b.rows))
	}
}

func TestCompetingFaultsAreCaught(t *testing.T) {
	for _, k := range []struct {
		fault   string
		contest string
		checks  []int
	}{
		{"allows overspending", "purchases", []int{1}},
		{"refuses both", "purchases", []int{1}},
		{"leaves the loser held", "purchases", []int{2, 4}},
		{"posts repeats", "same", []int{2, 4}},
		{"names the wrong winner", "purchases", []int{2, 5}},
	} {
		c, _ := competeWorld(k.fault)
		results, err := c.run(t.Context())
		var d *difference
		if !errors.As(err, &d) || !slices.Equal(d.Checks, k.checks) || results[len(results)-1].Name != k.contest {
			t.Errorf("%s: %v %v", k.fault, results, err)
		}
	}
}

func TestWrongPlanMustFailAtTheBalance(t *testing.T) {
	c, w := competeWorld("")
	sender := rival{desk{w, "synthetic-2"}, c.clients[1].(rival).a, -1}
	wrong := newCompetition(competeScope(), c.clients, [2]refusing{sender, sender}, 1, json.NewEncoder(io.Discard))
	if err := wrong.refute(t.Context()); err != nil {
		t.Fatal(err)
	}
	// A ledger with a real fault must not count as the planned failure.
	c, w = competeWorld("refuses both")
	a := c.clients[1].(rival).a
	wrong = newCompetition(competeScope(), c.clients, [2]refusing{rival{desk{w, "synthetic-2"}, a, 0}, rival{desk{w, "synthetic-2"}, a, 1}}, 1, json.NewEncoder(io.Discard))
	if err := wrong.refute(t.Context()); err == nil {
		t.Fatal("another failure was accepted")
	}
}

func TestPairsThatNeverOverlapAreInconclusive(t *testing.T) {
	c, _ := competeWorld("")
	// With a stopped clock no request can be shown to overlap another.
	c.now = func() time.Time { return time.Unix(0, 0) }
	_, err := c.run(t.Context())
	if !errors.Is(err, errInconclusive) || !strings.Contains(err.Error(), "0 of 30") {
		t.Fatal(err)
	}
}
