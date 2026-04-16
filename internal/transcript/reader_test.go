package transcript

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParseLine(t *testing.T) {
	tests := []struct {
		name       string
		line       string
		wantRole   string
		wantModel  string
		wantInput  int
		wantOutput int
		wantCache  int
		wantCreate int
		wantText   string
		wantTools  []string
		wantErr    bool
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
			name:     "user turn",
			line:     `{"type":"user","message":{"role":"user","content":[{"type":"text","text":"hi"}]},"sessionId":"abc"}`,
			wantRole: "user",
			wantText: "hi",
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
	if turns[1].TextContent != "First response." {
		t.Errorf("turn[1].TextContent = %q", turns[1].TextContent)
	}
	if turns[2].TextContent != "" {
		t.Errorf("turn[2].TextContent = %q, want empty", turns[2].TextContent)
	}
	if len(turns[2].ToolNames) != 1 || turns[2].ToolNames[0] != "Read" {
		t.Errorf("turn[2].ToolNames = %v", turns[2].ToolNames)
	}
	if turns[3].Model != "claude-sonnet-4-6" {
		t.Errorf("turn[3].Model = %q, want claude-sonnet-4-6", turns[3].Model)
	}
}

func TestSessionReaderInitialLoad(t *testing.T) {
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

func TestSessionReaderTailFollow(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test-session.jsonl")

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

	newLine := `{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"World"}],"model":"claude-opus-4-6","usage":{"input_tokens":10,"output_tokens":5}},"sessionId":"s1"}` + "\n"
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString(newLine)
	f.Close()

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

	got = r.LatestTextResponses(5)
	if len(got) != 2 {
		t.Fatalf("got %d, want 2", len(got))
	}
	if got[0].TextContent != "Second text" {
		t.Errorf("got[0] = %q", got[0].TextContent)
	}
	if got[1].TextContent != "First text" {
		t.Errorf("got[1] = %q", got[1].TextContent)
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

func TestSessionPath(t *testing.T) {
	got := sessionPath("/Users/t-rawww/Projects/viridian", "abc-123-def")
	wantSuffix := "/.claude/projects/-Users-t-rawww-Projects-viridian/abc-123-def.jsonl"
	if !strings.HasSuffix(got, wantSuffix) {
		t.Errorf("sessionPath() = %q, want suffix %q", got, wantSuffix)
	}
}
