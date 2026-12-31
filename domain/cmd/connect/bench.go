// The benchmark times answers and reconciliations on a disposable
// installation. A time counts only if the same run reconciled completely. See
// specs/benchmark.md.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"time"
)

const benchRuns, benchReads = 3, 5

var benchPoints = []int{100, 250, 500, 750, 1000}

// Millisecond values are rounded to a microsecond only when they are written.
type milliseconds float64

func (m milliseconds) MarshalJSON() ([]byte, error) {
	return strconv.AppendFloat(nil, float64(m), 'f', 3, 64), nil
}
func ms(d time.Duration) milliseconds { return milliseconds(float64(d) / float64(time.Millisecond)) }

type answerTime struct {
	Game int          `json:"game"`
	Row  int          `json:"row"`
	Kind string       `json:"kind"`
	MS   milliseconds `json:"ms"`
}
type lengthTime struct {
	Game      int            `json:"game"`
	Entries   int            `json:"entries"`
	Reconcile []milliseconds `json:"reconcileMs"`
	Statement []milliseconds `json:"statementMs"`
}

// A run without a passed comparison and a confirmed cleanup has no times.
type benchRun struct {
	Run     int          `json:"run"`
	Result  string       `json:"result"`
	Reason  string       `json:"reason,omitempty"`
	Entries []int        `json:"entries,omitempty"`
	Answers []answerTime `json:"answers,omitempty"`
	Lengths []lengthTime `json:"lengths,omitempty"`
	Summary *benchReport `json:"summary,omitempty"`
}
type spread struct {
	Count  int          `json:"count"`
	Median milliseconds `json:"medianMs"`
	P95    milliseconds `json:"p95Ms"`
}
type benchReport struct {
	Kinds     map[string]spread `json:"kinds"`
	PerSecond float64           `json:"instructionsPerSecond"`
	Lengths   []lengthReport    `json:"lengths"`
	// Reconciliation at 1000 entries over reconciliation at 250.
	Growth float64 `json:"reconcileGrowth250To1000,omitempty"`
	// Set only when a ledger has at least 200 instructions.
	First *milliseconds `json:"first100MedianMs,omitempty"`
	Last  *milliseconds `json:"last100MedianMs,omitempty"`
}
type lengthReport struct {
	Game      int          `json:"game"`
	Entries   int          `json:"entries"`
	Reconcile milliseconds `json:"reconcileMedianMs"`
	Statement milliseconds `json:"statementMedianMs"`
}

// percentile uses the nearest rank, so it is always a time that was measured.
func percentile(times []milliseconds, p float64) milliseconds {
	s := slices.Sorted(slices.Values(times))
	return s[max(0, int(math.Ceil(p*float64(len(s))))-1)]
}
func median(times []milliseconds) milliseconds { return percentile(times, 0.5) }

func summarise(answers []answerTime, lengths []lengthTime) *benchReport {
	r := &benchReport{Kinds: map[string]spread{}}
	kinds, first := map[string][]milliseconds{}, []milliseconds{}
	var total milliseconds
	for _, a := range answers {
		kinds[a.Kind] = append(kinds[a.Kind], a.MS)
		total += a.MS
		if a.Game == 1 {
			first = append(first, a.MS)
		}
	}
	for kind, times := range kinds {
		r.Kinds[kind] = spread{len(times), median(times), percentile(times, 0.95)}
	}
	if total > 0 {
		r.PerSecond = math.Round(float64(len(answers))/float64(total)*1e4) / 10
	}
	if n := len(first); n >= 200 {
		a, b := median(first[:100]), median(first[n-100:])
		r.First, r.Last = &a, &b
	}
	at := map[int]milliseconds{}
	for _, l := range lengths {
		r.Lengths = append(r.Lengths, lengthReport{l.Game, l.Entries, median(l.Reconcile), median(l.Statement)})
		if l.Game == 1 {
			at[l.Entries] = median(l.Reconcile)
		}
	}
	if at[250] > 0 && at[1000] > 0 {
		r.Growth = math.Round(float64(at[1000]/at[250])*100) / 100
	}
	return r
}

