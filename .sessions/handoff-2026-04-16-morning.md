# Session Handoff — 2026-04-16 morning

Prior handoff: `.sessions/handoff-2026-04-15-night.md` (Phases 1-2 complete).
This session executed Phases 3-4 of the Diffs + PTY plan, then TJ tested
the TUI manually and provided first-round usability feedback.

## Status

- **Branch**: `main` (no commits — TJ reviews diffs manually)
- **Commits this session**: 0
- **Uncommitted changes**: ~35 Go files total
- **Tests**: all 27 passing (10 diff, 9 store, 5 tracker, 3 pty, 1 animation)
- **Build**: `go build ./...` clean, `go vet ./...` clean

## What's Done

### Phase 3 — Integration pass (Agent epsilon, serial)

- Created `internal/ui/panels/shellpane.go` — renders PTY pane with
  focus-dependent border color (emerald when focused, dim when not)
- Modified `internal/ui/panels/layout.go`:
  - Expanded `State` with 6 new fields: `CurrentSession`, `Stats`,
    `DiffIdx`, `DiffScroll`, `ShellContent`, `ShellFocused`
  - Moved tab strip from bottom to top (second band)
  - Added shell pane as 4th band at bottom (18 lines fixed)
  - Dynamic main panel border (emerald when tabs focused, dim when shell focused)
  - Wired `tracker.Summary` into statsTab (tool calls, est. tokens, top tool)
  - Wired `CurrentSession` into topBar (truncated to 4 chars)
  - Updated tabStrip hints based on focus state
  - Height math: topH(1) + tabH(1) + mainH(variable) + shellH(18)
  - If mainH < 6, shell pane hides gracefully
- Rewrote `internal/ui/app.go`:
  - Shell lifecycle: Start in NewAppModel, Close in quit handler
  - Focus model: `Ctrl+Space` (tea.KeyCtrlAt) toggles shellFocused
  - Keystroke routing: shell-focused → PTY, tab-focused → tabs/diffs
  - `keyToBytes` mapping for 16+ key types (arrows, enter, backspace, etc.)
  - `waitForShellOutput` command with re-arm pattern
  - Stats recomputation on every DB change
- Modified `cmd/watch.go` — added `tea.WithoutSignalHandler()` to prevent
  Ctrl+C SIGINT from killing the TUI when shell is focused

### Phase 4 — Cleanup (deslop + Go reviewer)

- Code reviewer subagent found 3 critical issues, all fixed:
  1. **Ctrl+C kills TUI**: BubbleTea's default signal handler races with
     key routing. Fix: `tea.WithoutSignalHandler()`
  2. **diffIdx unbounded**: pressing 'l' indefinitely grew diffIdx without
     clamping. Fix: cap at `len(m.events)`
  3. **Shell stays focused when hidden**: resize below threshold left user
     typing into invisible shell. Fix: auto-unfocus in WindowSizeMsg handler
- Layout math verifier subagent confirmed all dimensions cascade correctly:
  18 (total) → 16 (inner) → 2 (border) throughout
- Renamed `cap` parameter to `limit` (shadowed builtin)
- Deslop pass: removed ~40 "what" comments across all Phase 1-3 files.
  Kept only WHY comments (hidden constraints, invariants, workarounds)
- Fixed `fmt.Sprintf("%s", unified)` → `fmt.Sprint(unified)` in render.go
  (gotextdiff.Unified implements fmt.Formatter, not fmt.Stringer)

## TJ's Manual Testing Feedback (critical for next session)

TJ ran `go build -o ./vir . && ./vir watch` and tested in VS Code terminal.
These observations must drive the next session's work:

### Issues found

1. **Ctrl+Space conflict in VS Code**: VS Code intercepts Ctrl+Space for
   autocomplete suggestions. A "no suggestions" popup appeared instead of
   toggling focus. Need a different keybinding that doesn't conflict with
   common terminal emulators/IDEs. Candidates: Ctrl+\, Ctrl+], F1, Esc.

2. **Shell broke on invalid command**: typing an invalid command caused the
   shell to hang. Likely a rendering issue with stderr output or the PTY
   not properly handling error output from the shell. Needs investigation.

3. **Shell history (up/down arrows) doesn't feel right**: pressing up/down
   to cycle through shell history works but doesn't feel as crisp as a
   native terminal. Likely latency in the keystroke → PTY → vt10x → render
   pipeline. May need frame throttling tuning or render optimization.

4. **Shell latency vs native terminal**: TJ specifically wants the embedded
   shell to feel identical to a native terminal. This is a high bar — need
   to measure and compare frame rates, input latency, and render fidelity.

5. **Focus toggle has no visual feedback**: switching between shell and tab
   focus has no noticeable feedback. The border color change (emerald ↔ dim)
   isn't prominent enough. Need a stronger visual signal — possible options:
   - Brief flash/highlight on the newly-focused pane
   - Status bar text change ("SHELL" vs "PANELS")
   - Different background tint
   - Cursor visibility change (show block cursor in shell only when focused)

6. **Diffs tab UX is unclear**: TJ couldn't tell what files changed or what
   the diff content means. The tab is too small to be useful. Issues:
   - Sidebar truncates filenames to ~20 chars, not enough context
   - Main diff area is cramped (mainH shrunk by shell pane)
   - No header explaining what the tab shows
   - No indication of which session's diffs are displayed
   - Tool indicators (E/W/M/N) aren't labeled or explained

