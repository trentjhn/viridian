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
