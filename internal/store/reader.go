package store

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"
)

const dbRelPath = ".local/share/viridian/session.db"

type Event struct {
	ID        int
	SessionID string
	Ts        string
	ToolName  string
	Phase     string
	InputJSON string
}

func DBPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, dbRelPath), nil
}

func GetRecent(n int) ([]Event, error) {
	return query(
		`SELECT id, COALESCE(session_id, ''), ts, tool_name, phase, COALESCE(input_json, '')
		 FROM tool_events ORDER BY id DESC LIMIT ?`,
		n,
	)
}

func GetSince(sinceID, limit int) ([]Event, error) {
	return query(
		`SELECT id, COALESCE(session_id, ''), ts, tool_name, phase, COALESCE(input_json, '')
		 FROM tool_events WHERE id > ? ORDER BY id DESC LIMIT ?`,
		sinceID, limit,
	)
}

func CurrentSessionID() (string, error) {
	path, err := DBPath()
	if err != nil {
		return "", err
	}
	return currentSessionIDAt(path)
}

func currentSessionIDAt(path string) (string, error) {
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return "", nil
	}

	db, err := openRO(path)
	if err != nil {
		return "", err
	}
	defer db.Close()

	var sessionID string
	err = db.QueryRow(
		`SELECT COALESCE(session_id, '') FROM tool_events ORDER BY id DESC LIMIT 1`,
	).Scan(&sessionID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return sessionID, nil
}

func query(sqlStr string, args ...any) ([]Event, error) {
	path, err := DBPath()
	if err != nil {
		return nil, err
	}
	return queryAt(path, sqlStr, args...)
}

func queryAt(path, sqlStr string, args ...any) ([]Event, error) {
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}

	db, err := openRO(path)
	if err != nil {
		return nil, err
	}
	defer db.Close()

	rows, err := db.Query(sqlStr, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var events []Event
	for rows.Next() {
		var e Event
		if err := rows.Scan(&e.ID, &e.SessionID, &e.Ts, &e.ToolName, &e.Phase, &e.InputJSON); err != nil {
			return nil, err
		}
		events = append(events, e)
	}
	return events, rows.Err()
}

func openRO(path string) (*sql.DB, error) {
	return sql.Open("sqlite", fmt.Sprintf("file:%s?mode=ro", path))
}
