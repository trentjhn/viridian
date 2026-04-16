package diff

import (
	"testing"

	"github.com/trentjhn/viridian/internal/store"
)

func TestExtractEdit(t *testing.T) {
	ev := store.Event{
		ID:        1,
		SessionID: "sess-1",
		Ts:        "2026-04-15T10:00:00Z",
		ToolName:  "Edit",
		Phase:     "pre",
		InputJSON: `{"file_path": "/tmp/foo.go", "old_string": "func old() {}", "new_string": "func new() {}"}`,
	}

	payloads, err := Extract(ev)
	if err != nil {
		t.Fatalf("Extract: %v", err)
	}
	if len(payloads) != 1 {
		t.Fatalf("got %d payloads, want 1", len(payloads))
	}

	p := payloads[0]
	if p.FilePath != "/tmp/foo.go" {
		t.Errorf("FilePath = %q, want %q", p.FilePath, "/tmp/foo.go")
	}
	if p.Before != "func old() {}" {
		t.Errorf("Before = %q, want %q", p.Before, "func old() {}")
	}
	if p.After != "func new() {}" {
		t.Errorf("After = %q, want %q", p.After, "func new() {}")
	}
	if p.Language != "go" {
		t.Errorf("Language = %q, want %q", p.Language, "go")
	}
	if p.Kind != KindEdit {
		t.Errorf("Kind = %d, want KindEdit (%d)", p.Kind, KindEdit)
	}
}

func TestExtractWrite(t *testing.T) {
	ev := store.Event{
		ID:        2,
		SessionID: "sess-1",
		Ts:        "2026-04-15T10:00:01Z",
		ToolName:  "Write",
		Phase:     "pre",
		InputJSON: `{"file_path": "/tmp/new.py", "content": "print('hello')\n"}`,
	}

	payloads, err := Extract(ev)
	if err != nil {
		t.Fatalf("Extract: %v", err)
	}
	if len(payloads) != 1 {
		t.Fatalf("got %d payloads, want 1", len(payloads))
	}

	p := payloads[0]
	if p.FilePath != "/tmp/new.py" {
		t.Errorf("FilePath = %q, want %q", p.FilePath, "/tmp/new.py")
	}
	if p.Before != "" {
		t.Errorf("Before = %q, want empty", p.Before)
	}
	if p.After != "print('hello')\n" {
		t.Errorf("After = %q, want %q", p.After, "print('hello')\n")
	}
	if p.Language != "python" {
		t.Errorf("Language = %q, want %q", p.Language, "python")
	}
	if p.Kind != KindWrite {
		t.Errorf("Kind = %d, want KindWrite (%d)", p.Kind, KindWrite)
	}
}

func TestExtractMultiEdit(t *testing.T) {
	ev := store.Event{
		ID:        3,
		SessionID: "sess-1",
		Ts:        "2026-04-15T10:00:02Z",
		ToolName:  "MultiEdit",
		Phase:     "pre",
		InputJSON: `{
			"file_path": "/tmp/multi.ts",
			"edits": [
				{"old_string": "a", "new_string": "b", "replace_all": false},
				{"old_string": "c", "new_string": "d", "replace_all": false},
				{"old_string": "e", "new_string": "f", "replace_all": false}
			]
		}`,
	}

	payloads, err := Extract(ev)
	if err != nil {
		t.Fatalf("Extract: %v", err)
	}
	if len(payloads) != 3 {
		t.Fatalf("got %d payloads, want 3", len(payloads))
	}

	for i, p := range payloads {
		if p.FilePath != "/tmp/multi.ts" {
			t.Errorf("payloads[%d].FilePath = %q, want %q", i, p.FilePath, "/tmp/multi.ts")
		}
		if p.Language != "ts" {
			t.Errorf("payloads[%d].Language = %q, want %q", i, p.Language, "ts")
		}
		if p.Kind != KindMultiEdit {
			t.Errorf("payloads[%d].Kind = %d, want KindMultiEdit (%d)", i, p.Kind, KindMultiEdit)
		}
	}

	// Check individual edits
	wantBefore := []string{"a", "c", "e"}
	wantAfter := []string{"b", "d", "f"}
	for i := range payloads {
		if payloads[i].Before != wantBefore[i] {
			t.Errorf("payloads[%d].Before = %q, want %q", i, payloads[i].Before, wantBefore[i])
		}
		if payloads[i].After != wantAfter[i] {
			t.Errorf("payloads[%d].After = %q, want %q", i, payloads[i].After, wantAfter[i])
		}
	}
}

