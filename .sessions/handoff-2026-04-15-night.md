# Session Handoff — 2026-04-15 night

Prior handoff: `.sessions/handoff-2026-04-15-evening.md` (layout redesign,
tracker, session ID, comprehensive plan). This session executed Phases 1-2
of the Diffs + PTY plan using parallel subagents.

## Status

- **Branch**: `main` (no commits yet — TJ reviews diffs manually)
- **Commits this session**: 0
- **Uncommitted changes**: 30 Go files total, 12 new/modified this session
- **Tests**: all 27 passing (10 diff, 9 store, 5 tracker, 3 pty)
- **Build**: `go build ./...` clean, `go vet ./...` clean

## What's Done

### Phase 1 — Parallel foundation (2 agents)

**Agent alpha — Diff parsing + rendering (TDD)**
- Created `internal/diff/parse.go` — `Extract(event) ([]DiffPayload, error)`
  dispatches on ToolName (Edit/Write/MultiEdit), JSON-unmarshals InputJSON,
  returns typed payloads. Language detection via 24-extension map.
- Created `internal/diff/render.go` — `Render(payload, width) string` uses
  `gotextdiff/myers` for unified diff computation and `chroma/v2` (terminal16m
  formatter, monokai style, diff lexer) for ANSI syntax highlighting.
- Created `internal/diff/parse_test.go` — 6 tests (Edit, Write, MultiEdit,
  non-edit tool, invalid JSON, language detection with 17 sub-cases)
- Created `internal/diff/render_test.go` — 4 tests (edit diff, write new file,
  file path header, width respect) with `stripANSI` helper
- Modified `internal/store/reader.go` — added `InputJSON string` to Event
  struct, updated GetRecent/GetSince SELECTs with `COALESCE(input_json, '')`,
  updated `queryAt` Scan to include 6th column
- Modified `internal/store/reader_test.go` — added `insertEventWithJSON` helper,
  added `TestQueryAtPopulatesInputJSON`, updated existing test queries for 6-column SELECT

**Agent beta — PTY spike (architect)**
- Created `cmd/shellspike/main.go` (539 lines) — standalone BubbleTea program
  embedding zsh via creack/pty + hinshun/vt10x. Coalescing channel, external
  mutex, exhaustive keyToBytes mapping, cell-level ANSI rendering.
- Created `docs/plans/SPIKE_NOTES.md` — comprehensive findings
- Result: **PARTIAL** (compiles, needs manual terminal testing)
- Key findings: vt10x works, RGB color bug identified, alt-screen nesting
  needs verification, KeyMsg is lossy (~95% coverage), no scrollback in vt10x

### Phase 2 — Parallel components (2 agents, gated on Phase 1)

**Agent gamma — Diffs tab UI component**
- Created `internal/ui/panels/diffs.go` — `renderDiffsTab()` with sidebar
  (24-char, tool indicators E/W/M/N, amber selection) + main diff area
  (file path header, scrollable rendered diff, multi-edit separators) +
  empty state placeholder
- Modified `internal/ui/panels/layout.go` — replaced `diffsTab` placeholder
  with `renderDiffsTab(contentW, innerH, state.Events, 0, 0)`, deleted old
  placeholder function

**Agent delta — PTY package (clean extraction)**
- Created `internal/pty/shell.go` — Shell struct with Start/Write/Resize/Close/
  Output/Done. Uses `sync.Once` for double-close safety. Import alias
  `ptylib "github.com/creack/pty"` avoids package name collision.
