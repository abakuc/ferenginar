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

// A small ledger for the money lab. When loose it allows accounts in minus.
type vault struct {
	fault   string
	loose   bool
	names   []named
	debits  map[string]*big.Int
	credits map[string]*big.Int
	rows    []l.Instruction
	refused []l.Refusal
}

func newVault(fault string, loose bool) *vault {
	return &vault{fault: fault, loose: loose, debits: map[string]*big.Int{}, credits: map[string]*big.Int{}}
}
func (v *vault) debitNormal(name string) bool {
	return slices.Contains(v.names, named{name, "debit"})
}
func (v *vault) move(debit, credit string, n *big.Int) {
	v.debits[debit].Add(v.debits[debit], n)
	v.credits[credit].Add(v.credits[credit], n)
}

// try posts one transfer, or names the account side that would be in minus.
func (v *vault) try(debit, credit, amount string) string {
	n := whole(amount)
	code := ""
	if next := new(big.Int).Add(v.debits[debit], n); !v.debitNormal(debit) && next.Cmp(v.credits[debit]) > 0 {
		code = "exceeds_credits"
	} else if next := new(big.Int).Add(v.credits[credit], n); v.debitNormal(credit) && next.Cmp(v.debits[credit]) > 0 {
		code = "exceeds_debits"
	}
	if code == "" || v.loose {
		v.move(debit, credit, n)
		return ""
	}
	return code
}
func (v *vault) Submit(_ context.Context, x l.Instruction) error {
	switch x.Kind {
	case "account":
		v.names = append(v.names, named{x.Account, x.Normal})
		v.debits[x.Account], v.credits[x.Account] = new(big.Int), new(big.Int)
	case "transfer", "linked":
		writeOff := strings.HasSuffix(x.Debit, "-equity")
		switch {
		case v.fault == "loses a write-off" && writeOff && len(v.refused) > 3:
			v.rows = append(v.rows, x)
			return nil
		case v.fault == "rounds the requirement down" && strings.HasSuffix(x.Debit, "-loans") && len(v.rows) > 30:
			v.move(x.Debit, x.Credit, big.NewInt(1))
		case v.fault == "forgets the second book" && x.Kind == "linked" && len(v.refused) == 0:
			v.try(x.Debit, x.Credit, x.Amount)
			v.rows = append(v.rows, x)
			return nil
		}
		codes := []string{v.try(x.Debit, x.Credit, x.Amount)}
		if x.Kind == "linked" {
			if codes[0] != "" {
				codes = append(codes, "linked_event_failed")
			} else if code := v.try(x.SecondDebit, x.SecondCredit, x.SecondAmount); code != "" {
				v.move(x.Debit, x.Credit, new(big.Int).Neg(whole(x.Amount)))
				codes = []string{"linked_event_failed", code}
			}
		}
		if codes[0] != "" {
			if v.fault == "swaps the reasons" {
				slices.Reverse(codes)
			}
			v.refused = append(v.refused, l.Refusal{Instruction: x, Codes: codes})
			return l.ErrRefused
		}
	}
	v.rows = append(v.rows, x)
	return nil
}
func (v *vault) Reconcile(_ context.Context, id uint32) (l.Snapshot, error) {
	s := l.Snapshot{Status: "matched", Definition: l.Definition{Ledger: id, Asset: "LAT", Scale: 7}}
	for _, a := range v.names {
		s.Accounts = append(s.Accounts, l.Balance{Account: a.Name, Normal: a.Normal, DebitsPosted: v.debits[a.Name].String(), CreditsPosted: v.credits[a.Name].String(), DebitsPending: "0", CreditsPending: "0"})
	}
	return s, nil
}
func (v *vault) Statement(_ context.Context, _ uint32, offset, end int) (l.Page, error) {
	if end == 0 {
		end = len(v.rows)
	}
	next := min(offset+64, end)
	return l.Page{Entries: slices.Clone(v.rows[offset:next]), Next: next, End: end}, nil
}
func (v *vault) Refusals(_ context.Context, _ uint32, offset, end int) (l.RefusalPage, error) {
	if end == 0 {
		end = len(v.refused)
	}
	next := min(offset+64, end)
	return l.RefusalPage{Entries: slices.Clone(v.refused[offset:next]), Next: next, End: end}, nil
}

func moneyFixture(t *testing.T, system string) stressPlan {
	t.Helper()
	raw, err := os.ReadFile("../../money-" + system + ".jsonl")
	if err != nil {
		t.Fatal(err)
	}
	p, err := moneyPlans(raw)
	if err != nil {
		t.Fatal(err)
	}
	return p
}
func compareVault(t *testing.T, p stressPlan, v *vault, log io.Writer) error {
	t.Helper()
	enc := json.NewEncoder(log)
	c := newComparison(p, []refusing{v}, enc)
	c.required, c.books = moneyRequired(p), moneyBooks(p, enc)
	c.now = func() time.Time { return time.Unix(0, 0) }
	return c.run(t.Context())
}

