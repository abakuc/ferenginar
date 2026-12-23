// The Go host records the Rust decisions. It has no network or ledger client.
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
	"os/exec"
	"strconv"
	"time"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
)

const maxBytes = 24 << 20
const module = "target/wasm32-unknown-unknown/release/ferenginar.wasm"

var revision = "unrecorded"

type Config struct {
	Seed  uint64 `json:"seed,string"`
	Games uint32 `json:"games"`
	Turns uint32 `json:"turns"`
}

func (c Config) valid() bool {
	return c.Games > 0 && c.Games <= 64 && c.Turns > 0 && c.Turns <= 10000 && c.Turns*c.Games <= 100000
}

type Header struct {
	Schema string `json:"schema"`
	Mode   string `json:"mode"`
	Source string `json:"source"`
	Engine string `json:"wasmSHA256"`
	Rules  string `json:"rulesSHA256"`
	Scale  int    `json:"scale"`
	Config Config `json:"config"`
}
type Event struct {
	Game   uint32 `json:"game"`
	Index  uint32 `json:"index"`
	Kind   string `json:"kind"`
	Site   uint8  `json:"site"`
	From   uint8  `json:"from"`
	To     uint8  `json:"to"`
	Amount string `json:"amount"`
}
type Summary struct {
	Game      uint32    `json:"game"`
	Positions [5]string `json:"positions"`
	Owners    [4]uint8  `json:"owners"`
}
type engine struct{ start, next api.Function }

func load(ctx context.Context, r wazero.Runtime, wasm []byte) (engine, error) {
	m, err := r.Instantiate(ctx, wasm)
	if err != nil {
		return engine{}, err
	}
	e := engine{m.ExportedFunction("start_game"), m.ExportedFunction("next_event")}
	if e.start == nil || e.next == nil {
		return engine{}, errors.New("market ABI unavailable")
	}
	return e, nil
}
func digest(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }
func simulate(ctx context.Context, c Config, wasm, rules []byte) ([]byte, error) {
	if !c.valid() {
		return nil, errors.New("invalid simulation bounds")
	}
	runtime := wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfig().WithMemoryLimitPages(64).WithCloseOnContextDone(true))
	defer runtime.Close(ctx)
	e, err := load(ctx, runtime, wasm)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	if err := enc.Encode(Header{"ferenginar.market.v1", "model", revision, digest(wasm), digest(rules), 7, c}); err != nil {
		return nil, err
	}
	kinds := [...]string{"", "issue", "purchase", "rent", "stay", "decline"}
	for g := uint32(1); g <= c.Games; g++ {
		if _, err := e.start.Call(ctx, c.Seed, uint64(g)); err != nil {
			return nil, err
		}
		var positions [5]int64
		summary := Summary{Game: g}
		for i := uint32(0); i < c.Turns+4; i++ {
			result, err := e.next.Call(ctx, uint64(i))
			if err != nil {
				return nil, err
			}
			if len(result) != 1 {
				return nil, errors.New("missing event")
			}
			w := result[0]
			kind, site, from, to := uint8(w>>24), uint8(w>>16), uint8(w>>8), uint8(w)
			amount := int64(w >> 32)
			if kind == 0 || int(kind) >= len(kinds) || from > 4 || to > 4 || site > 4 || (i < 4) != (kind == 1) || (site == 0) != (kind == 1) || (amount > 0) != (kind <= 3) {
				return nil, errors.New("invalid market event")
			}
			if kind == 2 {
				if summary.Owners[site-1] != 0 {
					return nil, errors.New("duplicate purchase")
				}
				summary.Owners[site-1] = from
			}
			positions[from] -= amount
			positions[to] += amount
			if from != 0 && positions[from] < 0 {
				return nil, errors.New("negative participant position")
			}
			if err := enc.Encode(Event{g, i, kinds[kind], site, from, to, strconv.FormatInt(amount, 10)}); err != nil {
				return nil, err
			}
		}
		for i, n := range positions {
			summary.Positions[i] = strconv.FormatInt(n, 10)
		}
		if err := enc.Encode(summary); err != nil {
			return nil, err
		}
	}
	if buf.Len() > maxBytes {
		return nil, errors.New("trace size limit")
	}
	return buf.Bytes(), nil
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
func replay(ctx context.Context, data, wasm, rules []byte) error {
	return compareTrace(ctx, data, wasm, rules, false)
}

