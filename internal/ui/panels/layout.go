// Package panels renders the Viridian rice-style TUI layout.
package panels

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/trentjhn/viridian/internal/store"
	"github.com/trentjhn/viridian/internal/tracker"
	"github.com/trentjhn/viridian/internal/ui/styles"
)

// Tab identifies which view is active inside the main content panel.
type Tab int

const (
	TabActivity Tab = iota
	TabStats
	TabMemory
	TabDiffs
)

// State is the read-only snapshot Render needs to draw a frame.
type State struct {
	ActiveTab    Tab
	Events       []store.Event
	SessionStart time.Time
	Err          error

	CurrentSession  string
	Stats           tracker.Summary
	TranscriptStats tracker.Summary
	DiffIdx         int
	DiffScroll      int
	DiffFileView    *FileView
	ShellContent      string
	ShellFocused      bool
	ShellExited       bool
	ShellPaneH        int
	ShellRows         int
	ShellScrollOffset int
	ShellTotalLines   int

	// Memory
	Memories []store.SessionMemory
	CWD      string

	// Copy mode
	CopyMode      bool
	CopyBlocks    []string
	CopyInput     string
	CopyScroll    int
	CopyFlash     string
	CopyFlashTime time.Time
}

const innerPadH = 2

// ShellDimensions computes the shell pane height based on focus state.
// When the shell is focused, it gets ~70% of available space.
// When panels are focused, the shell gets ~30%.
func ShellDimensions(focused bool, totalHeight int) (paneH, rows int) {
	chrome := 2 // top bar + tab strip
	available := totalHeight - chrome
	if focused {
		paneH = available * 70 / 100
	} else {
		paneH = available * 30 / 100
	}
	// Minimums: shell needs at least 8 (prompt + status), panels need at least 6
	if paneH < 8 {
		paneH = 8
	}
	maxShell := available - 6
	if paneH > maxShell {
		paneH = maxShell
	}
	rows = paneH - 2
	if rows < 1 {
		rows = 1
	}
	return
}

// Render composes the full frame: top strip, tab strip, main panel, shell pane.
func Render(width, height int, state State) string {
	if width < 40 || height < 10 {
		return tooSmall(width, height)
	}

	top := topBar(width, state)
	tabs := tabStrip(width, state.ActiveTab, state.ShellFocused)

	topH := lipgloss.Height(top)
	tabH := lipgloss.Height(tabs)

	shellPaneH := state.ShellPaneH
	if shellPaneH < 8 {
		shellPaneH = 8
	}

	mainH := height - topH - tabH - shellPaneH
	showShell := mainH >= 6
	if !showShell {
		mainH = height - topH - tabH
	}
	if mainH < 3 {
		mainH = 3
	}

	innerH := mainH - 2
	innerW := width - 2
	contentW := innerW - (innerPadH * 2)
	if contentW < 1 {
		contentW = 1
	}

	// Flash message in top bar (2-second display)
	if state.CopyFlash != "" && time.Since(state.CopyFlashTime) < 2*time.Second {
		top = flashTopBar(width, state.CopyFlash)
	}

	var body string
	if state.CopyMode {
		body = copyModeTab(contentW, innerH, state)
	} else {
		switch state.ActiveTab {
		case TabStats:
			body = statsTab(contentW, innerH, state)
		case TabMemory:
			body = memoryTab(contentW, innerH, state.Memories)
		case TabDiffs:
			body = renderDiffsTab(contentW, innerH, state.Events, state.DiffIdx, state.DiffScroll, state.DiffFileView, state.CWD)
		default:
			body = activityTab(contentW, innerH, filterEventsByCWD(state.Events, state.CWD))
		}
	}

	var mainBorder lipgloss.Border
	var mainBorderColor string
	if state.ShellFocused {
		mainBorder = lipgloss.RoundedBorder()
		mainBorderColor = styles.ColorDim
	} else {
		mainBorder = lipgloss.DoubleBorder()
		mainBorderColor = styles.ColorEmerald
	}
	mainBG := styles.ColorPanel
	if !state.ShellFocused {
		mainBG = styles.ColorPanelFocused
	}
	main := lipgloss.NewStyle().
		Border(mainBorder).
		BorderForeground(lipgloss.Color(mainBorderColor)).
		BorderBackground(lipgloss.Color(styles.ColorBackground)).
		Background(lipgloss.Color(mainBG)).
		Width(innerW).
		Height(innerH).
		Padding(0, innerPadH).
		Render(body)

	var frame string
	if !showShell {
		frame = lipgloss.JoinVertical(lipgloss.Left, top, tabs, main)
	} else {
		shell := renderShellPane(width, shellPaneH, state.ShellContent, state.ShellFocused, state.ShellExited, state.ShellScrollOffset, state.ShellTotalLines)
		frame = lipgloss.JoinVertical(lipgloss.Left, top, tabs, main, shell)
	}

	return fillBackground(frame, width, height)
}