7. **Prefers `vir intro` startup over `vir watch`**: the longer intro
   animation feels better. Currently `vir watch` uses `WatchProfile`
   (shorter). TJ prefers the `IntroProfile` (longer showcase). Consider
   making intro the default or adding a `--skip-intro` flag instead.

8. **Can't exit via shell**: TJ wants to be able to type `exit` in the
   shell and have Viridian quit (or at least switch to tabs-only mode).
   Currently shell exit is handled by shellDoneMsg but no UI action is taken.

### What worked

- `echo hello` worked correctly — output appeared in the shell pane
- Tab switching (1/2/3/4) works when tab-focused
- Stats tab shows real data
- Build and launch were smooth

## What's Pending

### Immediate (next session — UX fixes from testing)

1. **Replace Ctrl+Space keybinding** — find a binding that doesn't conflict
   with VS Code, iTerm2, Terminal.app, or WezTerm
2. **Debug shell hang on invalid command** — reproduce and fix
3. **Improve focus toggle feedback** — make the switch unmistakable
4. **Fix Diffs tab UX** — bigger area, clearer labels, scroll indicators
5. **Handle shell exit gracefully** — auto-switch to tabs, show "shell exited"
6. **Evaluate shell latency** — benchmark against native terminal
7. **Consider IntroProfile as default** for `vir watch`

### Deferred (from prior handoffs, still not blocking)

- Lizard tail iteration 2
- WatchProfile animation duration
- Transcript reader (PLAN.md Step 13)
- LiteLLM pricing cache (PLAN.md Step 12)
- One-shot rate metric (PLAN.md Step 15)
- Memory panel real integration (PLAN.md Phase 4 Steps 16-19)
- Phase 5 write-event file snapshots (Option 2 hook upgrade)

## Key Decisions Made

- **tea.WithoutSignalHandler()**: required for any BubbleTea app embedding
  a PTY. Without it, Ctrl+C SIGINT races with BubbleTea's key parsing and
  kills the TUI before Update sees the KeyMsg.
- **Focus toggle via tea.KeyCtrlAt**: Ctrl+Space sends NUL (0x00), which
  BubbleTea maps to KeyCtrlAt. This was confirmed correct but conflicts
  with VS Code — needs replacement.
- **shellFocused: true as default**: shell gets focus on startup so user
  can immediately run `claude`. TJ didn't flag this as a problem.
- **Stats wired with heuristic data**: tracker.Estimate provides TotalCalls,
  EstTokens, TopTool from per-tool heuristic weights. Real token counts
  come from transcript reader in Phase 3.5.

## Learnings Captured

- gotextdiff.Unified implements fmt.Formatter, not fmt.Stringer — use
  fmt.Sprint() not .String()
- VS Code terminal intercepts Ctrl+Space — avoid this binding for TUI apps
  that run inside IDE integrated terminals
- Shell embedding needs stronger visual focus indicators than just border
  color changes — users don't notice subtle color shifts during interaction

## Files Touched This Session

### Created
- `internal/ui/panels/shellpane.go` — shell pane renderer

### Modified
- `internal/ui/panels/layout.go` — expanded State, layout restructure
- `internal/ui/app.go` — shell lifecycle, focus model, keystroke routing
- `cmd/watch.go` — WithoutSignalHandler
- `internal/diff/render.go` — fmt.Sprint fix, comment cleanup
- `internal/diff/parse.go` — comment cleanup
- `internal/ui/panels/diffs.go` — comment cleanup
- `internal/pty/shell.go` — comment cleanup
- `internal/pty/terminal.go` — comment cleanup
- `internal/store/reader.go` — comment cleanup
- `internal/tracker/cost.go` — comment cleanup

## Gotchas for Next Session

- **No commits exist**: `git log` will fail. All work is in the working tree.
- **VS Code Ctrl+Space conflict**: the current focus toggle key DOES NOT WORK
  in VS Code integrated terminal. Must be replaced before any further testing.
- **Shell hang is unreproduced by agent**: TJ reported it but the agent hasn't
  debugged it. First step: reproduce with `asdfasdf` or similar invalid command.
- **Binary artifacts**: `vir` and `shellspike` binaries in the working tree.
  Don't stage them.
- **`internal/ui/animation.go` was deleted**: replaced by `animation/` package.
  Still shows in git status as deleted.
- **ShellPaneH = 18**: includes 2-line border. Inner content = 16 rows.
  PTY and Terminal are created with (width-2, 16).
- **TJ prefers brainstorming the UX fixes**: said "I want to brainstorm some
  of these things" and suggested doing it after a compact or new session.

## Resume Command

> Continue Viridian from the 2026-04-16 morning handoff. Read:
> 1. `/Users/t-rawww/Projects/viridian/.sessions/handoff-2026-04-16-morning.md`
> 2. `/Users/t-rawww/Projects/viridian/PLAN.md`
>
> TJ tested the TUI and found usability issues documented in the handoff
> under "TJ's Manual Testing Feedback". The next session should start with
> brainstorming UX fixes — specifically the focus toggle keybinding (Ctrl+Space
> conflicts with VS Code), shell hang on invalid commands, Diffs tab clarity,
> and focus toggle visual feedback. Do NOT commit — TJ reviews diffs manually.
