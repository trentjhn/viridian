# Implementation Plan — Diffs Tab + Embedded PTY Shell

Created: 2026-04-15
Status: **Ready for execution** (not started)
Prior handoff: `/Users/t-rawww/Projects/viridian/.sessions/handoff-2026-04-15.md`

---

## Vision

Viridian becomes a **terminal-native workbench**: panels on top showing live
session intelligence (Activity / Stats / Memory / Diffs), a real zsh shell
on the bottom where the user runs `claude`, `ls`, `git`, anything. When
Claude Code edits files, the Diffs tab shows before/after for every edit
in real time. The user never has to leave the TUI to understand what their
agent changed.

Reference aesthetic: r/unixporn rice layout — info panel top, interactive
shell bottom, single accent (amber), 95% muted, rounded emerald borders.

User's screenshot reference is described in the 2026-04-15 handoff under
"Visual Reference for Main TUI Build" and was confirmed this session as
the target layout (tabs on TOP, shell on BOTTOM).

---

## User Decisions (confirmed this session)

| Question | Answer |
|---|---|
| Write-event diff handling | **Option 2 (correct)**: add pre-edit file snapshot to hooks so Diffs tab gets real before/after for Write/MultiEdit events. Implement as a separate step after the basic Diffs tab ships with Option 1 (pragmatic fallback for Write = show full new content, no before). |
| Focus toggle key | **Ctrl+Space** to switch focus between tab panels and the shell pane. |
| Tab strip location | **Move to top** to match the reference. Layout becomes: top status strip + tab strip → bordered main content → shell pane at bottom. |
| Shell pane sizing | **Fixed height initially (18 lines suggested)**, resizable later via keybinding. The panels above must handle reduced height gracefully. |
| Default focus at startup | **Shell pane focused** — the panels update from Claude Code's activity, so focusing the shell lets the user immediately run `claude` on launch. |
| Lizard animation | `vir intro` timing is good. `vir watch` animation feels too short/cut-off — consider lengthening WatchProfile slightly or skipping animation on watch entirely (defer to polish pass). Tail doesn't read as a lizard tail — still needs iteration 2, but NOT blocking this plan. |

---

## Architecture Overview

### Data flow

```
User runs `claude` in Viridian's embedded shell (PTY)
        ↓
Claude Code's PreToolUse hook fires
        ↓
hooks/pre_tool_use.py writes to ~/.local/share/viridian/session.db
        ↓
internal/store/watcher.go (fsnotify) detects change
        ↓
internal/ui/app.go fetches new events via store.GetSince()
        ↓
panels.Render() updates Activity tab, Stats tab, Diffs tab
```

### Layout (final target)

```
┌──────────────────────────────────────────────────────┐
│  viridian · session 3f2a · 14m · 47 tools · $0.08   │ ← top status strip
│  [1] Activity  [2] Stats  [3] Memory  [4] Diffs     │ ← tab strip (amber active)
├──────────────────────────────────────────────────────┤
│                                                      │
│  (active tab content — bordered, emerald rounded)    │ ← main content panel
│                                                      │
├──────────────────────────────────────────────────────┤
│  ~/Projects/viridian $                               │ ← shell pane (PTY)
│  claude "add auth middleware"                         │
│  ⠋ Working...                                        │
│                                                      │
└──────────────────────────────────────────────────────┘
```

Focus indicator: when shell is focused, the shell pane border is emerald.
When tabs are focused, the main content border is emerald and the shell
border dims. Ctrl+Space toggles.

---

## Phases and Agent Assignments

### Phase 1 — Parallel foundation (2 agents)

Both agents run simultaneously. Zero shared files.

#### Agent alpha — Diff parsing + rendering (TDD)

**Skill**: `engineering/tdd-workflow`
**Role**: implementer
**Files created**:
- `internal/diff/parse.go`
- `internal/diff/parse_test.go`
- `internal/diff/render.go`
- `internal/diff/render_test.go`

