# Session Memory Implementation Plan

> **For Claude:** REQUIRED SUB-SKILL: Use executing-plans (if available) or follow manually to implement this plan task-by-task.

**Goal:** Make Claude Code remember across sessions by extracting context from transcripts and injecting it into future sessions.

**Architecture:** Two Python hooks (Stop + SessionStart) form the extraction/injection pipeline. A Go reader surfaces the same data in the TUI Memory panel. All share a `session_memory` table in the existing SQLite database.

**Tech Stack:** Python 3 (hooks), Go + modernc.org/sqlite (TUI reader), Claude Code hook system

---

### Task 1: Stop Hook — Transcript Parser + Memory Writer

**Files:**
- Create: `hooks/stop.py`

**Step 1: Create the stop hook with JSONL parser and SQLite writer**

```python
#!/usr/bin/env python3
"""
Viridian — Stop hook
Parses the session transcript at session end and writes a structured
memory record to SQLite for cross-session context injection.

CRITICAL: This hook must NEVER fail or raise exceptions.
A crash here could disrupt Claude Code session teardown.
All errors are swallowed and logged to stderr only.
"""

import sys
import json
import os
import sqlite3
from datetime import datetime, timezone

DB_PATH = os.path.expanduser("~/.local/share/viridian/session.db")

SCHEMA = """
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
    files_touched   TEXT,
    user_messages   TEXT,
    final_summary   TEXT,
    tools_used      TEXT,
    created_at      TEXT DEFAULT (datetime('now'))
);
CREATE INDEX IF NOT EXISTS idx_memory_project ON session_memory(project);
CREATE INDEX IF NOT EXISTS idx_memory_created ON session_memory(created_at DESC);
"""

MIN_MSG_LEN = 30
MAX_MESSAGES = 15
MAX_MSG_CHARS = 500
MIN_SUMMARY_LEN = 100
MAX_SUMMARY_CHARS = 2000
MIN_TURNS = 2


def parse_transcript(path):
    """Parse JSONL transcript and extract memory-worthy data."""
    user_messages = []
    files = set()
    tools = {}
    model = ""
    total_input = 0
    total_output = 0
    assistant_turns = 0
    last_text = ""

    with open(path, encoding="utf-8") as f:
        for line in f:
            line = line.strip()
            if not line:
                continue
            try:
                record = json.loads(line)
            except (json.JSONDecodeError, ValueError):
                continue

            rec_type = record.get("type", "")
            message = record.get("message", {})
            content = message.get("content", [])

            if rec_type == "user":
                for block in content:
                    if block.get("type") == "text":
                        text = block.get("text", "").strip()
                        if len(text) >= MIN_MSG_LEN:
                            user_messages.append(text[:MAX_MSG_CHARS])

            elif rec_type == "assistant":
                assistant_turns += 1
                model = message.get("model", "") or model
                usage = message.get("usage", {})
                total_input += usage.get("input_tokens", 0)
                total_output += usage.get("output_tokens", 0)

                texts = []
                for block in content:
                    btype = block.get("type", "")
                    if btype == "text":
                        texts.append(block.get("text", ""))
                    elif btype == "tool_use":
                        tool_name = block.get("name", "")
                        if tool_name:
                            tools[tool_name] = tools.get(tool_name, 0) + 1
                        tool_input = block.get("input", {})
                        if isinstance(tool_input, dict):
                            for key in ("file_path", "path"):
                                fp = tool_input.get(key, "")
                                if fp and isinstance(fp, str):
                                    files.add(fp)

                combined = "\n\n".join(texts).strip()
                if len(combined) >= MIN_SUMMARY_LEN:
                    last_text = combined

    # Cap user messages to most recent
    if len(user_messages) > MAX_MESSAGES:
        user_messages = user_messages[-MAX_MESSAGES:]

    return {
        "user_messages": user_messages,
        "files_touched": sorted(files),
        "tools_used": tools,
        "model": model,
        "total_tokens": total_input + total_output,
        "turns": assistant_turns,
        "final_summary": last_text[:MAX_SUMMARY_CHARS] if last_text else "",
    }


def write_record(session_id, project, data, transcript_path):
    """Write session memory record to SQLite."""
    os.makedirs(os.path.dirname(DB_PATH), exist_ok=True)

    ended_at = datetime.now(timezone.utc).isoformat()
    started_at = ended_at
    duration_secs = 0

    try:
        stat = os.stat(transcript_path)
        birth = getattr(stat, "st_birthtime", stat.st_ctime)
        started_at = datetime.fromtimestamp(birth, tz=timezone.utc).isoformat()
        duration_secs = max(0, int(stat.st_mtime - birth))
    except OSError:
        pass

    with sqlite3.connect(DB_PATH) as conn:
        for stmt in SCHEMA.split(";"):
            stmt = stmt.strip()
            if stmt:
                conn.execute(stmt)
        conn.commit()

        conn.execute(
            """INSERT OR REPLACE INTO session_memory
               (session_id, project, started_at, ended_at, duration_secs,
                model, total_tokens, turns, files_touched, user_messages,
                final_summary, tools_used)
               VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)""",
            (
                session_id,
                project,
                started_at,
                ended_at,
                duration_secs,
                data["model"],
                data["total_tokens"],
                data["turns"],
                json.dumps(data["files_touched"]),
                json.dumps(data["user_messages"]),
                data["final_summary"],
                json.dumps(data["tools_used"]),
            ),
        )
        conn.commit()


def main():
    try:
        raw = sys.stdin.read()
        payload = json.loads(raw) if raw.strip() else {}

        session_id = payload.get("session_id", "")
        transcript_path = payload.get("transcript_path", "")

        if not session_id or not transcript_path:
            sys.exit(0)

        if not os.path.isfile(transcript_path):
            sys.exit(0)

        data = parse_transcript(transcript_path)

        # Skip very short sessions
        if data["turns"] < MIN_TURNS:
            sys.exit(0)

        # Derive project name from CWD (fallback to transcript path)
        cwd = os.getcwd()
        project = os.path.basename(cwd)

        write_record(session_id, project, data, transcript_path)

    except Exception as e:
        print(f"[viridian stop hook error] {e}", file=sys.stderr)

    sys.exit(0)


if __name__ == "__main__":
    main()
```

