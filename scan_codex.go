package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type codexUsage struct {
	Input      int64 `json:"input_tokens"`
	Cached     int64 `json:"cached_input_tokens"`
	CacheWrite int64 `json:"cache_write_input_tokens"`
	Output     int64 `json:"output_tokens"`
	Reasoning  int64 `json:"reasoning_output_tokens"`
	Total      int64 `json:"total_tokens"`
}

type codexLine struct {
	Type      string `json:"type"`
	Timestamp string `json:"timestamp"`
	Payload   struct {
		Type          string `json:"type"`
		ID            string `json:"id"`
		CWD           string `json:"cwd"`
		Model         string `json:"model"`
		ModelProvider string `json:"model_provider"`
		Info          *struct {
			Total codexUsage `json:"total_token_usage"`
			Last  codexUsage `json:"last_token_usage"`
		} `json:"info"`
	} `json:"payload"`
}

func scanCodexRollouts(cutoff time.Time, root string) ([]Entry, error) {
	var entries []Entry
	// Forked rollouts can contain copied history. A persisted token snapshot
	// keeps its original timestamp and payload, which makes this key stable
	// across files.
	seen := make(map[string]struct{})
	for _, dir := range []string{filepath.Join(root, "sessions"), filepath.Join(root, "archived_sessions")} {
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".jsonl") {
				return nil //nolint:nilerr // unreadable entries are skipped, not fatal
			}
			scanCodexFile(&entries, cutoff, seen, path)
			return nil
		})
		if err != nil && !os.IsNotExist(err) {
			return nil, err
		}
	}
	return entries, nil
}

func scanCodexFile(entries *[]Entry, cutoff time.Time, seen map[string]struct{}, path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()

	var model, provider, cwd, sid string
	var previous codexUsage
	havePrevious := false

	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 1<<20), 16<<20)
	for sc.Scan() {
		var l codexLine
		if err := json.Unmarshal(sc.Bytes(), &l); err != nil {
			continue
		}
		switch l.Type {
		case "session_meta":
			// Forked and subagent histories may contain ancestor metadata later
			// in the file. The first record owns this rollout.
			if sid == "" {
				sid = l.Payload.ID
				provider = l.Payload.ModelProvider
				cwd = l.Payload.CWD
			}
			continue
		case "turn_context":
			if l.Payload.Model != "" {
				model = l.Payload.Model
			}
			if l.Payload.CWD != "" {
				cwd = l.Payload.CWD
			}
			continue
		case "event_msg":
			if l.Payload.Type != "token_count" || l.Payload.Info == nil {
				continue
			}
		default:
			continue
		}

		total, last := l.Payload.Info.Total, l.Payload.Info.Last
		// TokenCount is cumulative and can be replayed when a thread resumes.
		// Count Last only when the cumulative snapshot actually changes. This
		// also handles newer Codex versions that reset totals between tasks.
		if havePrevious && total == previous {
			continue
		}
		previous, havePrevious = total, true

		key := fmt.Sprintf("%s:%v:%v", l.Timestamp, total, last)
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}

		if model == "" || (last.Input == 0 && last.Cached == 0 && last.CacheWrite == 0 && last.Output == 0) {
			continue
		}
		ts, err := time.Parse(time.RFC3339, l.Timestamp)
		if err != nil || (!cutoff.IsZero() && ts.Before(cutoff)) {
			continue
		}

		// OpenAI input_tokens includes cached reads and cache writes. Split
		// those details out so the normalized categories still sum to input.
		nonCached := last.Input - last.Cached - last.CacheWrite
		if nonCached < 0 {
			nonCached = 0
		}
		tok := Tokens{
			Input:      nonCached,
			Output:     last.Output,
			CacheWrite: max(last.CacheWrite, 0),
			CacheRead:  max(last.Cached, 0),
		}
		if provider == "" {
			provider = "openai"
		}
		if sid == "" {
			sid = codexSIDFromPath(path)
		}
		e := Entry{
			TS:            ts.Local(),
			Source:        sourceCodex,
			ModelProvider: provider,
			Model:         model,
			Project:       projectFromCWD(cwd),
			SessionID:     shortSID(sid),
			Tokens:        tok,
		}
		e.CostUSD, e.Priced = cost(e.Source, e.ModelProvider, e.Model, tok)
		*entries = append(*entries, e)
	}
}

func projectFromCWD(cwd string) string {
	if cwd == "" {
		return "unknown"
	}
	name := filepath.Base(filepath.Clean(cwd))
	if name == "." || name == string(filepath.Separator) || name == "" {
		return "unknown"
	}
	return name
}

func codexSIDFromPath(path string) string {
	name := strings.TrimSuffix(filepath.Base(path), ".jsonl")
	if len(name) >= 36 {
		return name[len(name)-36:]
	}
	return name
}
