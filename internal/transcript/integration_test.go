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

	// Append a user turn + assistant turn with code blocks
	lines := []string{
		`{"type":"user","message":{"role":"user","content":[{"type":"text","text":"explain Go"}]},"sessionId":"s1"}`,
		`{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"Go is a compiled language.\n\nIt has goroutines.\n\n` + "```go\\nfunc main() {}\\n```" + `\n\nThat's the basics."}],"model":"claude-opus-4-6","usage":{"input_tokens":100,"cache_creation_input_tokens":0,"cache_read_input_tokens":500,"output_tokens":200}},"sessionId":"s1"}`,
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
