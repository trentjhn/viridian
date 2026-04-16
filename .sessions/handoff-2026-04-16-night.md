# Session Handoff — 2026-04-16 night

## Status
- **Branch**: main
- **Commits this session**: 2
- **Uncommitted changes**: none
- **Tests**: all passing (7 suites)

## What's Done

### Initial commit (30a13f5)
- Full Phases 0–3.5 committed: 51 files, 10,746 lines
- PreToolUse hook with line-number enrichment
- Animation system (spring-driven lizard, configurable profiles)
- 4-tab TUI (Activity, Stats, Memory, Diffs)
- Full-file diff viewer with Chroma syntax highlighting and anchor-guided change detection
- Integrated PTY shell pane with focus switching
- fsnotify-driven live updates

### UX fixes applied this session
- **Background bleeding fixed** — SGR reset rewriting in `fillBackground()` replaces all `\x1b[0m` with `\x1b[0;48;2;13;42;30m`. Same fix applied to animation engine `View()`. Root cause was Lipgloss emitting full resets between every styled span.
- **Animation display phase** — added `PhaseDisplay` (700ms) so "session intelligence" subtitle finishes spelling and the scene holds before cutting
- **Nav bar contrast** — arrows/counter in amber, file path in primary mint, tool type in lavender
- **Scroll speed** — j/k and mouse wheel now move 3 lines per input
- **Shell pane height** — reduced from 18 to 12 rows

### Design doc committed (33ee617)
- `docs/plans/2026-04-16-transcript-reader-copy-design.md`
- Covers transcript reader + clean copy feature
- Step 12 (pricing cache) removed — not useful on Max plan
- Step 15 (one-shot rate) removed — heuristic too fuzzy

### Learnings captured
- CLAUDE.md Gotchas section added (Lipgloss reset fix, BubbleTea value receiver trap)
- Cross-project memory: "trace raw output on second visual fix failure"

## What's In Progress
- Nothing — clean state, ready for next phase

## What's Pending

### Next: Implement transcript reader + clean copy (design doc complete)
1. **Transcript reader** (`internal/transcript/reader.go`) — tail-follow JSONL via fsnotify, parse assistant turns for usage data + text content. 1MB scanner buffer required (max line observed: 379KB).
2. **Stats panel upgrade** — replace heuristic estimates with real token counts, add cache rate, turns, live model name. Remove Cost and One-shot rate rows.
3. **Copy mode in TUI** — `c` key enters copy mode, shows numbered markdown blocks from latest assistant response, user picks blocks or copies all, pipes to `pbcopy`.
4. **`vir copy` CLI command** — same functionality from terminal.

### After that
- Phase 4: Memory integration (claude-mem)
- Phase 5: Wrapper mode + Glamour fix (may be partially solved by clean copy)

## Key Decisions Made
- **Kill Step 12 (pricing)**: User is on Max plan, per-token cost is not actionable. No replacement — transcript reader is infrastructure, not a metric.
- **Kill Step 15 (one-shot rate)**: Natural language heuristics for "did it work first try?" too unreliable. User agreed.
- **Live transcript reader over snapshot**: Tail-follow with fsnotify (Approach A) over periodic re-read. Already have fsnotify in codebase for SQLite watcher.
- **Copy mode with block selection**: User's core pain point is hard line breaks from terminal rendering polluting paste. JSONL has raw markdown pre-rendering. Copy mode shows numbered blocks so user can pick what to copy.
- **macOS only for v1**: `pbcopy` for clipboard. Linux support deferred to Phase 6.

## JSONL Format Notes (critical for implementation)
- Path: `~/.claude/projects/-Users-t-rawww-Projects-viridian/<session-uuid>.jsonl`
- Project dir derived from CWD: replace `/` with `-`, prepend `-`
- Session UUID = JSONL filename = SQLite `session_id`
- `assistant` records have `message.usage` (token counts) and `message.content[]` (text/thinking/tool_use blocks)
- Text and tool_use are NEVER in the same message (verified)
- `thinking` blocks must be excluded from copy content
- `sessionId` field is on most record types (except `file-history-snapshot`)
- LiteLLM pricing key `claude-opus-4-6` exists if ever needed later

## Files Touched
- `internal/ui/panels/layout.go` — fillBackground SGR reset rewriting, nav bar not in this file
- `internal/ui/panels/diffs.go` — nav bar colors (amber/primary/lavender)
- `internal/ui/animation/engine.go` — SGR reset fix in View(), PhaseDisplay in eye spring
- `internal/ui/animation/profiles.go` — PhaseDisplay phase, IntroProfile 700ms display hold
- `internal/ui/app.go` — scroll speed 3x, mouse wheel 3x
- `CLAUDE.md` — added Gotchas section
- `docs/plans/2026-04-16-transcript-reader-copy-design.md` — full design doc

## Gotchas for Next Session
- The design doc has the full architecture — read it first before implementing
- JSONL lines can be up to 379KB — scanner buffer MUST be 1MB
- Session switching: when SQLite session_id changes, transcript reader must close old watcher and open new JSONL
- Copy mode is a new "mode" in the TUI (like shell focus) — needs state in AppModel

## Resume Command
> Read `docs/plans/2026-04-16-transcript-reader-copy-design.md` for the full design. Next step: invoke the planning skill to create a task-by-task implementation plan, then execute. Build order: transcript reader first, stats upgrade second, copy mode third, `vir copy` CLI fourth.
