# Viridian — Implementation Plan

Read this when starting any build session. Work top to bottom. Mark items done as you go.

Step numbers are global and sequential across phases. When inserting a new step, renumber everything downstream rather than using suffixes.

---

## Phase 0 — Validate Pipeline ✓ DONE

- [x] Write `hooks/pre_tool_use.py` — PreToolUse hook that writes to SQLite
- [x] Install hook in `~/.claude/settings.json` under `PreToolUse`
- [x] Confirm hook fires on real tool calls (rows visible in session.db)
- [x] SQLite schema: `tool_events(id, ts, session_id, tool_name, input_json, phase)`

---

## Phase 1 — Foundation: Animation + TUI Shell

Goal: `go run . watch` opens the terminal, plays the lizard animation, shows empty styled panels.

**Aesthetic target:** the "Visual Reference for Main TUI Build" section in `~/AI-Knowledgebase/.sessions/viridian/handoff-2026-04-15.md` is the authoritative visual spec for the main TUI. r/unixporn fastfetch-style rice: rounded emerald borders, single amber accent, three horizontal bands, key-value alignment inside panels. Build toward that look from the start — do not retrofit.

### Step 1 — Wire the `vir watch` command

File: `cmd/watch.go`
- Create a `watch` Cobra subcommand
- Get terminal size with `term.GetSize()`
- Instantiate `ui.NewAnimationModel(width, height)`
- Run it with `tea.NewProgram(model, tea.WithAltScreen()).Run()`
- Register with `rootCmd.AddCommand(watchCmd)` in `root.go`

### Step 2 — Verify animation plays

```bash
cd ~/Projects/viridian && go run . watch
```

The lizard animation should play. Any key skips it.
Frames are procedurally rendered from `internal/ui/animation/` (harmonica springs + grid render). See the 2026-04-15 handoff for the redesign history.

### Step 3 — Build the main TUI app model [x] (done)

File: `internal/ui/app.go`
- Define `AppModel` struct (BubbleTea model for the main TUI after animation)
- Fields: `width`, `height`, `events []store.Event`, `lastID`, `watcher *store.Watcher`, `activeTab`, `sessionStart`
- Implement `Init() tea.Cmd` — load initial events and subscribe to the watcher
- Implement `Update(msg)` — handle `tea.WindowSizeMsg`, watcher-triggered delta fetch, tab keys 1–4, q/ctrl+c to quit
- Implement `View()` — render the panel layout

Built in this session. Uses fsnotify-driven push updates, not polling. Tab key routing (1/2/3/4) already wired to `panels.Tab` enum.

### Step 4 — Build the panel layout (empty but styled) — in progress, aesthetic redesign

File: `internal/ui/panels/layout.go`

Target layout — three horizontal bands, full-width:

- **Top status strip** — one line, rounded emerald border, ~2 char internal padding.
  Content: `session 3f2a · 00:14:32 · 47 tools · $0.08`
- **Main content panel** — fills the middle, rounded emerald border, ~2 char internal padding. Renders whichever tab is active: Activity, Stats, Memory, or Diffs.
- **Bottom tab strip** — one line, rounded emerald border.
  Layout: `[1] Activity  [2] Stats  [3] Memory  [4] Diffs`
  Active tab is bold + amber; inactive tabs are dim. Number keys 1–4 switch tabs (already wired in `AppModel.Update`).

Styling rules:
- Single accent: amber (`styles.ColorAmber`) is reserved for the active tab label and for cost/alert values. Everything else is monochrome/dim on forest background.
- Stats panel interior uses a fixed-width label column so values line up in a right-aligned value column. Example:
  ```
  Model            claude-opus-4-6
  Turns            23
  Input tokens     18,402
  Output tokens    4,127
  Cost             $0.08
  One-shot rate    62%
  ```
- All panel borders: `styles.Border` with `styles.ColorEmerald`. Rounded corners.
- Internal padding: ~2 chars on each side inside every border.

Use `lipgloss.JoinVertical` for the three bands and `lipgloss.JoinHorizontal` only where a panel needs multi-column internals.

An initial two-column placeholder was built earlier; it is being rewritten in this session to match the spec above.

### Step 5 — Transition from animation → app [x] (done)

