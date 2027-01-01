package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"math/big"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	l "github.com/abakuc/latinum/sdk/go/latinum"
)

// A small ledger written for these tests. Each fault is a stand-in for a
// broken implementation and says nothing about Latinum.
type world struct {
	fault string
	books map[string]*book
	now   time.Time
}
type book struct {
	rows     []l.Instruction
	refused  []l.Refusal
	totals   [5][4]*big.Int
	accounts int
	spent    *big.Int
	burned   map[string]bool
	// Work a fault puts off until the next instruction.
	later func()
	held  *l.Instruction
	done  bool
}
type desk struct {
	w      *world
	tenant string
}

func newWorld(fault string, tenants ...string) (*world, []refusing) {
	w := &world{fault: fault, books: map[string]*book{}, now: time.Unix(0, 0)}
	desks := []refusing{}
	for _, t := range tenants {
		b := &book{spent: new(big.Int), burned: map[string]bool{}}
		for i := range b.totals {
			for k := range b.totals[i] {
				b.totals[i][k] = new(big.Int)
			}
		}
		w.books[t] = b
		desks = append(desks, desk{w, t})
	}
	return w, desks
}

// Latinum leaves room for 2^32 of its largest amounts in one total.
var widest = new(big.Int).Lsh(big.NewInt(1), 96)

