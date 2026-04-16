# Transcript Reader + Clean Copy — Implementation Plan

> **For Claude:** REQUIRED SUB-SKILL: Use executing-plans (if available) or follow manually to implement this plan task-by-task.

**Goal:** Replace heuristic Stats panel estimates with real token data from Claude Code's JSONL transcripts, and add a clean-copy feature for paste-friendly clipboard output.

**Architecture:** A tail-follow JSONL reader (`internal/transcript/reader.go`) watches the active session's transcript file via fsnotify, parsing assistant turns for usage data and text content. The Stats panel consumes real token counts; a copy mode in the TUI and `vir copy` CLI command extract raw markdown blocks for clipboard.

**Tech Stack:** Go 1.26, BubbleTea, Lipgloss, Cobra, fsnotify, bufio.Scanner (1MB buffer), pbcopy (macOS)

**Design doc:** `docs/plans/2026-04-16-transcript-reader-copy-design.md`

---

## Deliverable 1: Transcript Reader

### Task 1: Turn data type and JSONL line parser

**Files:**
- Create: `internal/transcript/reader.go`
- Create: `internal/transcript/reader_test.go`
- Create: `internal/transcript/testdata/single_assistant.jsonl`
- Create: `internal/transcript/testdata/mixed_turns.jsonl`

**Step 1: Create test fixtures**

Create `internal/transcript/testdata/single_assistant.jsonl` with one assistant record:
```json
{"type":"assistant","message":{"id":"msg_01","type":"message","role":"assistant","content":[{"type":"text","text":"Hello, world!"}],"model":"claude-opus-4-6","usage":{"input_tokens":100,"cache_creation_input_tokens":500,"cache_read_input_tokens":200,"output_tokens":50}},"sessionId":"abc-123"}
```

Create `internal/transcript/testdata/mixed_turns.jsonl` with multiple record types:
```
{"type":"user","message":{"role":"user","content":[{"type":"text","text":"hi"}]},"sessionId":"abc-123"}
{"type":"assistant","message":{"id":"msg_01","type":"message","role":"assistant","content":[{"type":"thinking","thinking":"let me think"},{"type":"text","text":"First response."}],"model":"claude-opus-4-6","usage":{"input_tokens":100,"cache_creation_input_tokens":0,"cache_read_input_tokens":800,"output_tokens":50}},"sessionId":"abc-123"}
{"type":"assistant","message":{"id":"msg_02","type":"message","role":"assistant","content":[{"type":"tool_use","id":"tu_01","name":"Read","input":{"file_path":"/foo"}}],"model":"claude-opus-4-6","usage":{"input_tokens":200,"cache_creation_input_tokens":100,"cache_read_input_tokens":0,"output_tokens":30}},"sessionId":"abc-123"}
{"type":"assistant","message":{"id":"msg_03","type":"message","role":"assistant","content":[{"type":"text","text":"Second response.\n\nWith two paragraphs."}],"model":"claude-sonnet-4-6","usage":{"input_tokens":150,"cache_creation_input_tokens":0,"cache_read_input_tokens":900,"output_tokens":75}},"sessionId":"abc-123"}
```

**Step 2: Write failing tests for Turn struct and parseLine**

```go
package transcript

import (
	"os"
	"testing"
)

func TestParseLine(t *testing.T) {
	tests := []struct {
		name         string
		line         string
		wantRole     string
		wantModel    string
		wantInput    int
		wantOutput   int
		wantCache    int
		wantCreate   int
		wantText     string
		wantTools    []string
		wantErr      bool
	}{
		{
			name:    "empty line",
			line:    "",
			wantErr: true,
		},
		{
			name:    "malformed json",
			line:    `{broken`,
			wantErr: true,
		},
		{
			name:       "user turn",
			line:       `{"type":"user","message":{"role":"user","content":[{"type":"text","text":"hi"}]},"sessionId":"abc"}`,
			wantRole:   "user",
			wantModel:  "",
			wantInput:  0,
			wantOutput: 0,
		},
		{
			name:       "assistant with text",
			line:       `{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"Hello!"}],"model":"claude-opus-4-6","usage":{"input_tokens":100,"cache_creation_input_tokens":500,"cache_read_input_tokens":200,"output_tokens":50}},"sessionId":"abc"}`,
			wantRole:   "assistant",
			wantModel:  "claude-opus-4-6",
			wantInput:  100,
			wantOutput: 50,
			wantCache:  200,
			wantCreate: 500,
			wantText:   "Hello!",
		},
		{
			name:       "assistant with tool_use",
			line:       `{"type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","id":"tu","name":"Read","input":{}}],"model":"claude-opus-4-6","usage":{"input_tokens":50,"output_tokens":10}},"sessionId":"abc"}`,
			wantRole:   "assistant",
			wantModel:  "claude-opus-4-6",
			wantInput:  50,
			wantOutput: 10,
			wantTools:  []string{"Read"},
		},
		{
			name:       "thinking blocks excluded from text",
			line:       `{"type":"assistant","message":{"role":"assistant","content":[{"type":"thinking","thinking":"hmm"},{"type":"text","text":"answer"}],"model":"claude-opus-4-6","usage":{"input_tokens":10,"output_tokens":5}},"sessionId":"abc"}`,
			wantRole:   "assistant",
			wantModel:  "claude-opus-4-6",
			wantInput:  10,
			wantOutput: 5,
			wantText:   "answer",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			turn, err := parseLine([]byte(tc.line))
			if tc.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if turn.Role != tc.wantRole {
				t.Errorf("Role = %q, want %q", turn.Role, tc.wantRole)
			}
			if turn.Model != tc.wantModel {
				t.Errorf("Model = %q, want %q", turn.Model, tc.wantModel)
			}
			if turn.InputTokens != tc.wantInput {
				t.Errorf("InputTokens = %d, want %d", turn.InputTokens, tc.wantInput)
			}
			if turn.OutputTokens != tc.wantOutput {
				t.Errorf("OutputTokens = %d, want %d", turn.OutputTokens, tc.wantOutput)
			}
			if turn.CacheRead != tc.wantCache {
				t.Errorf("CacheRead = %d, want %d", turn.CacheRead, tc.wantCache)
			}
			if turn.CacheCreate != tc.wantCreate {
				t.Errorf("CacheCreate = %d, want %d", turn.CacheCreate, tc.wantCreate)
			}
			if turn.TextContent != tc.wantText {
				t.Errorf("TextContent = %q, want %q", turn.TextContent, tc.wantText)
			}
			if len(tc.wantTools) > 0 {
				if len(turn.ToolNames) != len(tc.wantTools) {
					t.Fatalf("ToolNames len = %d, want %d", len(turn.ToolNames), len(tc.wantTools))
				}
				for i, name := range tc.wantTools {
					if turn.ToolNames[i] != name {
						t.Errorf("ToolNames[%d] = %q, want %q", i, turn.ToolNames[i], name)
					}
				}
			}
		})
	}
}

func TestParseFile(t *testing.T) {
	data, err := os.ReadFile("testdata/mixed_turns.jsonl")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	turns, err := parseAll(data)
	if err != nil {
		t.Fatalf("parseAll: %v", err)
	}
	if len(turns) != 4 {
		t.Fatalf("got %d turns, want 4", len(turns))
	}

	// First assistant turn: has text, thinking excluded
	if turns[1].TextContent != "First response." {
		t.Errorf("turn[1].TextContent = %q", turns[1].TextContent)
	}
	// Second assistant: tool_use, no text
	if turns[2].TextContent != "" {
		t.Errorf("turn[2].TextContent = %q, want empty", turns[2].TextContent)
	}
	if len(turns[2].ToolNames) != 1 || turns[2].ToolNames[0] != "Read" {
		t.Errorf("turn[2].ToolNames = %v", turns[2].ToolNames)
	}
	// Third assistant: text with model switch
	if turns[3].Model != "claude-sonnet-4-6" {
		t.Errorf("turn[3].Model = %q, want claude-sonnet-4-6", turns[3].Model)
	}
}
```