Modify `cmd/watch.go`:
- After animation exits, check `engine.Done()`
- Create `ui.NewAppModel(width, height)` and run it as a second `tea.Program`

Wired in `cmd/watch.go` alongside the first-run profile selection. Animation that exits uncleanly (window closed mid-play) does not transition.

Checkpoint: `go run . watch` → animation plays → main TUI shows styled empty panels → q quits

---

## Phase 2 — Connect Hooks → Live Update [x] (done)

Goal: tool calls made in another Claude Code session appear in the Activity panel in real time.

### Step 6 — SQLite reader [x] (done)

File: `internal/store/reader.go`
- Open `~/.local/share/viridian/session.db` read-only
- `func GetRecent(n int) ([]Event, error)` — SELECT last N rows from `tool_events` ORDER BY id DESC
- `func GetSince(sinceID, limit int) ([]Event, error)` — delta fetch for the watcher path
- `type Event struct { ID int; Ts string; ToolName string; Phase string }`

### Step 7 — Wire live updates into AppModel [x] (done)

In `internal/ui/app.go`:
- Subscribe to `store.Watcher` via `waitForChange()`
- On `dbChangedMsg`: call `store.GetSince(m.lastID, maxEvents)`, prepend new events, re-arm the subscription
- In `View()`: render `m.events` in the Activity panel (current placeholder; Step 9 adds formatting)

**Note:** the original 2s polling design was replaced with a fsnotify-based push watcher (`internal/store/watcher.go`). This is strictly better — zero idle DB reads, sub-100ms latency on write. Keep the watcher; do not revert to polling.

### Step 8 — Test end-to-end [x] (done)

Open two terminals:
1. Terminal A: `go run . watch`
2. Terminal B: any Claude Code session

Tool calls in Terminal B appear in Terminal A's Activity panel within ~100ms via fsnotify.

---

## Phase 3 — Core Panels

Goal: Activity panel shows useful data; Stats panel has real numbers; Memory panel surfaces claude-mem.

Phase 3 is the critical path for the core live panels. Ship fast on heuristics and placeholders — Phase 3.5 upgrades them with real data sources (transcripts, pricing, diffs) afterward.

### Step 9 — Tool call display

In Activity panel:
- Show tool name + timestamp (relative: "2s ago")
- Color code by tool: Bash = amber, Read/Write = primary, Edit = lavender
- Scrollable list if > panel height (use BubbleTea viewport)

### Step 10 — Stats panel

File: `internal/tracker/cost.go`
- Token estimation: Bash output ≈ 1 token/4 chars, Read ≈ same
- Track cumulative tool calls per session
- Display: total calls, estimated tokens consumed, most-called tool
- **Real token counts when transcript is available (Step 13):** once the
  transcript reader lands, replace the 1-token/4-char estimate with the actual
  `usage.input_tokens` / `usage.output_tokens` fields from the JSONL turn
  events. Estimation stays as the fallback for sessions that predate the
  transcript being readable.

### Step 11 — Session detection

In `internal/store/reader.go`:
- Add `session_id` to Event (already in schema)
- Group events by session when querying
- Show which session is "current" (most recent activity)

---

## Phase 3.5 — Historical Data Layer: Transcripts, Pricing, Diffs

Goal: upgrade the core panels with real data sources that read stored or captured history rather than driving live updates.

Rationale: Phase 3 is the critical path for the core live panels (Activity, Stats, Memory). Phase 3.5 is the historical-data layer — transcript reader, real pricing, diff viewer, and one-shot metric, all of which read stored or captured data. Keeping them together lets Phase 3 ship fast on heuristics and placeholders, then Phase 3.5 upgrades them with real data sources.

### Step 12 — LiteLLM pricing cache (CodeBurn-inspired)

