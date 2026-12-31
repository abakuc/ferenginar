// The money lab adds checks 6 to 10 to the stress comparison. They use only
// the balances Latinum returns and the terms that were sent. See specs/money.md.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"slices"

	l "github.com/abakuc/latinum/sdk/go/latinum"
)

// The central bank's book comes first, then five accounts for each bank.
var moneyAccounts = []named{
	{"central-securities", "debit"}, {"central-lending-a", "debit"}, {"central-lending-b", "debit"}, {"central-due-a", "credit"}, {"central-due-b", "credit"},
	{"a-reserves", "debit"}, {"a-loans", "debit"}, {"a-deposits", "credit"}, {"a-borrowing", "credit"}, {"a-equity", "credit"},
	{"b-reserves", "debit"}, {"b-loans", "debit"}, {"b-deposits", "credit"}, {"b-borrowing", "credit"}, {"b-equity", "credit"},
}

var moneyWeaknesses = []string{
	"M1 demand, repayment and default are random draws and do not react to rates or prices",
	"M2 no prices, output, wages, government or trade",
	"M3 an event across books can take two instructions, and books may disagree between them",
	"M4 only system one has published answers",
	"M5 bank failure and borrowed reserves are rare, and no bank borrows within 12 periods",
}

// Whole dollars of deposits after a stage, from Modern Money Mechanics.
var booklet = map[int]int64{0: 10000, 1: 19000, 2: 27100, 3: 34390, 10: 68619, 20: 89058}

func moneyPlans(trace []byte) (stressPlan, error) {
	d := json.NewDecoder(bytes.NewReader(trace))
	var h struct {
		Schema, Mode string
		Scale        int
		Config       struct {
			System, Seed, Limit string
			Length              int
		}
	}
	if d.Decode(&h) != nil || h.Schema != "ferenginar.money.v1" || h.Mode != "money" || h.Scale != 7 || h.Config.Limit != stressLimit || h.Config.System != "reserve" && h.Config.System != "modern" || h.Config.Length < 1 || h.Config.Length > 300 {
		return stressPlan{}, errors.New("bad money scope")
	}
	return stressPlan{Seed: h.Config.Seed, Steps: h.Config.Length, System: h.Config.System, Games: make([][]stressRow, 1)}.read(d)
}

// moneyRequired lists cases every plan of a system contains.
func moneyRequired(p stressPlan) []string {
	probes := []string{"purchase", "loan", "unfunded-payment", "overpayment", "excess-write-off", "excess-sale"}
	if p.System == "reserve" {
		return append(probes, "payment", "settle", "sale", "call")
	}
	return append(probes, "shares", "interest")
}

// created is the sign of each event's effect on total deposits.
var created = map[string]int64{"purchase": 1, "loan": 1, "sale": -1, "call": -1, "shares": -1, "interest": -1, "repayment": -1}

// moneyBooks returns the checks made when an event ends.
func moneyBooks(p stressPlan, log *json.Encoder) func(stressRow, []l.Balance) ([]int, string, error) {
	before, change := new(big.Int), new(big.Int)
	return func(r stressRow, accounts []l.Balance) ([]int, string, error) {
		if r.Expect == "accepted" && created[r.Case] != 0 {
			amount, ok := new(big.Int).SetString(r.Amount, 10)
			if !ok {
				return nil, "", errors.New("unreadable plan amount")
			}
			change.Add(change, amount.Mul(amount, big.NewInt(created[r.Case])))
		}
		if !r.Done || len(accounts) != len(moneyAccounts) {
			return nil, "", nil
		}
		at := map[string]*big.Int{}
		for _, a := range accounts {
			debits, ok := new(big.Int).SetString(a.DebitsPosted, 10)
			credits, valid := new(big.Int).SetString(a.CreditsPosted, 10)
			if !ok || !valid {
				return nil, "", inconclusive("books", errors.New("unreadable balance"))
			}
			if a.Normal == "credit" {
				debits, credits = credits, debits
			}
			at[a.Account] = debits.Sub(debits, credits)
		}
		sum := func(names ...string) *big.Int {
			total := new(big.Int)
			for _, n := range names {
				total.Add(total, at[n])
			}
			return total
		}
		var failed []int
		var detail string
		same := func(check int, what string, a, b *big.Int) {
			if a.Cmp(b) != 0 {
				if !slices.Contains(failed, check) {
					failed = append(failed, check)
				}
				detail += fmt.Sprintf("[%d] %s: %s and %s ", check, what, a, b)
			}
		}
		for _, b := range []string{"a", "b"} {
			same(6, "reserves of bank "+b, sum(b+"-reserves"), sum("central-due-"+b))
			same(6, "borrowing of bank "+b, sum(b+"-borrowing"), sum("central-lending-"+b))
		}
		for _, b := range []string{"a", "b"} {
			same(7, "balance sheet of bank "+b, sum(b+"-reserves", b+"-loans"), sum(b+"-deposits", b+"-borrowing", b+"-equity"))
		}
		same(7, "balance sheet of the central bank", sum("central-securities", "central-lending-a", "central-lending-b"), sum("central-due-a", "central-due-b"))
		deposits := sum("a-deposits", "b-deposits")
		same(8, "change in deposits", new(big.Int).Sub(deposits, before), change)
		if want, ok := booklet[r.Step]; ok && p.System == "reserve" && (r.Case == "purchase" || r.Case == "settle") {
			// Round to the nearest dollar, as the booklet does.
			dollars := new(big.Int).Add(deposits, big.NewInt(500000))
			same(10, fmt.Sprintf("booklet after stage %d", r.Step), dollars.Div(dollars, big.NewInt(1000000)), big.NewInt(want))
		}
		before, change = deposits, new(big.Int)
		return failed, detail, log.Encode(map[string]any{
			"event": r.Event, "case": r.Case, "part": r.Part, "step": r.Step, "bank": r.Bank, "limited": r.Limited,
			"deposits": deposits.String(), "loans": sum("a-loans", "b-loans").String(), "reserves": sum("a-reserves", "b-reserves").String(),
			"borrowing": sum("a-borrowing", "b-borrowing").String(), "equity": sum("a-equity", "b-equity").String()})
	}
}

func completePlans(trace []byte) (stressPlan, error) {
	p, err := moneyPlans(trace)
	if err == nil && (p.System != "reserve" || p.Steps != 300) {
		err = errors.New("only a complete reserve plan is checked at intervals")
	}
	return p, err
}

// completeSample checks every row up to stage 20, then the end of every 25th
// stage and the last event. The complete comparison at the end always runs.
func completeSample(p stressPlan) func(stressRow) bool {
	rows := p.Games[0]
	last := 0
	ends := map[int]bool{}
	for i, r := range rows {
		if r.Done && r.Expect == "accepted" {
			last = i
			// Stages of the reverse half are counted on their own.
			if i+1 == len(rows) || rows[i+1].Step != r.Step || rows[i+1].Part != r.Part {
				ends[i] = r.Step%25 == 0
			}
		}
	}
	return func(r stressRow) bool {
		return r.Part == "opening" || r.Step <= 20 || ends[r.Index] || r.Index == last || r.Expect != "accepted"
	}
}