**Step 2: Test the stop hook with the existing test fixture**

Run:
```bash
echo '{"session_id":"test-123","transcript_path":"internal/transcript/testdata/mixed_turns.jsonl"}' | python3 hooks/stop.py
```

Then verify the record was written:
```bash
sqlite3 ~/.local/share/viridian/session.db "SELECT session_id, project, model, turns, total_tokens FROM session_memory WHERE session_id='test-123'"
```

Expected: `test-123|viridian|claude-sonnet-4-6|3|605`

Clean up:
```bash
sqlite3 ~/.local/share/viridian/session.db "DELETE FROM session_memory WHERE session_id='test-123'"
```

**Step 3: Commit**

```bash
git add hooks/stop.py
git commit -m "feat(hooks): add Stop hook for session memory extraction"
```

---

### Task 2: SessionStart Hook — Context Injection

**Files:**
- Create: `hooks/session_start.py`

**Step 1: Create the session start hook**

```python
#!/usr/bin/env python3
"""
Viridian — SessionStart hook
Reads recent session memories from SQLite and injects them as
additionalContext so Claude Code starts with cross-session context.

CRITICAL: This hook must NEVER fail or raise exceptions.
A crash here could block Claude Code session startup.
"""

import sys
import json
import os
import sqlite3
from datetime import datetime, timezone

DB_PATH = os.path.expanduser("~/.local/share/viridian/session.db")

MAX_SESSIONS = 5
MAX_FILES_SHOWN = 7


def format_duration(secs):
    """Format seconds as human-readable duration."""
    if secs is None or secs <= 0:
        return "unknown"
    if secs < 60:
        return f"{secs}s"
    if secs < 3600:
        return f"{secs // 60}min"
    hours = secs // 3600
    mins = (secs % 3600) // 60
    return f"{hours}h{mins:02d}m"


def format_time_ago(iso_str):
    """Format ISO timestamp as relative time."""
    if not iso_str:
        return "unknown"
    try:
        then = datetime.fromisoformat(iso_str)
        if then.tzinfo is None:
            then = then.replace(tzinfo=timezone.utc)
        now = datetime.now(timezone.utc)
        delta = now - then
        secs = int(delta.total_seconds())
        if secs < 60:
            return "just now"
        if secs < 3600:
            return f"{secs // 60}m ago"
        if secs < 86400:
            return f"{secs // 3600}h ago"
        days = secs // 86400
        if days == 1:
            return "yesterday"
        return f"{days} days ago"
    except (ValueError, TypeError):
        return "unknown"


def format_files(files_json):
    """Format file list with overflow."""
    try:
        files = json.loads(files_json) if files_json else []
    except (json.JSONDecodeError, TypeError):
        return ""
    if not files:
        return ""
    # Use basenames for readability
    basenames = [os.path.basename(f) for f in files]
    if len(basenames) <= MAX_FILES_SHOWN:
        return "Files: " + ", ".join(basenames)
    shown = ", ".join(basenames[:MAX_FILES_SHOWN])
    return f"Files: {shown}, +{len(basenames) - MAX_FILES_SHOWN} more"


def build_context(project):
    """Build injection context from recent session memories."""
    if not os.path.isfile(DB_PATH):
        return ""

    try:
        conn = sqlite3.connect(DB_PATH)
        conn.row_factory = sqlite3.Row
        rows = conn.execute(
            """SELECT * FROM session_memory
               WHERE project = ?
               ORDER BY created_at DESC
               LIMIT ?""",
            (project, MAX_SESSIONS),
        ).fetchall()
        conn.close()
    except (sqlite3.Error, sqlite3.OperationalError):
        return ""

    if not rows:
        return ""

    sections = []
    for i, row in enumerate(rows):
        time_ago = format_time_ago(row["ended_at"])
        duration = format_duration(row["duration_secs"])
        model = row["model"] or "unknown"
        turns = row["turns"] or 0

        header = f"## {'Recent Session' if i == 0 else 'Previous Session' if i == 1 else time_ago}: {time_ago} ({duration}, {model}, {turns} turns)"

        parts = [header]

        files_line = format_files(row["files_touched"])
        if files_line:
            parts.append(files_line)

        summary = row["final_summary"] or ""
        if summary:
            # Take first 2 sentences or 200 chars for older sessions
            if i == 0:
                # Most recent: more detail
                lines = summary.split("\n")
                preview = "\n".join(lines[:5])
                if len(preview) > 500:
                    preview = preview[:500] + "..."
                parts.append(f"Summary: {preview}")
            else:
                # Older: brief
                if len(summary) > 200:
                    summary = summary[:200] + "..."
                parts.append(f"Summary: {summary}")

        # User messages only for most recent session
        if i == 0:
            try:
                messages = json.loads(row["user_messages"]) if row["user_messages"] else []
            except (json.JSONDecodeError, TypeError):
                messages = []
            if messages:
                parts.append("")
                parts.append("Key messages:")
                for msg in messages[-5:]:  # Last 5 most recent
                    # Truncate for injection
                    display = msg[:150] + "..." if len(msg) > 150 else msg
                    parts.append(f'- "{display}"')

        sections.append("\n".join(parts))

    return f'<viridian-memory project="{project}">\n' + "\n\n".join(sections) + "\n</viridian-memory>"


def main():
    try:
        raw = sys.stdin.read()
        payload = json.loads(raw) if raw.strip() else {}

        cwd = payload.get("cwd", os.getcwd())
        project = os.path.basename(cwd)

        context = build_context(project)

        if context:
            result = {"additionalContext": context}
            print(json.dumps(result))

    except Exception as e:
        print(f"[viridian session_start hook error] {e}", file=sys.stderr)

    sys.exit(0)


if __name__ == "__main__":
    main()
```

