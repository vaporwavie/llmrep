package main

import (
	"math"
	"testing"
	"time"
)

func scanFixture(t *testing.T) *Result {
	t.Helper()
	time.Local = time.UTC
	res, err := scanProjects(time.Time{}, "testdata/projects")
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestScanDedupeAndFilter(t *testing.T) {
	res := scanFixture(t)
	// msg_1 appears three times (two streaming lines + one replay in a
	// subagent transcript) and must survive exactly once; <synthetic> is
	// dropped entirely.
	if len(res.Entries) != 4 {
		t.Fatalf("got %d entries, want 4: %+v", len(res.Entries), res.Entries)
	}
	for _, e := range res.Entries {
		if e.Model == "<synthetic>" {
			t.Errorf("synthetic entry not filtered: %+v", e)
		}
	}
}

func TestCostComputation(t *testing.T) {
	res := scanFixture(t)
	var opus, unknown Entry
	for _, e := range res.Entries {
		switch e.Model {
		case "claude-opus-4-8":
			opus = e
		case "experimental-model-x":
			unknown = e
		}
	}

	// opus-4-8 at $5/$25: 100 in + 200 out + 5000 cache-read (0.1x)
	// + 400 5m-write (1.25x) + 600 1h-write (2x)
	want := 100*5e-6 + 200*25e-6 + 5000*5*0.1e-6 + 400*5*1.25e-6 + 600*5*2e-6
	if math.Abs(opus.CostUSD-want) > 1e-9 {
		t.Errorf("opus cost = %v, want %v", opus.CostUSD, want)
	}
	if opus.Tokens.Cache1h != 600 || opus.Tokens.Cache5m != 400 {
		t.Errorf("cache split = %+v, want 400/600", opus.Tokens)
	}
	if unknown.Priced || unknown.CostUSD != 0 {
		t.Errorf("unknown model should be unpriced at $0, got %+v", unknown)
	}
}

func TestReportBuckets(t *testing.T) {
	res := scanFixture(t)
	rep := ComputeReport(res)

	if len(rep.Daily) != 2 {
		t.Fatalf("got %d daily buckets, want 2: %+v", len(rep.Daily), rep.Daily)
	}
	if rep.Daily[0].Key != "2026-07-21" || rep.Daily[1].Key != "2026-07-20" {
		t.Errorf("daily keys = %q, %q", rep.Daily[0].Key, rep.Daily[1].Key)
	}
	// 2026-07-20 and 2026-07-21 fall in the same ISO week (Mon 2026-07-20).
	if len(rep.Weekly) != 1 || rep.Weekly[0].Key != "2026-07-20 wk" {
		t.Errorf("weekly = %+v", rep.Weekly)
	}
	if len(rep.Monthly) != 1 || rep.Monthly[0].Key != "2026-07" {
		t.Errorf("monthly = %+v", rep.Monthly)
	}
	if rep.Unpriced != 1 {
		t.Errorf("unpriced = %d, want 1", rep.Unpriced)
	}

	// explicit costUSD (0.5) must be used verbatim for msg_2
	want := 0.5 + 0.0165 + (1000*3e-6 + 2000*15e-6 + 500*3*1.25e-6)
	if math.Abs(rep.Total.CostUSD-want) > 1e-9 {
		t.Errorf("total cost = %v, want %v", rep.Total.CostUSD, want)
	}
}
