# Session Memory — Design Document

> **For Claude:** REQUIRED SUB-SKILL: Use executing-plans (if available) or follow manually to implement this plan task-by-task.

**Goal:** Make Claude Code remember across sessions by extracting conversational context from transcripts, persisting it, and injecting relevant memories into future sessions.

**Architecture:** Two Python hooks (Stop + SessionStart) form the memory pipeline. Stop parses the JSONL transcript at session end and writes a structured session record to SQLite. SessionStart reads recent records and returns them as `additionalContext` in the hook JSON response, which Claude Code injects as system context. The TUI Memory panel reads the same SQLite table to display captured memories.

**Tech Stack:** Python (hooks), Go (TUI reader), SQLite, Claude Code hook system

---

## Context

### The Problem

Every new Claude Code session starts cold. It reads CLAUDE.md and memory files, but all the decisions, preferences, constraints, and project-specific nuances from previous sessions are gone. The user has to re-explain them or watch Claude make the same wrong assumptions.

### Why Viridian Solves This

Viridian already has a transcript reader that parses Claude Code's JSONL session files. The JSONL contains every user message and assistant response — the raw material for memory. The existing hook infrastructure (PreToolUse) proves the pattern works. Adding Stop and SessionStart hooks completes the lifecycle.

### Reference: claude-mem

claude-mem (github.com/thedotmack/claude-mem, 59k stars) solves this with AI-powered extraction — a shadow Claude agent classifies every tool event into structured observations. Viridian takes a different approach for Stage 1: heuristic extraction from transcripts, no AI calls required. The user's own messages are stored verbatim as the primary memory source. Stage 2 can upgrade to AI-powered extraction without changing the storage/injection architecture.

### Phasing

- **Stage 1 (this design):** Heuristic extraction, verbatim user messages, structured session records. No AI calls, no API key needed.
- **Stage 2 (future):** AI-powered extraction at session end. One Claude call per session via Agent SDK or Anthropic API. Upgrades extraction quality without changing infrastructure.

---

## Data Flow

```
Session ends → Stop hook fires (120s timeout)
    ↓
Hook receives: { session_id, transcript_path } via stdin
    ↓
Parse transcript JSONL:
  - User messages (filtered for substance)
  - Files touched (from tool_use inputs)
  - Last assistant text response (session summary)
  - Token counts, model, turn count
    ↓
Write structured record → session_memory table in session.db
    ↓
    ↓  ─── next session starts ───
    ↓
SessionStart hook fires
    ↓
Hook receives: { session_id, cwd } via stdin
    ↓
Derive project name from cwd
    ↓
Query session_memory WHERE project = ? ORDER BY created_at DESC LIMIT 5
    ↓
Format compact context block (<viridian-memory> XML)
    ↓
Output JSON: { "additionalContext": "<viridian-memory>...</viridian-memory>" }
    ↓
Claude Code injects as system context → agent "remembers"
```

---

## SQLite Schema

New table in existing `~/.local/share/viridian/session.db`:

```sql
CREATE TABLE IF NOT EXISTS session_memory (
    id              INTEGER PRIMARY KEY AUTOINCREMENT,
    session_id      TEXT NOT NULL UNIQUE,
    project         TEXT NOT NULL,
    started_at      TEXT,
    ended_at        TEXT,
    duration_secs   INTEGER,
    model           TEXT,
    total_tokens    INTEGER,
    turns           INTEGER,
    files_touched   TEXT,    -- JSON array of file paths
    user_messages   TEXT,    -- JSON array of substantive user messages
    final_summary   TEXT,    -- last assistant text response
    tools_used      TEXT,    -- JSON object: {"Edit": 12, "Read": 8}
    created_at      TEXT DEFAULT (datetime('now'))
);

CREATE INDEX IF NOT EXISTS idx_memory_project ON session_memory(project);
CREATE INDEX IF NOT EXISTS idx_memory_created ON session_memory(created_at DESC);
```

### Record Size

Each record is ~2KB. 100 sessions = ~200KB. No pruning needed — keep all records, only inject recent ones.

---

## Extraction (Stop Hook)

### Input

Claude Code passes to stdin:
```json
{
  "session_id": "fb809461-c0d3-476a-9187-d4efe43245bf",
  "transcript_path": "/Users/t-rawww/.claude/projects/-Users-t-rawww-Projects-viridian/fb809461.jsonl"
}
```

### What Gets Extracted

**User messages** — The primary memory source. Contains decisions, preferences, constraints.

Filtering rules:
- Include messages over 30 characters (filters "yes", "ok", "do it", "looks good")
- Cap at 15 messages per session (most recent if more)
- Truncate each to 500 characters
- Store as JSON array

**Files touched** — Extracted from tool_use blocks in assistant turns. Tools that reference files: Read, Edit, Write, MultiEdit, Glob, Grep. Extract `file_path` or `path` from tool input.

Store as deduplicated JSON array of relative paths (strip common prefix).

**Final summary** — The last assistant turn with substantial TextContent (>100 chars). This naturally captures "here's what we accomplished" wrap-ups.

**Session metadata:**
- `started_at` / `ended_at` — first and last turn timestamps
- `duration_secs` — calculated from timestamps
- `model` — latest assistant turn's model field
- `total_tokens` — sum of (input_tokens + output_tokens) across assistant turns
- `turns` — count of assistant turns
- `tools_used` — tool name frequency map from tool_use blocks

**Project name** — Derived from CWD using the same `projectDirName` logic: `/Users/t-rawww/Projects/viridian` → `viridian` (just the last path component, not the full dash-separated name — this is for human readability in the injection).