**Step 2: Test with pre-populated data**

First seed a record using the stop hook:
```bash
echo '{"session_id":"test-inject","transcript_path":"internal/transcript/testdata/mixed_turns.jsonl"}' | python3 hooks/stop.py
```

Then test injection:
```bash
echo '{"session_id":"new-session","cwd":"/Users/t-rawww/Projects/viridian"}' | python3 hooks/session_start.py
```

Expected: JSON output with `additionalContext` containing `<viridian-memory>` block.

Clean up:
```bash
sqlite3 ~/.local/share/viridian/session.db "DELETE FROM session_memory WHERE session_id='test-inject'"
```

**Step 3: Commit**

```bash
git add hooks/session_start.py
git commit -m "feat(hooks): add SessionStart hook for memory context injection"
```

---

### Task 3: Go Memory Reader — Write Tests

**Files:**
- Create: `internal/store/memory_test.go`

**Step 1: Write tests for the memory reader**

```go
package store

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
)

func seedMemoryDB(t *testing.T, path string) {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	_, err = db.Exec(`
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
			files_touched   TEXT,
			user_messages   TEXT,
			final_summary   TEXT,
			tools_used      TEXT,
			created_at      TEXT DEFAULT (datetime('now'))
		)`)
	if err != nil {
		t.Fatal(err)
	}

	_, err = db.Exec(`
		INSERT INTO session_memory
			(session_id, project, started_at, ended_at, duration_secs,
			 model, total_tokens, turns, files_touched, user_messages,
			 final_summary, tools_used, created_at)
		VALUES
			('sess-1', 'viridian', '2026-04-16T10:00:00Z', '2026-04-16T11:00:00Z', 3600,
			 'claude-opus-4-6', 50000, 20,
			 '["internal/ui/app.go","cmd/copy.go"]',
			 '["Build the copy feature","Make sure tests pass"]',
			 'Implemented copy mode with block selection.',
			 '{"Edit":5,"Read":10}',
			 '2026-04-16T11:00:00Z'),
			('sess-2', 'viridian', '2026-04-15T14:00:00Z', '2026-04-15T15:30:00Z', 5400,
			 'claude-sonnet-4-6', 30000, 15,
			 '["internal/diff/viewer.go"]',
			 '["Show before and after diffs"]',
			 'Built diff viewer panel.',
			 '{"Read":8,"Bash":3}',
			 '2026-04-15T15:30:00Z'),
			('sess-3', 'other-project', '2026-04-16T09:00:00Z', '2026-04-16T09:30:00Z', 1800,
			 'claude-opus-4-6', 10000, 5,
			 '["main.go"]',
			 '["Fix the login bug"]',
			 'Fixed authentication.',
			 '{"Edit":2}',
			 '2026-04-16T09:30:00Z')
	`)
	if err != nil {
		t.Fatal(err)
	}
}

func TestGetRecentMemories(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.db")
	seedMemoryDB(t, path)

	memories, err := getRecentMemoriesAt(path, "viridian", 10)
	if err != nil {
		t.Fatalf("getRecentMemoriesAt: %v", err)
	}
	if len(memories) != 2 {
		t.Fatalf("got %d memories, want 2 (viridian only)", len(memories))
	}
	// Most recent first
	if memories[0].SessionID != "sess-1" {
		t.Errorf("memories[0].SessionID = %q, want sess-1", memories[0].SessionID)
	}
	if memories[0].Model != "claude-opus-4-6" {
		t.Errorf("memories[0].Model = %q", memories[0].Model)
	}
	if memories[0].Turns != 20 {
		t.Errorf("memories[0].Turns = %d, want 20", memories[0].Turns)
	}
}

func TestGetRecentMemoriesEmpty(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.db")
	seedMemoryDB(t, path)

	memories, err := getRecentMemoriesAt(path, "nonexistent", 10)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(memories) != 0 {
		t.Fatalf("got %d memories, want 0", len(memories))
	}
}

func TestGetRecentMemoriesMissingDB(t *testing.T) {
	memories, err := getRecentMemoriesAt("/nonexistent/path.db", "viridian", 10)
	if err != nil {
		t.Fatalf("should return nil on missing db, got error: %v", err)
	}
	if memories != nil {
		t.Fatalf("got %v, want nil", memories)
	}
}

func TestGetRecentMemoriesLimit(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.db")
	seedMemoryDB(t, path)

	memories, err := getRecentMemoriesAt(path, "viridian", 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(memories) != 1 {
		t.Fatalf("got %d memories, want 1", len(memories))
	}
	if memories[0].SessionID != "sess-1" {
		t.Errorf("expected most recent session, got %q", memories[0].SessionID)
	}
}

func TestParseFilesTouched(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.db")
	seedMemoryDB(t, path)

	memories, _ := getRecentMemoriesAt(path, "viridian", 1)
	if len(memories) == 0 {
		t.Fatal("no memories")
	}
	files := memories[0].ParseFilesTouched()
	if len(files) != 2 {
		t.Fatalf("got %d files, want 2: %v", len(files), files)
	}
	if files[0] != "internal/ui/app.go" {
		t.Errorf("files[0] = %q", files[0])
	}
}

func TestParseUserMessages(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.db")
	seedMemoryDB(t, path)

	memories, _ := getRecentMemoriesAt(path, "viridian", 1)
	if len(memories) == 0 {
		t.Fatal("no memories")
	}
	msgs := memories[0].ParseUserMessages()
	if len(msgs) != 2 {
		t.Fatalf("got %d messages, want 2", len(msgs))
	}
	if msgs[0] != "Build the copy feature" {
		t.Errorf("msgs[0] = %q", msgs[0])
	}
}
```