// plainPlan pays 1 to 1000 units, one payment each, from the treasury to one
// participant. Different amounts make a lost or swapped payment visible.
func plainPlan() stressPlan {
	rows := []stressRow{{Part: "opening", Kind: "ledger", Case: "ledger", Totals: [][4]string{}}}
	for n := range 2 {
		r := stressRow{Part: "opening", Kind: "account", Case: "account", To: n}
		for range n + 1 {
			r.Totals = append(r.Totals, [4]string{"0", "0", "0", "0"})
		}
		rows = append(rows, r)
	}
	sum := 0
	for n := 1; n <= 1000; n++ {
		sum += n
		total := strconv.Itoa(sum)
		rows = append(rows, stressRow{Part: "step", Step: n, Kind: "transfer", Case: "transfer", To: 1, Amount: strconv.Itoa(n),
			Totals: [][4]string{{total, "0", "0", "0"}, {"0", total, "0", "0"}}})
	}
	for i := range rows {
		rows[i].Game, rows[i].Index, rows[i].Expect = 1, i, "accepted"
		rows[i].Request, rows[i].Journal = strconv.Itoa(i+1), i+1
	}
	return stressPlan{Seed: "plain", Steps: 1000, Games: [][]stressRow{rows}}
}

// measure sends the plan once and returns its times with the full comparison.
func measure(ctx context.Context, p stressPlan, clients []refusing, required []string, log io.Writer, now func() time.Time) ([]answerTime, []lengthTime, error) {
	var answers []answerTime
	var lengths []lengthTime
	c := newComparison(p, clients, json.NewEncoder(log))
	c.every, c.required, c.now = false, required, now
	reached := make([]int, len(clients))
	c.timed = func(ctx context.Context, game int, r stressRow, took time.Duration) error {
		answers = append(answers, answerTime{r.Game, r.Index, r.Kind, ms(took)})
		if r.Journal == reached[game] || !slices.Contains(benchPoints, r.Journal) {
			return nil
		}
		reached[game] = r.Journal
		// Compare with the plan before timing, so no time describes a wrong ledger.
		checks, detail, err := c.observe(ctx, game)
		if err != nil {
			return err
		}
		if checks != nil {
			return &difference{r.Game, r.Index, checks, detail}
		}
		l := lengthTime{Game: r.Game, Entries: r.Journal}
		id := stressLedger(r.Game)
		for range benchReads {
			started := now()
			if _, err := clients[game].Reconcile(ctx, id); err != nil {
				return inconclusive("timed reconciliation", err)
			}
			l.Reconcile = append(l.Reconcile, ms(now().Sub(started)))
			started = now()
			if _, err := clients[game].Statement(ctx, id, 0, 0); err != nil {
				return inconclusive("timed statement", err)
			}
			l.Statement = append(l.Statement, ms(now().Sub(started)))
		}
		lengths = append(lengths, l)
		return nil
	}
	err := c.run(ctx)
	return answers, lengths, err
}

// record keeps times only from a run that passed and was cleaned up.
func record(run int, answers []answerTime, lengths []lengthTime, err error) benchRun {
	if err != nil {
		return benchRun{Run: run, Result: "invalid", Reason: outcome(err) + ": " + err.Error()}
	}
	entries := []int{}
	for _, l := range lengths {
		entries = append(entries, l.Entries)
	}
	return benchRun{Run: run, Result: "reconciled", Entries: entries, Answers: answers, Lengths: lengths, Summary: summarise(answers, lengths)}
}

var pinnedImage = regexp.MustCompile(`(?m)^\s+image: (\S+@sha256:[0-9a-f]{64})\s*$`)

// images lists every image the installation's own source pins by digest.
func images(compose []byte) []string {
	var found []string
	for _, m := range pinnedImage.FindAllSubmatch(compose, -1) {
		if name := string(m[1]); !slices.Contains(found, name) {
			found = append(found, name)
		}
	}
	return found
}

