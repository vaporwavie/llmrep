package main

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

const (
	tabDaily = iota
	tabWeekly
	tabMonthly
	tabModels
	numTabs
)

var tabNames = [numTabs]string{"Daily", "Weekly", "Monthly", "Models"}

// ANSI palette themes: the terminal supplies light/dark-appropriate values,
// so these stay readable where background detection fails (tmux).
type theme struct {
	name              string
	accent, dim, warn lipgloss.Color
}

var themes = []theme{
	{"Cyan", "6", "8", "3"},
	{"Magenta", "5", "8", "3"},
	{"Green", "2", "8", "3"},
	{"Blue", "4", "8", "1"},
	{"Amber", "3", "8", "1"},
}

var (
	cAccent = themes[0].accent
	cDim    = themes[0].dim
	cWarn   = themes[0].warn

	stTitle   lipgloss.Style
	stTabOn   lipgloss.Style
	stTabOff  lipgloss.Style
	stThead   lipgloss.Style
	stSel     lipgloss.Style
	stDim     lipgloss.Style
	stAccent  lipgloss.Style
	stWarn    lipgloss.Style
	stSection lipgloss.Style
	stHelp    lipgloss.Style
)

// applyTheme rebuilds the style globals from t. Called on startup and on every
// selection change while the theme picker previews live.
func applyTheme(t theme) {
	cAccent, cDim, cWarn = t.accent, t.dim, t.warn
	stTitle = lipgloss.NewStyle().Bold(true).Foreground(cAccent).Reverse(true).Padding(0, 1)
	stTabOn = lipgloss.NewStyle().Bold(true).Foreground(cAccent)
	stTabOff = lipgloss.NewStyle().Foreground(cDim)
	stThead = lipgloss.NewStyle().Bold(true).Foreground(cDim)
	stSel = lipgloss.NewStyle().Bold(true).Foreground(cAccent).Reverse(true)
	stDim = lipgloss.NewStyle().Foreground(cDim)
	stAccent = lipgloss.NewStyle().Foreground(cAccent)
	stWarn = lipgloss.NewStyle().Foreground(cWarn)
	stSection = lipgloss.NewStyle().Bold(true).Foreground(cAccent)
	stHelp = lipgloss.NewStyle().Foreground(cDim)
}

func init() { applyTheme(themes[0]) }

func themeIndex(name string) int {
	for i, t := range themes {
		if t.name == name {
			return i
		}
	}
	return 0
}

type model struct {
	res       *Result
	rep       *Report
	tab       int
	cur       [numTabs]int
	showPane  bool
	w, h      int
	theme     int  // committed theme index
	themeMode bool // theme picker open, previewing live
	themeSel  int  // highlighted theme while picking
	themePrev int  // theme to restore on cancel
}

func newModel(res *Result, rep *Report) model {
	ti := themeIndex(loadConfig().Theme)
	applyTheme(themes[ti])
	return model{res: res, rep: rep, showPane: true, theme: ti}
}

func (m model) Init() tea.Cmd { return nil }

func (m model) buckets() []Bucket {
	switch m.tab {
	case tabWeekly:
		return m.rep.Weekly
	case tabMonthly:
		return m.rep.Monthly
	default:
		return m.rep.Daily
	}
}

func (m model) rowCount() int {
	if m.tab == tabModels {
		return len(m.rep.Models)
	}
	return len(m.buckets())
}