File: `internal/tracker/pricing.go`
- Fetch LiteLLM's `model_prices_and_context_window.json` once per day, cache at
  `~/.local/share/viridian/pricing.json`. (CodeBurn uses this same source —
  it's the closest thing to a canonical Claude/Codex price feed.)
- `func PriceFor(model string) (inputPer1k, outputPer1k float64, ok bool)` —
  looks up a model name, returns zero + `ok=false` if unknown so the Stats
  panel can degrade to "token count only" instead of crashing.
- Never blocks startup: if the network fetch fails, use whatever's in the
  cache, and if the cache is empty, return `ok=false` everywhere.
- Unit test with a table of known models (sonnet-4.5, opus-4.6, gpt-5).

### Step 13 — Transcript reader (CodeBurn-inspired)

Goal: read `~/.claude/projects/*.jsonl` as a *second* data source alongside
the live hook pipeline. Hooks give us real-time; transcripts give us history,
full turn content, and real token counts.

**Why both:** PreToolUse/PostToolUse hooks never see usage events or assistant
text — they only fire on tool calls. The JSONL transcripts Claude Code writes
to disk contain per-turn `usage` blocks (real token counts), model info, and
assistant/user messages. Reading them unlocks actual cost math, turn history,
and cross-session context that hooks can't provide.

File: `internal/transcript/reader.go`
- `func ProjectsDir() (string, error)` — returns `~/.claude/projects` with
  sensible fallback if `$HOME` is weird.
- `func RecentSessions(limit int) ([]Session, error)` — walks each
  project subdir, returns sessions sorted by most-recent-modified. Each
  session is one `.jsonl` file.
- `func ReadTurns(path string) ([]Turn, error)` — streams the file line by
  line (`bufio.Scanner` with a bumped buffer size for big messages), yields
  `Turn` values with: timestamp, role, model, input_tokens, output_tokens,
  cache_read_tokens, cache_creation_tokens, tool_calls []string.
- No struct for the full message — only extract the fields you actually use.
  JSONL is forgiving; unknown fields get ignored.

**What this feeds:**
- Stats panel gets real token counts (Step 10)
- Cost math becomes exact instead of estimated (Step 12)
- Diff viewer can walk historical edits (Step 14)
- One-shot rate metric (Step 15)
- New "History" surface in `vir gain` — rollups by day / project / model

Reference: CodeBurn's `src/providers/claude.ts` is the closest thing to a
spec for the JSONL format. The format is stable and has been documented by
multiple third-party tools, so this is safe to build against.

### Step 14 — Diff viewer

Goal: add a "Diffs" tab to the main TUI that lets the user flick through `Edit` / `Write` / `MultiEdit` tool events one at a time, seeing before/after for each change. Motivation: learning and reviewing what the agent actually modified.

File: `internal/diff/viewer.go` (new package)

Data source:
- Already captured in `internal/store/session.db` under `tool_events.input_json`.
- `Edit` rows expose `old_string` / `new_string`.
- `Write` rows expose `content` (no "old" — render as whole-file add).
- `MultiEdit` rows expose a list of edits — flatten and walk them in order.

Libraries:
- `sergi/go-diff` or `hexops/gotextdiff` for line-level diffing with `+` / `-` prefixes. Pick one after spiking both on a real row.
- `alecthomas/chroma` for syntax highlighting, language auto-detected from file extension.
- BubbleTea `viewport` for scrollable content inside the main panel.

UX:
- Activated by pressing `4` from the main TUI (already wired to `panels.TabDiffs`).
- Renders as a full-width panel in the main content band. Header line shows `edit N of M · <file path> · <tool>`.
- Left / Right arrows or `h` / `l` navigate between edits. `j` / `k` scroll the current diff inside the viewport.
- `Esc` returns to the previously-active tab.
- Degrade gracefully when there are zero edit events in the current session: render a dimmed "no edits yet" placeholder.

Dependency on Step 13: once the transcript reader lands, the diff viewer should also walk transcript-sourced edits so it works retroactively on sessions that predate the hook install. Keep the hook-sourced path as the default and the transcript-sourced path as a fallback feed.

### Step 15 — One-shot rate metric (CodeBurn-inspired)

Goal: quantify "did the AI nail it first try or burn tokens on
edit/test/fix retries?" Per activity type (feature / bug / refactor /
docs / etc.), what fraction of turns closed cleanly vs. triggered
follow-up edit/test/fix cycles?

CodeBurn frames this as cost observability; Viridian should frame it as
*session intelligence* — it's the metric that most directly answers "is
this tool earning its keep?" and it fits the product positioning better
than it fits a cost dashboard.

Depends on: Step 13 (transcript reader). The metric is computed over
completed turns in the JSONL, not from live hooks, because you need to
see the *end* of a multi-turn exchange to decide whether it was
one-shot.

