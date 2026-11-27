# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Commands

- `make build` — build the `llmrep` binary
- `make test` — `go vet ./...` + `go test ./...`
- `make install` — build and symlink into `~/.local/bin`

## What it is

A read-only Bubble Tea TUI (with plain-text and JSON fallbacks) that reports Claude Code, Codex, and Antigravity CLI (`agy`) token usage and API-equivalent cost from local session transcripts and logs. Claude defaults to `~/.claude/projects/**/*.jsonl` (`$CLAUDE_CONFIG_DIR/projects`); Codex defaults to `$CODEX_HOME` or `~/.codex`, including active and archived rollouts; agy reads `model_usage` records from `~/.gemini/antigravity-cli/log/*.log`. Native engine — deliberately no dependency on ccusage/npx. Single `main` package, modeled on the sibling `degrep` project.

## Architecture

Pipeline: `main.go` parses flags → `ScanSource()` (scan.go) merges source adapters into a `*Result` of priced `Entry` values → `ComputeReport()` (stats.go) buckets them daily/weekly/monthly plus per-source/model → one of three renderers: JSON, `renderPlain()` (plain.go, when `--plain` or piped), or the Bubble Tea `model` (tui.go).

Key Claude invariants in `scan_claude.go`:

- Transcript lines are JSONL; only `type == "assistant"` lines with a `message.usage` count. `<synthetic>` and empty models are skipped.
- **Dedupe is global** across all files, keyed on `message.id + ":" + requestId`. Streaming writes the same message id across several lines, and forked/continued sessions replay lines into sibling transcripts — without global dedupe, totals double-count.
- Cache-write tokens split into 5m/1h tiers via `usage.cache_creation`; when the split is absent or inconsistent, everything is treated as 5m.
- An explicit non-null `costUSD` on the line wins over the computed price.

Key Codex invariants in `scan_codex.go`:

- Usage comes from `event_msg` / `token_count`; model and cwd come from the latest `turn_context`.
- TokenCount snapshots are cumulative and replayed on resume. Count `last_token_usage` only when `total_token_usage` changes, then globally dedupe copied fork history by timestamp plus usage payload.
- OpenAI `input_tokens` includes cached reads and cache writes. Normalize regular input by subtracting both details; output already includes reasoning tokens.
- Scan both `sessions/**/*.jsonl` and `archived_sessions/*.jsonl`.

`pricing.go` holds provider-aware embedded per-MTok price tables. Anthropic uses substring matching (specific IDs before generic ones); OpenAI matching is exact apart from dated suffixes so unpublished variants do not inherit base rates. Unknown models/providers are counted with cost 0 and surfaced via `Report.Unpriced`. Costs are API-equivalent estimates for subscription-backed sessions.

Bucketing (stats.go) uses local time; weeks are keyed by their Monday. `scanProjects(cutoff, root)` exists so tests can point the scanner at `testdata/projects`.
