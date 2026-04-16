# UX Fixes Design — 2026-04-16

Brainstormed with TJ after first manual testing session. These fixes address
all usability issues found during hands-on testing of the TUI (Phase 3-4
integration). Prior handoff: `.sessions/handoff-2026-04-16-morning.md`.

## Context

- TJ's primary terminal: **Ghostty** (previously WezTerm)
- Terminal size: compact, roughly 80-100 cols × 35-45 rows (half-screen
  alongside VS Code)
- Goal: Viridian's diffs tab replaces VS Code for reviewing agent changes,
  so the diff UX is critical

---

## 1. Focus Toggle Keybinding

**Problem**: Ctrl+Space (`tea.KeyCtrlAt`) is intercepted by VS Code
(IntelliSense) and Claude Code (autocomplete). Unusable in practice.

**Decision**: Replace with **Ctrl+S** (`tea.KeyCtrlS`).

- "S for Switch/Shell" — easy to remember
- No conflict in Ghostty, WezTerm, VS Code terminal, iTerm2, Terminal.app
- Legacy XOFF flow control (Ctrl+S pauses output) is disabled by
  BubbleTea's raw mode — zero conflict
- Additionally: **mouse click** support — click the shell pane to focus it,
  click the main panel to focus panels. Requires `tea.WithMouseCellMotion()`

### Changes

- `app.go`: replace `tea.KeyCtrlAt` check with `tea.KeyCtrlS`
- `app.go`: add mouse event handling in Update (tea.MouseMsg)
- `cmd/watch.go`: add `tea.WithMouseCellMotion()` to program options
- `layout.go`: update tab strip hints from "ctrl+space" → "ctrl+s"

---

## 2. Focus Feedback (Four Signals)

**Problem**: Border color change (emerald ↔ dim) is too subtle. TJ couldn't
tell which pane was focused during interaction.

**Decision**: Four layered feedback signals, each working through a different
perceptual channel.

### 2a. Label Badge

Tab strip right side shows current mode:

- Shell focused: `▸ SHELL` in amber bold
- Panels focused: `▸ PANELS` in primary mint

Replaces the current hint text ("ctrl+space for shell/tabs").
New hint format: `▸ SHELL  ·  ctrl+s to switch` or `▸ PANELS  ·  ctrl+s for shell · q quit`

### 2b. Double Border

- Focused pane: `lipgloss.DoubleBorder()`
- Unfocused pane: `lipgloss.RoundedBorder()`

Peripherally visible without reading text.

### 2c. Cursor Visibility

- Shell focused: vt10x cursor renders normally (reverse block)
- Shell unfocused: suppress cursor rendering in `terminal.go`'s Render method
  by skipping the `isCursor` reverse attribute when a `focused` parameter is
  false

### 2d. Background Tint

- Focused pane: slightly lighter background from the forest palette
  (e.g. `#152f24` — one step up from `#112920` panels color)
- Unfocused pane: standard `#112920` panel background

Tune during implementation — stay within the forest palette, keep it subtle.

### Changes

- `layout.go`: border style conditional (Double vs Rounded), background
  style conditional, label badge in tabStrip
- `shellpane.go`: same border + background conditionals
- `terminal.go`: add `focused bool` parameter to `Render()`, skip cursor
  when unfocused
- `app.go`: pass focus state through to terminal.Render call

---

## 3. Diffs Tab Redesign — Full-Pane Hunk Navigator

**Problem**: Sidebar wastes 24 columns showing truncated filenames. Diff area
is cramped. Tool indicators (E/W/M/N) unexplained. Same file appears multiple
times. TJ couldn't understand what changed.

**Decision**: Kill the sidebar. Full-pane diff view with sequential navigation.

### Layout

```
┌──────────────────────────────────────────────────┐
│                                                  │
│    if old > MAX_TIMEOUT {                        │
│        return Err(...)                           │
│    }                                             │
│  - cfg.apply(old)                                │
│  + cfg.apply_validated(old)                      │
│                                                  │
│                                                  │
│                                                  │
│          ◂ 2 / 7 ▸   internal/tracker/cost.go    │
└──────────────────────────────────────────────────┘
```