File: `internal/tracker/oneshot.go`
- `type TurnClassification int` with values `OneShot`, `EditRetry`,
  `TestRetry`, `FixRetry`, `Abandoned`.
- `func Classify(turns []transcript.Turn) []TurnClassification` — heuristic
  pass: a user message immediately followed by an assistant message that
  runs Edit/Write and is NOT followed by another user turn within N turns
  is "one-shot." User turns containing "fix"/"error"/"doesn't work" flag
  the *previous* assistant turn as a retry cause.
- Aggregation exposed via `vir gain` as a breakdown: "last 7d: 62% one-shot
  on feature work, 31% on bug fixes."

Heuristics will be imperfect. That's fine — this is directional
intelligence, not an SLA. Start with a simple classifier, iterate once
you see it on real session data.

---

## Phase 4 — Session Memory ✓ DONE

Goal: Make Claude Code remember across sessions by extracting conversational context from transcripts and injecting it into future sessions.

**Decision (2026-04-16):** After studying claude-mem (59k stars), we took a different approach for Stage 1: heuristic extraction from transcripts with no AI calls required. User messages are stored verbatim as the primary memory source. Stage 2 (future) can upgrade to AI-powered extraction without changing the storage/injection architecture.

**Architecture:** Two Python hooks (Stop + SessionStart) form the memory pipeline. Stop parses the JSONL transcript at session end and writes a structured session record to SQLite. SessionStart reads recent records and returns them as `additionalContext` in the hook JSON response. The TUI Memory panel reads the same SQLite table.

Design doc: `docs/plans/2026-04-16-session-memory-design.md`
Implementation plan: `docs/plans/2026-04-16-session-memory-impl.md`

### Step 16 — Stop hook (transcript parser + memory writer) [x] (done)

File: `hooks/stop.py`
- Parses JSONL transcript at session end
- Extracts: user messages (>30 chars, capped at 15, truncated to 500), files touched, tool usage, final summary, session metadata
- Writes structured record to `session_memory` table in SQLite
- Safety: try/except, always exit 0

### Step 17 — SessionStart hook (context injection) [x] (done)

File: `hooks/session_start.py`
- Reads recent session memories from SQLite, scoped by project
- Formats as `<viridian-memory>` XML with recency weighting
- Outputs `{"additionalContext": "..."}` JSON for Claude Code injection
- Most recent session: full detail (summary + user messages + files)
- Older sessions: progressively less detail

### Step 18 — Go memory reader [x] (done)

Files: `internal/store/memory.go`, `internal/store/memory_test.go`
- `SessionMemory` struct with `ParseFilesTouched()` / `ParseUserMessages()` helpers
- `GetRecentMemories(project, limit)` — reads from session_memory table
- 7 tests covering retrieval, filtering, limits, missing DB, JSON parsing

### Step 19 — TUI Memory panel [x] (done)

Files: `internal/ui/panels/layout.go`, `internal/ui/app.go`
- Replaced placeholder with real data renderer
- Shows duration, model, turns, truncated summary, file basenames, message count
- Loads on tab switch to Memory (key 3)

### Step 20 — Hook registration (`vir init`) [x] (done)

File: `cmd/init.go`
- Cobra command that registers PreToolUse, Stop, and SessionStart hooks
- Merge-not-overwrite: preserves existing hooks from other tools
- Idempotent: skips already-registered hooks

---

## Phase 5 — Wrapper Mode + Glamour Fix

Goal: `vir run claude` wraps Claude Code, intercepts stdout, fixes copy-paste formatting.

Core of the Glamour fix: capture Claude's markdown output, re-render it with `glamour.Render()` before displaying. This is why Glamour is in the dependency list.

---

## Phase 6 — Multi-Tool Support

Aider, Gemini CLI, Codex CLI, Goose.
Each tool needs its own hook format in `internal/hooks/`.
Design after Phase 5 is working.

---

## Build Checklist Before Each Commit

```bash
cd ~/Projects/viridian
go build ./...          # must compile clean
go vet ./...            # no vet errors
go run . watch          # animation plays, TUI opens
```

No tests yet — add in Phase 3 when the store layer is stable.
