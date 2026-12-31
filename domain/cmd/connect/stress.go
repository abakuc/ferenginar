// The stress comparison sends a compared plan and checks every step against
// it. Observations never change the plan. See specs/stress.md.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	l "github.com/abakuc/latinum/sdk/go/latinum"
)

const stressLimit = "1000000000000"

// Debits older than this leave Latinum's limit and the closing answers with it.
const window = time.Hour

// One of each must be seen before a run can pass.
var required = []string{"ledger", "account", "transfer", "hold", "capture", "reduced", "cancel", "repeat", "changed-amount", "second-resolution", "reduced-equal", "reduced-above", "missing-hold", "same-account", "too-wide", "widest", "over-limit", "other-token", "overspend", "overspend-hold", "refused-repeat", "refused-change"}

var weaknesses = []string{
	"W2 totals near 2^128 are not reached",
	"W3 accepted amounts stay at or below 1000000000000 units",
	"W4 no injected crash, lost reply, restart or concurrency",
	"W5 public seeds, with one author for the model and the checker",
	"W6 aws, cloudflare and gcp only",
}

type stressRow struct {
	Game, Index                         int
	Part                                string
	Step                                int
	Kind, Case, Expect, Request, Amount string
	From, To, Journal, Refused          int
	Pending                             string
	Totals                              [][4]string
}
type stressPlan struct {
	Seed  string
	Steps int
	// Rows of each game, in order. Skipped steps are kept for the report.
	Games [][]stressRow
}

func stressLedger(game int) uint32 { return uint32(81000 + game) }

// stressTrace replays the plan with the engine and returns its exact bytes.
func stressTrace(ctx context.Context, path string) ([]byte, error) {
	replay := exec.CommandContext(ctx, "./out/stress", "-mode", "replay", "-emit", "-file", path)
	replay.Env = []string{"PATH=" + os.Getenv("PATH")}
	trace, err := replay.Output()
	if err != nil {
		return nil, errors.New("plan comparison failed")
	}
	return trace, nil
}

// connectAll opens one client for each game.
func connectAll(ctx context.Context, t target, n int) ([]refusing, func(), error) {
	clients := []refusing{}
	closers := []func(){}
	closeAll := func() {
		for _, c := range closers {
			c()
		}
	}
	for i := range n {
		client, err := t.connect(ctx, i)
		if err == nil {
			closers = append(closers, client.Close)
			// Without this capability an overspend would be posted.
			err = client.Requires(ctx, "never-minus")
		}
		if err != nil {
			closeAll()
			return nil, nil, err
		}
		clients = append(clients, client)
	}
	return clients, closeAll, nil
}

func stressPlans(trace []byte) (stressPlan, error) {
	d := json.NewDecoder(bytes.NewReader(trace))
	var h struct {
		Schema, Mode string
		Scale        int
		Config       struct {
			Seed, Limit  string
			Games, Steps int
		}
	}
	if d.Decode(&h) != nil || h.Schema != "ferenginar.stress.v2" || h.Mode != "stress" || h.Scale != 7 || h.Config.Limit != stressLimit || h.Config.Games < 2 || h.Config.Games > 8 || h.Config.Steps < 1 || h.Config.Steps > 200 {
		return stressPlan{}, errors.New("bad stress scope")
	}
	p := stressPlan{Seed: h.Config.Seed, Steps: h.Config.Steps, Games: make([][]stressRow, h.Config.Games)}
	for {
		var r stressRow
		if err := d.Decode(&r); err == io.EOF {
			break
		} else if err != nil {
			return stressPlan{}, errors.New("invalid stress row")
		}
		if r.Game < 1 || r.Game > len(p.Games) || r.Index != len(p.Games[r.Game-1]) || r.Index >= 1024 || r.From < 0 || r.From > 4 || r.To < 0 || r.To > 4 || len(r.Totals) > 5 {
			return stressPlan{}, errors.New("invalid stress scope")
		}
		p.Games[r.Game-1] = append(p.Games[r.Game-1], r)
	}
	for _, rows := range p.Games {
		if len(rows) == 0 {
			return stressPlan{}, errors.New("missing game")
		}
	}
	return p, nil
}

func (p stressPlan) instruction(r stressRow) (l.Instruction, error) {
	hash := sha256.Sum256([]byte("ferenginar/stress/1/" + p.Seed + "/" + strconv.Itoa(r.Game)))
	id := func(n string) string { return fmt.Sprintf("%x-%s", hash[:16], n) }
	v := l.Instruction{Kind: r.Kind, Request: id(r.Request), Ledger: stressLedger(r.Game), Amount: r.Amount}
	switch r.Kind {
	case "ledger":
		v.Asset = "LAT"
	case "account":
		v.Account = account(r.To)
		v.Normal = "credit"
		if r.To == 0 {
			v.Normal = "debit"
		}
	case "transfer", "reserve":
		v.Debit, v.Credit = account(r.From), account(r.To)
	case "post", "partial", "void":
		v.Pending = id(r.Pending)
	default:
		return v, errors.New("unsupported instruction")
	}
	return v, nil
}