func whole(s string) *big.Int { n, _ := new(big.Int).SetString(s, 10); return n }
func number(name string) int  { return int(name[len(name)-1] - '0') }
func (b *book) find(id string) *l.Instruction {
	for i := range b.rows {
		if b.rows[i].Request == id {
			return &b.rows[i]
		}
	}
	return nil
}
func (b *book) move(side int, from, to string, n *big.Int) {
	d, c := b.totals[number(from)][side], b.totals[number(to)][side+1]
	d.Add(d, n)
	c.Add(c, n)
}
func (b *book) funds(name string) *big.Int {
	t := b.totals[number(name)]
	n := new(big.Int).Sub(t[1], t[0])
	return n.Sub(n, t[2])
}
func (d desk) Refusals(_ context.Context, _ uint32, offset, end int) (l.RefusalPage, error) {
	rows := d.w.books[d.tenant].refused
	if offset > end || end > len(rows) {
		return l.RefusalPage{}, l.ErrInvalid
	}
	if end == 0 {
		end = len(rows)
	}
	next := min(offset+64, end)
	return l.RefusalPage{Entries: slices.Clone(rows[offset:next]), Next: next, End: end}, nil
}
func (d desk) Submit(_ context.Context, v l.Instruction) error {
	w, b := d.w, d.w.books[d.tenant]
	w.now = w.now.Add(time.Second)
	if later := b.later; later != nil {
		b.later = nil
		later()
	}
	registered := len(b.rows) > 0 && b.rows[0].Ledger == v.Ledger
	if !registered && v.Kind != "ledger" {
		if w.fault == "crosses tenants" {
			for _, other := range w.books {
				if len(other.rows) > 0 && other.rows[0].Ledger == v.Ledger {
					b = other
				}
			}
		} else if w.fault == "refuses but keeps a foreign entry" {
			b.rows = append(b.rows, v)
			return l.ErrConflict
		} else {
			return l.ErrConflict
		}
	}
	refuse := func(err error) error {
		switch w.fault {
		case "wrong refusal":
			if errors.Is(err, l.ErrConflict) {
				return l.ErrDenied
			}
		case "journals refusals":
			b.rows = append(b.rows, v)
		case "burns refused IDs":
			b.burned[v.Request] = true
		}
		return err
	}
	for _, r := range b.refused {
		if r.Request != v.Request || w.fault == "frees refused payments" && r.Instruction != v {
			continue
		}
		if r.Instruction != v {
			return refuse(l.ErrConflict)
		}
		if w.fault == "reconsiders a refusal" && v.Debit != "" && b.funds(v.Debit).Cmp(whole(v.Amount)) >= 0 {
			break
		}
		if w.fault == "lists a refusal twice" {
			b.refused = append(b.refused, r)
		}
		return l.ErrRefused
	}
	if b.burned[v.Request] {
		return l.ErrConflict
	}
	if old := b.find(v.Request); old != nil {
		if *old == v {
			if w.fault == "posts repeats" && v.Kind == "transfer" {
				b.move(0, v.Debit, v.Credit, whole(v.Amount))
			}
			if w.fault == "journals repeats" {
				b.rows = append(b.rows, v)
			}
			return nil
		}
		if w.fault == "accepts changed amounts" {
			return nil
		}
		return refuse(l.ErrConflict)
	}
	if w.fault == "rewrites history" && len(b.rows) > 12 {
		b.rows[10].Amount = "99"
	}
	record := func() {
		if w.fault == "renames requests" && v.Kind == "transfer" {
			v.Request += "x"
		}
		b.rows = append(b.rows, v)
	}
	switch v.Kind {
	case "ledger", "account":
		if v.Kind == "account" {
			b.accounts++
		}
		record()
		return nil
	case "transfer", "reserve":
		n := whole(v.Amount)
		if v.Debit == v.Credit || n.Cmp(widest) > 0 {
			return refuse(l.ErrConflict)
		}
		limit := whole(stressLimit)
		if w.fault == "limit off by one" {
			limit.Add(limit, big.NewInt(1))
		}
		if new(big.Int).Add(b.spent, n).Cmp(limit) > 0 {
			return refuse(l.ErrDenied)
		}
		if v.Debit != account(0) && b.funds(v.Debit).Cmp(n) < 0 && w.fault != "allows overspending" && !(w.fault == "allows overspent holds" && v.Kind == "reserve") {
			reason := "exceeds_credits"
			switch w.fault {
			case "posts a refused payment":
				b.move(0, v.Debit, v.Credit, n)
			case "journals a refused payment":
				record()
			case "hides a refusal":
				return l.ErrRefused
			case "calls a refusal a conflict":
				return l.ErrConflict
			case "gives the wrong reason":
				reason = "exceeds_debits"
			case "counts refusals in the limit":
				b.spent.Add(b.spent, n)
			case "rewrites a refusal":
				// The tour repeats the first three, which would show it at once.
				if len(b.refused) > 2 {
					b.refused[0].Amount = "7"
				}
			}
			b.refused = append(b.refused, l.Refusal{Instruction: v, Codes: []string{reason}})
			return l.ErrRefused
		}
		b.spent.Add(b.spent, n)
		record()
		if v.Kind == "reserve" {
			b.move(2, v.Debit, v.Credit, n)
			return nil
		}
		between := v.Debit != account(0) && v.Credit != account(0)
		switch {
		case w.fault == "drops a transfer" && between && !b.done:
			b.done = true
			return nil
		case w.fault == "single sided" && between && !b.done:
			b.done = true
			side := b.totals[number(v.Debit)][0]
			side.Add(side, n)
			return nil
		case w.fault == "wrong payee, corrected" && between && !b.done:
			b.done = true
			wrong := account(1 + number(v.Credit)%4)
			b.move(0, v.Debit, wrong, n)
			b.later = func() {
				b.totals[number(wrong)][1].Sub(b.totals[number(wrong)][1], n)
				b.totals[number(v.Credit)][1].Add(b.totals[number(v.Credit)][1], n)
			}
			return nil
		case w.fault == "swaps two payments" && between && !b.done:
			// Hold back the first payment and post it with the next one.
			if b.held == nil {
				b.held = &v
				return nil
			}
			b.done = true
			b.move(0, b.held.Debit, b.held.Credit, whole(b.held.Amount))
		case w.fault == "false matched" && between:
			b.move(0, v.Debit, v.Credit, big.NewInt(1))
		}
		b.move(0, v.Debit, v.Credit, n)
		return nil
	}
	hold := b.find(v.Pending)
	resolved := slices.ContainsFunc(b.rows, func(r l.Instruction) bool { return r.Pending == v.Pending })
	if hold == nil {
		return refuse(l.ErrConflict)
	}
	if resolved && w.fault != "resolves twice" {
		if w.fault == "calls a second capture a conflict" {
			return l.ErrConflict
		}
		voided := slices.ContainsFunc(b.rows, func(r l.Instruction) bool { return r.Pending == v.Pending && r.Kind == "void" })
		reason := "pending_transfer_already_posted"
		if voided != (w.fault == "gives the wrong resolution") {
			reason = "pending_transfer_already_voided"
		}
		b.refused = append(b.refused, l.Refusal{Instruction: v, Codes: []string{reason}})
		return l.ErrRefused
	}
	n, posted := whole(hold.Amount), whole(hold.Amount)
	if v.Kind == "partial" {
		posted = whole(v.Amount)
		if posted.Cmp(n) >= 0 {
			return refuse(l.ErrConflict)
		}
	}
	released := n
	if v.Kind == "partial" && w.fault == "keeps the remainder" {
		released = posted
	}
	if v.Kind == "partial" && w.fault == "captures the full hold" {
		posted = n
	}
	record()
	b.move(2, hold.Debit, hold.Credit, new(big.Int).Neg(released))
	if v.Kind != "void" {
		b.move(0, hold.Debit, hold.Credit, posted)
	}
	return nil
}
func (d desk) Reconcile(_ context.Context, id uint32) (l.Snapshot, error) {
	b := d.w.books[d.tenant]
	s := l.Snapshot{Status: "matched", Definition: l.Definition{Ledger: id, Asset: "LAT", Scale: 7}}
	for i := range b.accounts {
		t := b.totals[i]
		normal := "credit"
		if i == 0 {
			normal = "debit"
		}
		s.Accounts = append(s.Accounts, l.Balance{Account: account(i), Normal: normal, DebitsPosted: t[0].String(), CreditsPosted: t[1].String(), DebitsPending: t[2].String(), CreditsPending: t[3].String()})
	}
	return s, nil
}
func (d desk) Statement(_ context.Context, _ uint32, offset, end int) (l.Page, error) {
	rows := d.w.books[d.tenant].rows
	if offset > end || end > len(rows) {
		return l.Page{}, l.ErrInvalid
	}
	if end == 0 {
		end = len(rows)
	}
	next := min(offset+64, end)
	return l.Page{Entries: slices.Clone(rows[offset:next]), Next: next, End: end}, nil
}

