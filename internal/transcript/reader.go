package transcript

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
)

// Turn represents one parsed JSONL record from a Claude Code transcript.
type Turn struct {
	Role         string   // "assistant", "user", "system", etc.
	Model        string   // e.g. "claude-opus-4-6" — only on assistant turns
	InputTokens  int
	OutputTokens int
	CacheRead    int
	CacheCreate  int
	TextContent  string   // text blocks joined; thinking/tool_use excluded
	ToolNames    []string // tool_use block names
}

// maxScannerBuf is 1 MB — JSONL lines can be up to 379 KB.
const maxScannerBuf = 1 << 20

// debounceWindow coalesces rapid file change events into one read.
const debounceWindow = 50 * time.Millisecond

// SessionReader watches a JSONL transcript file via fsnotify and
// accumulates parsed turns. It does an initial full-file read, then
// tail-follows new lines on each file change.
type SessionReader struct {
	path    string
	offset  int64
	turns   []Turn
	mu      sync.RWMutex
	changes chan struct{}
	done    chan struct{}
	fs      *fsnotify.Watcher
}

// NewSessionReader opens a JSONL file, parses all existing lines,
// records the byte offset, and starts an fsnotify watcher for tail-follow.
func NewSessionReader(path string) (*SessionReader, error) {
	r := &SessionReader{
		path:    path,
		changes: make(chan struct{}, 1),
		done:    make(chan struct{}),
	}

	if err := r.readFull(); err != nil {
		return nil, fmt.Errorf("initial read: %w", err)
	}

	fs, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, fmt.Errorf("create watcher: %w", err)
	}
	dir := filepath.Dir(path)
	if err := fs.Add(dir); err != nil {
		fs.Close()
		return nil, fmt.Errorf("watch dir: %w", err)
	}
	r.fs = fs
	go r.loop()

	return r, nil
}

// Turns returns a copy of all accumulated turns.
func (r *SessionReader) Turns() []Turn {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Turn, len(r.turns))
	copy(out, r.turns)
	return out
}

// LatestTextResponses returns the last n assistant turns that have
// TextContent, ordered most-recent first.
func (r *SessionReader) LatestTextResponses(n int) []Turn {
	r.mu.RLock()
	defer r.mu.RUnlock()

	var result []Turn
	for i := len(r.turns) - 1; i >= 0 && len(result) < n; i-- {
		t := r.turns[i]
		if t.Role == "assistant" && t.TextContent != "" {
			result = append(result, t)
		}
	}
	return result
}

// Changes returns a channel that fires when new turns are parsed.
func (r *SessionReader) Changes() <-chan struct{} { return r.changes }

// SwitchSession closes the old watcher, resets state, opens a new JSONL.
func (r *SessionReader) SwitchSession(newPath string) error {
	if r.fs != nil {
		r.fs.Close()
	}

	r.mu.Lock()
	r.path = newPath
	r.turns = nil
	r.offset = 0
	r.mu.Unlock()

	if err := r.readFull(); err != nil {
		return fmt.Errorf("switch session read: %w", err)
	}

	fs, err := fsnotify.NewWatcher()
	if err != nil {
		return fmt.Errorf("switch session watcher: %w", err)
	}
	dir := filepath.Dir(newPath)
	if err := fs.Add(dir); err != nil {
		fs.Close()
		return fmt.Errorf("switch session watch: %w", err)
	}
	r.fs = fs
	go r.loop()

	return nil
}

// Close stops the watcher goroutine and releases resources.
func (r *SessionReader) Close() error {
	close(r.done)
	if r.fs != nil {
		return r.fs.Close()
	}
	return nil
}

// readFull reads the entire file from the start, parses all lines,
// and records the ending byte offset for subsequent tail reads.
func (r *SessionReader) readFull() error {
	f, err := os.Open(r.path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	defer f.Close()

	data, err := io.ReadAll(f)
	if err != nil {
		return err
	}

	turns, err := parseAll(data)
	if err != nil {
		return err
	}

	r.mu.Lock()
	r.turns = turns
	r.offset = int64(len(data))
	r.mu.Unlock()
	return nil
}

// readTail reads only new bytes appended since the last read.
func (r *SessionReader) readTail() error {
	f, err := os.Open(r.path)
	if err != nil {
		return err
	}
	defer f.Close()

	r.mu.RLock()
	offset := r.offset
	r.mu.RUnlock()

	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		return err
	}

	data, err := io.ReadAll(f)
	if err != nil {
		return err
	}
	if len(data) == 0 {
		return nil
	}

	scanner := bufio.NewScanner(bytes.NewReader(data))
	scanner.Buffer(make([]byte, 0, maxScannerBuf), maxScannerBuf)

	var newTurns []Turn
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		turn, err := parseLine(line)
		if err != nil {
			continue
		}
		newTurns = append(newTurns, turn)
	}
	if err := scanner.Err(); err != nil {
		return err
	}

	r.mu.Lock()
	r.turns = append(r.turns, newTurns...)
	r.offset = offset + int64(len(data))
	r.mu.Unlock()
	return nil
}

