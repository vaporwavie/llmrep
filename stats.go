package main

import (
	"sort"
	"time"
)

// Agg is a token/cost aggregate for one model (or one grand total).
type Agg struct {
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
	Models   []Agg    `json:"models"` // all-time per model, cost desc
	Total    Agg      `json:"total"`
	Unpriced int      `json:"unpriced"` // calls with unknown model pricing
}

func ComputeReport(res *Result) *Report {
	rep := &Report{}
	daily := map[string]*bucketAcc{}
	weekly := map[string]*bucketAcc{}
	monthly := map[string]*bucketAcc{}
	models := map[string]*Agg{}

	for _, e := range res.Entries {
		accFor(daily, e.TS.Format("2006-01-02")).add(e)
		accFor(weekly, mondayOf(e.TS).Format("2006-01-02")+" wk").add(e)
		accFor(monthly, e.TS.Format("2006-01")).add(e)

		ma := models[e.Model]
		if ma == nil {
			ma = &Agg{Model: e.Model}
			models[e.Model] = ma
		}
		ma.add(e)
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
	ma := b.models[e.Model]
	if ma == nil {
		ma = &Agg{Model: e.Model}
		b.models[e.Model] = ma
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