**Step 3: Run tests to verify they fail**

Run: `go test ./internal/transcript/ -v`
Expected: FAIL — package does not exist yet

**Step 4: Implement Turn struct and parseLine/parseAll**

```go
package transcript

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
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
		Role:         raw.Type, // top-level "type" is the role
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
		// "thinking" blocks are deliberately excluded
	}
	t.TextContent = strings.Join(texts, "\n\n")

	return t, nil
}

// parseAll reads all lines from data and returns parsed turns.
// Lines that fail to parse are silently skipped (non-standard record types).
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
			continue // skip unparseable lines (file-history-snapshot, etc.)
		}
		turns = append(turns, turn)
	}
	return turns, scanner.Err()
}
```

**Step 5: Run tests to verify they pass**

Run: `go test ./internal/transcript/ -v`
Expected: PASS

**Step 6: Commit**

```bash
git add internal/transcript/reader.go internal/transcript/reader_test.go internal/transcript/testdata/
git commit -m "feat(transcript): add Turn type and JSONL line parser with tests"
```

---

### Task 2: SessionReader with initial file load

**Files:**
- Modify: `internal/transcript/reader.go`
- Modify: `internal/transcript/reader_test.go`

**Step 1: Write failing test for NewSessionReader + Turns()**

Add to `reader_test.go`:

```go
func TestSessionReaderInitialLoad(t *testing.T) {
	// Create a temp JSONL file with known content
	dir := t.TempDir()
	path := filepath.Join(dir, "test-session.jsonl")

	lines := []string{
		`{"type":"user","message":{"role":"user","content":[{"type":"text","text":"hi"}]},"sessionId":"s1"}`,
		`{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"Hello!"}],"model":"claude-opus-4-6","usage":{"input_tokens":100,"output_tokens":50}},"sessionId":"s1"}`,
	}
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	r, err := NewSessionReader(path)
	if err != nil {
		t.Fatalf("NewSessionReader: %v", err)
	}
	defer r.Close()

	turns := r.Turns()
	if len(turns) != 2 {
		t.Fatalf("got %d turns, want 2", len(turns))
	}
	if turns[0].Role != "user" {
		t.Errorf("turns[0].Role = %q, want user", turns[0].Role)
	}
	if turns[1].TextContent != "Hello!" {
		t.Errorf("turns[1].TextContent = %q", turns[1].TextContent)
	}
}
```

**Step 2: Run test to verify it fails**

Run: `go test ./internal/transcript/ -run TestSessionReaderInitialLoad -v`
Expected: FAIL — NewSessionReader not defined

**Step 3: Implement SessionReader struct, NewSessionReader, Turns, Close**

Add to `reader.go`:

```go
import (
	"os"
	"sync"

	"github.com/fsnotify/fsnotify"
)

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

	// Initial full-file read
	if err := r.readFull(); err != nil {
		return nil, fmt.Errorf("initial read: %w", err)
	}

	// Start fsnotify watcher on the file's parent directory
	// (same pattern as store.Watcher — survives the file not existing yet)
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

// readFull reads the entire file from the start, parses all lines,
// and records the ending byte offset for subsequent tail reads.
func (r *SessionReader) readFull() error {
	f, err := os.Open(r.path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil // file doesn't exist yet — that's OK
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

// Turns returns a copy of all accumulated turns.
func (r *SessionReader) Turns() []Turn {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Turn, len(r.turns))
	copy(out, r.turns)
	return out
}

// Changes returns a channel that fires when new turns are parsed.
func (r *SessionReader) Changes() <-chan struct{} { return r.changes }

// Close stops the watcher goroutine and releases resources.
func (r *SessionReader) Close() error {
	close(r.done)
	if r.fs != nil {
		return r.fs.Close()
	}
	return nil
}
```

**Step 4: Run test to verify it passes**

Run: `go test ./internal/transcript/ -run TestSessionReaderInitialLoad -v`
Expected: PASS

**Step 5: Commit**

```bash
git add internal/transcript/reader.go internal/transcript/reader_test.go
git commit -m "feat(transcript): add SessionReader with initial file load"
```

---

### Task 3: Tail-follow with fsnotify

**Files:**
- Modify: `internal/transcript/reader.go`
- Modify: `internal/transcript/reader_test.go`

**Step 1: Write failing test for tail-follow behavior**

Add to `reader_test.go`:

```go
func TestSessionReaderTailFollow(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test-session.jsonl")

	// Start with one line
	initial := `{"type":"user","message":{"role":"user","content":[{"type":"text","text":"hi"}]},"sessionId":"s1"}` + "\n"
	if err := os.WriteFile(path, []byte(initial), 0o644); err != nil {
		t.Fatal(err)
	}

	r, err := NewSessionReader(path)
	if err != nil {
		t.Fatalf("NewSessionReader: %v", err)
	}
	defer r.Close()

	if len(r.Turns()) != 1 {
		t.Fatalf("initial turns = %d, want 1", len(r.Turns()))
	}

	// Append a new line to the file
	newLine := `{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"World"}],"model":"claude-opus-4-6","usage":{"input_tokens":10,"output_tokens":5}},"sessionId":"s1"}` + "\n"
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString(newLine)
	f.Close()

	// Wait for change notification
	select {
	case <-r.Changes():
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for change notification")
	}

	turns := r.Turns()
	if len(turns) != 2 {
		t.Fatalf("after append, turns = %d, want 2", len(turns))
	}
	if turns[1].TextContent != "World" {
		t.Errorf("turns[1].TextContent = %q, want World", turns[1].TextContent)
	}
}
```

