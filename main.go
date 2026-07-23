// llmrep — Claude Code usage & cost report, as a Bubble Tea TUI.
//
// Sweeps Claude Code session transcripts (~/.claude/projects/**/*.jsonl) for
// assistant messages with token usage, prices them with an embedded Claude
// pricing table, and aggregates daily/weekly/monthly with per-model
// breakdowns. Native engine — no ccusage / Node dependency. Read-only.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"golang.org/x/term"
)

func main() {
	days := flag.Int("days", 0, "look back N days (0 = all time)")
	period := flag.String("period", "daily", "plain/json period: daily, weekly, monthly")
	plain := flag.Bool("plain", false, "force the plain-text report (automatic when output is piped)")
	jsonOut := flag.Bool("json", false, "emit the full report as JSON")
	flag.Parse()

	var cutoff time.Time
	if *days > 0 {
		cutoff = time.Now().AddDate(0, 0, -*days)
	}

	res, err := Scan(cutoff)
	if err != nil {
		fmt.Fprintln(os.Stderr, "llmrep:", err)
		os.Exit(1)
	}
	rep := ComputeReport(res)

	switch {
	case *jsonOut:
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(rep); err != nil {
			fmt.Fprintln(os.Stderr, "llmrep:", err)
			os.Exit(1)
		}
	case *plain || !term.IsTerminal(int(os.Stdout.Fd())):
		renderPlain(os.Stdout, rep, *period)
	default:
		p := tea.NewProgram(newModel(res, rep), tea.WithAltScreen(), tea.WithMouseCellMotion())
		if _, err := p.Run(); err != nil {
			fmt.Fprintln(os.Stderr, "llmrep:", err)
			os.Exit(1)
		}
	}
}