// fillBackground forces our forest-green background across the entire frame.
//
// Lipgloss emits \x1b[0m (full SGR reset) between every styled span, which
// clears the background to the terminal's native color. We replace ALL such
// resets in the final output with a reset that immediately re-applies our
// background, then pad every line to the full terminal width and fill any
// remaining rows. The result is a seamless forest-green canvas with zero
// bleed-through regardless of terminal or IDE theme.
func fillBackground(frame string, width, height int) string {
	bg := "\x1b[48;2;13;42;30m" // ColorBackground #0d2a1e

	// Nuclear fix: rewrite every SGR reset so it re-applies our background.
	// \x1b[0m  — full reset (most common, emitted by Lipgloss everywhere)
	// \x1b[m   — shorthand for full reset
	// \x1b[49m — background-only reset
	frame = strings.ReplaceAll(frame, "\x1b[0m", "\x1b[0;48;2;13;42;30m")
	frame = strings.ReplaceAll(frame, "\x1b[m", "\x1b[0;48;2;13;42;30m")
	frame = strings.ReplaceAll(frame, "\x1b[49m", "\x1b[48;2;13;42;30m")

	lines := strings.Split(frame, "\n")
	out := make([]string, height)
	emptyLine := bg + strings.Repeat(" ", width)

	for i := 0; i < height; i++ {
		if i < len(lines) && lines[i] != "" {
			visible := lipgloss.Width(lines[i])
			pad := width - visible
			if pad > 0 {
				out[i] = bg + lines[i] + bg + strings.Repeat(" ", pad)
			} else {
				out[i] = bg + lines[i]
			}
		} else {
			out[i] = emptyLine
		}
	}
	return strings.Join(out, "\n")
}

// tooSmall renders a centered "terminal too small" message for tiny viewports.
func tooSmall(width, height int) string {
	if width < 1 {
		width = 1
	}
	if height < 1 {
		height = 1
	}
	msg := styles.Dim.Render("terminal too small — resize to at least 40x10")
	return lipgloss.Place(
		width, height,
		lipgloss.Center, lipgloss.Center,
		msg,
	)
}

// ─── top status strip ────────────────────────────────────────────────────

func topBar(width int, state State) string {
	sessionID := "—"
	if state.CurrentSession != "" {
		id := state.CurrentSession
		if len(id) > 4 {
			id = id[:4]
		}
		sessionID = id
	}

	elapsed := "—"
	if !state.SessionStart.IsZero() {
		elapsed = compactDuration(time.Since(state.SessionStart))
	}

	tools := fmt.Sprintf("%d tools", len(state.Events))

	sep := styles.Dim.Render("  ·  ")
	left := styles.Primary.Render("viridian") + sep +
		styles.Dim.Render("session "+sessionID) + sep +
		styles.Dim.Render(elapsed) + sep +
		styles.Dim.Render(tools)

	// 1 char left pad to match the bottom strip's visual rhythm.
	left = " " + left

	gap := width - lipgloss.Width(left)
	if gap < 0 {
		gap = 0
	}
	bar := left + strings.Repeat(" ", gap)

	return lipgloss.NewStyle().
		Background(lipgloss.Color(styles.ColorPanel)).
		Width(width).
		Render(bar)
}

