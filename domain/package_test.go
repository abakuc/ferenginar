package domain_test

import (
	"encoding/json"
	"io"
	"os"
	"testing"

	c "github.com/abakuc/latinum/domains/catalogue"
)

func TestMarket(t *testing.T) {
	raw, err := os.ReadFile("package.yaml")
	if err != nil {
		t.Fatal(err)
	}
	scope := c.Scope{Tenant: "sandbox", Ledger: 1}
	var r c.Registry
	b := c.Binding{Scope: scope, Name: "ferenginar", Version: "1.0.0", Digest: c.Digest(raw)}
	sel, err := r.Install(b, raw, true)
	if err != nil {
		t.Fatal(err)
	}
	var objects []c.Object
	for id, k := range map[string]string{"g": "game", "a": "player", "b": "player", "p": "property", "t": "title", "o": "obligation"} {
		objects = append(objects, c.Object{Scope: scope, ID: id, Kind: k, Fields: map[string]string{"reference": id}})
	}
	edges := []c.Edge{{From: "g", To: "a"}, {From: "g", To: "b"}, {From: "g", To: "p"}, {From: "p", To: "t"}, {From: "a", To: "t"}, {From: "a", To: "o"}, {From: "b", To: "o"}, {From: "p", To: "o"}}
	templates, err := r.Project(scope, sel, true, true, objects, edges)
	if err != nil || len(templates) != 2 {
		t.Fatalf("projection %v %v", templates, err)
	}
	want := map[string]string{"treasury": "game", "participant": "player"}
	for _, v := range templates {
		if want[v.Name] != v.Entity {
			t.Fatal(v)
		}
		delete(want, v.Name)
	}
	refuse := func(e []c.Edge) {
		t.Helper()
		if _, err := r.Project(scope, sel, true, true, objects, e); err == nil {
			t.Fatal("unexpected projection")
		}
	}
	refuse(append(edges, c.Edge{From: "b", To: "t"}))
	objects[0].Scope.Tenant = "other"
	refuse(edges)
	objects[0].Scope = scope
	objects[0].Fields = nil
	refuse(edges)
	objects[0].Fields = map[string]string{"reference": objects[0].ID}
	checkJournal(t)
	if err := r.Remove(scope, sel, true); err != nil {
		t.Fatal(err)
	}
	refuse(edges)
	checkJournal(t)
	archived, err := r.Export(scope, b, true)
	if err != nil || c.Digest(archived) != b.Digest {
		t.Fatal("missing original definition")
	}
}

// Reconstruct the first eight movements of seed 42 without interpreting
// site, action names, title ownership or account templates.
func checkJournal(t *testing.T) {
	t.Helper()
	f, err := os.Open("journal.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	dec := json.NewDecoder(f)
	var positions [5]int64
	for i := 0; i < 8; i++ {
		var transfer struct {
			Game, Index, From, To int
			Amount                int64 `json:"amount,string"`
		}
		if err := dec.Decode(&transfer); err != nil {
			t.Fatal(err)
		}
		if transfer.Game != 1 || transfer.Index != i || transfer.Amount <= 0 || transfer.Amount > 1000000000 {
			t.Fatal(transfer)
		}
		positions[transfer.From] -= transfer.Amount
		positions[transfer.To] += transfer.Amount
	}
	if dec.Decode(new(any)) != io.EOF || positions != [5]int64{-2800000000, 700000000, 700000000, 700000000, 700000000} {
		t.Fatal(positions)
	}
}
