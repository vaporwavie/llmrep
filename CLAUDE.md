# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Commands

- `make build` — build the `llmrep` binary
- `make test` — `go vet ./...` + `go test ./...`
- `make install` — build and symlink into `~/.local/bin`

## What it is

A read-only Bubble Tea TUI (with plain-text and JSON fallbacks) that reports Claude Code token usage and cost from session transcripts (`~/.claude/projects/**/*.jsonl`, or `$CLAUDE_CONFIG_DIR/projects`). Native engine — deliberately no dependency on ccusage/npx. Single `main` package, modeled on the sibling `degrep` project.

## Architecture

Pipeline: `main.go` parses flags → `Scan()` (scan.go) produces a `*Result` of priced `Entry` values → `ComputeReport()` (stats.go) buckets them daily/weekly/monthly plus per-model → one of three renderers: JSON, `renderPlain()` (plain.go, when `--plain` or piped), or the Bubble Tea `model` (tui.go).

Key invariants in `scan.go`:

- Transcript lines are JSONL; only `type == "assistant"` lines with a `message.usage` count. `<synthetic>` and empty models are skipped.
- **Dedupe is global** across all files, keyed on `message.id + ":" + requestId`. Streaming writes the same message id across several lines, and forked/continued sessions replay lines into sibling transcripts — without global dedupe, totals double-count.
- Cache-write tokens split into 5m/1h tiers via `usage.cache_creation`; when the split is absent or inconsistent, everything is treated as 5m.
- An explicit non-null `costUSD` on the line wins over the computed price.

`pricing.go` holds the embedded per-MTok price table (substring match, first hit wins — keep specific IDs before generic ones, e.g. `opus-4-1` before `opus-4`). Cache multipliers: read 0.1x, 5m write 1.25x, 1h write 2x of the input rate. Unknown models are counted with cost 0 and surfaced via `Report.Unpriced`.

Bucketing (stats.go) uses local time; weeks are keyed by their Monday. `scanProjects(cutoff, root)` exists so tests can point the scanner at `testdata/projects`.