func printRun(w io.Writer, r benchRun) {
	if r.Summary == nil {
		fmt.Fprintf(w, "Run %d invalid, no times: %s\n", r.Run, r.Reason)
		return
	}
	s := r.Summary
	fmt.Fprintf(w, "Run %d reconciled · %d answers · %.1f instructions a second\n", r.Run, len(r.Answers), s.PerSecond)
	kinds := []string{}
	for kind := range s.Kinds {
		kinds = append(kinds, kind)
	}
	slices.Sort(kinds)
	for _, kind := range kinds {
		k := s.Kinds[kind]
		fmt.Fprintf(w, "  %-9s %5d answers · median %8.1f ms · 95th %8.1f ms\n", kind, k.Count, k.Median, k.P95)
	}
	for _, l := range s.Lengths {
		fmt.Fprintf(w, "  game %d at %4d entries · reconcile %8.1f ms · statement %8.1f ms\n", l.Game, l.Entries, l.Reconcile, l.Statement)
	}
	if s.Growth > 0 {
		fmt.Fprintf(w, "  reconciliation at 1000 entries takes %.2f times as long as at 250\n", s.Growth)
	}
	if s.First != nil {
		fmt.Fprintf(w, "  median answer, first 100 %.1f ms, last 100 %.1f ms\n", *s.First, *s.Last)
	}
}

func runBench(ctx context.Context, workload, path, profile, source string) error {
	if os.Getenv("LATINUM_URL") != "" {
		return errors.New("the benchmark uses its own disposable installations only")
	}
	var p stressPlan
	var plan []byte
	var cases []string
	var err error
	switch workload {
	case "plain":
		p = plainPlan()
		if plan, err = json.Marshal(p); err != nil {
			return err
		}
	case "stress":
		if plan, err = stressTrace(ctx, path); err != nil {
			return err
		}
		if p, err = stressPlans(plan); err != nil {
			return err
		}
		cases = required
	default:
		return errors.New("expected WORKLOAD=plain or stress")
	}
	base := filepath.Clean("out/benchmark-" + workload + "-" + profile)
	open := func(name string) (*os.File, error) {
		return os.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	}
	out, err := open(base + ".json")
	if err != nil {
		return err
	}
	defer out.Close()
	report := map[string]any{
		"schema": "ferenginar.benchmark.v1", "workload": workload, "profile": profile,
		"ferenginar": source, "latinum": revision, "archiveSHA256": checksum,
		"planSHA256": fmt.Sprintf("%x", sha256.Sum256(plan)),
		"runner":     map[string]any{"os": runtime.GOOS, "arch": runtime.GOARCH, "processors": runtime.NumCPU(), "image": os.Getenv("ImageOS"), "imageVersion": os.Getenv("ImageVersion")},
	}
	runs := []benchRun{}
	var failed error
	for n := 1; n <= benchRuns && ctx.Err() == nil; n++ {
		var answers []answerTime
		var lengths []lengthTime
		// Each run needs its own log, which must confirm its own cleanup.
		err := func() error {
			log, err := open(fmt.Sprintf("%s-%d.install.log", base, n))
			if err != nil {
				return err
			}
			defer log.Close()
			return selectTarget(ctx, profile, len(p.Games), log, func(t target) error {
				report["pinnedImages"] = t.images
				clients, closeAll, err := connectAll(ctx, t, len(p.Games))
				if err != nil {
					return err
				}
				defer closeAll()
				answers, lengths, err = measure(ctx, p, clients, cases, io.Discard, time.Now)
				return err
			})
		}()
		r := record(n, answers, lengths, err)
		if err != nil {
			failed = errors.Join(failed, fmt.Errorf("run %d: %w", n, err))
		}
		runs = append(runs, r)
		printRun(os.Stdout, r)
	}
	report["runs"] = runs
	report["result"] = "reconciled"
	if failed == nil && len(runs) != benchRuns {
		failed = errors.New("interrupted before every run finished")
	}
	if failed != nil {
		report["result"] = "invalid"
	}
	enc := json.NewEncoder(out)
	return errors.Join(failed, enc.Encode(report), out.Sync())
}
