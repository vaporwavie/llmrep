package main

import (
	"sort"
	"time"
)

// Agg is a token/cost aggregate for one model (or one grand total).
type Agg struct {
	Source  string  `json:"source,omitempty"`
	Model   string  `json:"model,omitempty"`
	Calls   int     `json:"calls"`
	Tokens  Tokens  `json:"tokens"`
	CostUSD float64 `json:"costUSD"`
}

func (a *Agg) add(e Entry) {
	a.Calls++
	a.Tokens.Add(e.Tokens)
	a.CostUSD += e.CostUSD
}

// Bucket is one report period (a day, a week, or a month).
type Bucket struct {
	Key    string `json:"key"` // "2026-07-23", "2026-07-21 wk", "2026-07"
	Agg           // totals for the period
	Models []Agg  `json:"models"`
}

type Report struct {
	Daily    []Bucket `json:"daily"`  // newest first
	Weekly   []Bucket `json:"weekly"` // keyed by the week's Monday
	Monthly  []Bucket `json:"monthly"`
	Models   []Agg    `json:"models"`  // all-time per source/model, cost desc
	Sources  []Agg    `json:"sources"` // all-time per transcript source
	Total    Agg      `json:"total"`
	Unpriced int      `json:"unpriced"` // calls with unknown model pricing
}

func ComputeReport(res *Result) *Report {
	rep := &Report{}
	daily := map[string]*bucketAcc{}
	weekly := map[string]*bucketAcc{}
	monthly := map[string]*bucketAcc{}
	models := map[string]*Agg{}
	sources := map[string]*Agg{}

	for _, e := range res.Entries {
		accFor(daily, e.TS.Format("2006-01-02")).add(e)
		accFor(weekly, mondayOf(e.TS).Format("2006-01-02")+" wk").add(e)
		accFor(monthly, e.TS.Format("2006-01")).add(e)

		modelKey := e.Source + "\x00" + e.Model
		ma := models[modelKey]
		if ma == nil {
			ma = &Agg{Source: e.Source, Model: e.Model}
			models[modelKey] = ma
		}
		ma.add(e)
		sa := sources[e.Source]
		if sa == nil {
			sa = &Agg{Source: e.Source}
			sources[e.Source] = sa
		}
		sa.add(e)
		rep.Total.add(e)
		if !e.Priced {
			rep.Unpriced++
		}
	}

	rep.Daily = collect(daily)
	rep.Weekly = collect(weekly)
	rep.Monthly = collect(monthly)
	for _, a := range models {
		rep.Models = append(rep.Models, *a)
	}
	sort.Slice(rep.Models, func(i, j int) bool { return rep.Models[i].CostUSD > rep.Models[j].CostUSD })
	for _, a := range sources {
		rep.Sources = append(rep.Sources, *a)
	}
	sort.Slice(rep.Sources, func(i, j int) bool { return rep.Sources[i].Source < rep.Sources[j].Source })
	return rep
}

type bucketAcc struct {
	total  Agg
	models map[string]*Agg
}

func accFor(m map[string]*bucketAcc, key string) *bucketAcc {
	b := m[key]
	if b == nil {
		b = &bucketAcc{models: map[string]*Agg{}}
		m[key] = b
	}
	return b
}

func (b *bucketAcc) add(e Entry) {
	b.total.add(e)
	key := e.Source + "\x00" + e.Model
	ma := b.models[key]
	if ma == nil {
		ma = &Agg{Source: e.Source, Model: e.Model}
		b.models[key] = ma
	}
	ma.add(e)
}

func collect(m map[string]*bucketAcc) []Bucket {
	out := make([]Bucket, 0, len(m))
	for key, acc := range m {
		b := Bucket{Key: key, Agg: acc.total}
		for _, a := range acc.models {
			b.Models = append(b.Models, *a)
		}
		sort.Slice(b.Models, func(i, j int) bool { return b.Models[i].CostUSD > b.Models[j].CostUSD })
		out = append(out, b)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key > out[j].Key })
	return out
}

func mondayOf(t time.Time) time.Time {
	wd := (int(t.Weekday()) + 6) % 7 // Monday = 0
	return time.Date(t.Year(), t.Month(), t.Day()-wd, 0, 0, 0, 0, t.Location())
}

func sortEntries(entries []Entry) {
	sort.Slice(entries, func(i, j int) bool { return entries[i].TS.Before(entries[j].TS) })
}