**Frozen contract**:
```go
package diff

import "github.com/trentjhn/viridian/internal/store"

// DiffKind identifies the source tool.
type DiffKind int

const (
    KindEdit DiffKind = iota
    KindMultiEdit
    KindWrite
)

// DiffPayload is one before/after pair ready for rendering.
type DiffPayload struct {
    FilePath string
    Language string   // detected from file extension (e.g. "go", "py")
    Before   string   // empty for Write events until Option 2 hooks land
    After    string
    Kind     DiffKind
}

// Extract parses a store.Event's InputJSON and returns diff payloads.
// Edit → 1 payload. MultiEdit → N payloads. Write → 1 payload (Before empty).
// Returns nil, nil for non-edit tools (Bash, Read, Grep, etc.).
func Extract(event store.Event) ([]DiffPayload, error)

// Render produces a unified diff string with syntax highlighting.
// Width controls line wrapping. Returns a styled string ready for
// lipgloss rendering (ANSI escapes included).
func Render(payload DiffPayload, width int) string
```

**Dependencies to add to go.mod**:
- `github.com/hexops/gotextdiff` — unified diff algorithm
- `github.com/alecthomas/chroma/v2` — syntax highlighting

**Key details**:
- `Extract` must parse `input_json` from `store.Event`. The `Event` struct
  has an `InputJSON` field (or will need one — check `store/reader.go`
  and add it if missing, following the same COALESCE pattern used for
  SessionID).
- If `InputJSON` is not on `store.Event` yet, the agent MUST add it to
  `store/reader.go` as part of this task. Add `InputJSON string` to the
  struct, add `COALESCE(input_json, '')` to the SELECT in `GetRecent` and
  `GetSince` and `queryAt`. Update `reader_test.go` to insert and read it.
- For Write events: `Before` is empty string (Option 1 pragmatic fallback).
  The Render function should detect empty Before and display the content
  as a "new/overwrite" view instead of a diff.
- For MultiEdit events: `input_json` contains `{"file_path": "...", "edits":
  [{"old_string": "...", "new_string": "...", "replace_all": bool}, ...]}`.
  Return one DiffPayload per edit in the list.
- Language detection: strip the file extension, map to chroma lexer name.
  Fallback to plaintext.
- Test with realistic JSON payloads. Include an Edit, a Write, a MultiEdit
  with 3 edits, and a non-edit tool (Bash) that returns nil.

**Verification**: `go build ./...`, `go vet ./...`, `go test ./internal/diff/...`

---

#### Agent beta — PTY spike (architect)

**Role**: `core/architect` (from agent catalog)
**Files created**:
- `cmd/shellspike/main.go`
- `docs/plans/SPIKE_NOTES.md` (findings)

**Goal**: standalone BubbleTea program that embeds a zsh PTY. NOT integrated
into Viridian yet — just validates the stack works.

**Stack to validate**:
- `github.com/creack/pty` — spawn zsh under a PTY
- `github.com/hinshun/vt10x` — VT100 terminal emulator

**What the spike must prove**:
1. zsh renders correctly (prompt, colors, cursor positioning)
2. Keystrokes forward correctly (including arrows, Ctrl+C, tab completion)
3. Resize works (`tea.WindowSizeMsg` → `pty.Setsize`)
4. Running `claude` inside the PTY doesn't break (alt-screen nesting)
5. Frame rate is acceptable when claude's spinner is active (~30fps throttle)
6. No flicker in WezTerm

**Spike structure**:
```go
// cmd/shellspike/main.go
// Standalone BubbleTea program: full-screen PTY running zsh.
// Keystroke forwarding, VT100 rendering, resize handling.
// Run with: go run ./cmd/shellspike
```

**Dependencies to add to go.mod**:
- `github.com/creack/pty`
- `github.com/hinshun/vt10x`

