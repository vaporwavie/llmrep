package main

import (
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func scanCodexFixture(t *testing.T) []Entry {
	t.Helper()
	time.Local = time.UTC
	entries, err := scanCodexRollouts(time.Time{}, "testdata/codex")
	if err != nil {
		t.Fatal(err)
	}
	sortEntries(entries)
	return entries
}

func TestScanCodexDedupeResetAndArchive(t *testing.T) {
	entries := scanCodexFixture(t)
	if len(entries) != 6 {
		t.Fatalf("got %d entries, want 6: %+v", len(entries), entries)
	}

	var total Tokens
	models := map[string]int{}
	projects := map[string]bool{}
	for _, e := range entries {
		if e.Source != sourceCodex || e.ModelProvider != "openai" {
			t.Errorf("unexpected source/provider: %+v", e)
		}
		total.Add(e.Tokens)
		models[e.Model]++
		projects[e.Project] = true
	}
	want := Tokens{Input: 330, Output: 120, CacheRead: 240}
	if total != want {
		t.Errorf("tokens = %+v, want %+v", total, want)
	}
	if models["gpt-5.3-codex"] != 4 || models["gpt-5.3-codex-spark"] != 1 || models["gpt-5.4"] != 1 {
		t.Errorf("model calls = %+v", models)
	}
	for _, project := range []string{"project-one", "project-fork", "archived-project"} {
		if !projects[project] {
			t.Errorf("missing project %q in %+v", project, projects)
		}
	}
}

func TestCodexPricingAndUnpricedVariant(t *testing.T) {
	rep := ComputeReport(&Result{Entries: scanCodexFixture(t)})
	if rep.Total.Calls != 6 {
		t.Fatalf("calls = %d, want 6", rep.Total.Calls)
	}
	if rep.Unpriced != 1 {
		t.Errorf("unpriced = %d, want 1", rep.Unpriced)
	}
	// gpt-5.3-codex: 210 uncached input, 140 cached input, 65 output.
	// gpt-5.4: 100 uncached input, 100 cached input, 50 output.
	want := 210*1.75e-6 + 140*0.175e-6 + 65*14e-6 +
		100*2.5e-6 + 100*0.25e-6 + 50*15e-6
	if math.Abs(rep.Total.CostUSD-want) > 1e-12 {
		t.Errorf("cost = %v, want %v", rep.Total.CostUSD, want)
	}
	if len(rep.Sources) != 1 || rep.Sources[0].Source != sourceCodex || rep.Sources[0].Calls != 6 {
		t.Errorf("sources = %+v", rep.Sources)
	}
}

func TestCodexCacheWriteNormalization(t *testing.T) {
	path := filepath.Join(t.TempDir(), "rollout.jsonl")
	data := "{\"timestamp\":\"2026-07-21T12:00:00Z\",\"type\":\"session_meta\",\"payload\":{\"id\":\"cache-write-session\",\"cwd\":\"/tmp/cache-project\",\"model_provider\":\"openai\"}}\n" +
		"{\"timestamp\":\"2026-07-21T12:00:01Z\",\"type\":\"turn_context\",\"payload\":{\"model\":\"gpt-5.6-sol\"}}\n" +
		"{\"timestamp\":\"2026-07-21T12:00:02Z\",\"type\":\"event_msg\",\"payload\":{\"type\":\"token_count\",\"info\":{\"total_token_usage\":{\"input_tokens\":100,\"cached_input_tokens\":20,\"cache_write_input_tokens\":30,\"output_tokens\":10,\"total_tokens\":110},\"last_token_usage\":{\"input_tokens\":100,\"cached_input_tokens\":20,\"cache_write_input_tokens\":30,\"output_tokens\":10,\"total_tokens\":110}}}}\n"
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	var entries []Entry
	scanCodexFile(&entries, time.Time{}, map[string]struct{}{}, path)
	if len(entries) != 1 {
		t.Fatalf("entries = %+v", entries)
	}
	wantTokens := Tokens{Input: 50, Output: 10, CacheWrite: 30, CacheRead: 20}
	if entries[0].Tokens != wantTokens || entries[0].Tokens.Total() != 110 {
		t.Errorf("tokens = %+v, want %+v", entries[0].Tokens, wantTokens)
	}
	wantCost := (50*5 + 20*0.5 + 30*6.25 + 10*30) * 1e-6
	if math.Abs(entries[0].CostUSD-wantCost) > 1e-12 {
		t.Errorf("cost = %v, want %v", entries[0].CostUSD, wantCost)
	}
}

func TestScanSourceCodexOnly(t *testing.T) {
	t.Setenv("CODEX_HOME", "testdata/codex")
	res, err := ScanSource(time.Time{}, sourceCodex)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Entries) != 6 || res.SourceFilter != sourceCodex {
		t.Errorf("result = %+v", res)
	}
	if _, ok := res.Roots[sourceClaude]; ok {
		t.Errorf("Claude root unexpectedly scanned: %+v", res.Roots)
	}
}

func TestReportKeepsSameModelSeparateBySource(t *testing.T) {
	ts := time.Date(2026, 7, 21, 12, 0, 0, 0, time.UTC)
	res := &Result{Entries: []Entry{
		{TS: ts, Source: sourceClaude, Model: "shared-model", Priced: true},
		{TS: ts, Source: sourceCodex, Model: "shared-model", Priced: true},
	}}
	rep := ComputeReport(res)
	if len(rep.Models) != 2 || len(rep.Sources) != 2 {
		t.Errorf("models/sources were merged: models=%+v sources=%+v", rep.Models, rep.Sources)
	}
}