func TestExtractNonEditTool(t *testing.T) {
	ev := store.Event{
		ID:        4,
		SessionID: "sess-1",
		Ts:        "2026-04-15T10:00:03Z",
		ToolName:  "Bash",
		Phase:     "pre",
		InputJSON: `{"command": "ls -la"}`,
	}

	payloads, err := Extract(ev)
	if err != nil {
		t.Fatalf("Extract returned error: %v", err)
	}
	if payloads != nil {
		t.Errorf("got %d payloads, want nil for non-edit tool", len(payloads))
	}
}

func TestExtractInvalidJSON(t *testing.T) {
	ev := store.Event{
		ID:        5,
		SessionID: "sess-1",
		Ts:        "2026-04-15T10:00:04Z",
		ToolName:  "Edit",
		Phase:     "pre",
		InputJSON: `{not valid json`,
	}

	_, err := Extract(ev)
	if err == nil {
		t.Fatal("Extract should return error for invalid JSON")
	}
}

func TestExtractEditWithAnchorLine(t *testing.T) {
	ev := store.Event{
		ToolName:  "Edit",
		InputJSON: `{"file_path": "/tmp/foo.go", "old_string": "old", "new_string": "new", "_viridian_line": 42}`,
	}
	payloads, err := Extract(ev)
	if err != nil {
		t.Fatalf("Extract: %v", err)
	}
	if payloads[0].AnchorLine != 42 {
		t.Errorf("AnchorLine = %d, want 42", payloads[0].AnchorLine)
	}
}

func TestExtractEditWithoutAnchorLine(t *testing.T) {
	ev := store.Event{
		ToolName:  "Edit",
		InputJSON: `{"file_path": "/tmp/foo.go", "old_string": "old", "new_string": "new"}`,
	}
	payloads, err := Extract(ev)
	if err != nil {
		t.Fatalf("Extract: %v", err)
	}
	if payloads[0].AnchorLine != 0 {
		t.Errorf("AnchorLine = %d, want 0 (unset)", payloads[0].AnchorLine)
	}
}

func TestExtractMultiEditWithAnchorLines(t *testing.T) {
	ev := store.Event{
		ToolName: "MultiEdit",
		InputJSON: `{
			"file_path": "/tmp/multi.go",
			"edits": [
				{"old_string": "a", "new_string": "b"},
				{"old_string": "c", "new_string": "d"}
			],
			"_viridian_lines": [10, 50]
		}`,
	}
	payloads, err := Extract(ev)
	if err != nil {
		t.Fatalf("Extract: %v", err)
	}
	if payloads[0].AnchorLine != 10 {
		t.Errorf("payloads[0].AnchorLine = %d, want 10", payloads[0].AnchorLine)
	}
	if payloads[1].AnchorLine != 50 {
		t.Errorf("payloads[1].AnchorLine = %d, want 50", payloads[1].AnchorLine)
	}
}

func TestExtractWriteAnchorLine(t *testing.T) {
	ev := store.Event{
		ToolName:  "Write",
		InputJSON: `{"file_path": "/tmp/new.go", "content": "package main\n", "_viridian_line": 1}`,
	}
	payloads, err := Extract(ev)
	if err != nil {
		t.Fatalf("Extract: %v", err)
	}
	if payloads[0].AnchorLine != 1 {
		t.Errorf("AnchorLine = %d, want 1", payloads[0].AnchorLine)
	}
}

func TestLanguageDetection(t *testing.T) {
	cases := []struct {
		ext  string
		want string
	}{
		{".go", "go"},
		{".py", "python"},
		{".tsx", "tsx"},
		{".ts", "ts"},
		{".js", "js"},
		{".jsx", "jsx"},
		{".rs", "rust"},
		{".rb", "ruby"},
		{".java", "java"},
		{".md", "markdown"},
		{".json", "json"},
		{".yaml", "yaml"},
		{".yml", "yaml"},
		{".css", "css"},
		{".html", "html"},
		{".sh", "bash"},
		{".sql", "sql"},
		{".unknown", ""},
		{"", ""},
	}
	for _, tc := range cases {
		got := detectLanguage("/tmp/file" + tc.ext)
		if got != tc.want {
			t.Errorf("detectLanguage(%q) = %q, want %q", tc.ext, got, tc.want)
		}
	}
}