func compareTrace(ctx context.Context, data, wasm, rules []byte, report bool) error {
	line, _, ok := bytes.Cut(data, []byte{'\n'})
	var h Header
	if !ok || len(line) > 2048 || json.Unmarshal(line, &h) != nil {
		return errors.New("invalid trace header")
	}
	expected, err := simulate(ctx, h.Config, wasm, rules)
	if err != nil {
		return err
	}
	// Reports can span source revisions. Still require canonical header bytes,
	// matching rules, engine, every event and all terminal positions.
	if report {
		header, _, _ := bytes.Cut(expected, []byte{10})
		var current Header
		if err := json.Unmarshal(header, &current); err != nil {
			return err
		}
		current.Source = h.Source
		recorded, err := json.Marshal(current)
		if err != nil {
			return err
		}
		expected = append(recorded, expected[len(header):]...)
	}
	if !bytes.Equal(expected, data) {
		return errors.New("trace mismatch")
	}
	return nil
}
func save(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	closeErr := f.Close()
	if err != nil || closeErr != nil {
		_ = os.Remove(path)
		return errors.Join(err, closeErr)
	}
	return nil
}
func run() error {
	prepare := flag.Bool("prepare", false, "identify a model trace as input for a separate connected comparison")
	tui := flag.Bool("tui", false, "explore a compared report in a terminal")
	compared := flag.Bool("compared-jsonl", false, "write the exact compared report bytes for the viewer")
	human := flag.Bool("human", false, "show activity, final positions and site owners")
	mode := flag.String("mode", "", "model, replay or report")
	seed := flag.Uint64("seed", 42, "unsigned seed")
	games := flag.Uint("games", 1, "number of games")
	turns := flag.Uint("turns", 32, "turns per game")
	file := flag.String("file", "out/market.jsonl", "local transcript")
	flag.Parse()
	if *prepare && *mode != "model" {
		return errors.New("prepare requires model mode")
	}
	if *compared && (*mode != "report" || *human || *tui) {
		return errors.New("--compared-jsonl requires plain report mode")
	}
	if *tui && (*mode != "report" || *human) {
		return errors.New("--tui requires report mode without --human")
	}
	if flag.NArg() != 0 || (*mode != "model" && *mode != "replay" && *mode != "report") || os.Getenv("LATINUM_URL") != "" {
		return errors.New("only explicit offline model, replay and report are supported")
	}
	wasm, err := read(module)
	if err != nil {
		return err
	}
	rules, err := read("specs/market.md")
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	var data []byte
	if *mode == "replay" || *mode == "report" {
		data, err = read(*file)
		if err == nil {
			if *mode == "report" {
				err = compareTrace(ctx, data, wasm, rules, true)
			} else {
				err = replay(ctx, data, wasm, rules)
			}
		}
	} else {
		if *games > 64 || *turns > 10000 {
			return errors.New("run too large")
		}
		data, err = simulate(ctx, Config{*seed, uint32(*games), uint32(*turns)}, wasm, rules)
		if err == nil {
			err = save(*file, data)
		}
	}
	if err != nil {
		return err
	}
	if *compared {
		_, err = os.Stdout.Write(data)
		return err
	}
	if *tui {
		viewer := exec.Command("./explorer/target/debug/market-explorer", "--trace", *file)
		viewer.Stdin = bytes.NewReader(data)
		viewer.Stdout = os.Stdout
		viewer.Stderr = os.Stderr
		return viewer.Run()
	}
	if *mode == "report" {
		fmt.Println("Report only · Source revision excluded from comparison")
	}
	if *human || *mode == "report" {
		if err := humanSummary(os.Stdout, data); err != nil {
			return err
		}
	}
	if *prepare {
		fmt.Printf("Prepared model trace %s · sha256 %s. Awaiting ledger comparison.\n", *file, digest(data))
		return nil
	}
	fmt.Printf("%s · %s · %d bytes · sha256 %s\nModel only. No ledger connection or independent qualification.\n", *mode, *file, len(data), digest(data))
	return nil
}
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