func TestMoneyPassesCorrectLedger(t *testing.T) {
	for _, system := range []string{"reserve", "modern"} {
		p := moneyFixture(t, system)
		var log strings.Builder
		if err := compareVault(t, p, newVault("", false), &log); err != nil {
			t.Fatal(system, err)
		}
		ends := 0
		for _, r := range p.Games[0] {
			if r.Done && len(r.Totals) == len(moneyAccounts) {
				ends++
			}
		}
		if n := strings.Count(log.String(), `"deposits":`); n != ends || n < 30 {
			t.Fatal("events reported", n, "of", ends)
		}
	}
	// The linked terms and both ledgers' numbers must differ between scenarios.
	p := moneyFixture(t, "reserve")
	v, err := p.instruction(p.Games[0][16])
	if err != nil || v != (l.Instruction{Kind: "linked", Request: v.Request, Ledger: 82001, Debit: "central-securities", Credit: "central-due-a", Amount: "10000000000", SecondDebit: "a-reserves", SecondCredit: "a-deposits", SecondAmount: "10000000000"}) {
		t.Fatal(v, err)
	}
}

func caught(t *testing.T, p stressPlan, v *vault, row string, checks []int) {
	t.Helper()
	err := compareVault(t, p, v, io.Discard)
	var d *difference
	if !errors.As(err, &d) {
		t.Fatal("not caught:", err)
	}
	if got := p.Games[0][d.Index]; row != "" && got.Case != row || !slices.Equal(d.Checks, checks) {
		t.Fatalf("caught at %s by %v: %v", got.Case, d.Checks, err)
	}
}

func TestMoneyCatchesLedgerFaults(t *testing.T) {
	for _, c := range []struct {
		system, fault, row string
		loose              bool
		checks             []int
	}{
		{"modern", "loses a write-off", "default", false, []int{2}},
		{"reserve", "rounds the requirement down", "loan", false, []int{2, 8}},
		{"reserve", "forgets the second book", "purchase", false, []int{2, 6, 8, 10}},
		{"reserve", "swaps the reasons", "unfunded-payment", false, []int{5}},
		{"reserve", "", "unfunded-payment", true, []int{1, 2, 9, 5, 6, 8}},
		{"modern", "", "unfunded-payment", true, []int{1, 2, 9, 5, 6, 8}},
	} {
		t.Run(c.system+" "+c.fault, func(t *testing.T) {
			caught(t, moneyFixture(t, c.system), newVault(c.fault, c.loose), c.row, c.checks)
		})
	}
}

// spoil changes one event and derives the totals again, as a wrong model would.
// The plan ends with that event. Refused rows are left out, because the loose
// ledger would accept them.
func spoil(t *testing.T, p stressPlan, row string, change func(*stressRow)) stressPlan {
	t.Helper()
	var rows []stressRow
	event := 0
	debits, credits := make([]*big.Int, len(moneyAccounts)), make([]*big.Int, len(moneyAccounts))
	for i := range moneyAccounts {
		debits[i], credits[i] = new(big.Int), new(big.Int)
	}
	move := func(debit, credit int, amount string) {
		debits[debit].Add(debits[debit], whole(amount))
		credits[credit].Add(credits[credit], whole(amount))
	}
	var amount string
	for _, r := range p.Games[0] {
		if event != 0 && r.Event != event {
			break
		}
		if r.Kind == "skip" || r.Expect == "refused" {
			continue
		}
		if event != 0 {
			r.Amount = amount
		} else if r.Case == row {
			change(&r)
			event, amount = r.Event, r.Amount
		}
		if r.Kind == "transfer" || r.Kind == "linked" {
			move(r.From, r.To, r.Amount)
		}
		if r.Kind == "linked" {
			move(r.SecondFrom, r.SecondTo, r.SecondAmount)
		}
		r.Totals = slices.Clone(r.Totals)
		for i := range r.Totals {
			r.Totals[i] = [4]string{debits[i].String(), credits[i].String(), "0", "0"}
		}
		r.Index, r.Journal, r.Refused = len(rows), len(rows)+1, 0
		rows = append(rows, r)
	}
	if event == 0 {
		t.Fatal("no such event", row)
	}
	p.Games = [][]stressRow{rows}
	return p
}