**Step 2: Run tests to verify they fail**

Run: `go test ./internal/store/ -run TestGetRecentMemories -v`
Expected: FAIL — `getRecentMemoriesAt` undefined

**Step 3: Commit test file**

```bash
git add internal/store/memory_test.go
git commit -m "test(store): add failing tests for session memory reader"
```

---

### Task 4: Go Memory Reader — Implementation

**Files:**
- Create: `internal/store/memory.go`

**Step 1: Implement the memory reader**

```go
package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"os"
)

// SessionMemory is one session's extracted memory record.
type SessionMemory struct {
	ID           int
	SessionID    string
	Project      string
	StartedAt    string
	EndedAt      string
	DurationSecs int
	Model        string
	TotalTokens  int
	Turns        int
	FilesTouched string // JSON array
	UserMessages string // JSON array
	FinalSummary string
	ToolsUsed    string // JSON object
}

// ParseFilesTouched returns the file paths from the JSON array.
func (m SessionMemory) ParseFilesTouched() []string {
	var files []string
	if m.FilesTouched == "" {
		return nil
	}
	_ = json.Unmarshal([]byte(m.FilesTouched), &files)
	return files
}

// ParseUserMessages returns the user messages from the JSON array.
func (m SessionMemory) ParseUserMessages() []string {
	var msgs []string
	if m.UserMessages == "" {
		return nil
	}
	_ = json.Unmarshal([]byte(m.UserMessages), &msgs)
	return msgs
}

// GetRecentMemories returns the most recent session memories for a project.
func GetRecentMemories(project string, limit int) ([]SessionMemory, error) {
	path, err := DBPath()
	if err != nil {
		return nil, err
	}
	return getRecentMemoriesAt(path, project, limit)
}

func getRecentMemoriesAt(path, project string, limit int) ([]SessionMemory, error) {
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}

	db, err := openRO(path)
	if err != nil {
		return nil, err
	}
	defer db.Close()

	// Check if table exists
	var name string
	err = db.QueryRow(
		`SELECT name FROM sqlite_master WHERE type='table' AND name='session_memory'`,
	).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	rows, err := db.Query(
		`SELECT id, session_id, project, 
		        COALESCE(started_at, ''), COALESCE(ended_at, ''),
		        COALESCE(duration_secs, 0), COALESCE(model, ''),
		        COALESCE(total_tokens, 0), COALESCE(turns, 0),
		        COALESCE(files_touched, ''), COALESCE(user_messages, ''),
		        COALESCE(final_summary, ''), COALESCE(tools_used, '')
		 FROM session_memory
		 WHERE project = ?
		 ORDER BY created_at DESC
		 LIMIT ?`,
		project, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var memories []SessionMemory
	for rows.Next() {
		var m SessionMemory
		if err := rows.Scan(
			&m.ID, &m.SessionID, &m.Project,
			&m.StartedAt, &m.EndedAt,
			&m.DurationSecs, &m.Model,
			&m.TotalTokens, &m.Turns,
			&m.FilesTouched, &m.UserMessages,
			&m.FinalSummary, &m.ToolsUsed,
		); err != nil {
			return nil, err
		}
		memories = append(memories, m)
	}
	return memories, rows.Err()
}
```

