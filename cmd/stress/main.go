// Command stress writes and replays an offline stress market plan. It has no
// network or ledger client. See specs/stress.md.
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
	"github.com/tetratelabs/wazero/api"
)

const maxBytes = 8 << 20
const module = "target/wasm32-unknown-unknown/release/stress.wasm"

// The disposable Latinum installation pins this hourly limit per ledger.
const limit = 1_000_000_000_000

var revision = "unrecorded"

type config struct {
	Seed  uint64 `json:"seed,string"`
	Games uint32 `json:"games"`
	Steps uint32 `json:"steps"`
	Limit uint64 `json:"limit,string"`
}

func (c config) valid() bool {
	return c.Games >= 2 && c.Games <= 8 && c.Steps >= 1 && c.Steps <= 200 && c.Limit == limit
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
// each account registered so far. Skipped steps carry only a reason.
type row struct {
	Game    uint32      `json:"game"`
	Index   uint32      `json:"index"`
	Part    string      `json:"part"`
	Step    uint64      `json:"step,omitempty"`
	Kind    string      `json:"kind"`
	Case    string      `json:"case"`
	Expect  string      `json:"expect,omitempty"`
	Request string      `json:"request,omitempty"`
	From    uint64      `json:"from"`
	To      uint64      `json:"to"`
	Amount  string      `json:"amount,omitempty"`
	Pending string      `json:"pending,omitempty"`
	Journal uint64      `json:"journal,omitempty"`
	Refused uint64      `json:"refused,omitempty"`
	Codes   []string    `json:"codes,omitempty"`
	Totals  [][4]string `json:"totals,omitempty"`
}

var (
	parts   = []string{"opening", "tour", "step", "closing"}
	kinds   = []string{"skip", "ledger", "account", "transfer", "reserve", "post", "partial", "void"}
	expects = []string{"", "accepted", "conflict", "denied", "refused"}
	cases   = []string{"ledger", "account", "transfer", "hold", "capture", "reduced", "cancel", "repeat", "changed-amount", "second-resolution", "reduced-equal", "reduced-above", "missing-hold", "same-account", "too-wide", "widest", "over-limit", "other-token", "overspend", "overspend-hold", "refused-repeat", "refused-change", "no-funds", "zero-amount", "no-hold", "hold-too-small"}
	wide    = []string{"", "79228162514264337593543950337", "79228162514264337593543950336"}
	reasons = []string{"", "exceeds_credits", "pending_transfer_already_posted", "pending_transfer_already_voided"}
)

func digest(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }

func plan(ctx context.Context, c config, wasm, rules []byte) ([]byte, error) {
	if !c.valid() {
		return nil, errors.New("expected 2 to 8 games and 1 to 200 steps")
	}
	rt := wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfig().WithMemoryLimitPages(64).WithCloseOnContextDone(true))
	defer rt.Close(ctx)
	m, err := rt.Instantiate(ctx, wasm)
	if err != nil {
		return nil, err
	}
	start, field := m.ExportedFunction("start_stress"), m.ExportedFunction("stress_field")
	if start == nil || field == nil {
		return nil, errors.New("stress ABI unavailable")
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	if err := enc.Encode(header{"ferenginar.stress.v3", "stress", revision, digest(wasm), digest(rules), 7, c}); err != nil {
		return nil, err
	}
	for g := uint32(1); g <= c.Games; g++ {
		n, err := start.Call(ctx, c.Seed, uint64(g), uint64(c.Steps), c.Limit)
		if err != nil {
			return nil, err
		}
		if len(n) != 1 {
			return nil, errors.New("invalid stress plan")
		}
		// A 32-bit result shares its slot with the seed. Decode it first.
		count := api.DecodeU32(n[0])
		if count == 0 || count > 1024 {
			return nil, errors.New("invalid stress plan")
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
					bad = errors.New("invalid stress row")
					return ""
				}
				return names[v]
			}
			r := row{Game: g, Index: i, Part: name(0, parts), Step: get(1), Kind: name(2, kinds), Case: name(3, cases), Expect: name(4, expects)}
			if r.Kind != "skip" {
				r.Request = strconv.FormatUint(get(5), 10)
				r.From, r.To = get(6), get(7)
				r.Amount = name(9, wide)
				if a := get(8); a != 0 {
					r.Amount = strconv.FormatUint(a, 10)
				}
				if r.Kind == "post" || r.Kind == "void" || r.Kind == "partial" {
					r.Pending = strconv.FormatUint(get(10), 10)
				}
				r.Journal = get(12)
				r.Refused = get(13)
				if code := name(34, reasons); code != "" {
					r.Codes = []string{code}
				}
				accounts := get(11)
				if accounts > 5 || r.From > 4 || r.To > 4 {
					return nil, errors.New("invalid stress row")
				}
				for a := range accounts {
					var t [4]string
					for k := range t {
						t[k] = strconv.FormatUint(get(14+a*4+uint64(k)), 10)
					}
					r.Totals = append(r.Totals, t)
				}
			}
			if bad != nil {
				return nil, bad
			}
			if err := enc.Encode(r); err != nil {
				return nil, err
			}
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
		if slices.Index(cases, r.Case) < 0 {
			return errors.New("unknown case")
		}
		counts[r.Case]++
	}
	for _, c := range cases {
		if _, err := fmt.Fprintf(w, "%-18s %d\n", c, counts[c]); err != nil {
			return err
		}
	}
	return nil
}

func run() error {
	mode := flag.String("mode", "", "model or replay")
	seed := flag.Uint64("seed", 42, "unsigned seed")
	games := flag.Uint("games", 2, "number of games, 2 to 8")
	steps := flag.Uint("steps", 32, "seeded steps per game, 1 to 200")
	file := flag.String("file", "out/stress.jsonl", "local plan")
	emit := flag.Bool("emit", false, "write the exact replayed bytes for the connected runner")
	flag.Parse()
	if flag.NArg() != 0 || (*mode != "model" && *mode != "replay") || *emit && *mode != "replay" || os.Getenv("LATINUM_URL") != "" {
		return errors.New("only an explicit offline model or replay is supported")
	}
	if *games > 8 || *steps > 200 {
		return errors.New("run too large")
	}
	wasm, err := read(module)
	if err != nil {
		return err
	}
	rules, err := read("specs/stress.md")
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	var data []byte
	if *mode == "model" {
		if data, err = plan(ctx, config{*seed, uint32(*games), uint32(*steps), limit}, wasm, rules); err == nil {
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