**SPIKE_NOTES.md format**:
```markdown
# PTY Spike — Findings
Date: [date]
Result: PASS / FAIL / PARTIAL

## What worked
- [list]

## What didn't work
- [list with workarounds or blockers]

## Performance
- Frame rate: [observed]
- CPU idle: [observed]
- CPU with claude running: [observed]

## Alt-screen nesting
- Result: [works / broken / workaround needed]
- Details: [what happens when claude runs inside]

## Recommended approach for integration
- [architecture recommendation based on findings]
```

**Verification**: `go build ./cmd/shellspike`, manual testing in WezTerm

---

### Phase 2 — Parallel components (2 agents, gated on Phase 1 success)

Both agents run simultaneously. Zero shared files.

#### Agent gamma — Diffs tab UI component

**Depends on**: Agent alpha (diff package must exist)
**Skill**: `engineering/verification-loop`
**Files created**:
- `internal/ui/panels/diffs.go`

**What it builds**:
The Diffs tab interior. NOT a separate BubbleTea Model — just functions
called from the panels package, same pattern as `activityTab()` and
`statsTab()`.

**Frozen contract**:
```go
// in internal/ui/panels/diffs.go

// RenderDiffs renders the Diffs tab interior.
// events: all events in the current session (pre-filtered by caller).
// selectedIdx: which diff-able event is currently highlighted (0-indexed
//   among diff-able events only, NOT among all events).
// scrollOffset: vertical scroll within the current diff view.
// Returns a styled string ready for lipgloss placement.
func renderDiffsTab(innerW, innerH int, events []store.Event, selectedIdx, scrollOffset int) string
```

**Behavior**:
- Filter `events` to only those with tool names Edit / Write / MultiEdit /
  NotebookEdit (the diff-able set). Other tools are invisible in this tab.
- Display a left sidebar list of diff-able events (filename + tool icon)
  with the selected one highlighted in amber.
- Display the rendered diff for the selected event in the main area,
  scrolled by scrollOffset.
- If no diff-able events exist, show a centered dim placeholder:
  "no file edits yet in this session".
- Call `diff.Extract()` and `diff.Render()` from the diff package.
- Sidebar width: 24 chars (truncate filenames). Main diff area: remaining width.

**Navigation (handled in app.go, not here — but this function must support it)**:
- `h` / left arrow: selectedIdx - 1 (clamped to 0)
- `l` / right arrow: selectedIdx + 1 (clamped to len(diffable)-1)
- `j` / down arrow: scrollOffset + 1
- `k` / up arrow: scrollOffset - 1
- Scrolling clamps to [0, diffContentHeight - innerH]

**Do NOT touch**: `layout.go`, `app.go`, or any file outside `internal/ui/panels/diffs.go`.

**Verification**: `go build ./...`, `go vet ./...`

---

#### Agent delta — PTY package (core library)

**Depends on**: Agent beta (spike must report PASS or PARTIAL)
**If spike reports FAIL**: STOP. Do not build. Report the blocker.
**Files created**:
- `internal/pty/shell.go`
- `internal/pty/terminal.go`
- `internal/pty/shell_test.go`

**What it builds**:
The reusable PTY management layer. Extracted from the spike into a clean
package. NOT a BubbleTea component — just the PTY + VT100 state.