**Step 2: Run tests to verify they pass**

Run: `go test ./internal/store/ -run TestGetRecentMemories -v`
Expected: All 5 tests PASS

Run: `go test ./internal/store/ -v -race`
Expected: All store tests PASS

**Step 3: Commit**

```bash
git add internal/store/memory.go
git commit -m "feat(store): add session memory reader for TUI panel"
```

---

### Task 5: TUI Memory Panel — Replace Placeholder

**Files:**
- Modify: `internal/ui/panels/layout.go:536-554`
- Modify: `internal/ui/app.go`

**Step 1: Add memory fields to panel State and update app model**

In `internal/ui/panels/layout.go`, add to the `State` struct:

```go
Memories []store.SessionMemory
```

In `internal/ui/app.go`, add a field to `AppModel`:

```go
memories []store.SessionMemory
```

In `internal/ui/app.go`, load memories when switching to the Memory tab. In the `case "3":` branch:

```go
case "3":
    m.activeTab = panels.TabMemory
    project := filepath.Base(cwd)  // derive from CWD
    if mems, err := store.GetRecentMemories(project, 20); err == nil {
        m.memories = mems
    }
```

Actually, derive project name once at init (from CWD). Add a `project` field to AppModel, set it in `NewAppModel`:

```go
cwd, _ := os.Getwd()
project := filepath.Base(cwd)
```

