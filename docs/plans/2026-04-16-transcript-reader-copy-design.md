# Transcript Reader + Clean Copy — Design Document

> **For Claude:** REQUIRED SUB-SKILL: Use executing-plans (if available) or follow manually to implement this plan task-by-task.

**Goal:** Replace heuristic Stats panel estimates with real token data from Claude Code's JSONL transcripts, and add a clean-copy feature that extracts raw markdown from transcripts for paste-friendly clipboard output.

**Architecture:** A tail-follow JSONL reader watches the active session's transcript file via fsnotify, parsing assistant turns for usage data and text content. The Stats panel consumes real token counts; a copy mode in the TUI and `vir copy` CLI command extract and format text blocks for clipboard.

**Tech Stack:** Go, BubbleTea, fsnotify, bufio.Scanner (1MB buffer), pbcopy (macOS)

---

## Context

### Data Sources

**JSONL Transcripts** (`~/.claude/projects/<project-dir>/<session-uuid>.jsonl`):
- One file per session, filename = session UUID (matches SQLite `session_id`)
- Record types: `assistant`, `user`, `system`, `attachment`, `file-history-snapshot`
- `assistant` records contain `message.usage` (real token counts) and `message.content` (text/tool_use/thinking blocks)
- Text and tool_use are NEVER in the same assistant message
- `thinking` blocks must be excluded from copy content
- Max line size observed: 379KB — requires 1MB scanner buffer
- File sizes: 500KB to 6MB per session

**Usage fields on assistant messages:**
```json
{
  "input_tokens": 6,
  "cache_creation_input_tokens": 34393,
  "cache_read_input_tokens": 0,
  "output_tokens": 476
}
```

**Model field:** `message.model` (e.g., `claude-opus-4-6`) — present on every assistant turn, handles mid-session model switches.

**Project dir mapping:** CWD `/Users/t-rawww/Projects/viridian` → dir name `-Users-t-rawww-Projects-viridian` (replace `/` with `-`, prepend `-`).

### What This Replaces

- Step 12 (LiteLLM pricing cache) — **REMOVED**. User is on Max plan; per-token cost isn't actionable.
- Step 15 (one-shot rate) — **REMOVED**. Heuristic too fuzzy to be trustworthy.
- Cost row in Stats panel — **REMOVED**.
- One-shot rate row in Stats panel — **REMOVED**.

---

## Deliverable 1: Transcript Reader + Stats Upgrade

### Transcript Reader (`internal/transcript/reader.go`)

**Data structures:**
```go
type Turn struct {
    Timestamp   string
    Role        string   // "assistant", "user", "system"
    Model       string   // "claude-opus-4-6", etc.
    InputTokens int
    OutputTokens int
    CacheRead   int
    CacheCreate int
    TextContent string   // text blocks joined — for copy feature
    ToolNames   []string // tool_use block names
}

type SessionReader struct {
    path    string       // JSONL file path
    offset  int64        // byte offset for tail-follow
    turns   []Turn       // accumulated turns
    changes chan struct{} // notifies app.go of new data
    // internal: fsnotify watcher, mutex
}
```

**Startup flow:**
1. `store.CurrentSessionID()` → active session UUID
2. `os.Getwd()` → derive project dir name
3. Construct path: `~/.claude/projects/<project-dir>/<uuid>.jsonl`
4. Initial read: parse entire file line by line, build `[]Turn`, record byte offset
5. Start fsnotify watcher on the file

**Tail-follow on change:**
1. fsnotify fires (file modified)
2. Open file, seek to saved offset
3. Read new lines with `bufio.Scanner` (1MB buffer)
4. Parse only new lines, append to `turns`
5. Update offset
6. Send on `changes` channel

**Session switching:**
- When `app.go` detects a new `session_id` from `dbChangedMsg`, it calls `SessionReader.SwitchSession(newID)`
- Closes old fsnotify watcher, resets turns/offset, opens new JSONL

**Text extraction for copy:**
- Walk `message.content[]` array
- Include only blocks where `type == "text"`
- Skip `thinking` and `tool_use` blocks
- Join multiple text blocks with `\n\n`

**Exposed methods:**
- `NewSessionReader(sessionID string) (*SessionReader, error)`
- `Changes() <-chan struct{}`
- `Turns() []Turn` — returns copy of accumulated turns
- `LatestTextResponses(n int) []Turn` — last N assistant turns that have TextContent
- `SwitchSession(newID string) error`
- `Close() error`

### Stats Panel Upgrade

**Summary struct changes (`internal/tracker/cost.go`):**
```go
type Summary struct {
    TotalCalls int
    EstTokens  int            // heuristic (fallback)
    RealTokens int            // from JSONL (when available)
    RealData   bool           // true = JSONL data available
    Model      string         // current model from latest turn
    CacheRate  float64        // cache_read / total_input as percentage
    Turns      int            // count of assistant turns
    TopTool    string
    ByTool     map[string]int
}
```

**Stats panel rows (new):**