- Created `internal/pty/terminal.go` — Terminal struct wrapping vt10x with
  external mutex (not vt10x's Lock/Unlock which resets dirty flags). Write/
  Resize/Render all thread-safe. **Fixed RGB color bug** from spike:
  colors > 255 now emit `38;2;r;g;b` truecolor SGR. Cursor rendered as
  reverse-video block at vt10x cursor position.
- Created `internal/pty/shell_test.go` — 3 tests (start+close, resize, double-close)

### Pre-work: dependency hoisting

Added all 4 Phase 1 deps to go.mod before dispatching agents to prevent
go.mod/go.sum race conditions:
- `github.com/hexops/gotextdiff v1.0.3`
- `github.com/alecthomas/chroma/v2 v2.23.1`
- `github.com/creack/pty v1.1.24`
- `github.com/hinshun/vt10x`

## What's In Progress

Nothing — session ended after Phase 2 verification. All code is complete
and tested.

## What's Pending

### Immediate (next session — execute Phases 3-4 from the plan)

**Phase 3 — Integration pass (serial, Agent epsilon)**

The ONLY agent that touches `layout.go` and `app.go`. See
`docs/plans/2026-04-15-diffs-plus-pty.md` Phase 3 for full spec:

- Move tab strip from bottom to top in `layout.go`
- Add shell pane as 4th band at bottom (18 lines fixed height)
- Expand `panels.State` with: CurrentSession, Stats, DiffIdx, DiffScroll,
  ShellContent, ShellFocused
- Expand `AppModel` with: shell, terminal, shellFocused, diffIdx, diffScroll,
  currentSession, stats
- Wire Ctrl+Space focus toggle (shell vs tabs)
- Wire h/l/j/k navigation for Diffs tab when tab-focused
- Wire shell lifecycle (Start in NewAppModel, Close in quit handler)
- Create `internal/ui/panels/shellpane.go` — bordered PTY render band
- Height math: topH(1) + tabH(1) + shellH(18), mainH = remaining

**Phase 4 — Cleanup (serial, Agent zeta)**

- Deslop pass on all Phase 1-3 files
- Go-reviewer pass: idiomatic patterns, error handling, concurrency safety

### Deferred (not blocking)

- Lizard tail iteration 2
- WatchProfile animation duration
- Transcript reader (PLAN.md Step 13)
- LiteLLM pricing cache (PLAN.md Step 12)
- One-shot rate metric (PLAN.md Step 15)
- Memory panel real integration (PLAN.md Phase 4 Steps 16-19)
- Phase 5 write-event file snapshots (Option 2 hook upgrade)

## Key Decisions Made

- **Dependency hoisting before parallel dispatch**: All `go get` calls done
  by coordinator before agents launch. Prevents go.mod/go.sum conflicts.
  Validated — zero merge issues across 4 agents.
- **PARTIAL spike gates Phase 2**: The plan says FAIL blocks delta, PARTIAL
  allows it. Beta reported PARTIAL, so delta proceeded and extracted a
  clean package.
- **selectedIdx/scrollOffset hardcoded to 0**: Gamma wired the Diffs tab
  with `0, 0` because State doesn't have those fields yet. Phase 3
  integration adds them.
- **Shell.Start takes io.Writer**: Slightly adjusted from plan's original
  contract — Shell writes PTY output directly to the Terminal via io.Writer
  interface. Cleaner than exposing raw bytes.
- **RGB color bug fixed in extraction**: Delta fixed the spike's known bug
  (colors > 255 emitting wrong SGR) during extraction rather than deferring.

## Learnings Captured

- Frozen contract pattern validated at scale: 4 agents, 2 phases, zero
  merge conflicts. Pre-define types → dispatch → integrate.
- Dependency hoisting is mandatory for parallel Go agents.
- Phase gating (full build+vet+test between phases) catches issues before
  they compound.
- Agent prompts need: identity, file list, full context (current code state +
  contracts), explicit constraints, verification commands.
- These patterns logged in memory at
  `.claude/projects/-Users-t-rawww-Projects-viridian/memory/feedback_parallel_agent_patterns.md`
  for eventual integration into TJ's magnum-opus playbook.

## Files Touched

### Created this session
- `internal/diff/parse.go` — diff extraction from tool events
- `internal/diff/parse_test.go` — 6 tests
- `internal/diff/render.go` — syntax-highlighted unified diff rendering
- `internal/diff/render_test.go` — 4 tests
- `internal/pty/shell.go` — PTY process management
- `internal/pty/terminal.go` — vt10x wrapper with thread-safe rendering
- `internal/pty/shell_test.go` — 3 integration tests
- `internal/ui/panels/diffs.go` — Diffs tab real implementation
- `cmd/shellspike/main.go` — PTY spike (proof of concept)
- `docs/plans/SPIKE_NOTES.md` — PTY spike findings

### Modified this session
- `internal/store/reader.go` — added InputJSON field, updated SELECTs + Scan
- `internal/store/reader_test.go` — added InputJSON test + helper
- `internal/ui/panels/layout.go` — replaced diffsTab placeholder with renderDiffsTab
- `go.mod` / `go.sum` — added gotextdiff, chroma/v2, creack/pty, hinshun/vt10x

### Not modified (from prior sessions, still in working tree)
- `internal/ui/app.go` — AppModel (Phase 3 modifies this)
- `internal/tracker/cost.go` / `cost_test.go` — heuristic estimator
- `internal/store/firstrun.go` / `firstrun_test.go` — first-run marker
- `internal/store/watcher.go` — fsnotify push watcher
- `internal/ui/animation/` — spring-physics lizard animation
- `internal/ui/styles/palette.go` — color palette
- `cmd/watch.go`, `cmd/intro.go`, `cmd/root.go` — Cobra commands
- `hooks/pre_tool_use.py` — PreToolUse hook
- `CLAUDE.md`, `PLAN.md`, `SOUL.md`, `main.go`

## Gotchas for Next Session

- **Phase 3 is serial**: Only ONE agent (epsilon) should touch layout.go and
  app.go. This is the integration pass — it wires everything together.
- **Shell.Start signature differs from plan**: Plan says `Start(cols, rows)`
  but implementation is `Start(cols, rows, output io.Writer)`. Phase 3 agent
  must use the actual signature: `pty.Start(cols, 18, term)`.
- **No commits exist**: `git log` will fail. All work is in the working tree.
- **`internal/ui/animation.go` was deleted** (replaced by animation/ package).
  Still shows in git status.
- **Binary artifacts in working tree**: `vir` and `shellspike` binaries exist
  from `go build`. Don't stage them.
- **Diffs tab has hardcoded 0,0**: selectedIdx and scrollOffset are hardcoded
  in layout.go until Phase 3 adds them to State.
- **PTY package needs manual testing**: `go run ./cmd/shellspike` in a real
  terminal to verify shell embedding works. This hasn't been done yet.
- **vt10x Unlock() resets dirty flags**: The pty package uses an external
  mutex intentionally. Don't switch to vt10x's Lock/Unlock.

## Resume Command

> Continue Viridian from the 2026-04-15 night handoff. Read these files
> in order:
> 1. `/Users/t-rawww/Projects/viridian/.sessions/handoff-2026-04-15-night.md`
> 2. `/Users/t-rawww/Projects/viridian/docs/plans/2026-04-15-diffs-plus-pty.md`
> 3. `/Users/t-rawww/Projects/viridian/PLAN.md`
>
> Execute Phase 3 from `docs/plans/2026-04-15-diffs-plus-pty.md` — the
> integration pass (Agent epsilon). This is serial: one agent rewires
> layout.go, app.go, creates shellpane.go, expands panels.State. After
> Phase 3 passes verification, execute Phase 4 (cleanup). Do NOT commit —
> I review diffs manually.
