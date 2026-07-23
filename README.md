# llmrep

A terminal dashboard for Claude Code (for now) token usage and cost. It reads the session transcripts Claude Code writes to `~/.claude/projects/**/*.jsonl`, prices every assistant message with an embedded Claude pricing table, and aggregates the totals daily, weekly, and monthly with per-model breakdowns. It covers the same ground as [ccusage](https://github.com/ryoppippi/ccusage), but as a single native Go binary with no Node or npx dependency. Read-only, nothing is written or sent anywhere.

By default it opens a [Bubble Tea](https://github.com/charmbracelet/bubbletea) TUI. When output is piped it falls back to a plain-text report, and `--json` emits the full report for scripting.

## How it counts

- Only assistant messages that carry token usage count. Synthetic messages are skipped.
- Messages are deduped globally on `message.id` + `requestId`. Streaming writes the same message across several transcript lines, and forked or continued sessions replay lines into sibling files, so without global dedupe totals would double-count.
- When a transcript line carries an explicit `costUSD`, that value wins over the computed price.
- Weeks are keyed by their Monday, in local time.

## Usage

```
llmrep                      # TUI
llmrep --days 14            # look back 14 days (default: all time)
llmrep --plain              # plain-text report (automatic when piped)
llmrep --plain --period weekly
llmrep --json               # full report as JSON
```

Respects `CLAUDE_CONFIG_DIR` when set, otherwise reads `~/.claude`.

## TUI keys

| Key | Action |
| --- | --- |
| `1`–`4`, `tab` | switch between Daily / Weekly / Monthly / Models |
| `↑↓` `j k`, `g` `G`, `ctrl+d/u` | move / jump / page |
| `i` or `enter` | toggle the per-model breakdown pane |
| `r` | rescan transcripts |
| `q` | quit |

## Pricing notes

Cache reads bill at 0.1x the input rate. Cache writes bill at 1.25x for the 5-minute TTL and 2x for the 1-hour TTL. The table uses sticker prices (Sonnet 5 introductory pricing is ignored). Calls on models without a pricing entry still count tokens but cost $0 and are flagged in the report.

## Install

```
make install    # builds and symlinks into ~/.local/bin
```