**Step 2: Run test to verify it fails**

Run: `go test ./internal/transcript/ -run TestSessionReaderTailFollow -v -timeout 10s`
Expected: FAIL — loop() not implemented, no tail-follow

**Step 3: Implement loop() and readTail()**

Add to `reader.go`:

```go
const debounceWindow = 50 * time.Millisecond

func (r *SessionReader) loop() {
	base := filepath.Base(r.path)
	var timer *time.Timer
	fire := func() {
		if err := r.readTail(); err != nil {
			return // non-fatal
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
		case ev, ok := <-r.fs.Events:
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
		case <-r.fs.Errors:
			// non-fatal
		}
	}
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

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, maxScannerBuf), maxScannerBuf)

	var newTurns []Turn
	bytesRead := int64(0)
	for scanner.Scan() {
		line := scanner.Bytes()
		bytesRead += int64(len(line)) + 1 // +1 for newline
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

	if len(newTurns) > 0 {
		r.mu.Lock()
		r.turns = append(r.turns, newTurns...)
		r.offset = offset + bytesRead
		r.mu.Unlock()
	}
	return nil
}
```

**Step 4: Run test to verify it passes**

Run: `go test ./internal/transcript/ -run TestSessionReaderTailFollow -v -timeout 10s`
Expected: PASS

**Step 5: Run all transcript tests**

Run: `go test ./internal/transcript/ -v -race`
Expected: all PASS, no races

**Step 6: Commit**

```bash
git add internal/transcript/reader.go internal/transcript/reader_test.go
git commit -m "feat(transcript): add tail-follow via fsnotify with debounce"
```

---

### Task 4: LatestTextResponses and SwitchSession

**Files:**
- Modify: `internal/transcript/reader.go`
- Modify: `internal/transcript/reader_test.go`

**Step 1: Write failing tests**

Add to `reader_test.go`:

```go
func TestLatestTextResponses(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.jsonl")

	lines := []string{
		`{"type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","id":"t","name":"Read","input":{}}],"model":"claude-opus-4-6","usage":{"input_tokens":10,"output_tokens":5}},"sessionId":"s1"}`,
		`{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"First text"}],"model":"claude-opus-4-6","usage":{"input_tokens":10,"output_tokens":5}},"sessionId":"s1"}`,
		`{"type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","id":"t","name":"Edit","input":{}}],"model":"claude-opus-4-6","usage":{"input_tokens":10,"output_tokens":5}},"sessionId":"s1"}`,
		`{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"Second text"}],"model":"claude-opus-4-6","usage":{"input_tokens":10,"output_tokens":5}},"sessionId":"s1"}`,
	}
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	r, err := NewSessionReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()

	got := r.LatestTextResponses(1)
	if len(got) != 1 {
		t.Fatalf("got %d, want 1", len(got))
	}
	if got[0].TextContent != "Second text" {
		t.Errorf("got %q, want 'Second text'", got[0].TextContent)
	}

	got = r.LatestTextResponses(5) // more than available
	if len(got) != 2 {
		t.Fatalf("got %d, want 2", len(got))
	}
	// Most recent first
	if got[0].TextContent != "Second text" {
		t.Errorf("got[0] = %q", got[0].TextContent)
	}
	if got[1].TextContent != "First text" {
		t.Errorf("got[1] = %q", got[1].TextContent)
	}
}
```

**Step 2: Run test to verify it fails**

Run: `go test ./internal/transcript/ -run TestLatestTextResponses -v`
Expected: FAIL — LatestTextResponses not defined

**Step 3: Implement LatestTextResponses and SwitchSession**

Add to `reader.go`:

```go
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

// SwitchSession closes the old watcher, resets state, opens a new JSONL.
func (r *SessionReader) SwitchSession(newPath string) error {
	// Stop old watcher
	if r.fs != nil {
		r.fs.Close()
	}

	r.mu.Lock()
	r.path = newPath
	r.turns = nil
	r.offset = 0
	r.mu.Unlock()

	// Re-read the new file
	if err := r.readFull(); err != nil {
		return fmt.Errorf("switch session read: %w", err)
	}

	// Start new watcher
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
```

**Step 4: Run test to verify it passes**

Run: `go test ./internal/transcript/ -run TestLatestTextResponses -v`
Expected: PASS

**Step 5: Commit**

```bash
git add internal/transcript/reader.go internal/transcript/reader_test.go
git commit -m "feat(transcript): add LatestTextResponses and SwitchSession"
```

---

### Task 5: JSONL path discovery helper

**Files:**
- Modify: `internal/transcript/reader.go`
- Modify: `internal/transcript/reader_test.go`

**Step 1: Write failing test for SessionPath()**

Add to `reader_test.go`:

```go
func TestSessionPath(t *testing.T) {
	tests := []struct {
		name      string
		cwd       string
		sessionID string
		wantSuffix string
	}{
		{
			name:       "standard path",
			cwd:        "/Users/t-rawww/Projects/viridian",
			sessionID:  "abc-123-def",
			wantSuffix: "/.claude/projects/-Users-t-rawww-Projects-viridian/abc-123-def.jsonl",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := sessionPath(tc.cwd, tc.sessionID)
			if !strings.HasSuffix(got, tc.wantSuffix) {
				t.Errorf("sessionPath() = %q, want suffix %q", got, tc.wantSuffix)
			}
		})
	}
}

func TestProjectDirName(t *testing.T) {
	tests := []struct {
		cwd  string
		want string
	}{
		{"/Users/t-rawww/Projects/viridian", "-Users-t-rawww-Projects-viridian"},
		{"/home/user/code", "-home-user-code"},
	}
	for _, tc := range tests {
		t.Run(tc.cwd, func(t *testing.T) {
			got := projectDirName(tc.cwd)
			if got != tc.want {
				t.Errorf("projectDirName(%q) = %q, want %q", tc.cwd, got, tc.want)
			}
		})
	}
}
```

**Step 2: Run test to verify it fails**

Run: `go test ./internal/transcript/ -run "TestSessionPath|TestProjectDirName" -v`
Expected: FAIL

