package main

import (
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	l "github.com/abakuc/latinum/sdk/go/latinum"
)

// The test ledger's clock moves one second for each instruction and never for
// a read, so every expected time is known.
func timeWorld(t *testing.T, p stressPlan, fault string, cases []string) ([]answerTime, []lengthTime, error) {
	t.Helper()
	w, desks := newWorld(fault, "synthetic-1", "synthetic-2")
	return measure(t.Context(), p, desks[:len(p.Games)], cases, io.Discard, func() time.Time { return w.now })
}

func TestPlainPlan(t *testing.T) {
	p := plainPlan()
	rows := p.Games[0]
	if len(rows) != 1003 || rows[1002].Journal != 1003 || rows[1002].Totals[1] != [4]string{"0", "500500", "0", "0"} {
		t.Fatal("unexpected plan", len(rows), rows[1002])
	}
	a, _ := json.Marshal(p)
	b, _ := json.Marshal(plainPlan())
	if !slices.Equal(a, b) {
		t.Fatal("plan changes between runs")
	}
}

func TestBenchmarkTimesReconciledRuns(t *testing.T) {
	answers, lengths, err := timeWorld(t, plainPlan(), "", nil)
	if err != nil {
		t.Fatal(err)
	}
	r := record(1, answers, lengths, err)
	if r.Result != "reconciled" || len(r.Answers) != 1003 || !slices.Equal(r.Entries, benchPoints) {
		t.Fatal(r.Result, len(r.Answers), r.Entries)
	}
	for _, x := range lengths {
		if len(x.Reconcile) != benchReads || len(x.Statement) != benchReads {
			t.Fatal("missing reads", x)
		}
	}
	if k := r.Summary.Kinds["transfer"]; k != (spread{1000, 1000, 1000}) || r.Summary.PerSecond != 1 {
		t.Fatal(k, r.Summary.PerSecond)
	}
	// Refusals and holds are timed too, and full coverage is still required.
	p := fixture(t)
	answers, _, err = timeWorld(t, p, "", required)
	sent := 0
	for _, rows := range p.Games {
		for _, row := range rows {
			if row.Kind != "skip" {
				sent++
			}
		}
	}
	if err != nil || len(answers) != sent {
		t.Fatal(err, len(answers), sent)
	}
}

// No time may come from a run that did not reconcile.
func TestInvalidRunsHaveNoTimes(t *testing.T) {
	for _, fault := range []string{"drops a transfer", "single sided", "renames requests", "rewrites history", "rewrites a refusal"} {
		answers, lengths, err := timeWorld(t, fixture(t), fault, required)
		if err == nil || len(answers) == 0 {
			t.Fatal(fault, "was not noticed")
		}
		r := record(2, answers, lengths, err)
		text, _ := json.Marshal(r)
		if r.Result != "invalid" || !strings.HasPrefix(r.Reason, "failed: ") || strings.Contains(string(text), `"ms"`) || r.Summary != nil {
			t.Fatal(string(text))
		}
	}
	// An unknown answer to an instruction or a timed read is not a time either.
	for _, on := range []string{"submit", "reconcile", "statement"} {
		w, desks := newWorld("", "synthetic-1")
		u := &unreliable{refusing: desks[0], on: on, fail: 4, err: l.ErrUnknown}
		answers, lengths, err := measure(t.Context(), plainPlan(), []refusing{u}, nil, io.Discard, func() time.Time { return w.now })
		if r := record(1, answers, lengths, err); r.Result != "invalid" || r.Summary != nil || !errors.Is(err, errInconclusive) {
			t.Fatal(on, r.Result, err)
		}
	}
	// A ledger that disagrees with the plan at a timed length stops there.
	p := plainPlan()
	row := &p.Games[0][249]
	row.Totals = [][4]string{row.Totals[0], {"0", "1", "0", "0"}}
	answers, lengths, err := timeWorld(t, p, "", nil)
	var d *difference
	if !errors.As(err, &d) || d.Index != 249 || len(lengths) != 1 || len(answers) != 250 {
		t.Fatal(err, len(answers))
	}
}

func TestSummaryKeepsEverySample(t *testing.T) {
	times := []milliseconds{}
	for n := 100; n >= 1; n-- {
		times = append(times, milliseconds(n))
	}
	if median(times) != 50 || percentile(times, 0.95) != 95 || percentile(times[:1], 0.95) != 100 || times[0] != 100 {
		t.Fatal(median(times), percentile(times, 0.95))
	}
	var answers []answerTime
	for n := range 300 {
		took := milliseconds(10)
		if n >= 200 {
			took = 20
		}
		answers = append(answers, answerTime{1, n, "transfer", took})
	}
	answers = append(answers, answerTime{2, 0, "transfer", 9000})
	s := summarise(answers, []lengthTime{
		{1, 250, []milliseconds{5, 100, 6, 7, 8}, []milliseconds{1, 1, 1, 1, 1}},
		{1, 1000, []milliseconds{28, 27, 28, 29, 900}, []milliseconds{2, 2, 2, 2, 2}},
		{2, 1000, []milliseconds{1, 1, 1, 1, 1}, []milliseconds{1, 1, 1, 1, 1}},
	})
	if *s.First != 10 || *s.Last != 20 || s.Growth != 4 || s.Kinds["transfer"].Count != 301 || s.PerSecond != 23.2 {
		t.Fatal(*s.First, *s.Last, s.Growth, s.Kinds, s.PerSecond)
	}
}

func TestPinnedImages(t *testing.T) {
	d := strings.Repeat("a", 64)
	got := images([]byte("  a:\n    image: one@sha256:" + d + "\n  b:\n    image: one@sha256:" + d + "\n    image: loose:latest\n    image: two:1@sha256:" + d + "\n"))
	if !slices.Equal(got, []string{"one@sha256:" + d, "two:1@sha256:" + d}) {
		t.Fatal(got)
	}
}
