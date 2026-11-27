// llmrep — local coding-agent usage & cost report, as a Bubble Tea TUI.
//
// Sweeps Claude Code, Codex, and Antigravity CLI logs for token usage, prices
// known models with embedded API rates, and aggregates daily/weekly/monthly
// with per-model breakdowns. Native engine, read-only.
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
	source := flag.String("source", sourceAll, "usage source: all, claude, codex, agy")
	flag.Parse()

	if *source != sourceAll && *source != sourceClaude && *source != sourceCodex && *source != sourceAgy {
		fmt.Fprintln(os.Stderr, "llmrep: --source must be all, claude, codex, or agy")
		os.Exit(2)
	}

	var cutoff time.Time
	if *days > 0 {
		cutoff = time.Now().AddDate(0, 0, -*days)
	}

	res, err := ScanSource(cutoff, *source)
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
