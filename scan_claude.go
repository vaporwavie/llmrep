package main

import (
	"bufio"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// claudeLine is the subset of a Claude transcript line we care about.
type claudeLine struct {
	Type      string   `json:"type"`
	Timestamp string   `json:"timestamp"`
	RequestID string   `json:"requestId"`
	CostUSD   *float64 `json:"costUSD"`
	Message   struct {
		ID    string `json:"id"`
		Model string `json:"model"`
		Usage *struct {
			Input     int64 `json:"input_tokens"`
			Output    int64 `json:"output_tokens"`
			CacheW    int64 `json:"cache_creation_input_tokens"`
			CacheRead int64 `json:"cache_read_input_tokens"`
			Detail    *struct {
				E5m int64 `json:"ephemeral_5m_input_tokens"`
				E1h int64 `json:"ephemeral_1h_input_tokens"`
			} `json:"cache_creation"`
		} `json:"usage"`
	} `json:"message"`
}

func scanClaudeProjects(cutoff time.Time, root string) ([]Entry, error) {
	var entries []Entry
	seen := make(map[string]struct{})

	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".jsonl") {
			return nil //nolint:nilerr // unreadable entries are skipped, not fatal
		}
		rel, _ := filepath.Rel(root, path)
		proj := strings.Split(rel, string(filepath.Separator))[0]
		sid := strings.TrimSuffix(filepath.Base(path), ".jsonl")
		scanClaudeFile(&entries, cutoff, seen, path, proj, sid)
		return nil
	})
	return entries, err
}

// scanProjects is retained for fixture tests that point directly at a Claude
// projects directory.
func scanProjects(cutoff time.Time, root string) (*Result, error) {
	entries, err := scanClaudeProjects(cutoff, root)
	res := &Result{
		Entries:      entries,
		Cutoff:       cutoff,
		Roots:        map[string]string{sourceClaude: root},
		SourceFilter: sourceClaude,
	}
	sortEntries(res.Entries)
	return res, err
}

func scanClaudeFile(entries *[]Entry, cutoff time.Time, seen map[string]struct{}, path, proj, sid string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 1<<20), 16<<20)
	for sc.Scan() {
		var l claudeLine
		if err := json.Unmarshal(sc.Bytes(), &l); err != nil {
			continue
		}
		u := l.Message.Usage
		if l.Type != "assistant" || u == nil {
			continue
		}
		if l.Message.Model == "" || l.Message.Model == "<synthetic>" {
			continue
		}
		// Streaming rewrites the same message across several lines (and forked
		// sessions replay lines into sibling transcripts) — dedupe globally on
		// message id + request id.
		if l.Message.ID != "" || l.RequestID != "" {
			key := l.Message.ID + ":" + l.RequestID
			if _, dup := seen[key]; dup {
				continue
			}
			seen[key] = struct{}{}
		}
		ts, err := time.Parse(time.RFC3339, l.Timestamp)
		if err != nil || (!cutoff.IsZero() && ts.Before(cutoff)) {
			continue
		}

		tok := Tokens{Input: u.Input, Output: u.Output, CacheRead: u.CacheRead}
		if u.Detail != nil && u.Detail.E5m+u.Detail.E1h == u.CacheW {
			tok.Cache5m, tok.Cache1h = u.Detail.E5m, u.Detail.E1h
		} else {
			tok.Cache5m = u.CacheW
		}

		e := Entry{
			TS:            ts.Local(),
			Source:        sourceClaude,
			ModelProvider: "anthropic",
			Model:         l.Message.Model,
			Project:       proj,
			SessionID:     shortSID(sid),
			Tokens:        tok,
		}
		if l.CostUSD != nil {
			e.CostUSD, e.Priced = *l.CostUSD, true
		} else {
			e.CostUSD, e.Priced = cost(e.Source, e.ModelProvider, e.Model, tok)
		}
		*entries = append(*entries, e)
	}
}
