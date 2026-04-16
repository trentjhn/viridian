# Session Handoff — 2026-04-15 evening

Prior handoff: `handoff-2026-04-15.md` (morning session — lizard animation,
CodeBurn additions). This session redesigned the TUI layout, built the data
layer for sessions and stats, planned two major features (Diffs tab + embedded
PTY shell), and produced a comprehensive execution plan.

## Status

- **Branch**: `main` (no commits yet — repo is initial-import state, TJ
  reviews diffs manually before first commit)
- **Commits this session**: 0
- **Uncommitted changes**: 14+ tracked/untracked files modified or created
- **Tests**: `go build ./...` clean, `go vet ./...` clean, `go test ./...`
  all pass (17 tests: 5 store, 5 tracker, 4 animation/lizard, 3 firstrun)

## What's Done

### TUI layout redesign (Phase 1 Steps 3-5 completion)

Rewrote `internal/ui/panels/layout.go` from the two-column Activity+Stats
split to a rice-style three-band layout matching the r/unixporn aesthetic
reference from the morning handoff:

- Top status strip: `viridian · session — · {elapsed} · {N} tools · —`
- Bordered main content panel with ~2 char internal padding, rounded emerald
  border, renders the active tab interior
- Bottom tab strip: `[1] Activity  [2] Stats  [3] Memory  [4] Diffs` with
  active tab in bold amber, inactive in dim. `q to quit` right-aligned.
- Graceful too-small fallback below 40x10 via `lipgloss.Place` centered message
- Four tab interiors: Activity (event list with relative timestamps), Stats
  (key-value with 16-char fixed label width), Memory (placeholder), Diffs
  (placeholder)
- Defined `panels.Tab` enum and `panels.State` struct as the contract between
  AppModel and Render()

### AppModel tab state wiring

Updated `internal/ui/app.go`:
- Added `activeTab panels.Tab` and `sessionStart time.Time` fields
- Number keys 1/2/3/4 switch tabs
- `sessionStart: time.Now()` as proxy until real session detection
- View() passes `panels.State{...}` to `panels.Render()`
- Existing fsnotify watcher integration untouched

### Tracker package (Phase 3 Step 10 — data only)

Created `internal/tracker/cost.go`:
- Pure `Estimate(events []store.Event) Summary` function
- Heuristic per-tool token estimates (Bash 120, Read 200, Write 80, etc.)
- TopTool with recency tiebreaker (highest event ID wins ties)
- 5 table-driven tests in `cost_test.go`, all passing

### Session ID in store layer (Phase 3 Step 11 — data only)

Extended `internal/store/reader.go`:
- Added `SessionID string` to `Event` struct
- Updated SELECT queries with `COALESCE(session_id, '')` for NULL safety
- Added `CurrentSessionID()` with testable core `currentSessionIDAt(path)`
- Extracted `queryAt(path, sql, args...)` for path-injected testing
- 5 tests in `reader_test.go`, all passing
- Confirmed `pre_tool_use.py` already writes `session_id` (line 41, 51-52)

### Lizard centering fix

Fixed the lizard animation appearing right-shifted in the canvas:
- Added `LizardVisualLeft` / `LizardVisualRight` computed at init from the
  art's actual non-whitespace bounding box
- Changed `targetX` in engine.go from bounding-box centering to visual-bbox
  centering: `(canvasWidth - visualW)/2 - LizardVisualLeft`
- All existing animation tests pass
- TJ confirmed `vir intro` looks good in WezTerm. `vir watch` feels too
  short but that's deferred.

### PLAN.md restructured

- Introduced Phase 3.5 (Transcript, Pricing, Diff Viewer)
- Moved Steps 10b (pricing) and 12 (transcript reader) into Phase 3.5
- Added new Step 14 (Diff Viewer) in Phase 3.5
- Normalized step numbering: sequential 1-19 across all phases, no gaps
- Marked Phase 1 Steps 3/5 and Phase 2 as done
- Added fsnotify note to Phase 2 Step 7 (polling was superseded)

### Comprehensive execution plan written

`docs/plans/2026-04-15-diffs-plus-pty.md` — full plan for two major features:
1. **Diffs tab**: parse Edit/Write/MultiEdit events from `tool_events.input_json`,
   render unified diffs with syntax highlighting, navigate with h/l/j/k
2. **Embedded PTY shell**: real zsh prompt at the bottom of the TUI, run
   Claude Code inside it, watch edits happen in the Diffs tab above

Plan includes: 5 phases, 6 agent assignments, frozen contracts for every
package boundary, dependency list, skills/agents catalog mapping, layout
diagrams, user decision table, file inventory.

## What's In Progress

Nothing — session ended at the planning stage. All code changes from this
session are complete and tested. The Diffs + PTY plan is documented and
ready for execution.

## What's Pending

### Immediate (next session — execute the plan)

The comprehensive plan at `docs/plans/2026-04-15-diffs-plus-pty.md` is the
sole input for the next session. It specifies:

- Phase 1: Agent alpha (diff parsing + rendering, TDD) + Agent beta (PTY
  spike, architect role) in parallel
- Phase 2: Agent gamma (Diffs tab UI) + Agent delta (PTY package) in parallel,
  gated on Phase 1
- Phase 3: Agent epsilon (integration — layout restructure, focus model,
  State expansion), serial
- Phase 4: Agent zeta (deslop + go-reviewer cleanup), serial
- Phase 5: Write-event file snapshots (Option 2 hook upgrade), separate step

### Deferred (not blocking, polish)