// Here the plan and the ledger make the same mistake, so checks 1 to 5 agree.
// Only the rules about money can object.
func TestMoneyCatchesPlansThatBreakTheRules(t *testing.T) {
	index := map[string]int{}
	for i, n := range moneyAccounts {
		index[n.Name] = i
	}
	set := func(r *stressRow, debit, credit, amount string) {
		r.Kind, r.From, r.To, r.Amount = "transfer", index[debit], index[credit], amount
		r.SecondFrom, r.SecondTo, r.SecondAmount = 0, 0, ""
	}
	for name, c := range map[string]struct {
		system, row string
		change      func(r *stressRow)
		checks      []int
	}{
		"posts only one book of a purchase":   {"modern", "purchase", func(r *stressRow) { set(r, "central-securities", "central-due-a", r.Amount) }, []int{6, 8}},
		"creates a deposit without a loan":    {"modern", "default", func(r *stressRow) { set(r, r.Bank+"-equity", r.Bank+"-deposits", r.Amount) }, []int{8}},
		"pays without moving reserves":        {"reserve", "payment", func(r *stressRow) { set(r, "a-deposits", "a-reserves", r.Amount) }, []int{6}},
		"books a loan against equity":         {"modern", "interest", func(r *stressRow) { set(r, r.Bank+"-deposits", "central-due-a", r.Amount) }, []int{6, 7}},
		"borrows unknown to the central bank": {"modern", "shares", func(r *stressRow) { set(r, "a-deposits", "a-borrowing", r.Amount) }, []int{6}},
		"moves deposits between banks alone":  {"modern", "default", func(r *stressRow) { set(r, "b-deposits", "a-deposits", r.Amount) }, []int{7}},
		"pays before borrowing the reserves":  {"modern", "payment", func(r *stressRow) { r.Amount, r.SecondAmount = "11000000000", "11000000000" }, []int{9}},
		"repays more than is owed":            {"modern", "repayment", func(r *stressRow) { r.Amount = "8000000000" }, []int{9}},
		"writes off more than the equity":     {"modern", "default", func(r *stressRow) { r.Amount = "1900000000" }, []int{9}},
		"sells securities it does not hold":   {"modern", "purchase", func(r *stressRow) { r.From, r.To = r.To, r.From }, []int{9, 6}},
		"starts from an unpublished amount":   {"reserve", "purchase", func(r *stressRow) { r.Amount, r.SecondAmount = "9000000000", "9000000000" }, []int{10}},
	} {
		t.Run(name, func(t *testing.T) {
			p := moneyFixture(t, c.system)
			caught(t, spoil(t, p, c.row, c.change), newVault("", true), "", c.checks)
		})
	}
}

func TestMoneyPlanScope(t *testing.T) {
	raw, err := os.ReadFile("../../money-reserve.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	for _, change := range [][2]string{
		{`"limit":"1000000000000"`, `"limit":"1000000000001"`},
		{`"system":"reserve"`, `"system":"gold"`},
		{`"length":20`, `"length":0`},
		{`ferenginar.money.v1`, `ferenginar.stress.v2`},
		{`"game":1,"index":1,`, `"game":1,"index":2,`},
		{`"from":0,"to":14`, `"from":0,"to":15`},
	} {
		if !strings.Contains(string(raw), change[0]) {
			t.Fatal("fixture lacks", change[0])
		}
		if _, err := moneyPlans([]byte(strings.Replace(string(raw), change[0], change[1], 1))); err == nil {
			t.Fatal("accepted", change[1])
		}
	}
}

// The run to completion checks at intervals. Money made in between must still
// be explained, and a fault must be caught at the next check.
func TestMoneyCheckedAtIntervals(t *testing.T) {
	p := moneyFixture(t, "reserve")
	run := func(fault string) error {
		c := newComparison(p, []refusing{newVault(fault, false)}, json.NewEncoder(io.Discard))
		c.required = moneyRequired(p)
		c.books = moneyBooks(p, c.log)
		c.sample = func(r stressRow) bool {
			return r.Done && r.Step%5 == 0
		}
		return c.run(context.Background())
	}
	if err := run(""); err != nil {
		t.Fatal(err)
	}
	var d *difference
	if err := run("rounds the requirement down"); !errors.As(err, &d) || !slices.Contains(d.Checks, 2) {
		t.Fatal(err)
	}
}

func TestCompleteRunChecksTheEnds(t *testing.T) {
	p := stressPlan{System: "reserve", Steps: 300, Games: [][]stressRow{{}}}
	add := func(part string, step int, done bool, expect string) {
		p.Games[0] = append(p.Games[0], stressRow{Index: len(p.Games[0]), Part: part, Step: step, Done: done, Expect: expect})
	}
	add("opening", 0, true, "accepted")
	for step := 1; step <= 60; step++ {
		add("stage", step, true, "accepted")
		add("stage", step, false, "accepted")
		add("stage", step, true, "accepted")
	}
	add("probe", 0, true, "refused")
	add("reverse", 0, true, "accepted")
	sample := completeSample(p)
	var late []int
	for _, r := range p.Games[0] {
		if checked := sample(r); r.Step > 20 && checked {
			late = append(late, r.Index)
		} else if r.Step <= 20 && !checked {
			t.Fatal("unchecked", r)
		}
	}
	// The last row of stages 25 and 50, never one inside a stage.
	if !slices.Equal(late, []int{75, 150}) {
		t.Fatal(late)
	}
}