Pass `m.memories` in the `View()` panels.State:

```go
Memories: m.memories,
```

**Step 2: Implement the memory tab renderer**

Replace the `memoryTab` function in `internal/ui/panels/layout.go`:

```go
func memoryTab(innerW, innerH int, memories []store.SessionMemory) string {
	if len(memories) == 0 {
		return placeholder(innerW, innerH, "no session memories yet — memories appear after your first session ends")
	}

	title := styles.Primary.Bold(true).Render("Memory")
	countLabel := styles.Dim.Render(fmt.Sprintf("%d sessions", len(memories)))
	header := title + "  " + countLabel

	lines := []string{header, ""}

	for _, m := range memories {
		dur := compactDuration(time.Duration(m.DurationSecs) * time.Second)
		model := m.Model
		if model == "" {
			model = "unknown"
		}
		meta := styles.Dim.Render(fmt.Sprintf("%s · %s · %d turns", dur, model, m.Turns))
		lines = append(lines, "  "+meta)

		if m.FinalSummary != "" {
			summary := m.FinalSummary
			if len(summary) > 120 {
				summary = summary[:120] + "..."
			}
			lines = append(lines, "  "+styles.Primary.Render(summary))
		}

		files := m.ParseFilesTouched()
		if len(files) > 0 {
			var display []string
			for _, f := range files {
				display = append(display, filepath.Base(f))
			}
			fileStr := strings.Join(display, ", ")
			if len(display) > 5 {
				fileStr = strings.Join(display[:5], ", ") + fmt.Sprintf(", +%d", len(display)-5)
			}
			lines = append(lines, "  "+styles.Dim.Render("Files: "+fileStr))
		}

		msgs := m.ParseUserMessages()
		if len(msgs) > 0 {
			lines = append(lines, "  "+styles.Dim.Render(fmt.Sprintf("Messages: %d captured", len(msgs))))
		}

		lines = append(lines, "")
	}

	if len(lines) > innerH {
		lines = lines[:innerH]
	}
	return lipgloss.JoinVertical(lipgloss.Left, lines...)
}
```