// A difference names every numbered check that disagreed with the model.
type difference struct {
	Game, Index int
	Checks      []int
	Detail      string
}

func (d *difference) Error() string {
	return fmt.Sprintf("game %d row %d failed checks %v: %s", d.Game, d.Index, d.Checks, d.Detail)
}

var errInconclusive = errors.New("inconclusive")

func inconclusive(what string, err error) error {
	return fmt.Errorf("%w: %s: %w", errInconclusive, what, err)
}

// refusing also lists what the ledger refused. The property market needs no list.
type refusing interface {
	ledger
	Refusals(context.Context, uint32, int, int) (l.RefusalPage, error)
}
type comparison struct {
	plan    stressPlan
	clients []refusing
	log     *json.Encoder
	now     func() time.Time
	// Tests turn this off to show which faults only a per-step check finds. The
	// benchmark turns it off so that checks do not hide the answer times.
	every bool
	// Cases that must be seen before the run can pass.
	required []string
	// Called after each answer that agreed, with the time it took.
	timed func(ctx context.Context, game int, r stressRow, took time.Duration) error

	accepted [][]l.Instruction
	refused  [][]l.Instruction
	last     []*stressRow
	counts   map[string]int
	first    time.Time
}

func newComparison(p stressPlan, clients []refusing, log *json.Encoder) *comparison {
	return &comparison{plan: p, clients: clients, log: log, now: time.Now, every: true, required: required, accepted: make([][]l.Instruction, len(clients)), refused: make([][]l.Instruction, len(clients)), last: make([]*stressRow, len(clients)), counts: map[string]int{}}
}

func answer(err error) (string, bool) {
	switch {
	case err == nil:
		return "accepted", true
	case errors.Is(err, l.ErrUnknown):
		return "unknown", false
	case errors.Is(err, l.ErrConflict):
		return "conflict", true
	case errors.Is(err, l.ErrRefused):
		return "refused", true
	case errors.Is(err, l.ErrDenied):
		return "denied", true
	case errors.Is(err, l.ErrInvalid):
		return "invalid", true
	}
	return "unknown", false
}

// observe applies checks 2 to 5 to one ledger. Latinum's own matched status
// comes from comparing Latinum with itself, so it settles none of them.
func (c *comparison) observe(ctx context.Context, game int) ([]int, string, error) {
	want, terms := c.last[game], c.accepted[game]
	if want == nil {
		return nil, "", nil
	}
	var failed []int
	var detail string
	fail := func(check int, format string, args ...any) {
		if !slices.Contains(failed, check) {
			failed = append(failed, check)
			detail += fmt.Sprintf("[%d] "+format+" ", append([]any{check}, args...)...)
		}
	}
	id := stressLedger(game + 1)
	s, err := c.clients[game].Reconcile(ctx, id)
	if errors.Is(err, l.ErrMismatch) {
		fail(2, "Latinum reports a mismatch")
	} else if err != nil {
		return nil, "", inconclusive("reconciliation", err)
	} else {
		if s.Definition.Ledger != id || s.Definition.Asset != "LAT" || s.Definition.Scale != 7 || len(s.Accounts) != len(want.Totals) {
			fail(2, "unexpected scope or %d accounts", len(s.Accounts))
		}
		var sums [4]big.Int
		for i, a := range s.Accounts {
			var v [4]*big.Int
			got := [4]string{a.DebitsPosted, a.CreditsPosted, a.DebitsPending, a.CreditsPending}
			for k, text := range got {
				n, ok := new(big.Int).SetString(text, 10)
				if !ok {
					return nil, "", inconclusive("reconciliation", errors.New("unreadable balance"))
				}
				v[k] = n
				sums[k].Add(&sums[k], n)
			}
			normal := "credit"
			if i == 0 {
				normal = "debit"
			}
			if i >= len(want.Totals) || a.Account != account(i) || a.Normal != normal || got != want.Totals[i] {
				fail(2, "%s has %v", a.Account, got)
			}
			// The treasury is debit-normal and participants are credit-normal.
			// Each must cover what the other side posted and holds.
			own, spent, held := v[1], v[0], v[2]
			if i == 0 {
				own, spent, held = v[0], v[1], v[3]
			}
			if new(big.Int).Add(spent, held).Cmp(own) > 0 {
				fail(4, "%s is in minus", a.Account)
			}
		}
		if sums[0].Cmp(&sums[1]) != 0 || sums[2].Cmp(&sums[3]) != 0 {
			fail(3, "debits and credits differ")
		}
	}
	// The first page fixes the length. A second read then takes the tail.
	page, err := c.clients[game].Statement(ctx, id, 0, 0)
	if err != nil {
		return nil, "", inconclusive("statement", err)
	}
	if page.End != want.Journal || len(terms) != want.Journal {
		fail(5, "journal has %d entries, expected %d", page.End, want.Journal)
	} else {
		tail, err := c.clients[game].Statement(ctx, id, page.End-1, page.End)
		if err != nil {
			return nil, "", inconclusive("statement", err)
		}
		if len(tail.Entries) != 1 || tail.Entries[0] != terms[len(terms)-1] {
			fail(5, "newest entry differs")
		}
	}
	// Refusals have no effect, so the journal above leaves them out.
	refusals, err := c.clients[game].Refusals(ctx, id, 0, 0)
	if err != nil {
		return nil, "", inconclusive("refusals", err)
	}
	if n := len(c.refused[game]); refusals.End != want.Refused || n != want.Refused {
		fail(5, "%d refusals are listed, expected %d", refusals.End, want.Refused)
	} else if n > 0 {
		tail, err := c.clients[game].Refusals(ctx, id, n-1, n)
		if err != nil {
			return nil, "", inconclusive("refusals", err)
		}
		if !listed(tail.Entries, c.refused[game][n-1:]) {
			fail(5, "newest refusal differs")
		}
	}
	return failed, detail, nil
}