**Frozen contract**:
```go
package pty

// Shell owns a running shell process under a PTY.
type Shell struct { /* unexported fields */ }

// Start spawns the user's default shell ($SHELL or /bin/zsh fallback)
// under a PTY with the given initial dimensions.
func Start(cols, rows int) (*Shell, error)

// Write sends raw bytes to the shell's stdin (keystroke forwarding).
func (s *Shell) Write(p []byte) (int, error)

// Resize updates the PTY window size.
func (s *Shell) Resize(cols, rows int) error

// Close sends SIGHUP and waits for the process to exit.
func (s *Shell) Close() error

// Output returns a channel that emits whenever new PTY output arrives.
// The consumer should call Render() after receiving to get the current
// screen state.
func (s *Shell) Output() <-chan struct{}

// Terminal wraps vt10x and provides the current screen state.
type Terminal struct { /* unexported fields */ }

// NewTerminal creates a terminal emulator with the given dimensions.
func NewTerminal(cols, rows int) *Terminal

// Write feeds raw PTY output bytes into the VT100 emulator.
func (t *Terminal) Write(p []byte) (int, error)

// Resize updates the virtual terminal dimensions.
func (t *Terminal) Resize(cols, rows int)

// Render returns the current screen content as a styled string
// suitable for lipgloss rendering.
func (t *Terminal) Render(width, height int) string
```

**Key details**:
- Shell.Output() channel: use a buffered channel of size 1 with non-blocking
  send so fast PTY output coalesces naturally. The BubbleTea layer reads
  on tick, not on every byte.
- Terminal.Render() must handle the vt10x cell grid → lipgloss styled string
  conversion. Map vt10x color attributes to ANSI escapes. Handle cursor
  position (render a block cursor at the current position).
- Test: start a shell, write `echo hello\n`, read Output(), verify Render()
  contains "hello". Close cleanly. Skip test if CI (`testing.Short()`).

**Do NOT touch**: any file outside `internal/pty/`.

**Verification**: `go build ./...`, `go vet ./...`, `go test ./internal/pty/...`

---

### Phase 3 — Integration pass (1 agent, serial)

**Depends on**: Phase 2 complete (gamma + delta both done)
**Skill**: `engineering/verification-loop`
**Role**: this is the ONLY agent that touches layout.go and app.go

**Files modified**:
- `internal/ui/panels/layout.go` — layout restructure + expanded State
- `internal/ui/app.go` — new fields, keystroke routing, shell lifecycle
- `internal/ui/panels/shellpane.go` — new: composes pty package as a renderable band

**Layout restructure in layout.go**:

Move tab strip from bottom to top. New band order:
1. Top status strip (existing `topBar`, unchanged)
2. Tab strip (existing `tabStrip`, moved from bottom to second position)
3. Main content panel (existing bordered panel, shrinks to accommodate shell)
4. Shell pane (new: bordered band at bottom, `shellpane.Render()`)

Height math:
```
topH      = 1       (status strip)
tabH      = 1       (tab strip)
shellH    = 18      (fixed, later resizable)
mainH     = height - topH - tabH - shellH
```

If `mainH < 6`, hide the shell and show panels only with a dim note
"terminal too small for shell pane — resize".

**Expanded panels.State**:
```go
type State struct {
    ActiveTab    Tab
    Events       []store.Event
    SessionStart time.Time
    Err          error

    // Session (from store.CurrentSessionID)
    CurrentSession string

    // Stats (from tracker.Estimate)
    Stats tracker.Summary

    // Diffs navigation
    DiffIdx    int
    DiffScroll int

    // Shell
    ShellContent string // pre-rendered shell screen from pty.Terminal.Render()
    ShellFocused bool   // true = keystrokes go to shell; false = go to tabs
}
```

**AppModel changes in app.go**:
```go
type AppModel struct {
    // ... existing fields ...
    activeTab    panels.Tab
    sessionStart time.Time

    // New
    currentSession string
    stats          tracker.Summary
    diffIdx        int
    diffScroll     int
    shell          *pty.Shell
    terminal       *pty.Terminal
    shellFocused   bool
}
```

- `NewAppModel`: start the shell via `pty.Start(cols, 18)`, create terminal
  via `pty.NewTerminal(cols, 18)`, set `shellFocused: true`.
- `Init`: add `waitForShellOutput(m.shell)` command alongside existing
  watcher commands.
