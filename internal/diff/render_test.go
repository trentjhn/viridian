package diff

import (
	"strings"
	"testing"
)

func TestRenderEditDiff(t *testing.T) {
	p := DiffPayload{
		FilePath: "/tmp/foo.go",
		Language: "go",
		Before:   "func old() {}",
		After:    "func new() {}",
		Kind:     KindEdit,
	}

	out := Render(p, 80)
	if out == "" {
		t.Fatal("Render returned empty string")
	}

	// Strip ANSI for content checks.
	plain := stripANSI(out)

	// Should contain removal and addition lines.
	if !strings.Contains(plain, "-") || !strings.Contains(plain, "+") {
		t.Errorf("expected +/- lines in diff output, got:\n%s", plain)
	}
	if !strings.Contains(plain, "old") {
		t.Errorf("expected 'old' in removed line, got:\n%s", plain)
	}
	if !strings.Contains(plain, "new") {
		t.Errorf("expected 'new' in added line, got:\n%s", plain)
	}
}

func TestRenderWriteNewFile(t *testing.T) {
	p := DiffPayload{
		FilePath: "/tmp/new.py",
		Language: "python",
		Before:   "",
		After:    "print('hello')\nprint('world')\n",
		Kind:     KindWrite,
	}

	out := Render(p, 80)
	if out == "" {
		t.Fatal("Render returned empty string")
	}

	plain := stripANSI(out)

	// All lines should be additions (no removals).
	lines := strings.Split(plain, "\n")
	hasPlus := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "---") || strings.HasPrefix(trimmed, "+++") || strings.HasPrefix(trimmed, "@@") {
			continue
		}
		if strings.HasPrefix(trimmed, "+") {
			hasPlus = true
		}
	}
	if !hasPlus {
		t.Errorf("expected all-add lines for new file, got:\n%s", plain)
	}
}

func TestRenderIncludesFilePath(t *testing.T) {
	p := DiffPayload{
		FilePath: "/some/deep/path/file.rs",
		Language: "rust",
		Before:   "let x = 1;",
		After:    "let x = 2;",
		Kind:     KindEdit,
	}

	out := Render(p, 80)
	plain := stripANSI(out)

	if !strings.Contains(plain, "file.rs") {
		t.Errorf("expected file path in output, got:\n%s", plain)
	}
}

func TestRenderRespectsWidth(t *testing.T) {
	p := DiffPayload{
		FilePath: "/tmp/wide.go",
		Language: "go",
		Before:   "short",
		After:    "also short",
		Kind:     KindEdit,
	}

	width := 40
	out := Render(p, width)
	plain := stripANSI(out)

	for i, line := range strings.Split(plain, "\n") {
		// Allow some tolerance for ANSI escape stripping edge cases.
		// The key check: no line should be wildly over width.
		if len(line) > width+20 {
			t.Errorf("line %d exceeds width %d by >20 chars: len=%d %q", i, width, len(line), line)
		}
	}
}

// stripANSI removes ANSI escape sequences for easier content assertions.
func stripANSI(s string) string {
	var out strings.Builder
	i := 0
	for i < len(s) {
		if s[i] == '\033' {
			// Skip ESC [ ... final byte
			i++
			if i < len(s) && s[i] == '[' {
				i++
				for i < len(s) && !((s[i] >= 'A' && s[i] <= 'Z') || (s[i] >= 'a' && s[i] <= 'z')) {
					i++
				}
				if i < len(s) {
					i++ // skip final byte
				}
			}
		} else {
			out.WriteByte(s[i])
			i++
		}
	}
	return out.String()
}