func (m *model) clampCursor() {
	m.cur[m.tab] = clamp(m.cur[m.tab], 0, m.rowCount()-1)
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
	case tea.MouseMsg:
		switch msg.Button {
		case tea.MouseButtonWheelUp:
			m.cur[m.tab] -= 3
		case tea.MouseButtonWheelDown:
			m.cur[m.tab] += 3
		}
		m.clampCursor()
	case tea.KeyMsg:
		if m.themeMode {
			switch msg.String() {
			case "up", "k":
				m.themeSel = clamp(m.themeSel-1, 0, len(themes)-1)
			case "down", "j":
				m.themeSel = clamp(m.themeSel+1, 0, len(themes)-1)
			case "enter", "t", " ":
				m.theme, m.themeMode = m.themeSel, false
				saveConfig(config{Theme: themes[m.theme].name})
			case "esc", "q":
				m.themeSel, m.themeMode = m.themePrev, false
			case "ctrl+c":
				return m, tea.Quit
			}
			applyTheme(themes[m.themeSel])
			return m, nil
		}
		switch msg.String() {
		case "q", "ctrl+c", "esc":
			return m, tea.Quit
		case "t":
			m.themeMode, m.themePrev, m.themeSel = true, m.theme, m.theme
		case "1":
			m.tab = tabDaily
		case "2":
			m.tab = tabWeekly
		case "3":
			m.tab = tabMonthly
		case "4":
			m.tab = tabModels
		case "tab", "l", "right":
			m.tab = (m.tab + 1) % numTabs
		case "shift+tab", "h", "left":
			m.tab = (m.tab + numTabs - 1) % numTabs
		case "up", "k":
			m.cur[m.tab]--
		case "down", "j":
			m.cur[m.tab]++
		case "pgup", "ctrl+u":
			m.cur[m.tab] -= 10
		case "pgdown", "ctrl+d":
			m.cur[m.tab] += 10
		case "g", "home":
			m.cur[m.tab] = 0
		case "G", "end":
			m.cur[m.tab] = m.rowCount() - 1
		case "i", "enter":
			m.showPane = !m.showPane
		case "r":
			if res, err := ScanSource(m.res.Cutoff, m.res.SourceFilter); err == nil {
				m.res, m.rep = res, ComputeReport(res)
			}
		}
		m.clampCursor()
	}
	return m, nil
}

func (m model) View() string {
	if m.w == 0 || m.h == 0 {
		return "loading…"
	}
	bodyH := max(1, m.h-3)
	var body string
	if m.tab == tabModels {
		body = m.modelsView(bodyH)
	} else {
		body = m.bucketsView(bodyH)
	}
	frame := m.headerView() + "\n" + m.tabsView() + "\n" + padLines(body, bodyH) + "\n" + m.footerView()
	if m.themeMode {
		return overlay(frame, m.themeModal(), m.w, m.h)
	}
	return frame
}

func (m model) headerView() string {
	title := stTitle.Render("llmrep")
	scope := "all time"
	if !m.res.Cutoff.IsZero() {
		scope = "since " + m.res.Cutoff.Format("2006-01-02")
	}
	if m.res.SourceFilter != sourceAll {
		scope += " · " + m.res.SourceFilter
	}
	left := title + stDim.Render("  "+scope)
	summary := stDim.Render(fmt.Sprintf("%s tok · %d calls · ", humanTokens(m.rep.Total.Tokens.Total()), m.rep.Total.Calls)) +
		stAccent.Render(money(m.rep.Total.CostUSD))
	if m.rep.Unpriced > 0 {
		summary += stWarn.Render(fmt.Sprintf(" (+%d unpriced)", m.rep.Unpriced))
	}
	gap := m.w - lipgloss.Width(left) - lipgloss.Width(summary)
	if gap < 1 {
		return left
	}
	return left + strings.Repeat(" ", gap) + summary
}

func (m model) tabsView() string {
	parts := make([]string, 0, numTabs)
	for i, name := range tabNames {
		label := fmt.Sprintf("%d %s", i+1, name)
		if i == m.tab {
			parts = append(parts, stTabOn.Render("● "+label))
		} else {
			parts = append(parts, stTabOff.Render("○ "+label))
		}
	}
	return " " + strings.Join(parts, stDim.Render("  │  "))
}

func (m model) footerView() string {
	left := " ↑↓ move · i breakdown · t theme · tab views · r rescan · q quit"
	if m.tab == tabModels {
		left = " ↑↓ move · t theme · tab views · r rescan · q quit"
	}
	right := fmt.Sprintf("%d/%d ", min(m.cur[m.tab]+1, m.rowCount()), m.rowCount())
	gap := m.w - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 1 {
		gap = 1
	}
	return stHelp.Render(left) + strings.Repeat(" ", gap) + stDim.Render(right)
}