Update the call site in `Render()` to pass memories:

```go
case TabMemory:
    body = memoryTab(contentW, innerH, state.Memories)
```

Add necessary imports to layout.go: `"path/filepath"`, `"time"`.

**Step 3: Build and verify**

Run: `go build ./...`
Expected: Clean build

Run: `go test ./... -race`
Expected: All tests pass

**Step 4: Commit**

```bash
git add internal/ui/panels/layout.go internal/ui/app.go
git commit -m "feat(ui): connect Memory panel to session memory data"
```

---

### Task 6: Hook Registration in `vir init`

**Files:**
- Create: `cmd/init.go`

**Step 1: Create the init command**

```go
package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
)

var initCmd = &cobra.Command{
	Use:   "init",
	Short: "Install Viridian hooks into Claude Code",
	Long:  `Registers PreToolUse, Stop, and SessionStart hooks in ~/.claude/settings.json so Viridian can track sessions and inject memory context.`,
	RunE:  runInit,
}

func init() {
	rootCmd.AddCommand(initCmd)
}

func runInit(_ *cobra.Command, _ []string) error {
	settingsPath := filepath.Join(os.Getenv("HOME"), ".claude", "settings.json")

	// Read existing settings
	var settings map[string]any
	data, err := os.ReadFile(settingsPath)
	if err != nil {
		if os.IsNotExist(err) {
			settings = make(map[string]any)
		} else {
			return fmt.Errorf("read settings: %w", err)
		}
	} else {
		if err := json.Unmarshal(data, &settings); err != nil {
			return fmt.Errorf("parse settings: %w", err)
		}
	}

	// Get hooks dir (absolute path to this repo's hooks/)
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("find executable: %w", err)
	}
	hooksDir := filepath.Join(filepath.Dir(exe), "..", "hooks")
	// Resolve to absolute
	hooksDir, err = filepath.Abs(hooksDir)
	if err != nil {
		return fmt.Errorf("resolve hooks dir: %w", err)
	}

	// Use CWD-relative hooks path if we're in the viridian repo
	cwd, _ := os.Getwd()
	cwdHooks := filepath.Join(cwd, "hooks")
	if info, err := os.Stat(cwdHooks); err == nil && info.IsDir() {
		hooksDir = cwdHooks
	}

	hooks := map[string]string{
		"PreToolUse":   filepath.Join(hooksDir, "pre_tool_use.py"),
		"Stop":         filepath.Join(hooksDir, "stop.py"),
		"SessionStart": filepath.Join(hooksDir, "session_start.py"),
	}

	// Ensure hooks section exists
	hooksSection, _ := settings["hooks"].(map[string]any)
	if hooksSection == nil {
		hooksSection = make(map[string]any)
	}

	for event, scriptPath := range hooks {
		command := fmt.Sprintf("python3 %s", scriptPath)

		// Check if this hook is already registered
		if isHookRegistered(hooksSection, event, command) {
			fmt.Printf("  %s: already registered\n", event)
			continue
		}

		entry := map[string]any{
			"hooks": []any{
				map[string]any{
					"type":    "command",
					"command": command,
				},
			},
		}

		existing, _ := hooksSection[event].([]any)
		hooksSection[event] = append(existing, entry)
		fmt.Printf("  %s: registered → %s\n", event, scriptPath)
	}

	settings["hooks"] = hooksSection

	out, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal settings: %w", err)
	}

	if err := os.WriteFile(settingsPath, out, 0o644); err != nil {
		return fmt.Errorf("write settings: %w", err)
	}

	fmt.Println("\nHooks installed. Restart Claude Code to activate.")
	return nil
}

func isHookRegistered(hooks map[string]any, event, command string) bool {
	entries, ok := hooks[event].([]any)
	if !ok {
		return false
	}
	for _, entry := range entries {
		entryMap, ok := entry.(map[string]any)
		if !ok {
			continue
		}
		hooksList, ok := entryMap["hooks"].([]any)
		if !ok {
			continue
		}
		for _, h := range hooksList {
			hMap, ok := h.(map[string]any)
			if !ok {
				continue
			}
			if hMap["command"] == command {
				return true
			}
		}
	}
	return false
}
```