**Step 3: Implement sessionPath and projectDirName**

Add to `reader.go`:

```go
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
// It uses the provided session ID and current working directory.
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
```

**Step 4: Run tests to verify they pass**

Run: `go test ./internal/transcript/ -run "TestSessionPath|TestProjectDirName" -v`
Expected: PASS

**Step 5: Commit**

```bash
git add internal/transcript/reader.go internal/transcript/reader_test.go
git commit -m "feat(transcript): add JSONL path discovery helper"
```

---

## Deliverable 2: Stats Panel Upgrade

### Task 6: Extend tracker.Summary with real token fields

**Files:**
- Modify: `internal/tracker/cost.go`
- Modify: `internal/tracker/cost_test.go`

**Step 1: Write failing test for new Summary fields**

Add to `cost_test.go`:

```go
func TestSummaryFromTranscript(t *testing.T) {
	s := Summary{
		TotalCalls: 10,
		EstTokens:  500,
		RealData:   true,
		RealTokens: 142847,
		Model:      "claude-opus-4-6",
		CacheRate:  87.5,
		Turns:      23,
		TopTool:    "Read",
		ByTool:     map[string]int{"Read": 5},
	}
	if !s.RealData {
		t.Error("RealData should be true")
	}
	if s.RealTokens != 142847 {
		t.Errorf("RealTokens = %d", s.RealTokens)
	}
	if s.Model != "claude-opus-4-6" {
		t.Errorf("Model = %q", s.Model)
	}
	if s.CacheRate != 87.5 {
		t.Errorf("CacheRate = %f", s.CacheRate)
	}
	if s.Turns != 23 {
		t.Errorf("Turns = %d", s.Turns)
	}
}
```

**Step 2: Run test to verify it fails**

Run: `go test ./internal/tracker/ -run TestSummaryFromTranscript -v`
Expected: FAIL — fields don't exist

**Step 3: Add new fields to Summary**

Modify `internal/tracker/cost.go` — add fields to the Summary struct:

```go
type Summary struct {
	TotalCalls int
	EstTokens  int
	RealTokens int     // from JSONL (when available)
	RealData   bool    // true = JSONL data available
	Model      string  // current model from latest turn
	CacheRate  float64 // cache_read / total_input as percentage
	Turns      int     // count of assistant turns
	TopTool    string
	ByTool     map[string]int
}
```

**Step 4: Run all tracker tests**

Run: `go test ./internal/tracker/ -v`
Expected: all PASS

**Step 5: Commit**

```bash
git add internal/tracker/cost.go internal/tracker/cost_test.go
git commit -m "feat(tracker): add real token fields to Summary struct"
```

---

### Task 7: Add SummarizeTranscript function

**Files:**
- Modify: `internal/tracker/cost.go`
- Modify: `internal/tracker/cost_test.go`

**Step 1: Write failing test**

Add to `cost_test.go`:

```go
import "github.com/trentjhn/viridian/internal/transcript"

func TestSummarizeTranscript(t *testing.T) {
	turns := []transcript.Turn{
		{Role: "user"},
		{
			Role:         "assistant",
			Model:        "claude-opus-4-6",
			InputTokens:  100,
			OutputTokens: 50,
			CacheRead:    800,
			CacheCreate:  100,
			TextContent:  "hello",
		},
		{
			Role:         "assistant",
			Model:        "claude-opus-4-6",
			InputTokens:  200,
			OutputTokens: 100,
			CacheRead:    900,
			CacheCreate:  0,
			ToolNames:    []string{"Read"},
		},
		{
			Role:         "assistant",
			Model:        "claude-sonnet-4-6",
			InputTokens:  150,
			OutputTokens: 75,
			CacheRead:    700,
			CacheCreate:  50,
			TextContent:  "world",
		},
	}

	s := SummarizeTranscript(turns)
	if !s.RealData {
		t.Error("RealData should be true")
	}
	// Total = (100+50) + (200+100) + (150+75) = 675
	if s.RealTokens != 675 {
		t.Errorf("RealTokens = %d, want 675", s.RealTokens)
	}
	// Latest model
	if s.Model != "claude-sonnet-4-6" {
		t.Errorf("Model = %q, want claude-sonnet-4-6", s.Model)
	}
	// 3 assistant turns
	if s.Turns != 3 {
		t.Errorf("Turns = %d, want 3", s.Turns)
	}
	// Cache rate = (800+900+700) / (800+900+700 + 100+0+50 + 100+200+150)
	// = 2400 / (2400 + 150 + 450) = 2400 / 3000 = 80.0
	wantRate := 80.0
	if s.CacheRate < wantRate-0.1 || s.CacheRate > wantRate+0.1 {
		t.Errorf("CacheRate = %f, want ~%f", s.CacheRate, wantRate)
	}
}

func TestSummarizeTranscriptEmpty(t *testing.T) {
	s := SummarizeTranscript(nil)
	if s.RealData {
		t.Error("RealData should be false for nil turns")
	}
}
```

**Step 2: Run test to verify it fails**

Run: `go test ./internal/tracker/ -run TestSummarizeTranscript -v`
Expected: FAIL — SummarizeTranscript not defined

**Step 3: Implement SummarizeTranscript**

Add to `internal/tracker/cost.go`:

```go
import "github.com/trentjhn/viridian/internal/transcript"

// SummarizeTranscript builds a Summary from parsed JSONL turns.
func SummarizeTranscript(turns []transcript.Turn) Summary {
	if len(turns) == 0 {
		return Summary{}
	}

	var (
		totalTokens int
		totalInput  int
		cacheRead   int
		cacheCreate int
		assistTurns int
		model       string
	)

	for _, t := range turns {
		if t.Role != "assistant" {
			continue
		}
		assistTurns++
		totalTokens += t.InputTokens + t.OutputTokens
		totalInput += t.InputTokens
		cacheRead += t.CacheRead
		cacheCreate += t.CacheCreate
		model = t.Model // latest wins
	}

	var cacheRate float64
	denominator := float64(cacheRead + cacheCreate + totalInput)
	if denominator > 0 {
		cacheRate = float64(cacheRead) / denominator * 100
	}

	return Summary{
		RealData:   true,
		RealTokens: totalTokens,
		Model:      model,
		CacheRate:  cacheRate,
		Turns:      assistTurns,
	}
}
```

**Step 4: Run all tracker tests**

Run: `go test ./internal/tracker/ -v`
Expected: all PASS

**Step 5: Commit**

