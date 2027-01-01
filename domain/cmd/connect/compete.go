// Part E of the demonstration sends two instructions at once that cannot both
// succeed. Either may win, so the plan lists every allowed result and the
// ledger must equal the one that fits the answers. See specs/demonstration.md.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	l "github.com/abakuc/latinum/sdk/go/latinum"
)

const competeSystem = "compete"
const trialAmount = "200"

// A trial needs 20 pairs that overlapped at the client, from at most 30.
const trialsWanted, trialsAllowed = 20, 30

var competeAccounts = []named{{account(0), "debit"}, {account(1), "credit"}, {account(2), "credit"}, {account(3), "credit"}}

var competeWeaknesses = []string{
	"Latinum carries out one batch at a time for each tenant, so two never run inside it at once",
	"W5 one author for the plan and the checker",
	"W6 aws, cloudflare and gcp only",
}

// One leg moves an amount, or resolves the hold named in Pending.
type leg struct {
	Kind, Request, Pending, Amount string
	From, To                       int
}

// An allowed result gives both answers and what the pair adds to the ledger.
type allowed struct {
	Answers [2]string
	// The leg that is recorded, or refused, if any.
	Journal, Refused int
	Codes            []string
	Totals           [4][4]int64
	// Sent afterwards, so that the buyer always ends with nothing.
	After []leg
}
type contest struct {
	Name    string
	Before  []leg
	Pair    [2]leg
	Allowed []allowed
}

const none = -1

func contests() []contest {
	pay := func(id string, to int) leg {
		return leg{Kind: "transfer", Request: id, Amount: trialAmount, From: 1, To: to}
	}
	hold := func(id string, to int) leg {
		return leg{Kind: "reserve", Request: id, Amount: trialAmount, From: 1, To: to}
	}
	fund := leg{Kind: "transfer", Request: "fund", Amount: trialAmount, From: 0, To: 1}
	paid := func(to int) (t [4][4]int64) { t[1][0], t[to][1] = 200, 200; return }
	held := func(to int) (t [4][4]int64) { t[1][2], t[to][3] = 200, 200; return }
	const posted, voided = "pending_transfer_already_posted", "pending_transfer_already_voided"
	released := func(posted int64) (t [4][4]int64) {
		t[1][2], t[2][3], t[1][0], t[2][1] = -200, -200, posted, posted
		return
	}
	capture := func(id string) leg { return leg{Kind: "post", Request: "capture", Pending: id} }
	return []contest{
		{"purchases", []leg{fund}, [2]leg{pay("a", 2), pay("b", 3)}, []allowed{
			{[2]string{"accepted", "refused"}, 0, 1, []string{"exceeds_credits"}, paid(2), nil},
			{[2]string{"refused", "accepted"}, 1, 0, []string{"exceeds_credits"}, paid(3), nil}}},
		{"holds", []leg{fund}, [2]leg{hold("a", 2), hold("b", 3)}, []allowed{
			{[2]string{"accepted", "refused"}, 0, 1, []string{"exceeds_credits"}, held(2), []leg{capture("a")}},
			{[2]string{"refused", "accepted"}, 1, 0, []string{"exceeds_credits"}, held(3), []leg{capture("b")}}}},
		{"resolutions", []leg{fund, hold("hold", 2)}, [2]leg{{Kind: "post", Request: "a", Pending: "hold"}, {Kind: "void", Request: "b", Pending: "hold"}}, []allowed{
			{[2]string{"accepted", "refused"}, 0, 1, []string{posted}, released(200), nil},
			{[2]string{"refused", "accepted"}, 1, 0, []string{voided}, released(0), []leg{pay("empty", 3)}}}},
		{"same", []leg{fund}, [2]leg{pay("a", 2), pay("a", 2)}, []allowed{
			{[2]string{"accepted", "accepted"}, 0, none, nil, paid(2), nil}}},
		{"terms", []leg{fund}, [2]leg{pay("a", 2), pay("a", 3)}, []allowed{
			{[2]string{"accepted", "conflict"}, 0, none, nil, paid(2), nil},
			{[2]string{"conflict", "accepted"}, 1, none, nil, paid(3), nil}}},
	}
}

func competePlan() []byte {
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	_ = enc.Encode(map[string]any{"schema": "ferenginar.compete.v2", "mode": "compete", "scale": 7, "wanted": trialsWanted, "allowed": trialsAllowed, "accounts": competeAccounts})
	for _, c := range contests() {
		_ = enc.Encode(c)
	}
	return out.Bytes()
}

type contestResult struct {
	Name     string `json:"name"`
	Attempts int    `json:"attempts"`
	Overlaps int    `json:"overlaps"`
	// How often each allowed result happened, in plan order.
	Results []int `json:"results"`
}

// A competition keeps expected totals beside the comparison's own checks.
type competition struct {
	*comparison
	pair    [2]refusing
	game    int
	totals  [4][4]int64
	journal int
	refusal int
	index   int
	// Set only for the plan that must fail.
	wrong bool
}