// listed requires the exact terms and the reason of each refusal. Only an
// overspending participant is ever refused.
func listed(got []l.Refusal, want []l.Instruction) bool {
	return slices.EqualFunc(got, want, func(r l.Refusal, v l.Instruction) bool {
		return r.Instruction == v && slices.Equal(r.Codes, []string{"exceeds_credits"})
	})
}

func (c *comparison) step(ctx context.Context, game int, r stressRow) error {
	c.counts[r.Case]++
	if r.Kind == "skip" {
		return c.log.Encode(map[string]any{"game": r.Game, "row": r.Index, "skipped": r.Case})
	}
	v, err := c.plan.instruction(r)
	if err != nil {
		return err
	}
	if err := c.log.Encode(map[string]any{"game": r.Game, "row": r.Index, "case": r.Case, "expect": r.Expect, "intent": v}); err != nil {
		return err
	}
	if v.Kind == "transfer" && c.first.IsZero() {
		c.first = c.now()
	}
	sender := game
	if r.Case == "other-token" {
		sender = (game + 1) % len(c.clients)
	}
	started := c.now()
	got, known := answer(c.clients[sender].Submit(ctx, v))
	if !known {
		_, err := c.clients[game].Reconcile(ctx, v.Ledger)
		return inconclusive(fmt.Sprintf("game %d row %d answer", r.Game, r.Index), fmt.Errorf("%w (reconciliation: %v)", l.ErrUnknown, err))
	}
	answered := c.now()
	if r.Expect == "accepted" && r.Case != "repeat" {
		c.accepted[game] = append(c.accepted[game], v)
	}
	if r.Expect == "refused" && r.Case != "refused-repeat" {
		c.refused[game] = append(c.refused[game], v)
	}
	c.last[game] = &r
	var checks []int
	var detail string
	if got != r.Expect {
		checks = []int{1}
		detail = fmt.Sprintf("[1] %s was %s, expected %s ", r.Case, got, r.Expect)
	}
	if c.every {
		ledgers := []int{game}
		if sender != game {
			ledgers = append(ledgers, sender)
		}
		for _, g := range ledgers {
			more, text, err := c.observe(ctx, g)
			if err != nil && checks == nil {
				return err
			}
			for _, n := range more {
				if !slices.Contains(checks, n) {
					checks = append(checks, n)
				}
			}
			detail += text
		}
	}
	if checks != nil {
		return &difference{r.Game, r.Index, checks, detail}
	}
	if c.timed != nil {
		if err := c.timed(ctx, game, r, answered.Sub(started)); err != nil {
			return err
		}
	}
	return c.log.Encode(map[string]any{"game": r.Game, "row": r.Index, "answer": got, "compared": c.every, "answerMs": answered.Sub(started).Milliseconds(), "checkMs": c.now().Sub(answered).Milliseconds()})
}

