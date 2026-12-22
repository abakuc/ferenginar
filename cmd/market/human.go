package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"text/tabwriter"
)

// Format signed scale-seven positions without rounding or negating MinInt64.
func units(n int64) string {
	digits := strconv.FormatInt(n, 10)
	sign := ""
	if digits[0] == '-' {
		sign = "-"
		digits = digits[1:]
	}
	if len(digits) < 8 {
		digits = strings.Repeat("0", 8-len(digits)) + digits
	}
	split := len(digits) - 7
	return sign + digits[:split] + strings.TrimRight("."+digits[split:], "0.")
}

// Input is always generated locally or compared with a fresh run first.
func humanSummary(out io.Writer, data []byte) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	var h Header
	if err := dec.Decode(&h); err != nil {
		return err
	}
	var buf bytes.Buffer
	fmt.Fprintf(&buf, "FERENGINAR   /   Offline model\nSeed %d   ·   Games %d   ·   Turns per game %d\n\n", h.Config.Seed, h.Config.Games, h.Config.Turns)
	table := tabwriter.NewWriter(&buf, 0, 0, 3, ' ', tabwriter.AlignRight)
	fmt.Fprintln(table, "Game\tPurchases\tRent payments\tStays\tDeclined\t")
	var summaries []Summary
	for g := uint32(1); g <= h.Config.Games; g++ {
		counts := map[string]int{}
		for i := uint32(0); i < h.Config.Turns+4; i++ {
			var ev Event
			if err := dec.Decode(&ev); err != nil {
				return err
			}
			counts[ev.Kind]++
		}
		fmt.Fprintf(table, "%d\t%d\t%d\t%d\t%d\t\n", g, counts["purchase"], counts["rent"], counts["stay"], counts["decline"])
		var s Summary
		if err := dec.Decode(&s); err != nil {
			return err
		}
		summaries = append(summaries, s)
	}
	table.Flush()
	fmt.Fprintln(&buf, "\nFinal positions   ·   Synthetic units (scale 7)")
	fmt.Fprintln(table, "Game\tTreasury\tP1\tP2\tP3\tP4\tNet\t")
	for _, s := range summaries {
		fmt.Fprintf(table, "%d\t", s.Game)
		var net int64
		for _, p := range s.Positions {
			n, err := strconv.ParseInt(p, 10, 64)
			if err != nil {
				return err
			}
			net += n
			fmt.Fprintf(table, "%s\t", units(n))
		}
		fmt.Fprintf(table, "%s\t\n", units(net))
	}
	table.Flush()
	fmt.Fprintln(&buf, "\nSite owners   ·   P1–P4 are players")
	fmt.Fprintln(table, "Game\tSite 1\tSite 2\tSite 3\tSite 4\t")
	for _, s := range summaries {
		fmt.Fprintf(table, "%d\t", s.Game)
		for _, owner := range s.Owners {
			if owner == 0 {
				fmt.Fprint(table, "Unowned\t")
			} else {
				fmt.Fprintf(table, "P%d\t", owner)
			}
		}
		fmt.Fprintln(table)
	}
	table.Flush()
	fmt.Fprintln(&buf)
	_, err := buf.WriteTo(out)
	return err
}