- `Update`:
  - `Ctrl+Space` → toggle `m.shellFocused`
  - When `shellFocused`: forward ALL keystrokes to `m.shell.Write()` as
    raw bytes EXCEPT `Ctrl+Space` (focus toggle) and `Ctrl+C` when shell
    process has exited.
  - When NOT shellFocused: existing tab switching (1/2/3/4) + Diffs
    navigation (h/l/j/k when activeTab == TabDiffs) + q to quit.
  - On shell output signal: `m.terminal.Render()` into State.ShellContent.
  - On dbChangedMsg: also recompute `m.stats = tracker.Estimate(m.events)`
    and `m.currentSession, _ = store.CurrentSessionID()`.
- `View`: pass expanded State to `panels.Render()`.
- Cleanup: `m.shell.Close()` in the quit handler alongside `m.watcher.Close()`.

**shellpane.go**:
```go
// renderShellPane renders the bottom PTY band.
func renderShellPane(width, height int, content string, focused bool) string
```
Bordered (rounded). Border color emerald when focused, dim when not.
Content is the pre-rendered terminal string from `pty.Terminal.Render()`.

**Verification**: `go build ./...`, `go vet ./...`, `go test ./...`
Must also manually verify in WezTerm:
- `go build -o ./vir . && ./vir watch`
- Ctrl+Space toggles focus
- Type `echo hello` in shell, see output
- Type `ls` in shell, see output
- Press 1/2/3/4 when tabs focused, confirm tab switching
- Confirm shell pane resizes on terminal resize

---

### Phase 4 — Cleanup (1 agent, serial)

**Skills**: `workflow/deslop`, then `quality/go-reviewer`
**Files**: all files modified in Phases 1-3

Two-pass cleanup:
1. **Deslop**: remove unnecessary comments, over-engineering, AI-generated
   slop. Trim dead code. Verify no silent error swallowing.
2. **Go review**: idiomatic patterns, error handling, concurrency safety
   (especially in the PTY read loop), resource cleanup on exit.

**Verification**: `go build ./...`, `go vet ./...`, `go test ./...`

---

### Phase 5 — Write-event snapshots (Option 2, separate step)

**Depends on**: Phase 3 complete (Diffs tab working with Option 1 fallback)

This is the upgrade from "Write events show full new content" to "Write
events show real before/after diffs."

**Hook change** — `hooks/pre_tool_use.py`:
- When `tool_name` is `Write` or `MultiEdit`: read the target file from
  disk (if it exists) BEFORE the tool executes.
- Store the pre-edit content in a new column `pre_content` on `tool_events`,
  or in a sibling table `file_snapshots(event_id, file_path, content)`.
  Sibling table is cleaner — `pre_content` would bloat every non-Write row.

**CRITICAL**: the hook is PreToolUse, meaning it fires BEFORE the write
happens. This is perfect — the file on disk IS the "before" state at this
point. Read it, store it, done.

**Schema migration**: add `file_snapshots` table. No changes to `tool_events`.
```sql
CREATE TABLE IF NOT EXISTS file_snapshots (
    event_id INTEGER PRIMARY KEY,
    file_path TEXT NOT NULL,
    content TEXT NOT NULL
);
```

**Store layer**: add `store.GetSnapshot(eventID int) (string, error)`.

**Diff package**: update `Extract()` to accept an optional `beforeContent`
parameter (or a `SnapshotFetcher func(eventID int) string` callback) so
it can populate `DiffPayload.Before` for Write events.

**Size concern**: storing full file contents in SQLite could bloat the DB.
Mitigation: only store snapshots for files under 100KB. Larger files get
the Option 1 fallback.

---

## Dependency Summary

New Go modules to add (all in Phase 1):
```
github.com/hexops/gotextdiff    — unified diff algorithm
github.com/alecthomas/chroma/v2 — syntax highlighting
github.com/creack/pty            — PTY management
github.com/hinshun/vt10x         — VT100 terminal emulator
```

---

## Skills and Agents Reference

### Skills to invoke (from /Users/t-rawww/AI-Knowledgebase/future-reference/skills-catalog/)

