package panels

import (
	"testing"

	"github.com/trentjhn/viridian/internal/diff"
)

func TestFindChangeLines_Edit(t *testing.T) {
	file := "line1\nline2\nchanged line\nline4\nline5\n"
	payloads := []diff.DiffPayload{{
		After:      "changed line",
		Kind:       diff.KindEdit,
		AnchorLine: 3,
	}}

	got := findChangeLines(file, payloads)
	if !got[3] {
		t.Error("expected line 3 to be marked as changed")
	}
	if got[1] || got[2] || got[4] {
		t.Error("only line 3 should be marked")
	}
}

func TestFindChangeLines_Write(t *testing.T) {
	file := "line1\nline2\nline3\n"
	payloads := []diff.DiffPayload{{
		Kind: diff.KindWrite,
	}}

	got := findChangeLines(file, payloads)
	for i := 1; i <= 4; i++ {
		if !got[i] {
			t.Errorf("expected line %d to be marked for Write event", i)
		}
	}
}

func TestFindChangeLines_NoMatch(t *testing.T) {
	file := "line1\nline2\nline3\n"
	payloads := []diff.DiffPayload{{
		After:      "this does not exist in the file",
		Kind:       diff.KindEdit,
		AnchorLine: 1,
	}}

	got := findChangeLines(file, payloads)
	if len(got) != 0 {
		t.Error("expected no lines marked when new_string not found")
	}
}

func TestFindChangeLines_MultiLine(t *testing.T) {
	file := "a\nb\nnew1\nnew2\nnew3\nc\n"
	payloads := []diff.DiffPayload{{
		After:      "new1\nnew2\nnew3",
		Kind:       diff.KindEdit,
		AnchorLine: 3,
	}}

	got := findChangeLines(file, payloads)
	if !got[3] || !got[4] || !got[5] {
		t.Error("expected lines 3-5 to be marked")
	}
	if got[1] || got[2] || got[6] {
		t.Error("only lines 3-5 should be marked")
	}
}

func TestFindNearAnchor(t *testing.T) {
	var lines []string
	for i := 1; i <= 100; i++ {
		if i == 75 {
			lines = append(lines, "target_string")
		} else {
			lines = append(lines, "filler")
		}
	}
	content := ""
	for i, l := range lines {
		if i > 0 {
			content += "\n"
		}
		content += l
	}

	pos := findNearAnchor(content, "target_string", 75)
	if pos < 0 {
		t.Fatal("expected to find target near anchor 75")
	}

	pos = findNearAnchor(content, "target_string", 10)
	if pos >= 0 {
		t.Error("expected to NOT find target near anchor 10 (50-line window)")
	}
}