func (r *SessionReader) loop() {
	// Capture watcher and filename locally so this goroutine never
	// accidentally binds to a replacement watcher after SwitchSession.
	r.mu.RLock()
	base := filepath.Base(r.path)
	w := r.fs
	r.mu.RUnlock()

	var timer *time.Timer
	fire := func() {
		if err := r.readTail(); err != nil {
			return
		}
		select {
		case r.changes <- struct{}{}:
		default:
		}
	}

	for {
		select {
		case <-r.done:
			return
		case ev, ok := <-w.Events:
			if !ok {
				return
			}
			if filepath.Base(ev.Name) != base {
				continue
			}
			if ev.Op&(fsnotify.Write|fsnotify.Create) == 0 {
				continue
			}
			if timer != nil {
				timer.Stop()
			}
			timer = time.AfterFunc(debounceWindow, fire)
		case <-w.Errors:
			// non-fatal
		}
	}
}

// ── path discovery ───────────────────────────────────────────────────

// projectDirName converts a CWD to Claude Code's project directory name.
// /Users/t-rawww/Projects/viridian → -Users-t-rawww-Projects-viridian
func projectDirName(cwd string) string {
	return strings.ReplaceAll(cwd, "/", "-")
}

// sessionPath constructs the JSONL file path for a given session.
func sessionPath(cwd, sessionID string) string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".claude", "projects", projectDirName(cwd), sessionID+".jsonl")
}

// DiscoverPath finds the JSONL transcript path for the current session.
func DiscoverPath(sessionID string) (string, error) {
	if sessionID == "" {
		return "", fmt.Errorf("no session ID")
	}
	cwd, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("get cwd: %w", err)
	}
	path := sessionPath(cwd, sessionID)
	if _, err := os.Stat(path); err != nil {
		return "", fmt.Errorf("jsonl not found: %w", err)
	}
	return path, nil
}

// ── line parser ──────────────────────────────────────────────────────

// parseLine parses a single JSONL line into a Turn.
func parseLine(line []byte) (Turn, error) {
	line = bytes.TrimSpace(line)
	if len(line) == 0 {
		return Turn{}, fmt.Errorf("empty line")
	}

	var raw struct {
		Type    string `json:"type"`
		Message struct {
			Role    string `json:"role"`
			Model   string `json:"model"`
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
				Name string `json:"name"`
			} `json:"content"`
			Usage struct {
				InputTokens              int `json:"input_tokens"`
				CacheCreationInputTokens int `json:"cache_creation_input_tokens"`
				CacheReadInputTokens     int `json:"cache_read_input_tokens"`
				OutputTokens             int `json:"output_tokens"`
			} `json:"usage"`
		} `json:"message"`
	}

	if err := json.Unmarshal(line, &raw); err != nil {
		return Turn{}, fmt.Errorf("parse json: %w", err)
	}

	t := Turn{
		Role:         raw.Type,
		Model:        raw.Message.Model,
		InputTokens:  raw.Message.Usage.InputTokens,
		OutputTokens: raw.Message.Usage.OutputTokens,
		CacheRead:    raw.Message.Usage.CacheReadInputTokens,
		CacheCreate:  raw.Message.Usage.CacheCreationInputTokens,
	}

	var texts []string
	for _, block := range raw.Message.Content {
		switch block.Type {
		case "text":
			texts = append(texts, block.Text)
		case "tool_use":
			t.ToolNames = append(t.ToolNames, block.Name)
		}
	}
	t.TextContent = strings.Join(texts, "\n\n")

	return t, nil
}

// parseAll reads all lines from data and returns parsed turns.
func parseAll(data []byte) ([]Turn, error) {
	var turns []Turn
	scanner := bufio.NewScanner(bytes.NewReader(data))
	scanner.Buffer(make([]byte, 0, maxScannerBuf), maxScannerBuf)
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		turn, err := parseLine(line)
		if err != nil {
			continue
		}
		turns = append(turns, turn)
	}
	return turns, scanner.Err()
}