```bash
git add internal/tracker/cost.go internal/tracker/cost_test.go
git commit -m "feat(tracker): add SummarizeTranscript for real JSONL token data"
```

---

### Task 8: Wire transcript reader into app.go

**Files:**
- Modify: `internal/ui/app.go`

This task wires the SessionReader into the BubbleTea event loop. No separate test file — verified by building and running.

**Step 1: Add transcript imports and fields to AppModel**

Add to `internal/ui/app.go`:

```go
import "github.com/trentjhn/viridian/internal/transcript"
```

Add fields to `AppModel`:

```go
type AppModel struct {
	// ... existing fields ...
	transcriptReader *transcript.SessionReader
	transcriptStats  tracker.Summary
}
```

**Step 2: Add transcript message types**

```go
type transcriptChangedMsg struct{}
```

**Step 3: Initialize SessionReader in NewAppModel**

After `m.currentSession, _ = store.CurrentSessionID()` add:

```go
// Try to open transcript reader for the current session
if m.currentSession != "" {
	if path, err := transcript.DiscoverPath(m.currentSession); err == nil {
		m.transcriptReader, _ = transcript.NewSessionReader(path)
	}
}
```

Wait — this needs to happen after the initial events load, since `currentSession` isn't known at model creation time. Instead, initialize it lazily in `initialEventsMsg` handling.

**Step 4: Wire into Update() message handling**

In the `initialEventsMsg` handler, after `m.currentSession, _ = store.CurrentSessionID()`:

```go
// Start transcript reader
cmds := []tea.Cmd{}
if m.currentSession != "" {
	if path, err := transcript.DiscoverPath(m.currentSession); err == nil {
		if tr, err := transcript.NewSessionReader(path); err == nil {
			m.transcriptReader = tr
			m.transcriptStats = tracker.SummarizeTranscript(tr.Turns())
			cmds = append(cmds, waitForTranscript(tr))
		}
	}
}
return m, tea.Batch(cmds...)
```

In the `deltaEventsMsg` handler, check for session change:

```go
newSession, _ := store.CurrentSessionID()
if newSession != m.currentSession && newSession != "" {
	m.currentSession = newSession
	// Switch transcript reader
	if m.transcriptReader != nil {
		if path, err := transcript.DiscoverPath(newSession); err == nil {
			_ = m.transcriptReader.SwitchSession(path)
			m.transcriptStats = tracker.SummarizeTranscript(m.transcriptReader.Turns())
		}
	}
}
```

Add `transcriptChangedMsg` handler:

```go
case transcriptChangedMsg:
	if m.transcriptReader != nil {
		m.transcriptStats = tracker.SummarizeTranscript(m.transcriptReader.Turns())
		return m, waitForTranscript(m.transcriptReader)
	}
```

Add the command:

```go
func waitForTranscript(r *transcript.SessionReader) tea.Cmd {
	return func() tea.Msg {
		_, ok := <-r.Changes()
		if !ok {
			return nil
		}
		return transcriptChangedMsg{}
	}
}
```

Clean up in quit handler — add `if m.transcriptReader != nil { m.transcriptReader.Close() }`.

**Step 5: Pass transcriptStats to panels via State**

Add `TranscriptStats tracker.Summary` to `panels.State` struct.

Pass it in View():
```go
TranscriptStats: m.transcriptStats,
```

**Step 6: Verify build compiles**

Run: `go build ./...`
Expected: success

**Step 7: Commit**

```bash
git add internal/ui/app.go
git commit -m "feat(ui): wire transcript reader into BubbleTea event loop"
```

---

### Task 9: Update Stats panel to use real data

**Files:**
- Modify: `internal/ui/panels/layout.go`

**Step 1: Add TranscriptStats to State struct**

In `internal/ui/panels/layout.go`, add to the `State` struct:

```go
TranscriptStats tracker.Summary
```

**Step 2: Rewrite statsTab to use real data with heuristic fallback**

Replace the `statsTab` function:

```go
func statsTab(innerW, innerH int, state State) string {
	if innerH < 1 {
		return ""
	}
	title := styles.Primary.Bold(true).Render("Stats")

	// Prefer transcript data when available; fall back to heuristic
	ts := state.TranscriptStats
	hs := state.Stats

	// Model — from transcript or hardcoded fallback
	model := "—"
	if ts.Model != "" {
		model = ts.Model
	}

	// Tool calls — always from hook events
	totalCalls := "—"
	if hs.TotalCalls > 0 {
		totalCalls = fmt.Sprintf("%d", hs.TotalCalls)
	}

	// Tokens — real from JSONL or heuristic estimate with ~ prefix
	tokens := "—"
	if ts.RealData && ts.RealTokens > 0 {
		tokens = formatNumber(ts.RealTokens)
	} else if hs.EstTokens > 0 {
		tokens = "~" + formatNumber(hs.EstTokens)
	}

	// Cache rate — only from transcript
	cacheRate := "—"
	if ts.RealData && ts.CacheRate > 0 {
		cacheRate = fmt.Sprintf("%.0f%%", ts.CacheRate)
	}

	// Top tool — from hook events
	topTool := "—"
	if hs.TopTool != "" {
		topTool = hs.TopTool
	}

	// Turns — from transcript
	turns := "—"
	if ts.RealData && ts.Turns > 0 {
		turns = fmt.Sprintf("%d", ts.Turns)
	}

	rows := []struct {
		label string
		value string
		model bool
	}{
		{"Model", model, true},
		{"Tool calls", totalCalls, false},
		{"Tokens", tokens, false},
		{"Cache rate", cacheRate, false},
		{"Top tool", topTool, true},
		{"Turns", turns, false},
	}

	lines := make([]string, 0, len(rows)+2)
	lines = append(lines, title, "")
	for _, r := range rows {
		lines = append(lines, statRow(innerW, r.label, r.value, r.model))
	}

	if len(lines) > innerH {
		lines = lines[:innerH]
	}
	return lipgloss.JoinVertical(lipgloss.Left, lines...)
}

// formatNumber adds comma separators: 142847 → "142,847"
func formatNumber(n int) string {
	s := fmt.Sprintf("%d", n)
	if len(s) <= 3 {
		return s
	}
	var result []byte
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			result = append(result, ',')
		}
		result = append(result, byte(c))
	}
	return string(result)
}
```

**Step 3: Verify build compiles**

Run: `go build ./...`
Expected: success

**Step 4: Manual verification**

Run: `go run . watch` — Stats tab should show real token data if a Claude Code session is active, or heuristic fallback with `~` prefix.

**Step 5: Commit**