// finish compares the closing balances and the complete statement.
func (c *comparison) finish(ctx context.Context, game int) error {
	last := c.last[game]
	checks, detail, err := c.observe(ctx, game)
	if err != nil {
		return err
	}
	var actual []l.Instruction
	for offset, end := 0, 0; ; {
		page, err := c.clients[game].Statement(ctx, stressLedger(game+1), offset, end)
		if err != nil {
			return inconclusive("statement", err)
		}
		actual = append(actual, page.Entries...)
		if page.Next == page.End {
			break
		}
		if page.Next <= offset || page.End > 1024 {
			return inconclusive("statement", errors.New("invalid cursor"))
		}
		offset, end = page.Next, page.End
	}
	if !slices.Equal(actual, c.accepted[game]) && !slices.Contains(checks, 5) {
		checks = append(checks, 5)
		detail += "[5] complete statement differs"
	}
	var refused []l.Refusal
	for offset, end := 0, 0; ; {
		page, err := c.clients[game].Refusals(ctx, stressLedger(game+1), offset, end)
		if err != nil {
			return inconclusive("refusals", err)
		}
		refused = append(refused, page.Entries...)
		if page.Next == page.End {
			break
		}
		if page.Next <= offset || page.End > 1024 {
			return inconclusive("refusals", errors.New("invalid cursor"))
		}
		offset, end = page.Next, page.End
	}
	if !listed(refused, c.refused[game]) && !slices.Contains(checks, 5) {
		checks = append(checks, 5)
		detail += "[5] complete refusals differ"
	}
	if checks != nil {
		return &difference{last.Game, last.Index, checks, detail}
	}
	return nil
}

func (c *comparison) run(ctx context.Context) error {
	// Every ledger opens first, so another game's token can be checked on both.
	for _, opening := range []bool{true, false} {
		for g, rows := range c.plan.Games {
			for _, r := range rows {
				if (r.Part == "opening") != opening {
					continue
				}
				if err := c.step(ctx, g, r); err != nil {
					return err
				}
			}
			if !opening {
				if err := c.finish(ctx, g); err != nil {
					return err
				}
			}
		}
	}
	if c.now().Sub(c.first) >= window {
		return inconclusive("limit window", errors.New("the run took an hour or more"))
	}
	for _, name := range c.required {
		if c.counts[name] == 0 {
			return inconclusive("coverage", fmt.Errorf("%s was never seen", name))
		}
	}
	return nil
}

func outcome(err error) string {
	var d *difference
	switch {
	case err == nil:
		return "passed"
	case errors.As(err, &d):
		return "failed"
	}
	return "inconclusive"
}

func runStress(ctx context.Context, path, profile string) error {
	trace, err := stressTrace(ctx, path)
	if err != nil {
		return err
	}
	p, err := stressPlans(trace)
	if err != nil {
		return err
	}
	open := func(ext string) (*os.File, error) {
		return os.OpenFile(filepath.Clean(path)+ext, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	}
	out, err := open(".receipts")
	if err != nil {
		return err
	}
	defer out.Close()
	log, err := open(".install.log")
	if err != nil {
		return err
	}
	defer log.Close()
	enc := json.NewEncoder(out)
	head, _, _ := bytes.Cut(trace, []byte{'\n'})
	if err := enc.Encode(map[string]any{"plan": fmt.Sprintf("%x", sha256.Sum256(trace)), "header": json.RawMessage(head), "latinum": revision, "profile": profile, "local": os.Getenv("LATINUM_URL") == ""}); err != nil {
		return err
	}
	var c *comparison
	started := time.Now()
	err = selectTarget(ctx, profile, len(p.Games), log, func(t target) error {
		clients, closeAll, err := connectAll(ctx, t, len(p.Games))
		if err != nil {
			return err
		}
		defer closeAll()
		c = newComparison(p, clients, enc)
		started = time.Now()
		err = c.run(ctx)
		fmt.Printf("Compared in %s\n", time.Since(started).Round(time.Second))
		return err
	})
	// The target closes before this point, so a failed cleanup is in err.
	result := map[string]any{"result": outcome(err), "seed": p.Seed, "games": len(p.Games), "steps": p.Steps, "limit": stressLimit, "knownWeaknesses": weaknesses}
	if c != nil {
		result["counts"] = c.counts
	}
	if err != nil {
		result["reason"] = err.Error()
	}
	if e := errors.Join(enc.Encode(result), out.Sync()); e != nil {
		return e
	}
	fmt.Printf("Stress market %s · seed %s · %d games · %d steps\n", outcome(err), p.Seed, len(p.Games), p.Steps)
	if c != nil {
		names := []string{}
		for name := range c.counts {
			names = append(names, name)
		}
		slices.Sort(names)
		for _, name := range names {
			fmt.Printf("  %-18s %d\n", name, c.counts[name])
		}
	}
	for _, w := range weaknesses {
		fmt.Println("  Known weakness:", w)
	}
	return err
}
