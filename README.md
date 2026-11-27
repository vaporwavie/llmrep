# llmrep

A terminal dashboard for Claude Code, Codex, and Antigravity CLI token usage and API-equivalent cost. It reads the local session transcripts and logs written by these agents, prices calls to known models with embedded pricing tables, and aggregates totals daily, weekly, and monthly with per-source and per-model breakdowns. It is a single native Go binary with no Node or npx dependency. Read-only: nothing is written or sent anywhere.

By default it opens a [Bubble Tea](https://github.com/charmbracelet/bubbletea) TUI. When output is piped it falls back to a plain-text report, and `--json` emits the full report for scripting.

## Sources

| Source | Transcript location | Override |
| --- | --- | --- |
| Claude Code | `~/.claude/projects/**/*.jsonl` | `CLAUDE_CONFIG_DIR` |
| Codex | `~/.codex/sessions/**/*.jsonl` and `~/.codex/archived_sessions/*.jsonl` | `CODEX_HOME` |
| Antigravity CLI (`agy`) | `~/.gemini/antigravity-cli/log/*.log` | none |

All sources are included by default. Use `--source claude`, `--source codex`, or `--source agy` to report one only.

## How it counts

### Claude Code

- Only assistant messages that carry token usage count. Synthetic messages are skipped.
- Messages are deduped globally on `message.id` + `requestId`. Streaming writes the same message across several transcript lines, and forked or continued sessions replay lines into sibling files.
- Cache writes are split into 5-minute and 1-hour tiers when the transcript provides a consistent split.
- An explicit `costUSD` on a transcript line wins over computed pricing.

### Codex

- Each distinct `event_msg` / `token_count` update counts as one upstream model call. A single agent turn can make several calls around tool use.
- Codex emits cumulative snapshots and can replay the previous snapshot on resume. llmrep counts `last_token_usage` only when `total_token_usage` changes.
- Copied history in forked rollouts is deduped globally by its original timestamp and usage payload.
- OpenAI `input_tokens` includes cached reads and cache writes, so llmrep splits both details out of regular input and reports them in the corresponding cache categories.
- `reasoning_output_tokens` is already included in output and is not added twice.

### Antigravity CLI

- Only `model_usage` records in the CLI debug logs count. Antigravity writes them for Gemini calls; its conversation databases do not carry per-call usage.
- Records are deduped globally on `message_id`, since the same call is logged more than once.
- `output_tokens` already includes thinking tokens, so they are not added again.
- Antigravity reports no cost. Calls are counted with cost $0 and flagged as unpriced.
- Internal model enums are mapped to display IDs such as `gemini-4-neon-medium`. Unknown enums are shown as-is.
- Logs are only present for sessions Antigravity still has on disk, so older usage may be missing.

Weeks are keyed by Monday in local time for all sources.

## Usage

```console
llmrep                               # TUI, Claude + Codex + Antigravity
llmrep --days 14                     # look back 14 days
llmrep --source codex                # Codex only
llmrep --source agy                  # Antigravity CLI only
llmrep --source claude --plain       # Claude only, plain text
llmrep --plain --period weekly
llmrep --json                        # full report as JSON
```

`--source` accepts `all` (the default), `claude`, `codex`, or `agy`.

## TUI keys

| Key | Action |
| --- | --- |
| `1`–`4`, `tab` | switch between Daily / Weekly / Monthly / Models |
| `↑↓` `j k`, `g` `G`, `ctrl+d/u` | move / jump / page |
| `i` or `enter` | toggle the per-model breakdown pane |
| `t` | choose a color theme |
| `r` | rescan transcripts |
| `q` | quit |

## Pricing notes

Displayed costs use standard API sticker prices. They are **API-equivalent estimates**, not necessarily actual spend when Claude Code or Codex is used through a subscription plan. Calls on models or custom providers without a published pricing entry still count tokens, cost $0, and are flagged as unpriced.

Anthropic cache reads bill at 0.1x input, while 5-minute and 1-hour writes bill at 1.25x and 2x. OpenAI cached input uses each model's published cached-input rate. Pricing is selected by model provider so custom Codex backends do not accidentally inherit OpenAI prices.

## Install

```console
make install    # builds and symlinks into ~/.local/bin
```