func newCompetition(p stressPlan, clients []refusing, pair [2]refusing, game int, log *json.Encoder) *competition {
	return &competition{comparison: newComparison(p, clients, log), pair: pair, game: game}
}

func (c *competition) row(name string, accounts int) *stressRow {
	c.index++
	r := &stressRow{Game: c.game + 1, Index: c.index, Case: name, Journal: c.journal, Refused: c.refusal}
	for _, t := range c.totals[:accounts] {
		var text [4]string
		for k, v := range t {
			text[k] = strconv.FormatInt(v, 10)
		}
		r.Totals = append(r.Totals, text)
	}
	return r
}

func (c *competition) terms(trial string, v leg) (l.Instruction, error) {
	r := stressRow{Game: c.game + 1, Kind: v.Kind, Request: trial + v.Request, Amount: v.Amount, From: v.From, To: v.To}
	if v.Pending != "" {
		r.Pending = trial + v.Pending
	}
	return c.plan.instruction(r)
}

func (c *competition) check(ctx context.Context, r *stressRow) error {
	c.last[c.game] = r
	checks, detail, err := c.observe(ctx, c.game)
	if err != nil {
		return err
	}
	if checks != nil {
		return &difference{r.Game, r.Index, checks, r.Case + ": " + detail}
	}
	return nil
}

// alone sends one instruction that must be accepted.
func (c *competition) alone(ctx context.Context, v l.Instruction) error {
	c.index++
	got, known := answer(c.clients[c.game].Submit(ctx, v))
	if err := c.log.Encode(map[string]any{"row": c.index, "intent": v, "answer": got}); err != nil {
		return err
	}
	if !known {
		return inconclusive(v.Kind, l.ErrUnknown)
	}
	if got != "accepted" {
		return &difference{c.game + 1, c.index, []int{1}, v.Kind + " was " + got}
	}
	c.accepted[c.game] = append(c.accepted[c.game], v)
	c.journal++
	return nil
}

func (c *competition) open(ctx context.Context) error {
	if err := c.send(ctx, stressRow{Kind: "ledger", Request: "ledger"}); err != nil {
		return err
	}
	for i := range competeAccounts {
		if err := c.send(ctx, stressRow{Kind: "account", Request: "account-" + strconv.Itoa(i), To: i}); err != nil {
			return err
		}
	}
	return c.check(ctx, c.row("opening", len(competeAccounts)))
}
func (c *competition) send(ctx context.Context, r stressRow) error {
	r.Game = c.game + 1
	v, err := c.plan.instruction(r)
	if err != nil {
		return err
	}
	return c.alone(ctx, v)
}

// legs sends prepared single instructions and moves the expected totals.
func (c *competition) legs(ctx context.Context, trial string, legs []leg, held int) error {
	for _, v := range legs {
		terms, err := c.terms(trial, v)
		if err != nil {
			return err
		}
		if err = c.alone(ctx, terms); err != nil {
			return err
		}
		switch v.Kind {
		case "transfer":
			c.totals[v.From][0] += 200
			c.totals[v.To][1] += 200
		case "reserve":
			c.totals[v.From][2] += 200
			c.totals[v.To][3] += 200
		case "post":
			c.totals[1][2] -= 200
			c.totals[held][3] -= 200
			c.totals[1][0] += 200
			c.totals[held][1] += 200
		}
	}
	return nil
}

type reply struct {
	answer         string
	known          bool
	started, ended time.Time
}

// together releases both senders at the same moment, on two connections.
func (c *competition) together(ctx context.Context, terms [2]l.Instruction) ([2]reply, bool) {
	var replies [2]reply
	var ready, done sync.WaitGroup
	release := make(chan struct{})
	for i := range terms {
		ready.Add(1)
		done.Go(func() {
			ready.Done()
			<-release
			r := &replies[i]
			r.started = c.now()
			r.answer, r.known = answer(c.pair[i].Submit(ctx, terms[i]))
			r.ended = c.now()
		})
	}
	ready.Wait()
	close(release)
	done.Wait()
	return replies, replies[0].started.Before(replies[1].ended) && replies[1].started.Before(replies[0].ended)
}