// themeModal is the floating picker box. The highlighted row is applied
// globally before render, so the app behind it previews the theme live.
func (m model) themeModal() string {
	swatch := func(t theme) string {
		sw := func(c lipgloss.Color) string { return lipgloss.NewStyle().Foreground(c).Render("███") }
		return sw(t.accent) + " " + sw(t.warn) + " " + sw(t.dim)
	}
	var b strings.Builder
	b.WriteString(stSection.Render("Theme"))
	for i, t := range themes {
		if i == m.themeSel {
			b.WriteString("\n" + stSel.Render(" ▸ "+padR(t.name, 9)+" ") + "  " + swatch(t))
		} else {
			b.WriteString("\n   " + stDim.Render(padR(t.name, 9)+" ") + "  " + swatch(t))
		}
	}
	b.WriteString("\n\n" + stHelp.Render("↑↓ preview · enter apply · esc cancel"))
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).BorderForeground(cAccent).
		Padding(0, 2).Render(b.String())
}

// overlay composites fg centered over bg, cutting each covered background line
// ANSI-aware so styling on the visible edges survives.
func overlay(bg, fg string, w, h int) string {
	bgLines := strings.Split(bg, "\n")
	fgLines := strings.Split(fg, "\n")
	boxW := lipgloss.Width(fg)
	top := max(0, (h-len(fgLines))/2)
	left := max(0, (w-boxW)/2)
	for i, fl := range fgLines {
		row := top + i
		if row < 0 || row >= len(bgLines) {
			continue
		}
		bl := bgLines[row]
		if pad := left - ansi.StringWidth(bl); pad > 0 {
			bl += strings.Repeat(" ", pad)
		}
		bgLines[row] = ansi.Truncate(bl, left, "") + fl + ansi.TruncateLeft(bl, left+boxW, "")
	}
	return strings.Join(bgLines, "\n")
}

const bucketCols = " %-13s %9s %9s %9s %9s %9s %6s %9s"

const bucketTableW = 81 // rendered width of bucketCols

func (m model) bucketsView(h int) string {
	buckets := m.buckets()
	if len(buckets) == 0 {
		return "\n" + stDim.Render("  (no usage entries in window)")
	}

	sideW := min(m.w-bucketTableW-4, 64)
	side := m.showPane && sideW >= 40

	paneH := 0
	if m.showPane && !side {
		paneH = clamp(len(buckets[m.cur[m.tab]].Models)+2, 4, h-4)
	}
	tableH := h - paneH

	var b strings.Builder
	b.WriteString(stThead.Render(fmt.Sprintf(bucketCols,
		"period", "input", "output", "cache-w", "cache-r", "total", "calls", "cost")))

	vis := max(1, tableH-1)
	cur := m.cur[m.tab]
	off := 0
	if cur >= vis {
		off = cur - vis + 1
	}
	for i := off; i < len(buckets) && i < off+vis; i++ {
		bk := buckets[i]
		t := bk.Tokens
		row := fmt.Sprintf(bucketCols, bk.Key,
			humanTokens(t.Input), humanTokens(t.Output),
			humanTokens(t.CacheWrites()), humanTokens(t.CacheRead),
			humanTokens(t.Total()), fmt.Sprintf("%d", bk.Calls), money(bk.CostUSD))
		b.WriteString("\n")
		if i == cur {
			b.WriteString(stSel.Render(row))
		} else {
			// period keys and money are ASCII, so byte slicing is safe here
			b.WriteString(stDim.Render(row[:15]) + row[15:len(row)-9] + stAccent.Render(row[len(row)-9:]))
		}
	}

	if side {
		sep := strings.TrimRight(strings.Repeat(stDim.Render("│")+"\n", h), "\n")
		return lipgloss.JoinHorizontal(lipgloss.Top,
			padLines(b.String(), h), " ", sep, " ", m.sidePane(buckets[cur], sideW, h))
	}
	if m.showPane {
		for i := strings.Count(b.String(), "\n") + 1; i < tableH; i++ {
			b.WriteString("\n")
		}
		b.WriteString("\n" + m.breakdownPane(buckets[cur], paneH))
	}
	return b.String()
}