**Step 2: Build and verify**

Run: `go build ./...`
Expected: Clean build

Run: `go run . init --help`
Expected: Shows init command help text

**Step 3: Commit**

```bash
git add cmd/init.go
git commit -m "feat(cmd): add vir init for hook registration"
```

---

### Task 7: End-to-End Verification

**Step 1: Build the binary**

```bash
go build -o vir . && go vet ./... && go test ./... -race
```

Expected: All clean, all tests pass.

**Step 2: Verify stop hook with real-ish data**

Create a test transcript with substantive user messages:

```bash
cat > /tmp/test-transcript.jsonl << 'JSONL'
{"type":"user","message":{"role":"user","content":[{"type":"text","text":"I want you to build the authentication system using JWT tokens, not session cookies"}]},"sessionId":"e2e-test"}
{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"I'll implement JWT authentication. Let me start with the token generation."}],"model":"claude-opus-4-6","usage":{"input_tokens":500,"output_tokens":200}},"sessionId":"e2e-test"}
{"type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","id":"tu1","name":"Edit","input":{"file_path":"/project/auth/jwt.go","old_string":"// TODO","new_string":"func GenerateToken() {}"}}],"model":"claude-opus-4-6","usage":{"input_tokens":600,"output_tokens":150}},"sessionId":"e2e-test"}
{"type":"user","message":{"role":"user","content":[{"type":"text","text":"Make sure the token expiry is configurable, not hardcoded"}]},"sessionId":"e2e-test"}
{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"Good call. I've made the expiry configurable via environment variable. The auth system is complete with JWT generation, validation, and configurable expiry."}],"model":"claude-opus-4-6","usage":{"input_tokens":700,"output_tokens":300}},"sessionId":"e2e-test"}
JSONL
```

```bash
echo '{"session_id":"e2e-test","transcript_path":"/tmp/test-transcript.jsonl"}' | python3 hooks/stop.py
```

```bash
sqlite3 ~/.local/share/viridian/session.db "SELECT session_id, model, turns, user_messages FROM session_memory WHERE session_id='e2e-test'"
```

Expected: Record with 2 user messages about JWT and token expiry.

**Step 3: Verify session start injection**

```bash
echo '{"session_id":"new-session","cwd":"/Users/t-rawww/Projects/viridian"}' | python3 hooks/session_start.py
```

Expected: JSON output with `<viridian-memory>` containing the session record.

**Step 4: Clean up test data**

```bash
sqlite3 ~/.local/share/viridian/session.db "DELETE FROM session_memory WHERE session_id='e2e-test'"
rm /tmp/test-transcript.jsonl
```

**Step 5: Commit any fixes found during integration**

```bash
git add -p  # stage only fixes
git commit -m "fix: address integration issues found in e2e verification"
```

---

### Task 8: Update PLAN.md and CLAUDE.md

**Files:**
- Modify: `PLAN.md`
- Modify: `CLAUDE.md`

**Step 1: Update PLAN.md Phase 4 to reflect the new design**

Replace the Phase 4 section in PLAN.md with the actual implementation (Stop/SessionStart hooks, Go reader, Memory panel) instead of the claude-mem integration plan.

**Step 2: Update CLAUDE.md**

Add under Repo Structure:
- `hooks/stop.py` — session end memory extraction
- `hooks/session_start.py` — session start context injection
- `internal/store/memory.go` — Go reader for TUI

Update SOUL.md Phase 4 reference to match the new approach.

**Step 3: Commit**

```bash
git add PLAN.md CLAUDE.md SOUL.md
git commit -m "docs: update Phase 4 plan to reflect session memory implementation"
```