func (c *competition) trial(ctx context.Context, k contest, n int, result *contestResult) error {
	name := fmt.Sprintf("%s-%d-", k.Name, n)
	if err := c.legs(ctx, name, k.Before, 2); err != nil {
		return err
	}
	var terms [2]l.Instruction
	for i, v := range k.Pair {
		var err error
		if terms[i], err = c.terms(name, v); err != nil {
			return err
		}
	}
	replies, overlapped := c.together(ctx, terms)
	c.index++
	if err := c.log.Encode(map[string]any{"row": c.index, "contest": k.Name, "attempt": n, "pair": terms, "answers": [2]string{replies[0].answer, replies[1].answer}, "overlapped": overlapped}); err != nil {
		return err
	}
	if !replies[0].known || !replies[1].known {
		return inconclusive(name+"answers", l.ErrUnknown)
	}
	for i, a := range k.Allowed {
		if a.Answers != [2]string{replies[0].answer, replies[1].answer} {
			continue
		}
		c.accepted[c.game] = append(c.accepted[c.game], terms[a.Journal])
		c.journal++
		held := 0
		for who, t := range a.Totals {
			for side, v := range t {
				c.totals[who][side] += v
			}
			if t[3] > 0 {
				held = who
			}
		}
		if a.Refused != none {
			c.refused[c.game] = append(c.refused[c.game], l.Refusal{Instruction: terms[a.Refused], Codes: a.Codes})
			c.refusal++
		}
		if c.wrong {
			c.totals[1][0]++
		}
		if err := c.check(ctx, c.row(k.Name, len(competeAccounts))); err != nil {
			return err
		}
		if err := c.legs(ctx, name, a.After, held); err != nil {
			return err
		}
		if buyer := c.totals[1]; buyer[1] != buyer[0] || buyer[2] != 0 {
			return errors.New("the plan leaves the buyer with funds")
		}
		result.Attempts++
		result.Results[i]++
		if overlapped {
			result.Overlaps++
		}
		return nil
	}
	return &difference{c.game + 1, c.index, []int{1}, fmt.Sprintf("%s answered %s and %s", k.Name, replies[0].answer, replies[1].answer)}
}

func (c *competition) run(ctx context.Context) ([]contestResult, error) {
	var results []contestResult
	started := c.now()
	if err := c.open(ctx); err != nil {
		return nil, err
	}
	for _, k := range contests() {
		r := contestResult{Name: k.Name, Results: make([]int, len(k.Allowed))}
		for n := 1; r.Overlaps < trialsWanted && n <= trialsAllowed; n++ {
			if err := c.trial(ctx, k, n, &r); err != nil {
				return append(results, r), err
			}
		}
		results = append(results, r)
		if r.Overlaps < trialsWanted {
			return results, inconclusive(k.Name, fmt.Errorf("only %d of %d pairs overlapped", r.Overlaps, r.Attempts))
		}
	}
	c.last[c.game] = c.row("closing", len(competeAccounts))
	if err := c.finish(ctx, c.game); err != nil {
		return results, err
	}
	if c.now().Sub(started) >= window {
		return results, inconclusive("limit window", errors.New("the run took an hour or more"))
	}
	return results, nil
}

// refute runs one purchase trial whose plan is wrong by one unit. Anything but
// a failure of check 2 alone means that the checks do not work here.
func (c *competition) refute(ctx context.Context) error {
	if err := c.open(ctx); err != nil {
		return err
	}
	c.wrong = true
	k := contests()[0]
	err := c.trial(ctx, k, 1, &contestResult{Results: make([]int, len(k.Allowed))})
	var d *difference
	if !errors.As(err, &d) {
		return fmt.Errorf("the wrong plan did not fail a check: %w", errors.Join(err, errInconclusive))
	}
	if len(d.Checks) != 1 || d.Checks[0] != 2 {
		return fmt.Errorf("the wrong plan failed for another reason: %w", err)
	}
	return c.log.Encode(map[string]any{"wrongPlan": d.Detail, "checks": d.Checks})
}

func competeScope() stressPlan {
	return stressPlan{Seed: "0", System: competeSystem, Games: make([][]stressRow, 2)}
}

func runCompete(ctx context.Context, path, profile string) error {
	plan, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(plan, competePlan()) {
		return errors.New("plan comparison failed")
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
	if err = enc.Encode(map[string]any{"plan": fmt.Sprintf("%x", sha256.Sum256(plan)), "latinum": revision, "profile": profile, "local": os.Getenv("LATINUM_URL") == ""}); err != nil {
		return err
	}
	var results []contestResult
	refuted := false
	err = selectTarget(ctx, profile, 2, log, func(t target) error {
		clients, closeAll, err := connectAll(ctx, t, 2)
		if err != nil {
			return err
		}
		defer closeAll()
		senders := [2]refusing{}
		for i := range senders {
			// A client of its own, so the pair never shares a connection.
			client, err := t.connect(ctx, 0)
			if err != nil {
				return err
			}
			defer client.Close()
			senders[i] = client
		}
		if results, err = newCompetition(competeScope(), clients, senders, 0, enc).run(ctx); err != nil {
			return err
		}
		if err = newCompetition(competeScope(), clients, [2]refusing{clients[1], clients[1]}, 1, enc).refute(ctx); err != nil {
			return err
		}
		refuted = true
		return nil
	})
	result := map[string]any{"result": outcome(err), "contests": results, "wrongPlanFailed": refuted, "knownWeaknesses": competeWeaknesses}
	if err != nil {
		result["reason"] = err.Error()
	}
	if e := errors.Join(enc.Encode(result), out.Sync()); e != nil {
		return e
	}
	for _, r := range results {
		fmt.Printf("  %-12s %d pairs, %d overlapped, results %v\n", r.Name, r.Attempts, r.Overlaps, r.Results)
	}
	fmt.Println("Competing instructions", outcome(err))
	return err
}