- Lizard tail iteration 2 (doesn't read clearly as a tail)
- WatchProfile animation duration (too short, feels cut off)
- Transcript reader (PLAN.md Step 13)
- LiteLLM pricing cache (PLAN.md Step 12)
- One-shot rate metric (PLAN.md Step 15)
- Memory panel real integration (PLAN.md Phase 4 Steps 16-19)

## Key Decisions Made

- **Write-event handling**: Option 2 (correct — pre-edit file snapshot in
  hooks) is the target, but ship with Option 1 first (Write shows full
  content, no before). Option 2 becomes Phase 5 of the plan.
- **Focus toggle**: Ctrl+Space switches focus between tab panels and shell.
- **Tab strip moves to top**: matches the r/unixporn reference (info on top,
  shell on bottom). Layout becomes: status strip → tab strip → main content
  → shell pane.
- **Shell pane**: fixed 18 lines initially, resizable later via keybinding.
  Panels above must handle reduced height gracefully.
- **Default focus**: shell pane focused at startup — user can immediately
  run `claude` since the panels update from Claude Code's activity.
- **No commits**: TJ explicitly requested no commits. All changes are in the
  working tree. Preserve this rule until TJ says otherwise.
- **Frozen contracts for parallel agents**: define type signatures before
  dispatching agents. Two agents writing to different files against the same
  contract compiles on integration with zero conflicts. Pattern validated
  this session (panels.State + panels.Tab worked first try).

## Learnings Captured

- Frozen contract pattern works well for parallel Go agents — define shared
  types before dispatching, each agent writes to different files, integrated
  tree compiles on first try.
- fsnotify-based push watcher is strictly better than polling for SQLite
  change detection. Zero idle reads, sub-100ms latency.
- `COALESCE(col, '')` in SQL is preferable to `sql.NullString` in Go when
  downstream consumers only need string — keeps structs boring.
- Testable core pattern (public thin wrapper + unexported core with
  injected path) is the house style for all store functions.

## Files Touched

### Created this session
- `internal/tracker/cost.go` — heuristic token estimator
- `internal/tracker/cost_test.go` — 5 table-driven tests
- `internal/store/reader_test.go` — 5 tests for SessionID + CurrentSessionID
- `docs/plans/2026-04-15-diffs-plus-pty.md` — comprehensive execution plan

### Modified this session
- `internal/ui/panels/layout.go` — full rewrite to rice-style 3-band layout
- `internal/ui/app.go` — added tab state, session start, expanded View()
- `internal/store/reader.go` — added SessionID, CurrentSessionID, queryAt
- `internal/ui/animation/lizard.go` — added LizardVisualLeft/Right for centering
- `internal/ui/animation/engine.go` — visual-bbox centering for targetX
- `PLAN.md` — Phase 3.5 introduced, numbering normalized, done markers added

### Not modified (from prior sessions, still in working tree)
- `internal/ui/animation/render.go`, `profiles.go`, `spring.go` — animation package
- `internal/ui/animation/lizard_test.go`, `profiles_test.go` — animation tests
- `internal/store/firstrun.go`, `firstrun_test.go` — first-run marker
- `internal/ui/styles/palette.go` — color palette (unchanged)
- `cmd/watch.go`, `cmd/intro.go`, `cmd/root.go` — Cobra commands
- `hooks/pre_tool_use.py` — PreToolUse hook (unchanged this session)
- `main.go`, `go.mod`, `go.sum` — module root

## Gotchas for Next Session

- **`store.Event` does NOT yet have `InputJSON`**. The diff parsing agent
  (alpha) MUST add it to the Event struct and update the SELECTs in
  `reader.go` before `diff.Extract()` can work. This is documented in the
  plan under Agent alpha's "Key details."
- **PTY spike may fail**. Alt-screen nesting (Viridian BubbleTea + Claude
  Code BubbleTea) is the biggest risk. If Agent beta's spike reports FAIL,
  Agent delta should NOT be deployed. The plan documents this gate.
- **`go run . watch` doesn't work reliably** — use `go build -o ./vir .
  && ./vir watch` instead. Go may parse `watch` as a package argument.
- **No commits exist**. `git log` will fail with "does not have any commits
  yet." All work is in the working tree, mix of staged and unstaged.
- **`internal/ui/animation.go` was deleted** (replaced by
  `internal/ui/animation/` package). It still shows in git status as a
  staged new file + unstaged deletion.
- **Tab strip is currently at the bottom** of the layout. Phase 3 of the
  plan moves it to the top. Don't be confused when reading `layout.go` —
  the current layout is an intermediate state, not the final target.
- **Tracker and SessionID are data-only** — not wired into the UI yet.
  `panels.State` doesn't have `Stats` or `CurrentSession` fields. Phase 3
  of the plan adds them during the integration pass.

## Resume Command

> Continue Viridian from the 2026-04-15 evening handoff. Read these files
> in order:
> 1. `/Users/t-rawww/Projects/viridian/.sessions/handoff-2026-04-15-evening.md`
> 2. `/Users/t-rawww/Projects/viridian/docs/plans/2026-04-15-diffs-plus-pty.md`
> 3. `/Users/t-rawww/Projects/viridian/PLAN.md`
>
> Execute the plan in `docs/plans/2026-04-15-diffs-plus-pty.md`. Deploy
> Phase 1 agents (alpha: diff TDD, beta: PTY spike) in parallel
> immediately. Do NOT commit — I review diffs manually. Phase 2 deploys
> only after Phase 1 agents report success. No lizard work, no polish —
> Diffs tab and PTY shell are the priorities.