```bash
git add internal/ui/panels/layout.go
git commit -m "feat(stats): upgrade panel with real tokens, cache rate, turns from JSONL"
```

---

## Deliverable 3: Copy Mode in TUI

### Task 10: Block parser for text content

**Files:**
- Create: `internal/transcript/blocks.go`
- Create: `internal/transcript/blocks_test.go`

**Step 1: Write failing tests for ParseBlocks**

```go
package transcript

import "testing"

func TestParseBlocks(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  int
		check func([]string) error
	}{
		{
			name:  "empty",
			input: "",
			want:  0,
		},
		{
			name:  "single paragraph",
			input: "Hello world.",
			want:  1,
		},
		{
			name:  "two paragraphs",
			input: "First paragraph.\n\nSecond paragraph.",
			want:  2,
		},
		{
			name:  "code fence not split",
			input: "Before.\n\n```go\nfunc main() {\n\n\tfmt.Println(\"hi\")\n}\n```\n\nAfter.",
			want:  3,
			check: func(blocks []string) error {
				// The code block should be intact (block[1])
				if !strings.Contains(blocks[1], "```go") || !strings.Contains(blocks[1], "```") {
					return fmt.Errorf("code block split: %q", blocks[1])
				}
				return nil
			},
		},
		{
			name:  "multiple code fences",
			input: "Text.\n\n```\ncode1\n```\n\nMiddle.\n\n```python\ncode2\n```",
			want:  4,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			blocks := ParseBlocks(tc.input)
			if len(blocks) != tc.want {
				t.Errorf("got %d blocks, want %d: %v", len(blocks), tc.want, blocks)
			}
			if tc.check != nil {
				if err := tc.check(blocks); err != nil {
					t.Error(err)
				}
			}
		})
	}
}
```

**Step 2: Run test to verify it fails**

Run: `go test ./internal/transcript/ -run TestParseBlocks -v`
Expected: FAIL — ParseBlocks not defined

**Step 3: Implement ParseBlocks**

Create `internal/transcript/blocks.go`:

```go
package transcript

import "strings"

// ParseBlocks splits text content into numbered blocks.
// Splits on blank lines (\n\n) but never splits inside
// triple-backtick code fences.
func ParseBlocks(text string) []string {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}

	lines := strings.Split(text, "\n")
	var blocks []string
	var current []string
	inFence := false

	flush := func() {
		if len(current) > 0 {
			block := strings.TrimSpace(strings.Join(current, "\n"))
			if block != "" {
				blocks = append(blocks, block)
			}
			current = nil
		}
	}

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") {
			inFence = !inFence
			current = append(current, line)
			continue
		}

		if !inFence && trimmed == "" && len(current) > 0 {
			flush()
			continue
		}

		current = append(current, line)
	}
	flush()

	return blocks
}
```

**Step 4: Run test to verify it passes**

Run: `go test ./internal/transcript/ -run TestParseBlocks -v`
Expected: PASS

**Step 5: Commit**

```bash
git add internal/transcript/blocks.go internal/transcript/blocks_test.go
git commit -m "feat(transcript): add block parser that preserves code fences"
```

---

### Task 11: Copy mode state and key handling in app.go

**Files:**
- Modify: `internal/ui/app.go`
- Modify: `internal/ui/panels/layout.go`

**Step 1: Add copy mode fields to AppModel**

Add to `AppModel` in `app.go`:

```go
copyMode      bool
copyBlocks    []string
copyInput     string
copyScroll    int
previousTab   panels.Tab
copyFlash     string    // flash message ("copied to clipboard")
copyFlashTime time.Time // when flash was set
```

**Step 2: Add `c` key handler to enter copy mode**

In the key handling section of `Update()`, after tab switching (before the `default:` diffs case):

```go
case "c":
	if m.transcriptReader == nil {
		return m, nil
	}
	latest := m.transcriptReader.LatestTextResponses(1)
	if len(latest) == 0 {
		m.copyFlash = "no responses to copy"
		m.copyFlashTime = time.Now()
		return m, nil
	}
	blocks := transcript.ParseBlocks(latest[0].TextContent)
	if len(blocks) == 0 {
		m.copyFlash = "no responses to copy"
		m.copyFlashTime = time.Now()
		return m, nil
	}
	m.copyMode = true
	m.copyBlocks = blocks
	m.copyInput = ""
	m.copyScroll = 0
	m.previousTab = m.activeTab
	return m, nil
```

**Step 3: Add copy mode input handling**

Before the main key switch, add a copy mode block:

```go
if m.copyMode {
	switch msg.String() {
	case "esc":
		m.copyMode = false
		m.activeTab = m.previousTab
	case "enter":
		m.executeCopy()
		m.copyMode = false
		m.activeTab = m.previousTab
	case "j", "down":
		m.copyScroll += 3
	case "k", "up":
		m.copyScroll -= 3
		if m.copyScroll < 0 {
			m.copyScroll = 0
		}
	case "backspace":
		if len(m.copyInput) > 0 {
			m.copyInput = m.copyInput[:len(m.copyInput)-1]
		}
	default:
		// Allow digits and dash for range input
		s := msg.String()
		if len(s) == 1 && (s[0] >= '0' && s[0] <= '9' || s[0] == '-') {
			m.copyInput += s
		}
	}
	return m, nil
}
```

**Step 4: Implement executeCopy helper**

```go
import "os/exec"

func (m *AppModel) executeCopy() {
	if len(m.copyBlocks) == 0 {
		return
	}

	var selected []string
	if m.copyInput == "" {
		// Copy all blocks
		selected = m.copyBlocks
	} else {
		selected = selectBlocks(m.copyBlocks, m.copyInput)
	}

	if len(selected) == 0 {
		m.copyFlash = "invalid selection"
		m.copyFlashTime = time.Now()
		return
	}

	text := strings.Join(selected, "\n\n")
	cmd := exec.Command("pbcopy")
	cmd.Stdin = strings.NewReader(text)
	if err := cmd.Run(); err != nil {
		m.copyFlash = "clipboard error"
		m.copyFlashTime = time.Now()
		return
	}

	m.copyFlash = fmt.Sprintf("copied %d chars to clipboard", len(text))
	m.copyFlashTime = time.Now()
}

