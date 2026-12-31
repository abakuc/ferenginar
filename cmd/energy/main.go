// Command energy produces a compared, offline EV-01 plan. No ledger access.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"reflect"
	"strconv"
	"time"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
)

type reading struct {
	ID       string
	Sequence int
	At, Wh   string
}
type fixture struct {
	Scenario                   string
	Revision                   int
	Session, Register, Vehicle string
	Assignment                 struct {
		Revision      int
		Eligible      *bool
		Driver, Fleet string
	}
	Tariff struct {
		Revision int
		Rate     string `json:"gbp7_per_kwh"`
	}
	Observations []reading
	Order        []string `json:"delivery_order"`
	Faults       []string
	Expected     struct {
		Postings []posting
		Pending  map[string]string
		Sends    int    `json:"credit_sends"`
		Restart  string `json:"after_restart"`
		Final    string `json:"after_exact_readback"`
	}
}
type posting struct {
	Purpose string `json:"purpose"`
	Asset   string `json:"asset"`
	Scale   int    `json:"scale"`
	Debit   string `json:"debit"`
	Credit  string `json:"credit"`
	Amount  string `json:"amount"`
}
type trace struct {
	Scenario     string    `json:"scenario"`
	Session      string    `json:"session"`
	Evidence     string    `json:"evidence"`
	Postings     []posting `json:"postings"`
	CreditStatus string    `json:"creditStatus"`
}

var invalid = errors.New("invalid or conflicting EV-01 evidence")

func whole(s string) (uint64, bool) {
	v, err := strconv.ParseUint(s, 10, 64)
	return v, err == nil && strconv.FormatUint(v, 10) == s
}

func simulate(ctx context.Context, m api.Module, f fixture) (trace, error) {
	if f.Scenario != "EV-01" || f.Revision != 1 || f.Session != "session-1" || f.Vehicle != "vehicle-1" || f.Register != "connector-1-import" {
		return trace{}, invalid
	}
	unique := map[string]reading{}
	for _, r := range f.Observations {
		if old, ok := unique[r.ID]; ok && r != old {
			return trace{}, invalid
		}
		unique[r.ID] = r
	}
	seen := map[string]bool{}
	var ordered []reading
	for _, id := range f.Order {
		r, ok := unique[id]
		if !ok {
			return trace{}, invalid
		}
		if !seen[id] {
			ordered = append(ordered, r)
			seen[id] = true
		}
	}
	if len(unique) != 2 || len(ordered) != 2 {
		return trace{}, invalid
	}
	a, b := ordered[0], ordered[1]
	t, e := time.Parse(time.RFC3339, a.At)
	u, h := time.Parse(time.RFC3339, b.At)
	start, ok := whole(a.Wh)
	end, valid := whole(b.Wh)
	if !ok || !valid || a.ID != "open" || b.ID != "close" || a.Sequence != 1 || b.Sequence != 2 || e != nil || h != nil || !t.Before(u) {
		return trace{}, invalid
	}
	// Hash only admitted source facts. Replay delivery and fault injection are separate.
	facts, _ := json.Marshal([]any{f.Scenario, f.Revision, f.Session, f.Register, f.Vehicle, f.Assignment, f.Tariff, ordered})
	out := trace{f.Scenario, f.Session, fmt.Sprintf("%x", sha256.Sum256(facts)), []posting{}, "unresolved"}
	call := func(name string, args ...uint64) (uint64, error) {
		fn := m.ExportedFunction(name)
		if fn == nil {
			return 0, invalid
		}
		v, err := fn.Call(ctx, args...)
		if err != nil || len(v) != 1 {
			return 0, invalid
		}
		return v[0], nil
	}
	kwh, err := call("delivery", start, end)
	if err != nil || kwh == math.MaxUint64 {
		return trace{}, invalid
	}
	if kwh == 0 {
		out.CreditStatus = "zero"
		return out, nil
	}
	out.Postings = append(out.Postings, posting{"delivery", "KWH", 7, "connector-supply", "vehicle-consumption", strconv.FormatUint(kwh, 10)})
	eligible := uint64(2)
	if f.Assignment.Revision == 1 && f.Assignment.Driver == "driver-1" && f.Assignment.Fleet == "fleet-1" && f.Assignment.Eligible != nil {
		eligible = 0
		if *f.Assignment.Eligible {
			eligible = 1
		}
	}
	rate, ok := whole(f.Tariff.Rate)
	if !ok || f.Tariff.Revision != 1 {
		rate = 0
	}
	gbp, err := call("credit", start, end, rate, eligible)
	if err != nil {
		return trace{}, err
	}
	switch gbp {
	case math.MaxUint64:
	case 0:
		out.CreditStatus = "excluded"
	default:
		out.CreditStatus = "conditional"
		out.Postings = append(out.Postings, posting{"credit", "GBP", 7, "fleet-expense", "driver-payable", strconv.FormatUint(gbp, 10)})
	}
	return out, nil
}

func compare(raw, wasm []byte) (trace, error) {
	var f fixture
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&f) != nil || d.Decode(new(any)) != io.EOF {
		return trace{}, invalid
	}
	// EV-01 fixes the downstream test schedule. It cannot choose economic terms.
	if !reflect.DeepEqual(f.Faults, []string{"lose_credit_reply_after_commit", "restart_host"}) ||
		!reflect.DeepEqual(f.Expected.Pending, map[string]string{"KWH": "0", "GBP": "0"}) ||
		f.Expected.Sends != 1 || f.Expected.Restart != "lookup_original_credit" || f.Expected.Final != "reconciled" {
		return trace{}, invalid
	}
	ctx := context.Background()
	rt := wazero.NewRuntime(ctx)
	defer rt.Close(ctx)
	var out trace
	for i := 0; i < 2; i++ {
		m, err := rt.Instantiate(ctx, wasm)
		if err != nil {
			return trace{}, err
		}
		next, err := simulate(ctx, m, f)
		m.Close(ctx)
		if err != nil {
			return trace{}, err
		}
		if !reflect.DeepEqual(next.Postings, f.Expected.Postings) || (i == 1 && !reflect.DeepEqual(out, next)) {
			return trace{}, errors.New("EV-01 comparison failed")
		}
		out = next
	}
	return out, nil
}
func execute() error {
	data, err := os.ReadFile("specs/ev-01.json")
	if err != nil {
		return err
	}
	wasm, err := os.ReadFile("target/wasm32-unknown-unknown/release/energy.wasm")
	if err != nil {
		return err
	}
	out, err := compare(data, wasm)
	if err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(out)
}
func main() {
	if err := execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
