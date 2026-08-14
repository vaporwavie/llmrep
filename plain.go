package main

import (
	"fmt"
	"io"
)

func renderPlain(w io.Writer, rep *Report, period string) {
	var buckets []Bucket
	switch period {
	case "weekly":
		buckets = rep.Weekly
	case "monthly":
		buckets = rep.Monthly
	default:
		buckets = rep.Daily
	}

	fmt.Fprintf(w, "%-13s %9s %9s %9s %9s %9s %6s %9s\n",
		"period", "input", "output", "cache-w", "cache-r", "total", "calls", "cost")
	for _, b := range buckets {
		t := b.Tokens
		fmt.Fprintf(w, "%-13s %9s %9s %9s %9s %9s %6d %9s\n",
			b.Key, humanTokens(t.Input), humanTokens(t.Output),
			humanTokens(t.CacheWrites()), humanTokens(t.CacheRead),
			humanTokens(t.Total()), b.Calls, money(b.CostUSD))
	}

	t := rep.Total.Tokens
	fmt.Fprintf(w, "%-13s %9s %9s %9s %9s %9s %6d %9s\n",
		"total", humanTokens(t.Input), humanTokens(t.Output),
		humanTokens(t.CacheWrites()), humanTokens(t.CacheRead),
		humanTokens(t.Total()), rep.Total.Calls, money(rep.Total.CostUSD))

	if len(rep.Sources) > 1 {
		fmt.Fprintln(w)
		fmt.Fprintf(w, "%-8s %6s %9s %9s\n", "source", "calls", "tokens", "cost")
		for _, a := range rep.Sources {
			fmt.Fprintf(w, "%-8s %6d %9s %9s\n", a.Source, a.Calls, humanTokens(a.Tokens.Total()), money(a.CostUSD))
		}
	}

	fmt.Fprintln(w)
	fmt.Fprintf(w, "%-8s %-24s %6s %9s %9s %9s %9s\n", "source", "model", "calls", "input", "output", "cache", "cost")
	for _, a := range rep.Models {
		fmt.Fprintf(w, "%-8s %-24s %6d %9s %9s %9s %9s\n",
			a.Source, shortModel(a.Model), a.Calls, humanTokens(a.Tokens.Input), humanTokens(a.Tokens.Output),
			humanTokens(a.Tokens.CacheWrites()+a.Tokens.CacheRead), money(a.CostUSD))
	}
	if rep.Unpriced > 0 {
		fmt.Fprintf(w, "\nwarning: %d call(s) on models without a pricing entry (counted at $0)\n", rep.Unpriced)
	}
}
