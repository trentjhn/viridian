# UX Fixes Implementation Plan

> **For Claude:** REQUIRED SUB-SKILL: Use executing-plans (if available) or follow manually to implement this plan task-by-task.

**Goal:** Implement all 7 UX fixes from the 2026-04-16 design brainstorm — new keybinding, focus feedback (4 signals), diffs tab redesign, shell exit handling, and IntroProfile consolidation.

**Architecture:** Changes span 3 layers: input handling (app.go), rendering (layout.go, shellpane.go, diffs.go, terminal.go), and command wiring (cmd/*.go). The frozen contract pattern applies — finalize `panels.State` and `Terminal.Render` signatures before dispatching parallel agents.

**Tech Stack:** Go 1.26, BubbleTea v1.3.10, Lipgloss, Cobra

**Design doc:** `docs/plans/2026-04-16-ux-fixes-design.md`

**Commit policy:** Do NOT commit. TJ reviews diffs manually.

---

## Agent Deployment Strategy

```
Phase A (serial)  → Agent Alpha: frozen contracts + focus system
Phase B (parallel) → Agent Beta: diffs tab redesign
                   → Agent Gamma: IntroProfile + remove vir intro
Phase C (serial)  → Agent Delta: robustness pass + shell exit + go-reviewer
```

**Agent selection rationale** (from agent-catalog):
- Alpha does the serial contract-freezing work — no agent role needed, just careful sequential implementation
- Beta and Gamma are independent once contracts are frozen — true parallelism
- Delta self-selects as **go-reviewer** + **code-reviewer** combo for the final quality pass

**Skill activation for build session:**
- `deslop` — after each phase, clean up any AI-generated comments
- `session-handoff` — at end of build session

---

## Phase A: Frozen Contracts + Focus System (Serial — Agent Alpha)

### Task 1: Add focused background color to palette

**Files:**
- Modify: `internal/ui/styles/palette.go`

**Step 1: Add the new color constant**

In `palette.go`, add `ColorPanelFocused` between `ColorPanel` and `ColorPrimary`:

```go
ColorPanel        = "#112920" // Slightly lighter for panel contrast
ColorPanelFocused = "#152f24" // Focused pane — one step brighter than panel
ColorPrimary      = "#95d5b2" // Sage mint — labels, active text
```

**Step 2: Verify build**

Run: `go build ./...`
Expected: clean

---

### Task 2: Update Terminal.Render signature (frozen contract)

**Files:**
- Modify: `internal/pty/terminal.go`

**Step 1: Add `focused` parameter to Render**

Change the signature at line 46:

```go
func (t *Terminal) Render(width, height int, focused bool) string {
```

Change the cursor line at line 87:

```go
isCursor := focused && cursorVisible && x == cur.X && y == cur.Y
```

**Step 2: Update the single call site in app.go**

In `internal/ui/app.go` line 167, update:

```go
shellContent = m.terminal.Render(shellCols, panels.ShellRows, m.shellFocused)
```

**Step 3: Verify build + tests**

Run: `go build ./... && go vet ./... && go test ./internal/pty/...`
Expected: all pass

---

### Task 3: Add ShellExited to panels.State (frozen contract)

**Files:**
- Modify: `internal/ui/panels/layout.go`

**Step 1: Add field to State struct**

After `ShellFocused bool` (line 37), add:

```go
ShellExited  bool
```

**Step 2: Verify build**

Run: `go build ./...`
Expected: clean (field unused is fine in a struct)

---

### Task 4: Replace Ctrl+Space with Ctrl+S

**Files:**
- Modify: `internal/ui/app.go`

**Step 1: Replace keybinding**

At line 84, change:

```go
if msg.Type == tea.KeyCtrlAt {
```

to:

```go
if msg.Type == tea.KeyCtrlS {
```

**Step 2: Verify build**

Run: `go build ./...`
Expected: clean

---

### Task 5: Add mouse support

**Files:**
- Modify: `internal/ui/app.go`
- Modify: `cmd/watch.go`

**Step 1: Add mouse option to BubbleTea program**

In `cmd/watch.go` line 60, add `tea.WithMouseCellMotion()`:

```go
if _, err := tea.NewProgram(app, tea.WithAltScreen(), tea.WithoutSignalHandler(), tea.WithMouseCellMotion()).Run(); err != nil {
```

**Step 2: Add mouse handler in Update**

In `internal/ui/app.go`, add a `tea.MouseMsg` case inside the `switch msg := msg.(type)` block, after the `tea.KeyMsg` case:

```go
case tea.MouseMsg:
	if msg.Action != tea.MouseActionPress || msg.Button != tea.MouseButtonLeft {
		return m, nil
	}
	// Shell pane occupies the bottom ShellPaneH rows.
	shellTop := m.height - panels.ShellPaneH
	if msg.Y >= shellTop {
		m.shellFocused = true
	} else {
		m.shellFocused = false
	}
	return m, nil
```

**Step 3: Verify build**

Run: `go build ./...`
Expected: clean

---

### Task 6: Focus feedback — label badge in tab strip

**Files:**
- Modify: `internal/ui/panels/layout.go`

**Step 1: Replace hint text in tabStrip function**

Replace the current hint block (lines 195-199):

```go
var right string
if shellFocused {
	right = styles.Dim.Render("·  ctrl+space for tabs ")
} else {
	right = styles.Dim.Render("·  ctrl+space for shell · q to quit ")
}
```

with:

```go
var right string
if shellFocused {
	right = styles.Amber.Bold(true).Render("▸ SHELL") +
		styles.Dim.Render("  ·  ctrl+s to switch ")
} else {
	right = styles.Primary.Bold(true).Render("▸ PANELS") +
		styles.Dim.Render("  ·  ctrl+s for shell · q quit ")
}
```

**Step 2: Verify build**

Run: `go build ./...`
Expected: clean

---

### Task 7: Focus feedback — double border on focused pane

**Files:**
- Modify: `internal/ui/panels/layout.go`
- Modify: `internal/ui/panels/shellpane.go`

**Step 1: Update main panel border in Render function**

In `layout.go`, replace the main panel styling block (lines 88-98):

```go
mainBorderColor := styles.ColorEmerald
if state.ShellFocused {
	mainBorderColor = styles.ColorDim
}
main := lipgloss.NewStyle().
	Border(lipgloss.RoundedBorder()).
	BorderForeground(lipgloss.Color(mainBorderColor)).
	Width(innerW).
	Height(innerH).
	Padding(0, innerPadH).
	Render(body)
```

with:

```go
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
	Background(lipgloss.Color(mainBG)).
	Width(innerW).
	Height(innerH).
	Padding(0, innerPadH).
	Render(body)
```

**Step 2: Update shell pane border in renderShellPane**

In `shellpane.go`, replace the entire function body:

```go
func renderShellPane(width, height int, content string, focused bool) string {
	var border lipgloss.Border
	var borderColor string
	if focused {
		border = lipgloss.DoubleBorder()
		borderColor = styles.ColorEmerald
	} else {
		border = lipgloss.RoundedBorder()
		borderColor = styles.ColorDim
	}

	bg := styles.ColorPanel
	if focused {
		bg = styles.ColorPanelFocused
	}

	innerH := height - 2
	innerW := width - 2
	if innerH < 1 {
		innerH = 1
	}
	if innerW < 1 {
		innerW = 1
	}

	return lipgloss.NewStyle().
		Border(border).
		BorderForeground(lipgloss.Color(borderColor)).
		Background(lipgloss.Color(bg)).
		Width(innerW).
		Height(innerH).
		Render(content)
}
```

**Step 3: Verify build**

Run: `go build ./...`
Expected: clean

---

### Task 8: Shell exit handling

**Files:**
- Modify: `internal/ui/app.go`
- Modify: `internal/ui/panels/shellpane.go`
- Modify: `internal/ui/panels/layout.go`

**Step 1: Add shellExited field to AppModel**

In `app.go`, add after `shellFocused bool`:

```go
shellExited  bool
```

**Step 2: Handle shellDoneMsg**

Replace the current handler (lines 154-155):

```go
case shellDoneMsg:
	// Shell exited — stop re-arming the output listener.
```

with:

```go
case shellDoneMsg:
	m.shellExited = true
	m.shellFocused = false
```

**Step 3: Add restart logic in Ctrl+S handler**

Replace the simple toggle (around line 84-87):

```go
if msg.Type == tea.KeyCtrlS {
	m.shellFocused = !m.shellFocused
	return m, nil
}
```

with:

```go
if msg.Type == tea.KeyCtrlS {
	if m.shellExited {
		shellCols := m.width - 2
		term := pty.NewTerminal(shellCols, panels.ShellRows)
		shell, err := pty.Start(shellCols, panels.ShellRows, term)
		if err == nil {
			m.shell = shell
			m.terminal = term
			m.shellExited = false
			m.shellFocused = true
			return m, waitForShellOutput(m.shell)
		}
		return m, nil
	}
	m.shellFocused = !m.shellFocused
	return m, nil
}
```

**Step 4: Pass ShellExited through to View**

In `app.go` View(), add to the State literal:

```go
ShellExited:    m.shellExited,
```

**Step 5: Update shellpane.go to show exited state**

Add an `exited` parameter and handle it:

```go
func renderShellPane(width, height int, content string, focused bool, exited bool) string {
	if exited {
		innerH := height - 2
		innerW := width - 2
		if innerH < 1 {
			innerH = 1
		}
		if innerW < 1 {
			innerW = 1
		}
		msg := styles.Dim.Render("shell exited · ctrl+s to restart")
		exitedContent := lipgloss.Place(innerW, innerH, lipgloss.Center, lipgloss.Center, msg)
		return lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color(styles.ColorDim)).
			Background(lipgloss.Color(styles.ColorPanel)).
			Width(innerW).
			Height(innerH).
			Render(exitedContent)
	}

	// ... rest of existing focused/unfocused rendering
```

**Step 6: Update the call site in layout.go**

In `layout.go` line 104, add `state.ShellExited`:

```go
shell := renderShellPane(width, ShellPaneH, state.ShellContent, state.ShellFocused, state.ShellExited)
```

**Step 7: Verify build**

Run: `go build ./... && go vet ./...`
Expected: clean

---

### Task 9: Verify all Phase A changes together

**Step 1: Run full test suite**

Run: `go test ./... -count=1`
Expected: all 27+ tests pass

**Step 2: Build binary and manual smoke test**

Run: `go build -o ./vir . && echo "binary built"`
Expected: `binary built`

Manual checklist (for TJ):
- [ ] Launch `./vir watch`, verify Ctrl+S toggles focus
- [ ] Verify double border on focused pane, rounded on unfocused
- [ ] Verify `▸ SHELL` / `▸ PANELS` label in tab strip
- [ ] Verify cursor only shows in shell when shell is focused
- [ ] Verify background tint difference (subtle but present)
- [ ] Click shell pane — should focus shell
- [ ] Click main panel — should focus panels

---

## Phase B: Diffs Tab Redesign (Parallel — Agent Beta)

> **Prerequisite:** Phase A Tasks 1-3 complete (frozen contracts).
> **Independent of:** Phase B has no file overlap with Gamma.

### Task 10: Rewrite diffs.go — full-pane hunk navigator

**Files:**
- Modify: `internal/ui/panels/diffs.go`

**Step 1: Rewrite renderDiffsTab**

Replace the entire file content with:

```go
package panels

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/trentjhn/viridian/internal/diff"
	"github.com/trentjhn/viridian/internal/store"
	"github.com/trentjhn/viridian/internal/ui/styles"
)

type diffEvent struct {
	event    store.Event
	payloads []diff.DiffPayload
}

func renderDiffsTab(innerW, innerH int, events []store.Event, selectedIdx, scrollOffset int) string {
	if innerH < 1 {
		return ""
	}

	diffEvents := filterDiffEvents(events)
	if len(diffEvents) == 0 {
		return emptyDiffsState(innerW, innerH)
	}

	if selectedIdx < 0 {
		selectedIdx = 0
	}
	if selectedIdx >= len(diffEvents) {
		selectedIdx = len(diffEvents) - 1
	}

	// Reserve 1 line for the bottom nav bar.
	bodyH := innerH - 1
	if bodyH < 1 {
		bodyH = 1
	}

	body := renderDiffBody(diffEvents[selectedIdx], innerW, bodyH, scrollOffset)
	nav := renderNavBar(innerW, selectedIdx, len(diffEvents), diffEvents[selectedIdx])

	return lipgloss.JoinVertical(lipgloss.Left, body, nav)
}

func filterDiffEvents(events []store.Event) []diffEvent {
	var result []diffEvent
	for _, e := range events {
		payloads, err := diff.Extract(e)
		if err != nil || len(payloads) == 0 {
			continue
		}
		result = append(result, diffEvent{event: e, payloads: payloads})
	}
	return result
}

func emptyDiffsState(innerW, innerH int) string {
	if innerW < 1 {
		innerW = 1
	}
	if innerH < 1 {
		innerH = 1
	}
	return lipgloss.Place(
		innerW, innerH,
		lipgloss.Center, lipgloss.Center,
		styles.Dim.Render("no file edits yet in this session"),
	)
}

func renderDiffBody(de diffEvent, width, height, scrollOffset int) string {
	var sections []string
	for i, p := range de.payloads {
		rendered := diff.Render(p, width)
		if rendered == "" {
			rendered = styles.Dim.Render("(no changes)")
		}
		if i > 0 {
			sep := styles.Dim.Render(strings.Repeat("─", width))
			sections = append(sections, sep)
		}
		sections = append(sections, rendered)
	}

	full := strings.Join(sections, "\n")
	allLines := strings.Split(full, "\n")

	if scrollOffset > 0 {
		if scrollOffset >= len(allLines) {
			scrollOffset = len(allLines) - 1
		}
		if scrollOffset < 0 {
			scrollOffset = 0
		}
		allLines = allLines[scrollOffset:]
	}

	if len(allLines) > height {
		allLines = allLines[:height]
	}

	for len(allLines) < height {
		allLines = append(allLines, "")
	}

	return lipgloss.NewStyle().Width(width).Render(strings.Join(allLines, "\n"))
}

func renderNavBar(width, idx, total int, de diffEvent) string {
	// Build relative path: use dir/file format for context.
	filePath := de.payloads[0].FilePath
	dir := filepath.Dir(filePath)
	base := filepath.Base(filePath)
	relPath := filepath.Join(dir, base)

	// Counter: ◂ 2 / 7 ▸
	leftArrow := styles.Dim.Render("◂")
	rightArrow := styles.Dim.Render("▸")
	if idx > 0 {
		leftArrow = styles.Primary.Render("◂")
	}
	if idx < total-1 {
		rightArrow = styles.Primary.Render("▸")
	}
	counter := fmt.Sprintf("%s %d / %d %s", leftArrow, idx+1, total, rightArrow)

	// File path in dim.
	pathStr := styles.Dim.Render(relPath)

	nav := counter + "   " + pathStr

	// Center the nav bar.
	navWidth := lipgloss.Width(nav)
	pad := (width - navWidth) / 2
	if pad < 0 {
		pad = 0
	}

	return strings.Repeat(" ", pad) + nav
}
```

**Step 2: Verify build + existing tests**

Run: `go build ./... && go test ./internal/diff/... -count=1`
Expected: all pass

---

### Task 11: Increase diff context lines

**Files:**
- Modify: `internal/diff/render.go`

**Step 1: Check gotextdiff unified diff context**

The `gotextdiff.ToUnified` function uses a default context of 3 lines.
Look at the function signature — if it accepts a context parameter, increase
to 7. If not, this is controlled by the edits themselves and we skip this task.

Run: `grep -n "ToUnified" /Users/t-rawww/Projects/viridian/internal/diff/render.go`

If ToUnified has a context lines parameter, set it to 7 for more surrounding
code visibility. If it doesn't, skip — the current 3-line default is baked
into gotextdiff.

**Step 2: Verify build**

Run: `go build ./...`
Expected: clean

---

## Phase C: IntroProfile + Remove vir intro (Parallel — Agent Gamma)

> **Prerequisite:** None — fully independent.
> **Independent of:** No file overlap with Beta.

### Task 12: Switch vir watch to always use IntroProfile

**Files:**
- Modify: `cmd/watch.go`

**Step 1: Replace animation profile logic**

In `cmd/watch.go`, replace lines 33-38:

```go
// First-run gets the long-form showcase; everyone else gets
// the fast daily-driver animation.
profile := animation.WatchProfile
if store.IsFirstRun() {
	profile = animation.IntroProfile
}
```

with:

```go
profile := animation.IntroProfile
```

Also remove the `store` import since `store.IsFirstRun()` is no longer called
here. Check if the `store` import is still needed for other uses in this file
— it's not, since the `MarkFirstRunComplete` call below also becomes unnecessary.

**Step 2: Remove first-run tracking logic**

Remove the post-animation first-run block (lines 48-54):

```go
// Mark first-run complete even if the user skipped the
// animation — the intent is "they've launched at least once."
if engine, ok := finalModel.(animation.Engine); ok && engine.Done() {
	_ = store.MarkFirstRunComplete()
} else {
```

Replace with a simpler done-check:

```go
if engine, ok := finalModel.(animation.Engine); ok && !engine.Done() {
	return nil
}
```

Remove the `store` import from the imports list.

**Step 3: Verify build**

Run: `go build ./...`
Expected: clean

---

### Task 13: Delete vir intro command

**Files:**
- Delete: `cmd/intro.go`
- Modify: `cmd/root.go` (if intro is registered there — check first)

**Step 1: Delete intro.go**

Run: `rm cmd/intro.go`

Note: The `introCmd` registers itself via `init()` in `cmd/intro.go` with
`rootCmd.AddCommand(introCmd)`. Deleting the file removes both the command
and its registration.

**Step 2: Verify build**

Run: `go build ./...`
Expected: clean — the intro command's `init()` is gone with the file.

**Step 3: Verify the CLI**

Run: `go run . --help`
Expected: `intro` should NOT appear in the subcommand list. `watch` should
still be present.

---

## Phase D: Robustness Pass + Final Review (Serial — Agent Delta)

> **Prerequisite:** Phases A, B, C all complete.
> **Agent role:** go-reviewer + code-reviewer

### Task 14: Run full test suite

**Step 1: All tests**

Run: `go test ./... -count=1 -v`
Expected: all tests pass (27+ tests)

**Step 2: Vet**

Run: `go vet ./...`
Expected: clean

---

### Task 15: Build and manual smoke test

**Step 1: Build binary**

Run: `go build -o ./vir .`

**Step 2: Manual testing checklist**

Launch: `./vir watch` (or just `./vir`)

Focus system:
- [ ] Ctrl+S toggles between shell and panels
- [ ] Double border appears on the focused pane
- [ ] Rounded border on the unfocused pane
- [ ] `▸ SHELL` amber label when shell focused
- [ ] `▸ PANELS` mint label when panels focused
- [ ] Shell cursor visible when shell focused, hidden when not
- [ ] Subtle background tint on focused pane
- [ ] Click shell pane → focuses shell
- [ ] Click main panel → focuses panels

Diffs tab:
- [ ] Press 4 to switch to Diffs tab
- [ ] Full-width diff view (no sidebar)
- [ ] Bottom nav bar shows `◂ 1 / N ▸ path/to/file.go`
- [ ] h/l navigates between edits
- [ ] j/k scrolls within current diff
- [ ] Arrow indicators dim when at boundary (first/last)

Shell:
- [ ] Type `echo hello` — output appears
- [ ] Type invalid command — no hang, error shows normally
- [ ] Rapid keystrokes — no lag or dropped characters
- [ ] Up/down arrow — shell history works

Startup:
- [ ] `./vir` uses IntroProfile (longer animation)
- [ ] `./vir watch` uses IntroProfile
- [ ] `./vir intro` shows error (command removed)
- [ ] `./vir --help` does NOT list `intro`

---

### Task 16: Go code review

Deploy the **go-reviewer** agent to review all changed files for:

- Idiomatic Go patterns
- Error handling correctness
- Concurrency safety (PTY restart race conditions)
- Unused imports or variables
- Shadowed builtins

Files to review:
- `internal/ui/app.go`
- `internal/ui/panels/layout.go`
- `internal/ui/panels/shellpane.go`
- `internal/ui/panels/diffs.go`
- `internal/pty/terminal.go`
- `internal/ui/styles/palette.go`
- `cmd/watch.go`

---

### Task 17: Deslop pass

Run the **deslop** skill across all modified files. Remove:
- "What" comments (keep only "why" comments)
- Unnecessary blank lines
- Over-verbose variable names introduced during implementation

---

### Task 18: Session handoff

Write a session handoff to `.sessions/handoff-YYYY-MM-DD-<time>.md` capturing:
- All changes made
- Test results
- Any issues found during manual testing
- Remaining deferred items from prior handoffs