// sidePane is the wide-terminal breakdown: full-width cost-share bars plus
// the per-model token split the bucket table has no room for.
func (m model) sidePane(bk Bucket, w, h int) string {
	var b strings.Builder
	b.WriteString(stSection.Render(bk.Key) + stDim.Render(" · by model"))
	rows := clamp((h-1)/4, 1, len(bk.Models))
	for _, a := range bk.Models[:rows] {
		frac := 0.0
		if bk.CostUSD > 0 {
			frac = a.CostUSD / bk.CostUSD
		}
		name := sourceModel(a)
		info := fmt.Sprintf("%d calls · %s tok · %s", a.Calls, humanTokens(a.Tokens.Total()), money(a.CostUSD))
		gap := max(1, w-lipgloss.Width(name)-len(info))
		b.WriteString("\n\n" + stAccent.Render(name) + strings.Repeat(" ", gap) + info)
		b.WriteString("\n" + stAccent.Render(bar(frac, w-7)) + stDim.Render(fmt.Sprintf(" %5.1f%%", frac*100)))
		b.WriteString("\n" + stDim.Render(trunc(fmt.Sprintf("in %s · out %s · cache-w %s · cache-r %s",
			humanTokens(a.Tokens.Input), humanTokens(a.Tokens.Output),
			humanTokens(a.Tokens.CacheWrites()), humanTokens(a.Tokens.CacheRead)), w)))
	}
	if rows < len(bk.Models) {
		b.WriteString("\n\n" + stDim.Render(fmt.Sprintf("… +%d more", len(bk.Models)-rows)))
	}
	return padLines(b.String(), h)
}

func (m model) breakdownPane(bk Bucket, h int) string {
	title := " " + bk.Key + " by model "
	rule := stDim.Render("───") + stSection.Render(title) +
		stDim.Render(strings.Repeat("─", max(0, m.w-lipgloss.Width(title)-4)))

	var b strings.Builder
	b.WriteString(rule)
	maxCost := 0.0
	for _, a := range bk.Models {
		if a.CostUSD > maxCost {
			maxCost = a.CostUSD
		}
	}
	rows := min(len(bk.Models), max(1, h-1))
	for _, a := range bk.Models[:rows] {
		frac := 0.0
		if maxCost > 0 {
			frac = a.CostUSD / maxCost
		}
		b.WriteString(fmt.Sprintf("\n   %s %6d calls %9s tok  %s  %s",
			stAccent.Render(padR(sourceModel(a), 18)), a.Calls,
			humanTokens(a.Tokens.Total()), stAccent.Render(bar(frac, 16)), money(a.CostUSD)))
	}
	return b.String()
}

func (m model) modelsView(h int) string {
	models := m.rep.Models
	if len(models) == 0 {
		return "\n" + stDim.Render("  (no usage entries in window)")
	}
	var b strings.Builder
	b.WriteString(stThead.Render(fmt.Sprintf(" %-7s %-20s %6s %9s %9s %9s %9s %9s  %s",
		"source", "model", "calls", "input", "output", "cache-w", "cache-r", "cost", "share")))

	maxCost := 0.0
	for _, a := range models {
		if a.CostUSD > maxCost {
			maxCost = a.CostUSD
		}
	}
	barW := clamp(m.w-90, 16, 48)
	vis := max(1, h-1)
	cur := m.cur[m.tab]
	off := 0
	if cur >= vis {
		off = cur - vis + 1
	}
	for i := off; i < len(models) && i < off+vis; i++ {
		a := models[i]
		frac := 0.0
		if maxCost > 0 {
			frac = a.CostUSD / maxCost
		}
		row := fmt.Sprintf(" %-7s %-20s %6d %9s %9s %9s %9s %9s  ",
			a.Source, shortModel(a.Model), a.Calls, humanTokens(a.Tokens.Input), humanTokens(a.Tokens.Output),
			humanTokens(a.Tokens.CacheWrites()), humanTokens(a.Tokens.CacheRead), money(a.CostUSD))
		b.WriteString("\n")
		if i == cur {
			b.WriteString(stSel.Render(row + bar(frac, barW)))
		} else {
			b.WriteString(row + stAccent.Render(bar(frac, barW)))
		}
	}
	return b.String()
}

func bar(frac float64, width int) string {
	if frac < 0 {
		frac = 0
	}
	if frac > 1 {
		frac = 1
	}
	fill := int(frac*float64(width) + 0.5)
	return strings.Repeat("█", fill) + strings.Repeat("░", width-fill)
}
