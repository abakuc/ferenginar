// Command connect rechecks a frozen model and submits only public instructions.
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
	"slices"
	"strconv"

	c "github.com/abakuc/latinum/domains/catalogue"
	l "github.com/abakuc/latinum/sdk/go/latinum"
)

type game struct {
	ID        int
	Ledger    uint32
	Terms     []l.Instruction
	Positions [5]string
	Owners    [4]int
}
type event struct {
	Game, Index, From, To int
	Kind, Amount          string
}

func account(n int) string { return "account-" + strconv.Itoa(n) }
func plans(trace []byte) ([]game, error) {
	d := json.NewDecoder(bytes.NewReader(trace))
	var h struct {
		Mode   string
		Scale  int
		Config struct {
			Seed         string
			Games, Turns int
		}
	}
	if d.Decode(&h) != nil || h.Mode != "model" || h.Scale != 7 || h.Config.Games < 1 || h.Config.Games > 64 || h.Config.Turns < 1 || h.Config.Turns > 10000 {
		return nil, errors.New("bad model scope")
	}
	var out []game
	for i := 1; i <= h.Config.Games; i++ {
		hash := sha256.Sum256([]byte("ferenginar/1/" + h.Config.Seed + "/" + strconv.Itoa(i)))
		prefix := fmt.Sprintf("%x-", hash[:16])
		g := game{ID: i, Ledger: uint32(80000 + i)}
		add := func(v l.Instruction) {
			v.Ledger = g.Ledger
			v.Request = prefix + v.Request
			g.Terms = append(g.Terms, v)
		}
		add(l.Instruction{Kind: "ledger", Request: "ledger", Asset: "LAT"})
		for n := 0; n <= 4; n++ {
			side := "credit"
			if n == 0 {
				side = "debit"
			}
			add(l.Instruction{Kind: "account", Request: account(n), Normal: side, Account: account(n)})
		}
		for k := 0; k < h.Config.Turns+4; k++ {
			var e event
			if d.Decode(&e) != nil || e.Game != i || e.Index != k || e.From < 0 || e.From > 4 || e.To < 0 || e.To > 4 {
				return nil, errors.New("invalid event scope")
			}
			id := "effect-" + strconv.Itoa(k)
			v := l.Instruction{Kind: "transfer", Request: id, Debit: account(e.From), Credit: account(e.To), Amount: e.Amount}
			switch e.Kind {
			case "issue", "rent":
				add(v)
			case "purchase":
				v.Kind = "reserve"
				add(v)
				add(l.Instruction{Kind: "post", Request: "post-" + strconv.Itoa(k), Pending: prefix + id})
			case "stay", "decline":
				if e.Amount != "0" {
					return nil, errors.New("unexpected payment")
				}
			default:
				return nil, errors.New("unsupported event")
			}
		}
		var s struct {
			Game      int
			Positions [5]string
			Owners    [4]int
		}
		if d.Decode(&s) != nil || s.Game != i || len(g.Terms) > 1024 {
			return nil, errors.New("invalid summary or over 1024 instructions in a game")
		}
		g.Positions = s.Positions
		g.Owners = s.Owners
		out = append(out, g)
	}
	if d.Decode(new(any)) != io.EOF {
		return nil, errors.New("trailing data")
	}
	return out, nil
}

type ledger interface {
	Submit(context.Context, l.Instruction) error
	Statement(context.Context, uint32, int, int) (l.Page, error)
	Reconcile(context.Context, uint32) (l.Snapshot, error)
}

func execute(ctx context.Context, client ledger, g game, tenant string, raw []byte, log *json.Encoder) error {
	scope := c.Scope{Tenant: tenant, Ledger: g.Ledger}
	var registry c.Registry
	binding := c.Binding{Scope: scope, Name: "ferenginar", Version: "1.0.0", Digest: c.Digest(raw)}
	selection, err := registry.Install(binding, raw, true)
	if err != nil {
		return err
	}
	var objects []c.Object
	var edges []c.Edge
	add := func(id, kind string) {
		objects = append(objects, c.Object{Scope: scope, ID: id, Kind: kind, Fields: map[string]string{"reference": id}})
	}
	add("game", "game")
	for n, owner := range g.Owners {
		player := fmt.Sprintf("player-%d", n+1)
		site := fmt.Sprintf("site-%d", n+1)
		add(player, "player")
		add(site, "property")
		edges = append(edges, c.Edge{From: "game", To: player}, c.Edge{From: "game", To: site})
		if owner != 0 {
			title := fmt.Sprintf("title-%d", n+1)
			add(title, "title")
			edges = append(edges, c.Edge{From: site, To: title}, c.Edge{From: fmt.Sprintf("player-%d", owner), To: title})
		}
	}
	templates, err := registry.Project(scope, selection, true, true, objects, edges)
	if err != nil || !slices.Equal(templates, []c.Template{{Name: "treasury", Entity: "game"}, {Name: "participant", Entity: "player"}}) {
		return errors.New("invalid account templates")
	}
	for _, v := range g.Terms {
		if err := log.Encode(map[string]any{"game": g.ID, "intent": v, "package": binding.Digest}); err != nil {
			return err
		}
		if err := client.Submit(ctx, v); err != nil {
			if errors.Is(err, l.ErrUnknown) {
				_, check := client.Reconcile(ctx, g.Ledger)
				return fmt.Errorf("%s: %w (reconciliation: %v)", v.Request, err, check)
			}
			return fmt.Errorf("%s: %w", v.Request, err)
		}
		if err := log.Encode(map[string]string{"receipt": v.Request}); err != nil {
			return err
		}
	}
	if err := registry.Remove(scope, selection, true); err != nil {
		return err
	}
	if _, err := registry.Project(scope, selection, true, true, objects, edges); err == nil {
		return errors.New("stale projection")
	}
	var actual []l.Instruction
	for offset, end := 0, 0; ; {
		page, err := client.Statement(ctx, g.Ledger, offset, end)
		if err != nil {
			return err
		}
		actual = append(actual, page.Entries...)
		if page.Next == page.End {
			break
		}
		if page.Next <= offset || page.End > 1024 {
			return errors.New("invalid statement cursor")
		}
		offset, end = page.Next, page.End
	}
	if !slices.Equal(actual, g.Terms) {
		return errors.New("journal terms mismatch after package removal")
	}
	s, err := client.Reconcile(ctx, g.Ledger)
	if err != nil {
		return err
	}
	if s.Status != "matched" || s.Definition.Ledger != g.Ledger || s.Definition.Asset != "LAT" || s.Definition.Scale != 7 || len(s.Accounts) != 5 {
		return errors.New("unexpected financial scope")
	}
	for i, a := range s.Accounts {
		debit, ok := new(big.Int).SetString(a.DebitsPosted, 10)
		credit, valid := new(big.Int).SetString(a.CreditsPosted, 10)
		if !ok || !valid || a.Account != account(i) || a.Normal != g.Terms[i+1].Normal || a.DebitsPending != "0" || a.CreditsPending != "0" || credit.Sub(credit, debit).String() != g.Positions[i] {
			return errors.New("financial position mismatch")
		}
	}
	return log.Encode(map[string]any{"game": g.ID, "matched": len(actual), "positions": g.Positions, "packageRemoved": true})
}
func readTokens(path string, i int) (string, error) {
	b, err := os.ReadFile(path)
	var tokens []string
	if err != nil || json.Unmarshal(b, &tokens) != nil || i >= len(tokens) || tokens[i] == "" {
		return "", l.ErrDenied
	}
	return tokens[i], nil
}