// ─── tab strip ──────────────────────────────────────────────────────────

func tabStrip(width int, active Tab, shellFocused bool) string {
	labels := []struct {
		tab  Tab
		n    string
		name string
	}{
		{TabActivity, "1", "Activity"},
		{TabStats, "2", "Stats"},
		{TabMemory, "3", "Memory"},
		{TabDiffs, "4", "Diffs"},
	}

	amberBold := styles.Amber.Bold(true)

	parts := make([]string, 0, len(labels))
	for _, l := range labels {
		var seg string
		if l.tab == active {
			seg = amberBold.Render("["+l.n+"] ") + amberBold.Render(l.name)
		} else {
			seg = styles.Dim.Render("["+l.n+"] ") + styles.Dim.Render(l.name)
		}
		parts = append(parts, seg)
	}

	left := " " + strings.Join(parts, " ")
	var right string
	if shellFocused {
		right = styles.Amber.Bold(true).Render("▸ SHELL") +
			styles.Dim.Render("  ·  ctrl+s to switch ")
	} else {
		right = styles.Primary.Bold(true).Render("▸ PANELS") +
			styles.Dim.Render("  ·  ctrl+s for shell · q quit ")
	}

	gap := width - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 0 {
		gap = 0
	}
	bar := left + strings.Repeat(" ", gap) + right

	return lipgloss.NewStyle().
		Background(lipgloss.Color(styles.ColorPanel)).
		Width(width).
		Render(bar)
}

// ─── activity tab ────────────────────────────────────────────────────────

func activityTab(innerW, innerH int, events []store.Event) string {
	if innerH < 1 {
		return ""
	}
	title := styles.Primary.Bold(true).Render("Activity")
	bodyLines := innerH - 2 // title + blank row
	if bodyLines < 1 {
		bodyLines = 1
	}
	body := buildEventList(innerW, bodyLines, formatEvents(events))
	return lipgloss.JoinVertical(lipgloss.Left, title, "", body)
}

func buildEventList(innerW, maxLines int, events []string) string {
	_ = innerW
	if len(events) == 0 {
		return styles.Dim.Render("no tool calls yet")
	}
	if maxLines < 1 {
		maxLines = 1
	}
	if len(events) > maxLines {
		events = events[:maxLines]
	}
	return strings.Join(events, "\n")
}

func formatEvents(events []store.Event) []string {
	now := time.Now()
	out := make([]string, 0, len(events))
	for _, e := range events {
		ts, err := time.Parse(time.RFC3339Nano, e.Ts)
		var rel string
		if err != nil {
			rel = "—"
		} else {
			rel = relTime(now.Sub(ts))
		}
		name := colorTool(e.ToolName)
		line := fmt.Sprintf("%s  %s", styles.Dim.Render(rel), name)
		out = append(out, line)
	}
	return out
}

func relTime(d time.Duration) string {
	switch {
	case d < time.Second:
		return "now"
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	default:
		return fmt.Sprintf("%dh", int(d.Hours()))
	}
}

func compactDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	default:
		return fmt.Sprintf("%dh%02dm", int(d.Hours()), int(d.Minutes())%60)
	}
}

func colorTool(name string) string {
	switch name {
	case "Bash":
		return styles.Amber.Render(name)
	case "Edit", "Write", "NotebookEdit":
		return lipgloss.NewStyle().
			Foreground(lipgloss.Color(styles.ColorLavender)).
			Render(name)
	default:
		return styles.Primary.Render(name)
	}
}

