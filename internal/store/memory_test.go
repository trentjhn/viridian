package store

import (
	"database/sql"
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