func fixture(t *testing.T) stressPlan {
	t.Helper()
	raw, err := os.ReadFile("../../stress.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	p, err := stressPlans(raw)
	if err != nil {
		t.Fatal(err)
	}
	return p
}
func compareWorld(p stressPlan, fault string, every bool) error {
	w, desks := newWorld(fault, "synthetic-1", "synthetic-2")
	c := newComparison(p, desks, json.NewEncoder(io.Discard))
	c.now = func() time.Time { return w.now }
	c.every = every
	return c.run(context.Background())
}

func TestStressPassesCorrectLedger(t *testing.T) {
	for _, every := range []bool{true, false} {
		if err := compareWorld(fixture(t), "", every); err != nil {
			t.Fatal(err)
		}
	}
}

// Each planted fault must fail at exactly the checks named in the specification.
func TestStressCatchesPlantedFaults(t *testing.T) {
	p := fixture(t)
	for _, c := range []struct {
		fault, row string
		checks     []int
	}{
		{"drops a transfer", "transfer", []int{2}},
		{"posts repeats", "repeat", []int{2}},
		{"accepts changed amounts", "changed-amount", []int{1}},
		{"resolves twice", "second-resolution", []int{1, 2, 5}},
		{"wrong refusal", "changed-amount", []int{1}},
		{"keeps the remainder", "reduced", []int{2}},
		{"captures the full hold", "reduced", []int{2}},
		{"wrong payee, corrected", "transfer", []int{2}},
		{"swaps two payments", "transfer", []int{2}},
		{"single sided", "transfer", []int{2, 3}},
		{"renames requests", "transfer", []int{5}},
		{"journals refusals", "changed-amount", []int{5}},
		{"burns refused IDs", "transfer", []int{1, 2, 5}},
		{"limit off by one", "over-limit", []int{1, 2, 5}},
		{"crosses tenants", "other-token", []int{1, 2, 5}},
		{"false matched", "transfer", []int{2}},
		// Beyond the specification's list. Each needs one part of a check.
		{"journals repeats", "repeat", []int{5}},
		{"refuses but keeps a foreign entry", "other-token", []int{5}},
		{"rewrites history", "over-limit", []int{5}},
		// Revision 2, no account in minus.
		{"allows overspending", "overspend", []int{1, 2, 4, 5}},
		{"allows overspent holds", "overspend-hold", []int{1, 2, 4, 5}},
		{"posts a refused payment", "overspend", []int{2, 4}},
		{"journals a refused payment", "overspend", []int{5}},
		{"hides a refusal", "overspend", []int{5}},
		{"calls a refusal a conflict", "overspend", []int{1, 5}},
		{"gives the wrong reason", "overspend", []int{5}},
		{"reconsiders a refusal", "refused-repeat", []int{1, 2, 5}},
		{"lists a refusal twice", "refused-repeat", []int{5}},
		{"frees refused payments", "refused-change", []int{1, 2, 5}},
		{"counts refusals in the limit", "transfer", []int{1, 2, 5}},
		{"rewrites a refusal", "over-limit", []int{5}},
		// Revision 3, a second capture is refused.
		{"calls a second capture a conflict", "second-resolution", []int{1, 5}},
		{"gives the wrong resolution", "second-resolution", []int{5}},
	} {
		t.Run(c.fault, func(t *testing.T) {
			err := compareWorld(p, c.fault, true)
			var d *difference
			if !errors.As(err, &d) || outcome(err) != "failed" {
				t.Fatal("not caught:", err)
			}
			if row := p.Games[d.Game-1][d.Index]; row.Case != c.row || !slices.Equal(d.Checks, c.checks) {
				t.Fatalf("caught at %s by %v: %v", row.Case, d.Checks, err)
			}
			// The first repeat is in the tour. A later catch means the length
			// of the journal was not compared.
			if c.fault == "journals repeats" && p.Games[d.Game-1][d.Index].Part != "tour" {
				t.Fatal("caught late:", err)
			}
		})
	}
}

// These errors cancel out. A final comparison alone accepts both.
func TestFinalComparisonMissesCancellingErrors(t *testing.T) {
	for _, fault := range []string{"wrong payee, corrected", "swaps two payments"} {
		if err := compareWorld(fixture(t), fault, false); err != nil {
			t.Fatal(fault, "was visible at the end:", err)
		}
	}
}

// A model that overspends agrees with a ledger that allows it. Only check 4
// can object.
func TestOverspendingModelIsStopped(t *testing.T) {
	for kind, totals := range map[string][2][4]string{
		"transfer": {{"1000000001", "1000000000", "0", "0"}, {"0", "2000000001", "0", "0"}},
		"reserve":  {{"0", "1000000000", "1000000001", "0"}, {"0", "1000000000", "0", "1000000001"}},
	} {
		p := fixture(t)
		rows := slices.Clone(p.Games[0][:11])
		last := &rows[10]
		if last.Part != "tour" || last.Case != "transfer" {
			t.Fatal("unexpected fixture")
		}
		last.Kind = kind
		last.Amount = "1000000001"
		last.Totals = slices.Clone(last.Totals)
		last.Totals[1], last.Totals[2] = totals[0], totals[1]
		p.Games = [][]stressRow{rows, p.Games[1]}
		var d *difference
		if err := compareWorld(p, "allows overspending", true); !errors.As(err, &d) || !slices.Equal(d.Checks, []int{4}) {
			t.Fatal(kind, err)
		}
	}
}

// Funds paid back beyond what was issued put the treasury in minus too.
func TestTreasuryIsNeverInMinus(t *testing.T) {
	for kind, totals := range map[string][2][4]string{
		"transfer": {{"4000000000", "4000000001", "0", "0"}, {"4000000001", "1000000000", "0", "0"}},
		"reserve":  {{"4000000000", "0", "0", "4000000001"}, {"0", "1000000000", "4000000001", "0"}},
	} {
		p := fixture(t)
		rows := slices.Clone(p.Games[0][:11])
		last := &rows[10]
		last.Kind, last.To, last.Amount = kind, 0, "4000000001"
		last.Totals = slices.Clone(last.Totals)
		last.Totals[0], last.Totals[1] = totals[0], totals[1]
		last.Totals[2] = [4]string{"0", "1000000000", "0", "0"}
		p.Games = [][]stressRow{rows, p.Games[1]}
		var d *difference
		if err := compareWorld(p, "allows overspending", true); !errors.As(err, &d) || !slices.Equal(d.Checks, []int{4}) || !strings.Contains(d.Detail, "account-0 is in minus") {
			t.Fatal(kind, err)
		}
	}
}

type unreliable struct {
	refusing
	calls, fail int
	on          string
	err         error
}

func (u *unreliable) hit(on string) error {
	if u.on == on {
		if u.calls++; u.calls == u.fail {
			return u.err
		}
	}
	return nil
}
func (u *unreliable) Submit(ctx context.Context, v l.Instruction) error {
	if err := u.hit("submit"); err != nil {
		return err
	}
	return u.refusing.Submit(ctx, v)
}
func (u *unreliable) Reconcile(ctx context.Context, id uint32) (l.Snapshot, error) {
	if err := u.hit("reconcile"); err != nil {
		return l.Snapshot{}, err
	}
	return u.refusing.Reconcile(ctx, id)
}
func (u *unreliable) Statement(ctx context.Context, id uint32, offset, end int) (l.Page, error) {
	if err := u.hit("statement"); err != nil {
		return l.Page{}, err
	}
	return u.refusing.Statement(ctx, id, offset, end)
}

func (u *unreliable) Refusals(ctx context.Context, id uint32, offset, end int) (l.RefusalPage, error) {
	if err := u.hit("refusals"); err != nil {
		return l.RefusalPage{}, err
	}
	return u.refusing.Refusals(ctx, id, offset, end)
}

func TestStressStopsWithoutEvidence(t *testing.T) {
	p := fixture(t)
	for _, c := range []struct {
		on, want string
		err      error
	}{
		{"submit", "inconclusive", l.ErrUnknown},
		{"reconcile", "inconclusive", l.ErrUnknown},
		{"statement", "inconclusive", l.ErrUnknown},
		{"refusals", "inconclusive", l.ErrUnknown},
		{"reconcile", "failed", l.ErrMismatch},
	} {
		w, desks := newWorld("", "synthetic-1", "synthetic-2")
		u := &unreliable{refusing: desks[0], on: c.on, fail: 12, err: c.err}
		r := newComparison(p, []refusing{u, desks[1]}, json.NewEncoder(io.Discard))
		r.now = func() time.Time { return w.now }
		err := r.run(t.Context())
		if outcome(err) != c.want {
			t.Fatal(c.on, err)
		}
		// Nothing may be sent after the first missing or different result.
		if c.on == "submit" && u.calls != 12 {
			t.Fatal("instruction repeated or continued")
		}
	}
	// A run longer than the limit window cannot know the closing answers.
	_, desks := newWorld("", "synthetic-1", "synthetic-2")
	r := newComparison(p, desks, json.NewEncoder(io.Discard))
	var ticks int
	r.now = func() time.Time { ticks++; return time.Unix(int64(ticks)*60, 0) }
	if err := r.run(t.Context()); outcome(err) != "inconclusive" || !strings.Contains(err.Error(), "limit window") {
		t.Fatal(err)
	}
	// A plan without every table row cannot pass.
	p.Games[0] = slices.DeleteFunc(slices.Clone(p.Games[0]), func(r stressRow) bool { return r.Case == "widest" })
	p.Games[1] = slices.DeleteFunc(slices.Clone(p.Games[1]), func(r stressRow) bool { return r.Case == "widest" })
	if err := compareWorld(p, "", true); outcome(err) != "inconclusive" || !strings.Contains(err.Error(), "widest") {
		t.Fatal(err)
	}
}

func TestStressPlanScope(t *testing.T) {
	raw, err := os.ReadFile("../../stress.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	for _, change := range [][2]string{
		{`"limit":"1000000000000"`, `"limit":"1000000000001"`},
		{`"games":2`, `"games":1`},
		{`"steps":32`, `"steps":0`},
		{`"game":1,"index":1,`, `"game":1,"index":2,`},
		{`"game":2,"index":0,`, `"game":3,"index":0,`},
		{`ferenginar.stress.v3`, `ferenginar.market.v1`},
	} {
		if !strings.Contains(string(raw), change[0]) {
			t.Fatal("fixture lacks", change[0])
		}
		if _, err := stressPlans([]byte(strings.Replace(string(raw), change[0], change[1], 1))); err == nil {
			t.Fatal("accepted", change[1])
		}
	}
}
