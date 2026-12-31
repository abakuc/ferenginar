// Command money writes and replays an offline money lab plan. It has no network
// or ledger client. See specs/money.md.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"time"

	"github.com/tetratelabs/wazero"
)

const maxBytes = 8 << 20
const module = "target/wasm32-unknown-unknown/release/money.wasm"

// The disposable Latinum installation pins this hourly limit per ledger.
const limit = 1_000_000_000_000

var revision = "unrecorded"

// Length is the most stages of system reserve, or the periods of system modern.
type config struct {
	System string `json:"system"`
	Seed   uint64 `json:"seed,string"`
	Length uint32 `json:"length"`
	Limit  uint64 `json:"limit,string"`
}

func (c config) valid() bool {
	longest := map[string]uint32{"reserve": 300, "modern": 60}[c.System]
	return c.Length >= 1 && c.Length <= longest && c.Limit == limit
}

type header struct {
	Schema string `json:"schema"`
	Mode   string `json:"mode"`
	Source string `json:"source"`
	Engine string `json:"wasmSHA256"`
	Rules  string `json:"rulesSHA256"`
	Scale  int    `json:"scale"`
	Config config `json:"config"`
}

// Totals are posted debits and credits, then pending debits and credits, for
// each account registered so far. Skipped decisions carry only a reason.
type row struct {
	Game         uint32      `json:"game"`
	Index        uint32      `json:"index"`
	Part         string      `json:"part"`
	Step         uint64      `json:"step,omitempty"`
	Bank         string      `json:"bank"`
	Event        uint64      `json:"event,omitempty"`
	Kind         string      `json:"kind"`
	Case         string      `json:"case"`
	Expect       string      `json:"expect,omitempty"`
	Codes        []string    `json:"codes,omitempty"`
	Request      string      `json:"request,omitempty"`
	From         uint64      `json:"from"`
	To           uint64      `json:"to"`
	Amount       string      `json:"amount,omitempty"`
	SecondFrom   uint64      `json:"secondFrom,omitempty"`
	SecondTo     uint64      `json:"secondTo,omitempty"`
	SecondAmount string      `json:"secondAmount,omitempty"`
	Done         bool        `json:"done,omitempty"`
	Limited      bool        `json:"limited,omitempty"`
	Journal      uint64      `json:"journal,omitempty"`
	Refused      uint64      `json:"refused,omitempty"`
	Totals       [][4]string `json:"totals,omitempty"`
}

var (
	parts = []string{"opening", "stage", "period", "probe", "reverse"}
	kinds = []string{"skip", "ledger", "account", "transfer", "linked"}
	codes = []string{"", "exceeds_credits", "exceeds_debits", "linked_event_failed"}
	cases = []string{"ledger", "account", "purchase", "shares", "loan", "payment", "settle", "borrow", "interest", "repayment", "default", "sale", "call", "unfunded-payment", "overpayment", "excess-write-off", "excess-sale", "bank-failed", "declined", "no-payment", "no-interest", "no-repayment", "no-default"}
)

const accounts = 15

func digest(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }

