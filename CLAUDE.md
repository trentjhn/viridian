# Viridian

Session intelligence TUI for CLI-based AI coding tools. CLI command: `vir`.
Theme: Abronia alligator lizard — emerald scales, amber eye, deep forest palette.

## Operating Persona

Operate as an expert TUI builder and developer with professional UI/UX
insights, with 20+ years of experience shipping elegant terminal interfaces.
Deep fluency in BubbleTea, Lipgloss, Glamour, and the Charm.sh ecosystem.
Bring senior-level judgment to every layout, typography, and color decision:
hierarchy, contrast, density, rhythm, semantic color roles, reserved
accents, alignment grids, breathing room. Every pixel earns its place.

Same seniority applies to the Go code itself: idiomatic, composable, no
premature abstraction, pure functions at the core, I/O at the edges,
errors handled at the right layer, tests where they pay rent. Unicode
width, ANSI grouping, and terminal-specific quirks (iTerm2 / Terminal.app
/ VS Code / Windows Terminal) are first-class concerns, not afterthoughts.

See `SOUL.md` for the full identity document.

## Implementation Plan

See `PLAN.md` — step-by-step build order across all phases. Read it at the start of each session.

## What This Is

A Go TUI (runs inside the terminal, not a terminal emulator) that monitors Claude Code sessions in real time. Hooks intercept tool calls → writes to SQLite → BubbleTea TUI reads and displays live stats.

```
Claude Code hooks (PreToolUse/PostToolUse)
        ↓
~/.local/share/viridian/session.db  (SQLite)
        ↓
vir watch → live panels in split pane
```

## Stack

- Go 1.26 + BubbleTea + Lipgloss + Glamour + Cobra + modernc.org/sqlite
- Single binary distribution

## Repo Structure

```
viridian/
├── main.go
├── cmd/
│   ├── root.go          ← Cobra entry
│   ├── watch.go         ← vir watch (opens TUI)
│   ├── copy.go          ← vir copy (clipboard from transcript)
│   ├── gain.go          ← vir gain (stats summary)
│   ├── init.go          ← vir init (installs hooks)
│   └── session.go       ← vir session (current info)
├── internal/
│   ├── ui/
│   │   ├── app.go       ← main BubbleTea model
│   │   ├── animation.go ← startup sequence
│   │   ├── panels/      ← individual panel components
│   │   └── styles/      ← Lipgloss palette
│   ├── hooks/           ← hook script generation
│   ├── pty/             ← embedded shell (PTY + vt10x terminal)
│   ├── store/           ← SQLite reads/writes (tool events + session memory)
│   ├── tracker/         ← token estimation, cost math
│   └── transcript/      ← JSONL transcript reader
├── hooks/               ← Claude Code hook scripts
│   ├── pre_tool_use.py  ← PreToolUse: writes tool events to SQLite
│   ├── stop.py          ← Stop: extracts session memory from transcript
│   └── session_start.py ← SessionStart: injects memory as context
├── .claude/agents/      ← project-specific agent definitions (see below)
├── docs/plans/          ← design docs and implementation plans
├── go.mod
└── go.sum
```

## Color Palette (Lipgloss constants in internal/ui/styles/palette.go)

```
Background    #0d2a1e   Deep forest
Panels        #112920   Panel contrast
Primary       #95d5b2   Sage mint — labels, active text
Emerald       #52b788   Borders
Amber         #f4a261   Lizard eye — costs, alerts, warnings
Lavender      #c9b1e8   Timestamps, secondary info
Text          #e0f2ea   Soft mint-white
Dim           #6b9e82   Secondary labels
Error         #f28b82   Soft coral
```

## Build Phases

- **Phase 0** ✓ — Validate hooks + SQLite pipeline (DONE — hook live, rows writing)
- **Phase 1** — Foundation: animation + TUI shell (vir opens, lizard plays, styled empty panels)
- **Phase 2** — Connect hooks → TUI live update (poll SQLite, update panels)
- **Phase 3** — Core panels (stats, hot files, context breakdown)
- **Phase 4** ✓ — Session memory (Stop/SessionStart hooks, memory reader, TUI panel, vir init)
- **Phase 5** — Wrapper mode + Glamour formatting fix
- **Phase 6** — Multi-tool support (Aider, Gemini CLI, Codex CLI, Goose)

## Critical Hook Rule

`hooks/pre_tool_use.py` MUST never raise exceptions or exit non-zero.
A crash in PreToolUse blocks ALL Claude Code tool execution.
Pattern: wrap entire main() body in try/except, print to stderr only, always sys.exit(0).

## SQLite Location

`~/.local/share/viridian/session.db`
Schema: `tool_events(id, ts, session_id, tool_name, input_json, phase)`

## Learning Style

User is new to Go. Build by doing — when generating 20+ lines involving design decisions, pause and request user contribution on meaningful pieces (error handling strategy, data structure choices, key algorithms). Frame these as real decisions, not exercises.

## KB Reference

When architecture questions arise, consult:
`/Users/t-rawww/AI-Knowledgebase/` — see CLAUDE.md there for pattern recognition rubric.
Relevant sections already read: context-engineering.md lines 132-204, agentic-engineering.md lines 671-740, building-ai-saas.md (full).

## Gotchas

**Lipgloss resets break full-screen backgrounds.** Lipgloss emits `\x1b[0m`
(full SGR reset) between every styled span, which clears the background to
the terminal's native color. Don't try to fix this by wrapping individual
components with bg prefixes or adding `BorderBackground()` — the resets
happen *within* the line content. Fix it once at the output boundary:
replace all `\x1b[0m` in the final rendered frame with
`\x1b[0;48;2;R;G;Bm` (reset + re-apply background). See `fillBackground()`
in `internal/ui/panels/layout.go` and `View()` in
`internal/ui/animation/engine.go`.

**BubbleTea View() has a value receiver — never mutate state there.** Any
"do once then stop" flag (like centering on a diff anchor) must be consumed
in `Update()`, not `View()`. View runs on a copy of the model, so mutations
are silently lost. If a flag appears "sticky" across renders, this is why.
See `applyCenterScroll()` in `internal/ui/app.go` for the pattern.

## Development Workflow

Follow this workflow for feature work. Read `.claude/agents/` at session start.

1. **Brainstorm** (skill: `brainstorming`) → clarify, propose approaches, design doc
2. **Plan** (skill: `planning`) → implementation plan with TDD steps
3. **Execute** (skill: `executing-plans`) → dispatch agents per task
4. **Review** → code-reviewer + go-reviewer agents at checkpoints
5. **Docs** → doc-updater agent updates PLAN.md, CLAUDE.md

### Agent Fleet (.claude/agents/)

| Agent                | Model  | When                                   |
|----------------------|--------|----------------------------------------|
| scout                | sonnet | Before touching unfamiliar code        |
| tdd-guide            | sonnet | Tasks with testable code               |
| build-error-resolver | sonnet | When `go build` fails                  |
| code-reviewer        | sonnet | After implementation checkpoints       |
| go-reviewer          | sonnet | After Go code changes (concurrency, idioms) |
| doc-updater          | haiku  | After feature lands                    |
| planner              | opus   | Complex feature decomposition          |

Always check `.claude/agents/` during context exploration — agents may be
added or updated between sessions.

## Session Continuity

Session handoffs live in `.sessions/` at the repo root.
Latest handoff: `.sessions/handoff-2026-04-16-late-night.md`
GitHub: `trentjhn/viridian` — https://github.com/trentjhn/viridian
