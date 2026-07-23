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

// Entry is one priced API call (a deduped assistant message with usage).
type Entry struct {
	TS        time.Time `json:"ts"`
	Model     string    `json:"model"`
	Project   string    `json:"project"`
	SessionID string    `json:"session"`
	Tokens    Tokens    `json:"tokens"`
	CostUSD   float64   `json:"costUSD"`
	// Priced is false when the model has no pricing entry and the transcript
	// carried no costUSD — tokens still count, cost is 0.
	Priced bool `json:"priced"`
}

// Tokens holds the raw usage counts of one or more API calls.
type Tokens struct {
	Input     int64 `json:"input"`
	Output    int64 `json:"output"`
	Cache5m   int64 `json:"cacheWrite5m"`
	Cache1h   int64 `json:"cacheWrite1h"`
	CacheRead int64 `json:"cacheRead"`
}

func (t *Tokens) Add(o Tokens) {
	t.Input += o.Input
	t.Output += o.Output
	t.Cache5m += o.Cache5m
	t.Cache1h += o.Cache1h
	t.CacheRead += o.CacheRead
}

func (t Tokens) Total() int64 {
	return t.Input + t.Output + t.Cache5m + t.Cache1h + t.CacheRead
}

type Result struct {
	Entries []Entry
	Cutoff  time.Time
	Root    string
}

// line is the subset of a transcript JSONL line we care about.
type line struct {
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

// Scan walks every transcript under the Claude config dir. A zero cutoff
// means all time.
func Scan(cutoff time.Time) (*Result, error) {
	root := os.Getenv("CLAUDE_CONFIG_DIR")
	if root == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, err
		}
		root = filepath.Join(home, ".claude")
	}
	return scanProjects(cutoff, filepath.Join(root, "projects"))
}

func scanProjects(cutoff time.Time, root string) (*Result, error) {
	res := &Result{Cutoff: cutoff, Root: root}
	seen := make(map[string]struct{})

	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".jsonl") {
			return nil //nolint:nilerr // unreadable entries are skipped, not fatal
		}
		rel, _ := filepath.Rel(root, path)
		proj := strings.Split(rel, string(filepath.Separator))[0]
		sid := strings.TrimSuffix(filepath.Base(path), ".jsonl")
		scanFile(res, seen, path, proj, sid)
		return nil
	})
	if err != nil {
		return nil, err
	}

	sortEntries(res.Entries)
	return res, nil
}

func scanFile(res *Result, seen map[string]struct{}, path, proj, sid string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 1<<20), 16<<20)
	for sc.Scan() {
		var l line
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
		if err != nil {
			continue
		}
		if !res.Cutoff.IsZero() && ts.Before(res.Cutoff) {
			continue
		}

		tok := Tokens{Input: u.Input, Output: u.Output, CacheRead: u.CacheRead}
		if u.Detail != nil && u.Detail.E5m+u.Detail.E1h == u.CacheW {
			tok.Cache5m, tok.Cache1h = u.Detail.E5m, u.Detail.E1h
		} else {
			tok.Cache5m = u.CacheW
		}

		e := Entry{TS: ts.Local(), Model: l.Message.Model, Project: proj, SessionID: shortSID(sid), Tokens: tok}
		if l.CostUSD != nil {
			e.CostUSD, e.Priced = *l.CostUSD, true
		} else {
			e.CostUSD, e.Priced = cost(l.Message.Model, tok)
		}
		res.Entries = append(res.Entries, e)
	}
}

func shortSID(sid string) string {
	if len(sid) > 8 {
		return sid[:8]
	}
	return sid
}