| Phase | Skill | Purpose |
|---|---|---|
| 1 (alpha) | `engineering/tdd-workflow` | Test-first for diff parsing |
| 1 (beta) | — | Spike is exploratory, no rigid skill |
| 2-3 | `engineering/verification-loop` | Verify build/test at every gate |
| 4 | `workflow/deslop` | Remove slop from all new code |
| 4 | `engineering/error-handling-patterns` | PTY error handling review |
| End | `workflow/session-handoff` | Capture state for next session |

### Agents to self-select (from /Users/t-rawww/AI-Knowledgebase/future-reference/agent-catalog/)

| Phase | Agent role | Why |
|---|---|---|
| 1 (beta) | `core/architect` | PTY spike needs architectural judgment |
| 3 | `core/planner` | Integration agent must sequence carefully |
| 4 | `quality/go-reviewer` | Go-specific idiom check |
| 4 | `quality/refactor-cleaner` | Post-integration cleanup |
| If build fails | `quality/build-error-resolver` | Systematic diagnosis |

---

## File Inventory (what exists today, 2026-04-15)

### Already implemented and tested
- `internal/store/reader.go` — Event with SessionID, GetRecent, GetSince, CurrentSessionID, fsnotify watcher
- `internal/store/watcher.go` — push-based file watcher on session.db
- `internal/store/firstrun.go` — first-run marker check
- `internal/tracker/cost.go` — heuristic Estimate(events) → Summary
- `internal/ui/app.go` — AppModel with tab state (1/2/3/4), session timer, watcher integration
- `internal/ui/panels/layout.go` — rice-style 3-band layout, Activity/Stats/Memory/Diffs tabs (Diffs is placeholder)
- `internal/ui/styles/palette.go` — full color palette
- `internal/ui/animation/` — spring-physics lizard animation (engine, render, profiles, lizard art)
- `cmd/watch.go` — animation → app transition
- `cmd/intro.go` — standalone intro animation
- `hooks/pre_tool_use.py` — PreToolUse hook writing to SQLite

### NOT yet implemented (this plan covers these)
- `internal/diff/` — diff parsing and rendering (Phase 1 alpha)
- `internal/pty/` — PTY shell management (Phase 1 beta spike → Phase 2 delta)
- `internal/ui/panels/diffs.go` — Diffs tab real implementation (Phase 2 gamma)
- `internal/ui/panels/shellpane.go` — shell pane component (Phase 3)
- Layout restructure (tabs to top, shell band at bottom) (Phase 3)
- Focus model (Ctrl+Space toggle) (Phase 3)
- File snapshot hooks for Write events (Phase 5)

### NOT blocking (deferred / polish)
- Lizard tail iteration 2 (art doesn't read as a lizard tail clearly)
- WatchProfile animation duration (feels too short / cut-off)
- Transcript reader (PLAN.md Phase 3.5 Step 13)
- LiteLLM pricing cache (PLAN.md Phase 3.5 Step 12)
- One-shot rate metric (PLAN.md Phase 3.5 Step 15)
- Memory panel real integration (PLAN.md Phase 4)

---

## How to Execute This Plan

Start of next session:

```
Continue Viridian from the 2026-04-15 handoff. Read these files:
1. /Users/t-rawww/Projects/viridian/.sessions/handoff-2026-04-15-evening.md
2. /Users/t-rawww/Projects/viridian/docs/plans/2026-04-15-diffs-plus-pty.md
3. /Users/t-rawww/Projects/viridian/PLAN.md

Execute the plan in docs/plans/2026-04-15-diffs-plus-pty.md. Deploy
Phase 1 agents (alpha + beta) in parallel immediately. Do NOT commit.
Phase 2 agents deploy only after Phase 1 agents report success.
Phase 3 is a single integration agent. Phase 4 is cleanup.

No commits — I review diffs manually.
```
