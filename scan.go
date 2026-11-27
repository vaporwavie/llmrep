package main

import (
	"errors"
	"os"
	"path/filepath"
	"time"
)

const (
	sourceAll    = "all"
	sourceClaude = "claude"
	sourceCodex  = "codex"
	sourceAgy    = "agy"
)

// Entry is one priced API call from an agent transcript.
type Entry struct {
	TS            time.Time `json:"ts"`
	Source        string    `json:"source"`
	ModelProvider string    `json:"modelProvider,omitempty"`
	Model         string    `json:"model"`
	Project       string    `json:"project"`
	SessionID     string    `json:"session"`
	Tokens        Tokens    `json:"tokens"`
	CostUSD       float64   `json:"costUSD"`
	// Priced is false when the model has no pricing entry and the transcript
	// carried no costUSD — tokens still count, cost is 0.
	Priced bool `json:"priced"`
}

// Tokens holds the normalized usage counts of one or more API calls. Input
// excludes cache reads/writes; output includes reasoning reported by Codex.
type Tokens struct {
	Input      int64 `json:"input"`
	Output     int64 `json:"output"`
	CacheWrite int64 `json:"cacheWrite,omitempty"`
	Cache5m    int64 `json:"cacheWrite5m"`
	Cache1h    int64 `json:"cacheWrite1h"`
	CacheRead  int64 `json:"cacheRead"`
}

func (t *Tokens) Add(o Tokens) {
	t.Input += o.Input
	t.Output += o.Output
	t.CacheWrite += o.CacheWrite
	t.Cache5m += o.Cache5m
	t.Cache1h += o.Cache1h
	t.CacheRead += o.CacheRead
}

func (t Tokens) Total() int64 {
	return t.Input + t.Output + t.CacheWrites() + t.CacheRead
}

func (t Tokens) CacheWrites() int64 {
	return t.CacheWrite + t.Cache5m + t.Cache1h
}

type Result struct {
	Entries      []Entry
	Cutoff       time.Time
	Roots        map[string]string
	SourceFilter string
}

// Scan reads all supported local agent transcripts. A zero cutoff means all
// time.
func Scan(cutoff time.Time) (*Result, error) {
	return ScanSource(cutoff, sourceAll)
}

// ScanSource reads one source (claude, codex, or agy), or all of them.
func ScanSource(cutoff time.Time, source string) (*Result, error) {
	res := &Result{
		Cutoff:       cutoff,
		Roots:        make(map[string]string),
		SourceFilter: source,
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}

	if source == sourceAll || source == sourceClaude {
		root := os.Getenv("CLAUDE_CONFIG_DIR")
		if root == "" {
			root = filepath.Join(home, ".claude")
		}
		root = filepath.Join(root, "projects")
		res.Roots[sourceClaude] = root
		entries, err := scanClaudeProjects(cutoff, root)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		res.Entries = append(res.Entries, entries...)
	}

	if source == sourceAll || source == sourceCodex {
		root := os.Getenv("CODEX_HOME")
		if root == "" {
			root = filepath.Join(home, ".codex")
		}
		res.Roots[sourceCodex] = root
		entries, err := scanCodexRollouts(cutoff, root)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		res.Entries = append(res.Entries, entries...)
	}

	if source == sourceAll || source == sourceAgy {
		root := filepath.Join(home, ".gemini", "antigravity-cli")
		res.Roots[sourceAgy] = root
		entries, err := scanAgyLogs(cutoff, root)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		res.Entries = append(res.Entries, entries...)
	}

	sortEntries(res.Entries)
	return res, nil
}

func shortSID(sid string) string {
	if len(sid) > 8 {
		return sid[:8]
	}
	return sid
}