### Behavior

- **Full width**: no sidebar, diff content gets the entire panel width
- **One edit at a time**: each Edit/Write/MultiEdit event is one stop.
  Navigate with `h/l` or `left/right`
- **Vertical scroll**: `j/k` or `up/down` scrolls within current diff
- **Generous context**: show surrounding code so the change is understood
  in context of the file, not just isolated hunks
- **Bottom nav bar**: centered `◂ 2 / 7 ▸` counter + relative file path
  (e.g. `internal/tracker/cost.go`, not absolute path, not just `cost.go`)
- **Syntax-highlighted unified diff**: already implemented via chroma in
  `diff/render.go`

### Changes

- `diffs.go`: rewrite — remove `renderSidebar`, `renderSeparator`,
  `sidebarW`. New `renderDiffsTab` is full-width with bottom nav bar
- `diff/render.go`: increase default context lines in unified diff output
- `app.go`: h/l navigation logic already exists, just needs to work with
  new flat edit list

---

## 4. Shell Exit Handling (Defensive)

**Problem**: Not a real UX problem — TJ confirmed `exit` is a Claude Code
command, not a shell exit. But if zsh does die, the pane goes dead silently.

**Decision**: Minimal defensive fallback.

- On `shellDoneMsg`: set a `shellExited bool` flag, auto-switch focus to panels
- Shell pane renders dim message: `shell exited · ctrl+s to restart`
- On Ctrl+S when `shellExited`: spawn a new shell, clear the flag

### Changes

- `app.go`: add `shellExited` field, handle in `shellDoneMsg` case,
  restart logic in Ctrl+S handler
- `shellpane.go`: render exited state when content is empty and exited flag
  is set (pass through State)

---

## 5. IntroProfile as Default + Remove `vir intro`

**Problem**: `vir watch` uses WatchProfile (too abrupt). TJ prefers
IntroProfile (longer, smoother). No reason to keep `vir intro` as a
separate command.

**Decision**: Fold `vir intro` into `vir watch`. Single entry point.

### Changes

- `cmd/watch.go`: use IntroProfile instead of WatchProfile for the startup
  animation
- `cmd/intro.go`: delete file
- `cmd/root.go`: remove intro subcommand registration

---

## 6. Robustness Pass (Non-Design)

Not a design decision — just implementation work. During the build session:

- Test invalid commands (`asdfasdf`, `laksjdflk`) in the embedded shell
- Test rapid keystroke input
- Test stderr-heavy output
- Test shell resize at various terminal sizes
- Verify no hangs or rendering glitches

---

## 7. Shell Latency (Deferred)

No dedicated latency work. Hypothesis: perceived latency was caused by
unclear focus state, not actual input lag. Revisit after focus feedback
(section 2) is implemented and tested. If still perceptible, investigate
frame throttling and render pipeline optimization.

---

## Implementation Strategy

Recommended subagent deployment for the build session:

1. **Agent Alpha** (serial): Focus system — keybinding, mouse support, four
   feedback signals. Touches `app.go`, `layout.go`, `shellpane.go`,
   `terminal.go`, `watch.go`. Must be serial because these files have
   tight interdependencies.

2. **Agent Beta** (parallel after Alpha's types are frozen): Diffs tab
   redesign. Touches `diffs.go`, `diff/render.go`. Independent once the
   State struct is finalized.

3. **Agent Gamma** (parallel): IntroProfile + remove `vir intro`. Touches
   `cmd/watch.go`, `cmd/intro.go`, `cmd/root.go`. Fully independent.

4. **Agent Delta** (serial, last): Robustness pass + shell exit handling.
   Integration testing across all changes.

Frozen contract: finalize `panels.State` struct additions (if any) before
dispatching parallel agents.