| Row | Source | Display |
|-----|--------|---------|
| Model | Latest `Turn.Model` | `claude-opus-4-6` (live, reflects switches) |
| Tool calls | Hook event count | `47` |
| Tokens | `Sum(InputTokens + OutputTokens)` across all turns | `142,847` (or `~8,400` with `~` prefix if heuristic) |
| Cache rate | `CacheRead / (CacheRead + CacheCreate + InputTokens)` | `87%` |
| Top tool | Most frequent tool name | `Read` |
| Turns | Count of assistant turns | `23` |

**Fallback:** If JSONL not found or unreadable, `RealData = false`. Stats panel shows heuristic estimates with `~` prefix. No error toast, no crash.

---

## Deliverable 2: Clean Copy

### The Problem

Claude Code wraps text at terminal column width (~80 chars) with hard newline characters. When pasted into Gmail, iMessage, Slack, etc., these hard breaks land mid-sentence, requiring manual cleanup.

### The Solution

The JSONL transcript contains raw markdown BEFORE terminal rendering — no hard wraps, no ANSI codes. Extract this text and put it on the clipboard.

### Copy Mode (TUI — `c` key)

**Entry:** Press `c` when shell is not focused.

**Empty state:** If no text responses exist, flash `"no responses to copy"` in top bar.

**UI:** Takes over the main panel temporarily:
```
┌─ COPY MODE ─────────────────────────────────────────┐
│                                                      │
│  [1] First paragraph of the response text flows      │
│      naturally without hard line breaks...           │
│                                                      │
│  [2] Second paragraph continues here with more       │
│      detail about the topic...                       │
│                                                      │
│  [3] ```go                                           │
│      func Example() { ... }                          │
│      ```                                             │
│                                                      │
│  [4] Final paragraph wraps up the response.          │
│                                                      │
├──────────────────────────────────────────────────────┤
│  enter: copy all · 2-3: range · 3: single · esc: cancel │
└──────────────────────────────────────────────────────┘
```

**Interaction:**
- `j/k` or arrow keys: scroll within the copy view
- Type number or range (e.g., `3` or `1-3`): select specific blocks
- `enter` with no input: copy all blocks
- `enter` after typing selection: copy selected blocks
- `esc`: cancel, return to previous tab

**Block parsing:** Split `TextContent` on `\n\n` boundaries, but never split inside triple-backtick code fences. Each resulting chunk is a numbered block.

**Clipboard:** Pipe selected text to `pbcopy` via `exec.Command`. macOS only for v1.

**Flash confirmation:** Top bar shows `"✓ copied to clipboard"` for 2 seconds.

**State in AppModel:**
```go
copyMode      bool
copyBlocks    []string  // parsed blocks from latest text response
copyInput     string    // user's typed selection
copyScroll    int       // scroll within copy view
previousTab   panels.Tab // restore on exit
```

### `vir copy` CLI Command

**File:** `cmd/copy.go`

**Usage:**
- `vir copy` — interactive: shows numbered blocks, prompts for selection
- `vir copy --all` — copies entire last response without prompting
- `vir copy --nth 3` — targets the 3rd-to-last text response

**Flow:**
1. Discover active JSONL (same logic as transcript reader)
2. Parse file, find last assistant turn with text content
3. Extract and parse into blocks
4. Show numbered blocks in terminal
5. Prompt: `"Copy all, or which blocks? (e.g., 2-3):"` 
6. Pipe selection to `pbcopy`
7. Print: `"Copied 847 chars to clipboard"`

---

## File Inventory

**New files:**
- `internal/transcript/reader.go` — JSONL parser + tail-follow watcher
- `internal/transcript/reader_test.go` — tests with fixture data
- `cmd/copy.go` — `vir copy` CLI command

**Modified files:**
- `internal/tracker/cost.go` — add `RealTokens`, `RealData`, `Model`, `CacheRate`, `Turns` to Summary
- `internal/ui/app.go` — add SessionReader, wire transcript messages, handle `c` key + copy mode
- `internal/ui/panels/layout.go` — add copy mode state to State, add flash rendering, update statsTab rows
- `cmd/root.go` — register `copyCmd`

---

## Edge Cases

| Case | Handling |
|------|----------|
| No JSONL found | Stats falls back to heuristic estimates with `~` prefix |
| JSONL line > 64KB | 1MB scanner buffer handles up to 1MB lines |
| Session switches mid-run | `SwitchSession()` closes old watcher, opens new JSONL |
| No text responses yet | Copy mode shows flash "no responses to copy" |
| Model switches mid-session | Each Turn carries its own Model; Stats shows latest |
| File permissions | JSONL is 600 owned by same user — readable |
| `pbcopy` not available | Error message: "clipboard not supported on this platform" |
| Very long response in copy mode | j/k scrolling within the copy panel |

---

## What's NOT in scope

- Linux/Windows clipboard support (Phase 6)
- Block selection v2 (interactive range selection with arrow keys)
- LiteLLM pricing / cost tracking
- One-shot rate metric
- Wrapper mode (`vir run claude`)
- Transcript-sourced diffs (existing hook-sourced diffs are sufficient)