### What's NOT Extracted

- Full assistant responses — too large, not useful for injection
- Thinking blocks — excluded by parser
- Tool inputs/outputs — that's activity tracking, not memory
- System messages — infrastructure, not user intent

### Safety

The Stop hook follows the same critical rule as PreToolUse: wrap entire body in try/except, always `sys.exit(0)`. A crash in Stop must never cause problems.

---

## Injection (SessionStart Hook)

### Input

Claude Code passes to stdin:
```json
{
  "session_id": "new-session-uuid",
  "cwd": "/Users/t-rawww/Projects/viridian"
}
```

### Query

```sql
SELECT * FROM session_memory
WHERE project = ?
ORDER BY created_at DESC
LIMIT 5
```

### Output Format

```xml
<viridian-memory project="viridian">
## Recent Session: 2h ago (45min, opus-4-6, 23 turns)
Files: internal/transcript/reader.go, internal/ui/app.go, cmd/copy.go, +4 more
Summary: Implemented JSONL transcript reader with tail-follow and copy mode.
Fixed nil pointer bug in deltaEventsMsg when session appears after TUI init.

Key messages:
- "Make sure to double check the final solution"
- "Continue with implementation after you have the plan ran"
- "I want you to take a look at this file"

## Previous Session: yesterday (1h20m, opus-4-6, 41 turns)
Files: internal/ui/panels/layout.go, internal/diff/viewer.go, +6 more
Summary: Built diff viewer panel with syntax highlighting and scroll navigation.

Key messages:
- "I want the diffs to show before and after, not unified"
- "The anchor line should center the change in the viewport"

## 2 days ago (30min, sonnet-4-6, 12 turns)
Files: hooks/pre_tool_use.py, internal/store/reader.go
Summary: Debugged hook not firing — fixed Python path in settings.json.
</viridian-memory>
```

### Token Budget

| Sessions back | Detail level | ~Tokens |
|---------------|-------------|---------|
| Most recent | Summary + user messages + files | 200-300 |
| 2nd | Summary + files | 80-100 |
| 3rd | Summary + files | 80-100 |
| 4th-5th | Summary only | 40-60 each |
| **Total** | | **~500-600** |

### Recency Weighting

- Most recent session: full detail (summary, user messages, files)
- 2nd-3rd sessions: summary + files, no user messages
- 4th-5th sessions: summary only
- Older: not injected (still in SQLite for TUI viewing)

### Edge Cases

| Case | Handling |
|------|----------|
| First session ever | No records → empty `additionalContext` → silent |
| Very short session (<3 turns) | Still write record, but likely filtered out by having no substantive content |
| Transcript missing or unreadable | Stop hook catches exception, exits 0, no record written |
| Same session ID appears twice | `UNIQUE` constraint on `session_id` — use `INSERT OR REPLACE` |
| Multiple projects | Records are project-scoped; only same-project memories injected |
| CWD changes between sessions | Project name derived from CWD at session start |

---

## TUI Memory Panel

The Memory tab (`3` key) reads from `session_memory` table on tab activation.

### Display

```
Memory                                              12 sessions

  2h ago · 45min · opus-4-6
  Implemented transcript reader with tail-follow and copy mode.
  Files: reader.go, app.go, copy.go +4
  Messages: 5 captured

  yesterday · 1h20m · opus-4-6
  Built diff viewer panel with syntax highlighting.
  Files: layout.go, viewer.go +6
  Messages: 8 captured

  2 days ago · 30min · sonnet-4-6
  Debugged hook not firing.
  Files: pre_tool_use.py, reader.go
  Messages: 2 captured
```

### Implementation

- Query on tab switch, not polling (memory changes only between sessions, not during)
- Scrollable list with j/k
- Selected session could expand to show user messages (future enhancement)
- Go-side reader: `internal/store/memory.go` with `GetRecentMemories(project string, limit int) ([]SessionMemory, error)`

---

## Hook Installation

`vir init` (or a new `vir hooks install` subcommand) writes to `~/.claude/settings.json`:

```json
{
  "hooks": {
    "PreToolUse": [
      {
        "hooks": [{ "type": "command", "command": "python3 /path/to/viridian/hooks/pre_tool_use.py" }]
      }
    ],
    "Stop": [
      {
        "hooks": [{ "type": "command", "command": "python3 /path/to/viridian/hooks/stop.py" }]
      }
    ],
    "SessionStart": [
      {
        "hooks": [{ "type": "command", "command": "python3 /path/to/viridian/hooks/session_start.py" }]
      }
    ]
  }
}
```

Must preserve existing hooks from other tools (merge, not overwrite).

---

## File Inventory

| File | Type | Purpose |
|------|------|---------|
| `hooks/stop.py` | New | Parse transcript at session end, write memory record |
| `hooks/session_start.py` | New | Read memory records, output context injection |
| `internal/store/memory.go` | New | Go reader for TUI Memory panel |
| `internal/store/memory_test.go` | New | Tests for memory reader |
| `internal/ui/panels/layout.go` | Modified | Memory tab renders session records |
| `internal/ui/app.go` | Modified | Load memory data, pass to panel state |
| `cmd/init.go` | Modified | Register Stop + SessionStart hooks |

---

## What's NOT in Scope (Stage 1)

- AI-powered extraction (Stage 2)
- Semantic search / vector embeddings (Stage 2)
- Privacy filtering (`<private>` tags) (Stage 2)
- Cross-project memory injection
- Memory editing/deletion UI
- `vir memory` CLI command
- ChromaDB or any vector database