// selectBlocks parses a selection string like "2", "1-3", "2,4".
func selectBlocks(blocks []string, input string) []string {
	input = strings.TrimSpace(input)
	var result []string

	// Try range: "1-3"
	if strings.Contains(input, "-") {
		parts := strings.SplitN(input, "-", 2)
		start, err1 := strconv.Atoi(strings.TrimSpace(parts[0]))
		end, err2 := strconv.Atoi(strings.TrimSpace(parts[1]))
		if err1 != nil || err2 != nil {
			return nil
		}
		for i := start; i <= end && i <= len(blocks); i++ {
			if i >= 1 {
				result = append(result, blocks[i-1])
			}
		}
		return result
	}

	// Single number: "3"
	n, err := strconv.Atoi(input)
	if err != nil {
		return nil
	}
	if n >= 1 && n <= len(blocks) {
		return []string{blocks[n-1]}
	}
	return nil
}
```

**Step 5: Add copy mode state to panels.State**

In `panels/layout.go`, add to `State`:

```go
CopyMode      bool
CopyBlocks    []string
CopyInput     string
CopyScroll    int
CopyFlash     string
CopyFlashTime time.Time
```

Pass these from `View()` in `app.go`.

**Step 6: Verify build compiles**

Run: `go build ./...`
Expected: success

**Step 7: Commit**

```bash
git add internal/ui/app.go internal/ui/panels/layout.go
git commit -m "feat(ui): add copy mode state and key handling"
```

---

### Task 12: Copy mode rendering in layout.go

**Files:**
- Modify: `internal/ui/panels/layout.go`

**Step 1: Add copy mode rendering branch in Render()**

In the `Render` function, before `var body string`, add:

```go
// Flash message in top bar (2-second display)
if state.CopyFlash != "" && time.Since(state.CopyFlashTime) < 2*time.Second {
	// Override top bar with flash
	top = flashTopBar(width, state.CopyFlash)
}

if state.CopyMode {
	body = copyModeTab(contentW, innerH, state)
} else {
	// existing switch on state.ActiveTab
}
```

**Step 2: Implement copyModeTab()**

```go
func copyModeTab(innerW, innerH int, state State) string {
	title := styles.Amber.Bold(true).Render("COPY MODE")
	help := styles.Dim.Render("enter: copy all · 2-3: range · 3: single · esc: cancel")

	// Show input if user is typing
	var inputLine string
	if state.CopyInput != "" {
		inputLine = styles.Primary.Render("Selection: ") + styles.Amber.Render(state.CopyInput)
	}

	// Render numbered blocks
	var blockLines []string
	for i, block := range state.CopyBlocks {
		num := styles.Amber.Bold(true).Render(fmt.Sprintf("[%d]", i+1))
		// Truncate long blocks to ~3 lines for display
		preview := truncateBlock(block, innerW-6)
		blockLines = append(blockLines, num+" "+preview)
		blockLines = append(blockLines, "") // spacing
	}

	lines := make([]string, 0, len(blockLines)+4)
	lines = append(lines, title, "")
	lines = append(lines, blockLines...)
	if inputLine != "" {
		lines = append(lines, inputLine)
	}
	lines = append(lines, "", help)

	// Apply scroll
	if state.CopyScroll > 0 && state.CopyScroll < len(lines) {
		lines = lines[state.CopyScroll:]
	}

	if len(lines) > innerH {
		lines = lines[:innerH]
	}
	return lipgloss.JoinVertical(lipgloss.Left, lines...)
}

func truncateBlock(block string, maxW int) string {
	lines := strings.Split(block, "\n")
	if len(lines) <= 3 {
		return block
	}
	preview := strings.Join(lines[:3], "\n")
	return preview + "\n" + styles.Dim.Render("...")
}

func flashTopBar(width int, msg string) string {
	bar := " " + styles.Amber.Bold(true).Render(msg)
	gap := width - lipgloss.Width(bar)
	if gap < 0 {
		gap = 0
	}
	return lipgloss.NewStyle().
		Background(lipgloss.Color(styles.ColorPanel)).
		Width(width).
		Render(bar + strings.Repeat(" ", gap))
}
```

**Step 3: Verify build compiles**

Run: `go build ./...`
Expected: success

**Step 4: Manual verification**

Run `go run . watch`, make sure a Claude Code session is running, press `c`. Should see numbered blocks. Press `esc` to exit. Press `c` then `enter` to copy all. Check clipboard with `pbpaste`.

**Step 5: Commit**

```bash
git add internal/ui/panels/layout.go
git commit -m "feat(ui): add copy mode panel rendering with block display"
```

---

## Deliverable 4: `vir copy` CLI Command

### Task 13: Implement `cmd/copy.go`

**Files:**
- Create: `cmd/copy.go`
- Modify: `cmd/root.go`

**Step 1: Create `cmd/copy.go`**

```go
package cmd

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	"github.com/trentjhn/viridian/internal/store"
	"github.com/trentjhn/viridian/internal/transcript"
)

var (
	copyAll bool
	copyNth int
)

var copyCmd = &cobra.Command{
	Use:   "copy",
	Short: "Copy Claude Code's last response to clipboard",
	Long:  `Extracts raw markdown from the last assistant response (no terminal line wrapping) and copies it to the clipboard via pbcopy.`,
	RunE:  runCopy,
}

func init() {
	copyCmd.Flags().BoolVar(&copyAll, "all", false, "Copy entire last response without prompting")
	copyCmd.Flags().IntVar(&copyNth, "nth", 1, "Which response to copy (1 = latest, 2 = second-to-last)")
	rootCmd.AddCommand(copyCmd)
}

func runCopy(_ *cobra.Command, _ []string) error {
	sessionID, err := store.CurrentSessionID()
	if err != nil || sessionID == "" {
		return fmt.Errorf("no active session found")
	}

	path, err := transcript.DiscoverPath(sessionID)
	if err != nil {
		return fmt.Errorf("transcript not found: %w", err)
	}

	r, err := transcript.NewSessionReader(path)
	if err != nil {
		return fmt.Errorf("open transcript: %w", err)
	}
	defer r.Close()

	responses := r.LatestTextResponses(copyNth)
	if len(responses) == 0 {
		return fmt.Errorf("no text responses found")
	}

	target := responses[len(responses)-1] // nth-to-last
	blocks := transcript.ParseBlocks(target.TextContent)
	if len(blocks) == 0 {
		return fmt.Errorf("no content blocks in response")
	}

	if copyAll {
		return copyToClipboard(strings.Join(blocks, "\n\n"))
	}

	// Interactive mode: show numbered blocks
	for i, block := range blocks {
		lines := strings.Split(block, "\n")
		preview := block
		if len(lines) > 3 {
			preview = strings.Join(lines[:3], "\n") + "\n  ..."
		}
		fmt.Printf("\n  [%d] %s\n", i+1, preview)
	}

	fmt.Printf("\nCopy all, or which blocks? (e.g., 2-3): ")
	scanner := bufio.NewScanner(os.Stdin)
	if !scanner.Scan() {
		return nil
	}
	input := strings.TrimSpace(scanner.Text())

	var selected []string
	if input == "" || input == "all" {
		selected = blocks
	} else if strings.Contains(input, "-") {
		parts := strings.SplitN(input, "-", 2)
		start, err1 := strconv.Atoi(strings.TrimSpace(parts[0]))
		end, err2 := strconv.Atoi(strings.TrimSpace(parts[1]))
		if err1 != nil || err2 != nil {
			return fmt.Errorf("invalid range: %s", input)
		}
		for i := start; i <= end && i <= len(blocks); i++ {
			if i >= 1 {
				selected = append(selected, blocks[i-1])
			}
		}
	} else {
		n, err := strconv.Atoi(input)
		if err != nil || n < 1 || n > len(blocks) {
			return fmt.Errorf("invalid selection: %s", input)
		}
		selected = []string{blocks[n-1]}
	}

	if len(selected) == 0 {
		return fmt.Errorf("no blocks selected")
	}

	return copyToClipboard(strings.Join(selected, "\n\n"))
}

