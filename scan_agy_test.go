package main

import (
	"testing"
	"time"
)

func scanAgyFixture(t *testing.T) []Entry {
	t.Helper()
	time.Local = time.UTC
	entries, err := scanAgyLogs(time.Time{}, "testdata/agy")
	if err != nil {
		t.Fatal(err)
	}
	sortEntries(entries)
	return entries
}

func TestScanAgyDedupesAcrossLogs(t *testing.T) {
	entries := scanAgyFixture(t)
	// msgA appears in both log files and msgC is a second unknown-model call.
	if len(entries) != 3 {
		t.Fatalf("got %d entries, want 3: %+v", len(entries), entries)
	}

	models := map[string]int{}
	var total Tokens
	for _, e := range entries {
		if e.Source != sourceAgy || e.ModelProvider != "google" {
			t.Fatalf("unexpected source/provider: %+v", e)
		}
		models[e.Model]++
		total.Add(e.Tokens)
	}
	if models["gemini-4-neon-medium"] != 1 || models["gemini-4-neon-xhigh"] != 1 || models["MODEL_PLACEHOLDER_M999"] != 1 {
		t.Fatalf("model names = %v", models)
	}
	// Output already includes thinking tokens: 597 = 523 response + 74 thinking.
	if total.Input != 7150 || total.Output != 2096 || total.CacheRead != 44437 {
		t.Fatalf("totals = %+v", total)
	}
}

func TestAgyUsageIsUnpricedButCounted(t *testing.T) {
	rep := ComputeReport(&Result{Entries: scanAgyFixture(t)})
	if rep.Unpriced != 3 {
		t.Fatalf("unpriced = %d, want 3", rep.Unpriced)
	}
	if rep.Total.CostUSD != 0 {
		t.Fatalf("cost = %v, want 0", rep.Total.CostUSD)
	}
	if len(rep.Sources) != 1 || rep.Sources[0].Source != sourceAgy || rep.Sources[0].Calls != 3 {
		t.Fatalf("sources = %+v", rep.Sources)
	}
}

func TestScanAgyCutoffDropsOldRecords(t *testing.T) {
	cutoff := time.Unix(1795799200, 0)
	entries, err := scanAgyLogs(cutoff, "testdata/agy")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Model != "MODEL_PLACEHOLDER_M999" {
		t.Fatalf("entries after cutoff = %+v", entries)
	}
}
