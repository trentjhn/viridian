package store

import (
	"database/sql"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"
)

// newTestDB creates a fresh SQLite file in a tempdir with the
// tool_events schema mirroring hooks/pre_tool_use.py, and returns
// the absolute file path. Closing is the caller's responsibility —
// we close the init handle before returning so reader can reopen RO.
func newTestDB(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "session.db")

	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatalf("open init db: %v", err)
	}
	_, err = db.Exec(`
		CREATE TABLE tool_events (
			id          INTEGER PRIMARY KEY AUTOINCREMENT,
			ts          TEXT NOT NULL,
			session_id  TEXT,
			tool_name   TEXT NOT NULL,
			input_json  TEXT,
			phase       TEXT DEFAULT 'pre'
		)
	`)
	if err != nil {
		t.Fatalf("create schema: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close init db: %v", err)
	}
	return path
}

// insertEvent appends a row in the same shape the Python hook writes.
func insertEvent(t *testing.T, path, ts, sessionID, toolName string) {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatalf("open for insert: %v", err)
	}
	defer db.Close()
	_, err = db.Exec(
		`INSERT INTO tool_events (ts, session_id, tool_name, input_json, phase)
		 VALUES (?, ?, ?, ?, ?)`,
		ts, sessionID, toolName, "{}", "pre",
	)
	if err != nil {
		t.Fatalf("insert: %v", err)
	}
}

// insertEventWithJSON appends a row with a custom input_json payload.
func insertEventWithJSON(t *testing.T, path, ts, sessionID, toolName, inputJSON string) {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatalf("open for insert: %v", err)
	}
	defer db.Close()
	_, err = db.Exec(
		`INSERT INTO tool_events (ts, session_id, tool_name, input_json, phase)
		 VALUES (?, ?, ?, ?, ?)`,
		ts, sessionID, toolName, inputJSON, "pre",
	)
	if err != nil {
		t.Fatalf("insert: %v", err)
	}
}

func TestQueryAtPopulatesInputJSON(t *testing.T) {
	path := newTestDB(t)
	want := `{"file_path":"/tmp/foo.go","old_string":"a","new_string":"b"}`
	insertEventWithJSON(t, path, "2026-04-15T10:00:00Z", "sess-json", "Edit", want)

	events, err := queryAt(
		path,
		`SELECT id, COALESCE(session_id, ''), ts, tool_name, phase, COALESCE(input_json, '')
		 FROM tool_events ORDER BY id DESC LIMIT ?`,
		10,
	)
	if err != nil {
		t.Fatalf("queryAt: %v", err)
	}
	if len(events) != 1 {
		t.Fatalf("got %d events, want 1", len(events))
	}
	if events[0].InputJSON != want {
		t.Errorf("InputJSON = %q, want %q", events[0].InputJSON, want)
	}
}

func TestQueryAtPopulatesSessionID(t *testing.T) {
	path := newTestDB(t)

	cases := []struct {
		ts, sessionID, tool string
	}{
		{"2026-04-15T10:00:00Z", "sess-alpha", "Read"},
		{"2026-04-15T10:00:01Z", "sess-beta", "Edit"},
		{"2026-04-15T10:00:02Z", "sess-gamma", "Bash"},
	}
	for _, c := range cases {
		insertEvent(t, path, c.ts, c.sessionID, c.tool)
	}

	events, err := queryAt(
		path,
		`SELECT id, COALESCE(session_id, ''), ts, tool_name, phase, COALESCE(input_json, '')
		 FROM tool_events ORDER BY id DESC LIMIT ?`,
		10,
	)
	if err != nil {
		t.Fatalf("queryAt: %v", err)
	}
	if len(events) != len(cases) {
		t.Fatalf("got %d events, want %d", len(events), len(cases))
	}

	// Rows come back newest-first, so events[0] maps to cases[2].
	want := []string{"sess-gamma", "sess-beta", "sess-alpha"}
	for i, w := range want {
		if events[i].SessionID != w {
			t.Errorf("events[%d].SessionID = %q, want %q", i, events[i].SessionID, w)
		}
		if events[i].ToolName == "" {
			t.Errorf("events[%d].ToolName is empty; other fields not scanning", i)
		}
	}
}

func TestQueryAtNullSessionBecomesEmpty(t *testing.T) {
	path := newTestDB(t)

	// Raw insert with SQL NULL — older hook writes predate the column.
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	_, err = db.Exec(
		`INSERT INTO tool_events (ts, session_id, tool_name, input_json, phase)
		 VALUES (?, NULL, ?, ?, ?)`,
		"2026-04-15T09:00:00Z", "Read", "{}", "pre",
	)
	if err != nil {
		t.Fatalf("insert null: %v", err)
	}
	db.Close()

	events, err := queryAt(
		path,
		`SELECT id, COALESCE(session_id, ''), ts, tool_name, phase, COALESCE(input_json, '')
		 FROM tool_events ORDER BY id DESC LIMIT ?`,
		10,
	)
	if err != nil {
		t.Fatalf("queryAt: %v", err)
	}
	if len(events) != 1 {
		t.Fatalf("got %d events, want 1", len(events))
	}
	if events[0].SessionID != "" {
		t.Errorf("NULL session_id scanned as %q, want empty string", events[0].SessionID)
	}
}

func TestCurrentSessionIDAtReturnsMostRecent(t *testing.T) {
	path := newTestDB(t)

	insertEvent(t, path, "2026-04-15T10:00:00Z", "sess-old", "Read")
	insertEvent(t, path, "2026-04-15T10:00:01Z", "sess-mid", "Edit")
	insertEvent(t, path, "2026-04-15T10:00:02Z", "sess-current", "Bash")

	got, err := currentSessionIDAt(path)
	if err != nil {
		t.Fatalf("currentSessionIDAt: %v", err)
	}
	if got != "sess-current" {
		t.Errorf("currentSessionIDAt = %q, want %q", got, "sess-current")
	}
}

func TestCurrentSessionIDAtEmptyTable(t *testing.T) {
	path := newTestDB(t)

	got, err := currentSessionIDAt(path)
	if err != nil {
		t.Fatalf("currentSessionIDAt on empty table: %v", err)
	}
	if got != "" {
		t.Errorf("currentSessionIDAt on empty table = %q, want empty", got)
	}
}

func TestCurrentSessionIDAtMissingFile(t *testing.T) {
	// Path that does not exist — reader should treat it the same as an
	// empty table, so early TUI startup doesn't error before the first
	// hook fires.
	dir := t.TempDir()
	missing := filepath.Join(dir, "does-not-exist.db")

	got, err := currentSessionIDAt(missing)
	if err != nil {
		t.Fatalf("currentSessionIDAt on missing file: %v", err)
	}
	if got != "" {
		t.Errorf("currentSessionIDAt on missing file = %q, want empty", got)
	}
}