func copyToClipboard(text string) error {
	cmd := exec.Command("pbcopy")
	cmd.Stdin = strings.NewReader(text)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("clipboard error (pbcopy): %w", err)
	}
	fmt.Printf("Copied %d chars to clipboard\n", len(text))
	return nil
}
```

**Step 2: Verify build compiles**

Run: `go build ./...`
Expected: success

**Step 3: Manual test**

Run (with active Claude Code session): `go run . copy --all`
Then: `pbpaste` to verify clipboard content.

Run interactive: `go run . copy`
Should show numbered blocks, accept input.

**Step 4: Commit**

```bash
git add cmd/copy.go
git commit -m "feat(cli): add vir copy command for clean clipboard output"
```

---

## Task 14: Clean up Stats panel — remove dead rows

**Files:**
- Modify: `internal/ui/panels/layout.go`

**Step 1: Remove "Cost" and "One-shot rate" rows**

These rows were placeholders. The new statsTab (from Task 9) already replaces them. Verify they are gone.

**Step 2: Remove old `cost` variable from topBar**

In `topBar()`, remove the `cost := "—"` line and its rendering. Replace with tokens or just remove — the top bar was already showing a placeholder.

**Step 3: Verify build compiles**

Run: `go build ./...`
Expected: success

**Step 4: Commit**

```bash
git add internal/ui/panels/layout.go
git commit -m "refactor(stats): remove dead Cost and One-shot rate placeholders"
```

---

## Task 15: Integration test — full pipeline

**Files:**
- Create: `internal/transcript/integration_test.go`

**Step 1: Write integration test that exercises the full pipeline**

```go
package transcript

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestIntegrationFullPipeline(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "integration.jsonl")

	// Start with empty file
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatal(err)
	}

	r, err := NewSessionReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()

	if len(r.Turns()) != 0 {
		t.Fatalf("expected 0 turns initially")
	}

	// Append a user turn + assistant turn
	lines := []string{
		`{"type":"user","message":{"role":"user","content":[{"type":"text","text":"explain Go"}]},"sessionId":"s1"}`,
		`{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"Go is a compiled language.\n\nIt has goroutines.\n\n` + "```go\nfunc main() {}\n```" + `\n\nThat's the basics."}],"model":"claude-opus-4-6","usage":{"input_tokens":100,"cache_creation_input_tokens":0,"cache_read_input_tokens":500,"output_tokens":200}},"sessionId":"s1"}`,
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString(strings.Join(lines, "\n") + "\n")
	f.Close()

	// Wait for change
	select {
	case <-r.Changes():
	case <-time.After(2 * time.Second):
		t.Fatal("timeout waiting for tail follow")
	}

	turns := r.Turns()
	if len(turns) != 2 {
		t.Fatalf("got %d turns, want 2", len(turns))
	}

	// Verify text responses
	latest := r.LatestTextResponses(1)
	if len(latest) != 1 {
		t.Fatalf("got %d text responses, want 1", len(latest))
	}

	// Verify block parsing
	blocks := ParseBlocks(latest[0].TextContent)
	if len(blocks) != 4 {
		t.Fatalf("got %d blocks, want 4: %v", len(blocks), blocks)
	}
	// Block 3 should contain the code fence intact
	if !strings.Contains(blocks[2], "```go") {
		t.Errorf("block[2] missing code fence: %q", blocks[2])
	}
}
```

**Step 2: Run integration test**

Run: `go test ./internal/transcript/ -run TestIntegrationFullPipeline -v -timeout 10s`
Expected: PASS

**Step 3: Run all tests**

Run: `go test ./... -v -race`
Expected: all PASS

**Step 4: Commit**

```bash
git add internal/transcript/integration_test.go
git commit -m "test(transcript): add full pipeline integration test"
```

---

## Summary

| Task | Deliverable | Files | Description |
|------|------------|-------|-------------|
| 1 | Reader | `transcript/reader.go`, `reader_test.go`, `testdata/` | Turn struct + JSONL parser |
| 2 | Reader | `transcript/reader.go`, `reader_test.go` | SessionReader with initial load |
| 3 | Reader | `transcript/reader.go`, `reader_test.go` | Tail-follow with fsnotify |
| 4 | Reader | `transcript/reader.go`, `reader_test.go` | LatestTextResponses + SwitchSession |
| 5 | Reader | `transcript/reader.go`, `reader_test.go` | JSONL path discovery |
| 6 | Stats | `tracker/cost.go`, `cost_test.go` | Extend Summary struct |
| 7 | Stats | `tracker/cost.go`, `cost_test.go` | SummarizeTranscript function |
| 8 | Stats | `ui/app.go` | Wire transcript reader into TUI |
| 9 | Stats | `ui/panels/layout.go` | Upgrade Stats panel rendering |
| 10 | Copy | `transcript/blocks.go`, `blocks_test.go` | Block parser for code fences |
| 11 | Copy | `ui/app.go`, `ui/panels/layout.go` | Copy mode state + key handling |
| 12 | Copy | `ui/panels/layout.go` | Copy mode panel rendering |
| 13 | Copy | `cmd/copy.go` | `vir copy` CLI command |
| 14 | Clean | `ui/panels/layout.go` | Remove dead Cost/One-shot rows |
| 15 | Test | `transcript/integration_test.go` | Full pipeline integration test |