// filterEventsByCWD returns only events whose file paths are under the given
// directory. Events without a file path (e.g. Bash) are included by default.
func filterEventsByCWD(events []store.Event, cwd string) []store.Event {
	if cwd == "" {
		return events
	}
	var result []store.Event
	for _, e := range events {
		fp := extractFilePath(e.InputJSON)
		if fp == "" || isUnderCWD(fp, cwd) {
			result = append(result, e)
		}
	}
	return result
}

func extractFilePath(inputJSON string) string {
	if inputJSON == "" {
		return ""
	}
	var input struct {
		FilePath string `json:"file_path"`
		Path     string `json:"path"`
	}
	if err := json.Unmarshal([]byte(inputJSON), &input); err != nil {
		return ""
	}
	if input.FilePath != "" {
		return input.FilePath
	}
	return input.Path
}

func isUnderCWD(filePath, cwd string) bool {
	rel, err := filepath.Rel(cwd, filePath)
	if err != nil {
		return false
	}
	return !strings.HasPrefix(rel, "..")
}

// ─── stats tab ───────────────────────────────────────────────────────────

const statLabelWidth = 16

func statsTab(innerW, innerH int, state State) string {
	if innerH < 1 {
		return ""
	}
	title := styles.Primary.Bold(true).Render("Stats")

	ts := state.TranscriptStats
	hs := state.Stats

	model := "—"
	if ts.Model != "" {
		model = ts.Model
	}

	totalCalls := "—"
	if hs.TotalCalls > 0 {
		totalCalls = fmt.Sprintf("%d", hs.TotalCalls)
	}

	tokens := "—"
	if ts.RealData && ts.RealTokens > 0 {
		tokens = formatNumber(ts.RealTokens)
	} else if hs.EstTokens > 0 {
		tokens = "~" + formatNumber(hs.EstTokens)
	}

	cacheRate := "—"
	if ts.RealData && ts.CacheRate > 0 {
		cacheRate = fmt.Sprintf("%.0f%%", ts.CacheRate)
	}

	topTool := "—"
	if hs.TopTool != "" {
		topTool = hs.TopTool
	}

	turns := "—"
	if ts.RealData && ts.Turns > 0 {
		turns = fmt.Sprintf("%d", ts.Turns)
	}

	rows := []struct {
		label string
		value string
		model bool
	}{
		{"Model", model, true},
		{"Tool calls", totalCalls, false},
		{"Tokens", tokens, false},
		{"Cache rate", cacheRate, false},
		{"Top tool", topTool, true},
		{"Turns", turns, false},
	}

	lines := make([]string, 0, len(rows)+2)
	lines = append(lines, title, "")
	for _, r := range rows {
		lines = append(lines, statRow(innerW, r.label, r.value, r.model))
	}

	if len(lines) > innerH {
		lines = lines[:innerH]
	}
	return lipgloss.JoinVertical(lipgloss.Left, lines...)
}

func statRow(innerW int, label, value string, isModel bool) string {
	labelStyle := styles.Dim.Width(statLabelWidth)
	l := labelStyle.Render(label)

	var v string
	if isModel {
		v = styles.Primary.Render(value)
	} else {
		v = styles.Amber.Render(value)
	}

	pad := innerW - lipgloss.Width(l) - lipgloss.Width(v)
	if pad < 1 {
		pad = 1
	}
	return l + strings.Repeat(" ", pad) + v
}

// formatNumber adds comma separators: 142847 → "142,847"
func formatNumber(n int) string {
	s := fmt.Sprintf("%d", n)
	if len(s) <= 3 {
		return s
	}
	var result []byte
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			result = append(result, ',')
		}
		result = append(result, byte(c))
	}
	return string(result)
}

// ─── copy mode tab ──────────────────────────────────────────────────────