func plan(ctx context.Context, c config, wasm, rules []byte) ([]byte, error) {
	if !c.valid() {
		return nil, errors.New("expected SYSTEM=reserve with 1 to 300 stages, or SYSTEM=modern with 1 to 60 periods")
	}
	rt := wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfig().WithMemoryLimitPages(64).WithCloseOnContextDone(true))
	defer rt.Close(ctx)
	m, err := rt.Instantiate(ctx, wasm)
	if err != nil {
		return nil, err
	}
	start, field := m.ExportedFunction("start_money"), m.ExportedFunction("money_field")
	if start == nil || field == nil {
		return nil, errors.New("money ABI unavailable")
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	if err := enc.Encode(header{"ferenginar.money.v1", "money", revision, digest(wasm), digest(rules), 7, c}); err != nil {
		return nil, err
	}
	system := uint64(slices.Index([]string{"reserve", "modern"}, c.System))
	n, err := start.Call(ctx, system, c.Seed, uint64(c.Length), c.Limit)
	if err != nil {
		return nil, err
	}
	if len(n) != 1 {
		return nil, errors.New("invalid money plan")
	}
	// A 32-bit result shares its slot with an argument. Decode it first.
	count := uint32(n[0])
	if count == 0 || count > 2048 {
		return nil, errors.New("the run does not fit one journal or the hourly limit")
	}
	for i := range count {
		var bad error
		get := func(f uint64) uint64 {
			v, err := field.Call(ctx, uint64(i), f)
			if err != nil || len(v) != 1 {
				bad = errors.Join(errors.New("missing field"), err)
				return 0
			}
			return v[0]
		}
		name := func(f uint64, names []string) string {
			v := get(f)
			if v >= uint64(len(names)) {
				bad = errors.New("invalid money row")
				return ""
			}
			return names[v]
		}
		r := row{Game: 1, Index: i, Part: name(0, parts), Step: get(1), Bank: name(2, []string{"a", "b"}), Event: get(3), Case: name(4, cases), Kind: name(5, kinds)}
		if r.Kind != "skip" {
			r.Expect = name(6, []string{"accepted", "refused"})
			r.Request = strconv.FormatUint(get(7), 10)
			r.From, r.To = get(8), get(9)
			if a := get(10); a != 0 {
				r.Amount = strconv.FormatUint(a, 10)
			}
			if r.Kind == "linked" {
				r.SecondFrom, r.SecondTo = get(11), get(12)
				r.SecondAmount = strconv.FormatUint(get(13), 10)
			}
			for _, f := range []uint64{14, 15} {
				if code := name(f, codes); code != "" {
					r.Codes = append(r.Codes, code)
				}
			}
			r.Journal, r.Refused = get(17), get(18)
			r.Done, r.Limited = get(19) == 1, get(20) == 1
			known := get(16)
			if known > accounts || max(r.From, r.To, r.SecondFrom, r.SecondTo) >= accounts {
				return nil, errors.New("invalid money row")
			}
			for a := range known {
				r.Totals = append(r.Totals, [4]string{strconv.FormatUint(get(21+a*2), 10), strconv.FormatUint(get(22+a*2), 10), "0", "0"})
			}
		}
		if bad != nil {
			return nil, bad
		}
		if err := enc.Encode(r); err != nil {
			return nil, err
		}
	}
	if buf.Len() > maxBytes {
		return nil, errors.New("plan size limit")
	}
	return buf.Bytes(), nil
}

// Replay derives the whole plan again and requires identical bytes.
func replay(ctx context.Context, data, wasm, rules []byte) error {
	line, _, ok := bytes.Cut(data, []byte{'\n'})
	var h header
	if !ok || len(line) > 2048 || json.Unmarshal(line, &h) != nil {
		return errors.New("invalid plan header")
	}
	want, err := plan(ctx, h.Config, wasm, rules)
	if err != nil {
		return err
	}
	if !bytes.Equal(want, data) {
		return errors.New("plan mismatch")
	}
	return nil
}

func read(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if len(b) > maxBytes {
		return nil, errors.New("input size limit")
	}
	return b, err
}

func save(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err = errors.Join(err, f.Close()); err != nil {
		_ = os.Remove(path)
	}
	return err
}

func summary(w io.Writer, data []byte) error {
	counts := map[string]int{}
	d := json.NewDecoder(bytes.NewReader(data))
	var h header
	if err := d.Decode(&h); err != nil {
		return err
	}
	for {
		var r row
		if err := d.Decode(&r); err == io.EOF {
			break
		} else if err != nil {
			return err
		}
		counts[r.Case]++
	}
	for _, c := range cases {
		if counts[c] > 0 {
			if _, err := fmt.Fprintf(w, "%-18s %d\n", c, counts[c]); err != nil {
				return err
			}
		}
	}
	return nil
}

func run() error {
	mode := flag.String("mode", "", "model or replay")
	system := flag.String("system", "reserve", "reserve or modern")
	seed := flag.Uint64("seed", 42, "unsigned seed, used by system modern")
	length := flag.Uint("length", 20, "most stages of reserve, 1 to 300, or periods of modern, 1 to 60")
	file := flag.String("file", "out/money.jsonl", "local plan")
	emit := flag.Bool("emit", false, "write the exact replayed bytes for the connected runner")
	flag.Parse()
	if flag.NArg() != 0 || (*mode != "model" && *mode != "replay") || *emit && *mode != "replay" || os.Getenv("LATINUM_URL") != "" {
		return errors.New("only an explicit offline model or replay is supported")
	}
	if *length > 300 {
		return errors.New("run too long")
	}
	wasm, err := read(module)
	if err != nil {
		return err
	}
	rules, err := read("specs/money.md")
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	var data []byte
	if *mode == "model" {
		if data, err = plan(ctx, config{*system, *seed, uint32(*length), limit}, wasm, rules); err == nil {
			err = save(*file, data)
		}
	} else if data, err = read(*file); err == nil {
		err = replay(ctx, data, wasm, rules)
	}
	if err != nil {
		return err
	}
	if *emit {
		_, err = os.Stdout.Write(data)
		return err
	}
	if err = summary(os.Stdout, data); err != nil {
		return err
	}
	fmt.Printf("%s · %s · %d bytes · sha256 %s\nPlan only. No ledger was contacted.\n", *mode, *file, len(data), digest(data))
	return nil
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