func copyModeTab(innerW, innerH int, state State) string {
	title := styles.Amber.Bold(true).Render("COPY MODE")
	help := styles.Dim.Render("enter: copy all · 2-3: range · 3: single · esc: cancel")

	var inputLine string
	if state.CopyInput != "" {
		inputLine = styles.Primary.Render("Selection: ") + styles.Amber.Render(state.CopyInput)
	}

	var blockLines []string
	for i, block := range state.CopyBlocks {
		num := styles.Amber.Bold(true).Render(fmt.Sprintf("[%d]", i+1))
		preview := truncateBlock(block, innerW-6)
		blockLines = append(blockLines, num+" "+preview)
		blockLines = append(blockLines, "")
	}

	lines := make([]string, 0, len(blockLines)+4)
	lines = append(lines, title, "")
	lines = append(lines, blockLines...)
	if inputLine != "" {
		lines = append(lines, inputLine)
	}
	lines = append(lines, "", help)

	if state.CopyScroll > 0 && state.CopyScroll < len(lines) {
		lines = lines[state.CopyScroll:]
	}

	if len(lines) > innerH {
		lines = lines[:innerH]
	}
	return lipgloss.JoinVertical(lipgloss.Left, lines...)
}

func truncateBlock(block string, maxW int) string {
	_ = maxW
	lines := strings.Split(block, "\n")
	if len(lines) <= 3 {
		return block
	}
	preview := strings.Join(lines[:3], "\n")
	return preview + "\n" + styles.Dim.Render("...")
}

func flashTopBar(width int, msg string) string {
	bar := " " + styles.Amber.Bold(true).Render(msg)
	gap := width - lipgloss.Width(bar)
	if gap < 0 {
		gap = 0
	}
	return lipgloss.NewStyle().
		Background(lipgloss.Color(styles.ColorPanel)).
		Width(width).
		Render(bar + strings.Repeat(" ", gap))
}

// ─── memory tab ──────────────────────────────────────────────────────────

func memoryTab(innerW, innerH int, memories []store.SessionMemory) string {
	if len(memories) == 0 {
		return placeholder(innerW, innerH, "no session memories yet — memories appear after your first session ends")
	}

	title := styles.Primary.Bold(true).Render("Memory")
	countLabel := styles.Dim.Render(fmt.Sprintf("%d sessions", len(memories)))
	header := title + "  " + countLabel

	lines := []string{header, ""}

	for _, m := range memories {
		dur := compactDuration(time.Duration(m.DurationSecs) * time.Second)
		model := m.Model
		if model == "" {
			model = "unknown"
		}
		meta := styles.Dim.Render(fmt.Sprintf("%s · %s · %d turns", dur, model, m.Turns))
		lines = append(lines, "  "+meta)

		if m.FinalSummary != "" {
			summary := m.FinalSummary
			if len(summary) > 120 {
				summary = summary[:120] + "..."
			}
			lines = append(lines, "  "+styles.Primary.Render(summary))
		}

		files := m.ParseFilesTouched()
		if len(files) > 0 {
			var display []string
			for _, f := range files {
				display = append(display, filepath.Base(f))
			}
			fileStr := strings.Join(display, ", ")
			if len(display) > 5 {
				fileStr = strings.Join(display[:5], ", ") + fmt.Sprintf(", +%d", len(display)-5)
			}
			lines = append(lines, "  "+styles.Dim.Render("Files: "+fileStr))
		}

		msgs := m.ParseUserMessages()
		if len(msgs) > 0 {
			lines = append(lines, "  "+styles.Dim.Render(fmt.Sprintf("Messages: %d captured", len(msgs))))
		}

		lines = append(lines, "")
	}

	if len(lines) > innerH {
		lines = lines[:innerH]
	}
	return lipgloss.JoinVertical(lipgloss.Left, lines...)
}

func placeholder(innerW, innerH int, msg string) string {
	if innerW < 1 {
		innerW = 1
	}
	if innerH < 1 {
		innerH = 1
	}
	return lipgloss.Place(
		innerW, innerH,
		lipgloss.Center, lipgloss.Center,
		styles.Dim.Render(msg),
	)
}
