# Full-File Diff Viewer Implementation Plan

> **For Claude:** REQUIRED SUB-SKILL: Use executing-plans (if available) or follow manually to implement this plan task-by-task.

**Goal:** Replace the unified-diff-hunk view with a full-file code viewer that syntax-highlights the entire file, highlights changed lines with gutter markers + background tint, and supports chronological edit navigation.

**Architecture:** Hook enriches events with line numbers at capture time. New `fileview.go` component reads files from disk, applies chroma highlighting, and overlays change markers. Existing `diffs.go` orchestrates the file viewer with fallback to hunk rendering. Navigation lives in `app.go` (already handles h/l/j/k).

**Tech Stack:** Go 1.26, BubbleTea v1.3.10, Lipgloss, Chroma v2, modernc.org/sqlite

**Design doc:** `docs/plans/2026-04-16-full-file-viewer-design.md`

**Commit policy:** Do NOT commit. TJ reviews diffs manually.

---

## Critical Watch-Outs

These were identified during design review. The executing agent MUST handle them:

1. **File caching**: `NewFileView` calls `os.ReadFile` — do NOT call it on every
   render frame. BubbleTea calls `View()` every ~16ms. Build the FileView once
   in `app.go` on h/l navigation, cache it in `diffFileView`, pass it through
   State. Only rebuild when `diffIdx` changes or `diffFileView` is nil.

2. **Centering flag**: Use `diffNeedsCenter bool` — do NOT overload
   `scrollOffset == 0` as a centering signal. If the user scrolls up to line 0
   with k/k/k, that would falsely trigger re-centering. Set the flag true on
   h/l navigation and Enter, consume it in renderDiffsTab, clear it after use.

3. **Export renames**: The caching logic in `app.go` needs to call
   `panels.FilterDiffEvents` and access `DiffEvent.Payloads`. This requires
   exporting `filterDiffEvents` → `FilterDiffEvents`, `diffEvent` → `DiffEvent`,
   and the struct fields. Handle these renames in Phase C.

4. **Animation coloring**: Unrelated to this feature, but the intro animation
   has a background color mismatch visible in VS Code terminal. Track separately.

---

## Agent Deployment Strategy

```
Phase A (serial)  → Agent Alpha: hook enhancement + parse line numbers
Phase B (serial)  → Agent Beta: fileview.go component + highlighting
Phase C (serial)  → Agent Gamma: integration into diffs.go + app.go
Phase D (serial)  → Agent Delta: verification + review
```

All phases serial — tight file coupling across the feature.

**Skill activation:**
- `deslop` — after each phase, clean up AI-generated comments
- `session-handoff` — at end of build session

---

## Phase A: Hook Enhancement + Parse (Agent Alpha)

### Task 1: Enhance pre_tool_use.py with line number capture

**Files:**
- Modify: `hooks/pre_tool_use.py`

**Step 1: Add _enrich_line_numbers helper function**

Add this function before `main()` (after `ensure_db` at line 31):

```python
def _enrich_line_numbers(tool_name: str, inp: dict) -> None:
    """Add _viridian_line to Edit/Write/MultiEdit inputs for the file viewer."""
    try:
        file_path = inp.get("file_path", "")
        if not file_path or not os.path.isfile(file_path):
            return

        if tool_name == "Write":
            inp["_viridian_line"] = 1
            return

        if tool_name == "Edit":
            old_str = inp.get("old_string", "")
            if not old_str:
                return
            with open(file_path) as f:
                content = f.read()
            pos = content.find(old_str)
            if pos >= 0:
                inp["_viridian_line"] = content[:pos].count("\n") + 1
            return

        if tool_name == "MultiEdit":
            edits = inp.get("edits", [])
            if not edits:
                return
            with open(file_path) as f:
                content = f.read()
            lines = []
            for edit in edits:
                old_str = edit.get("old_string", "")
                if old_str:
                    pos = content.find(old_str)
                    if pos >= 0:
                        lines.append(content[:pos].count("\n") + 1)
                    else:
                        lines.append(-1)
                else:
                    lines.append(-1)
            inp["_viridian_lines"] = lines
    except Exception:
        pass
```

**Step 2: Call the enrichment in main()**

Replace lines 40-42 in `main()`:

```python
tool_name = payload.get("tool_name", "unknown")
session_id = payload.get("session_id", "")
tool_input = json.dumps(payload.get("tool_input", {}))
```

with:

```python
tool_name = payload.get("tool_name", "unknown")
session_id = payload.get("session_id", "")
inp = payload.get("tool_input", {})
_enrich_line_numbers(tool_name, inp)
tool_input = json.dumps(inp)
```

**Step 3: Verify hook syntax**

Run: `python3 -c "import py_compile; py_compile.compile('hooks/pre_tool_use.py', doraise=True)"`
Expected: no output (clean compile)

---

### Task 2: Add AnchorLine to DiffPayload and parse input structs

**Files:**
- Modify: `internal/diff/parse.go`

**Step 1: Add AnchorLine field to DiffPayload**

At line 28 (after `Kind DiffKind`), add:

```go
AnchorLine int // line number where edit starts (0 = unknown)
```

**Step 2: Add ViridianLine to editInput**

At line 35 (after `NewString`), add:

```go
ViridianLine int `json:"_viridian_line"`
```

**Step 3: Add ViridianLine to writeInput**

At line 41 (after `Content`), add:

```go
ViridianLine int `json:"_viridian_line"`
```

**Step 4: Add ViridianLines to multiEditInput**

At line 51 (after the `Edits` field), add:

```go
ViridianLines []int `json:"_viridian_lines"`
```

**Step 5: Wire AnchorLine into extractEdit**

In `extractEdit` (line 75-81), add `AnchorLine`:

```go
return []DiffPayload{{
    FilePath:   inp.FilePath,
    Language:   detectLanguage(inp.FilePath),
    Before:     inp.OldString,
    After:      inp.NewString,
    Kind:       KindEdit,
    AnchorLine: inp.ViridianLine,
}}, nil
```

**Step 6: Wire AnchorLine into extractWrite**

In `extractWrite` (line 89-95), add `AnchorLine`:

```go
return []DiffPayload{{
    FilePath:   inp.FilePath,
    Language:   detectLanguage(inp.FilePath),
    Before:     "",
    After:      inp.Content,
    Kind:       KindWrite,
    AnchorLine: inp.ViridianLine,
}}, nil
```

**Step 7: Wire AnchorLine into extractMultiEdit**

In `extractMultiEdit`, after `lang := detectLanguage(inp.FilePath)` (line 104), update the loop:

```go
for i, edit := range inp.Edits {
    anchor := 0
    if i < len(inp.ViridianLines) {
        anchor = inp.ViridianLines[i]
    }
    payloads[i] = DiffPayload{
        FilePath:   inp.FilePath,
        Language:   lang,
        Before:     edit.OldString,
        After:      edit.NewString,
        Kind:       KindMultiEdit,
        AnchorLine: anchor,
    }
}
```

**Step 8: Verify build + tests**

Run: `go build ./... && go test ./internal/diff/... -count=1`
Expected: all pass (existing tests don't check AnchorLine — zero values are fine)

---

### Task 3: Add tests for AnchorLine parsing

**Files:**
- Modify: `internal/diff/parse_test.go`

**Step 1: Add test for Edit with _viridian_line**

Append after `TestExtractInvalidJSON` (line 164):

```go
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
```

**Step 2: Run tests**

Run: `go test ./internal/diff/... -count=1 -v`
Expected: all tests pass including the 4 new ones

---

### Task 4: Verify all Phase A changes

Run: `go build ./... && go vet ./... && go test ./... -count=1`
Expected: all pass

---

## Phase B: File Viewer Component (Agent Beta)

> **Prerequisite:** Phase A complete (AnchorLine available in DiffPayload).

### Task 5: Add ColorChangeBG to palette

**Files:**
- Modify: `internal/ui/styles/palette.go`

**Step 1: Add the constant**

After `ColorPanelFocused` (line 11), add:

```go
ColorChangeBG     = "#2a2118" // Amber tint — changed lines in file viewer
```

**Step 2: Verify build**

Run: `go build ./...`
Expected: clean

---

### Task 6: Create fileview.go — core file viewer

**Files:**
- Create: `internal/ui/panels/fileview.go`

**Step 1: Write the complete file**

```go
package panels

import (
	"bytes"
	"fmt"
	"os"
	"strings"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/formatters"
	"github.com/alecthomas/chroma/v2/lexers"
	chromaStyles "github.com/alecthomas/chroma/v2/styles"
	"github.com/charmbracelet/lipgloss"
	"github.com/trentjhn/viridian/internal/diff"
	"github.com/trentjhn/viridian/internal/ui/styles"
)

// FileView renders a full-file code viewer with change highlighting.
type FileView struct {
	Lines       []string     // raw lines (for line count)
	Highlighted []string     // syntax-highlighted lines (ANSI)
	ChangeLines map[int]bool // 1-indexed line numbers that changed
	Err         error        // non-nil if file couldn't be read
}

// NewFileView reads a file from disk, syntax-highlights it, and locates
// changed lines using the provided diff payloads.
func NewFileView(filePath string, payloads []diff.DiffPayload) FileView {
	raw, err := os.ReadFile(filePath)
	if err != nil {
		return FileView{Err: err}
	}

	content := string(raw)
	lines := strings.Split(content, "\n")
	highlighted := highlightFileLines(content, filePath)
	changeLines := findChangeLines(content, payloads)

	return FileView{
		Lines:       lines,
		Highlighted: highlighted,
		ChangeLines: changeLines,
	}
}

// Render produces the visible portion of the file viewer.
// scrollOffset is 0-indexed (first line of file = 0).
func (fv FileView) Render(width, height, scrollOffset int) string {
	if fv.Err != nil || len(fv.Lines) == 0 {
		return ""
	}

	totalLines := len(fv.Lines)
	gutterW := len(fmt.Sprintf("%d", totalLines))
	if gutterW < 4 {
		gutterW = 4
	}

	// Clamp scroll offset.
	if scrollOffset < 0 {
		scrollOffset = 0
	}
	maxScroll := totalLines - height
	if maxScroll < 0 {
		maxScroll = 0
	}
	if scrollOffset > maxScroll {
		scrollOffset = maxScroll
	}

	endLine := scrollOffset + height
	if endLine > totalLines {
		endLine = totalLines
	}

	// ANSI escapes for change highlighting.
	bgOn := "\x1b[48;2;42;33;24m"  // #2a2118
	bgOff := "\x1b[49m"

	emeraldFG := lipgloss.NewStyle().
		Foreground(lipgloss.Color(styles.ColorEmerald)).Render

	var rendered []string
	for i := scrollOffset; i < endLine; i++ {
		lineNum := i + 1
		isChanged := fv.ChangeLines[lineNum]

		numStr := fmt.Sprintf("%*d", gutterW, lineNum)

		code := ""
		if i < len(fv.Highlighted) {
			code = fv.Highlighted[i]
		}

		if isChanged {
			gutter := styles.Primary.Render(numStr) + " " + emeraldFG("│") + " "
			line := bgOn + gutter + code + bgOff
			rendered = append(rendered, line)
		} else {
			gutter := styles.Dim.Render(numStr) + "   "
			rendered = append(rendered, gutter+code)
		}
	}

	for len(rendered) < height {
		rendered = append(rendered, "")
	}

	return strings.Join(rendered, "\n")
}

// TotalLines returns the number of lines in the file.
func (fv FileView) TotalLines() int {
	return len(fv.Lines)
}

// highlightFileLines syntax-highlights a file and returns per-line output.
func highlightFileLines(content, filePath string) []string {
	l := lexers.Match(filePath)
	if l == nil {
		l = lexers.Fallback
	}
	l = chroma.Coalesce(l)

	f := formatters.Get("terminal16m")
	if f == nil {
		f = formatters.Fallback
	}

	s := chromaStyles.Get("monokai")
	if s == nil {
		s = chromaStyles.Fallback
	}

	it, err := l.Tokenise(nil, content)
	if err != nil {
		return strings.Split(content, "\n")
	}

	var buf bytes.Buffer
	if err := f.Format(&buf, s, it); err != nil {
		return strings.Split(content, "\n")
	}

	return strings.Split(buf.String(), "\n")
}

// findChangeLines locates which lines in the current file correspond
// to the given diff payloads. Returns a map of 1-indexed line numbers.
func findChangeLines(fileContent string, payloads []diff.DiffPayload) map[int]bool {
	result := make(map[int]bool)

	for _, p := range payloads {
		if p.Kind == diff.KindWrite {
			total := strings.Count(fileContent, "\n") + 1
			for i := 1; i <= total; i++ {
				result[i] = true
			}
			continue
		}

		target := p.After
		if target == "" {
			continue
		}

		pos := -1
		if p.AnchorLine > 0 {
			pos = findNearAnchor(fileContent, target, p.AnchorLine)
		}
		if pos < 0 {
			pos = strings.Index(fileContent, target)
		}

		if pos >= 0 {
			startLine := strings.Count(fileContent[:pos], "\n") + 1
			numLines := strings.Count(target, "\n") + 1
			for i := startLine; i < startLine+numLines; i++ {
				result[i] = true
			}
		}
	}

	return result
}

// findNearAnchor searches for target within ±50 lines of the anchor.
func findNearAnchor(content, target string, anchorLine int) int {
	lines := strings.Split(content, "\n")

	startLine := anchorLine - 50
	if startLine < 1 {
		startLine = 1
	}
	endLine := anchorLine + 50
	if endLine > len(lines) {
		endLine = len(lines)
	}

	// Byte offset of startLine.
	byteOffset := 0
	for i := 0; i < startLine-1 && i < len(lines); i++ {
		byteOffset += len(lines[i]) + 1
	}

	searchRegion := strings.Join(lines[startLine-1:endLine], "\n")
	idx := strings.Index(searchRegion, target)
	if idx >= 0 {
		return byteOffset + idx
	}
	return -1
}
```

**Step 2: Verify build**

Run: `go build ./...`
Expected: clean

---

### Task 7: Add tests for findChangeLines

**Files:**
- Create: `internal/ui/panels/fileview_test.go`

**Step 1: Write tests**

```go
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
	// Write marks every line.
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
	// Build a 100-line file with "target" at line 75.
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

	// Search near anchor 75 — should find it.
	pos := findNearAnchor(content, "target_string", 75)
	if pos < 0 {
		t.Fatal("expected to find target near anchor 75")
	}

	// Search near anchor 10 — too far, should miss.
	pos = findNearAnchor(content, "target_string", 10)
	if pos >= 0 {
		t.Error("expected to NOT find target near anchor 10 (50-line window)")
	}
}
```

**Step 2: Run tests**

Run: `go test ./internal/ui/panels/... -count=1 -v`
Expected: all pass

---

### Task 8: Verify Phase B

Run: `go build ./... && go vet ./... && go test ./... -count=1`
Expected: all pass

---

## Phase C: Integration (Agent Gamma)

> **Prerequisite:** Phase B complete (FileView component available).

### Task 9: Add new state fields to AppModel

**Files:**
- Modify: `internal/ui/app.go`

**Step 1: Add file viewer state fields**

After `shellExited bool` (line 33), add:

```go
diffFileView    *panels.FileView // cached file viewer for current diff
diffFilePath    string           // path of the cached file
diffNeedsCenter bool             // true when viewport should snap to edit
```

**Step 2: Verify build**

Run: `go build ./...`
Expected: clean (unused fields in a struct are fine)

---

### Task 10: Add mouse wheel scroll handler

**Files:**
- Modify: `internal/ui/app.go`

**Step 1: Extend the existing tea.MouseMsg handler**

Replace the current mouse handler (lines 148-158):

```go
case tea.MouseMsg:
    if msg.Action != tea.MouseActionPress || msg.Button != tea.MouseButtonLeft {
        return m, nil
    }
    shellTop := m.height - panels.ShellPaneH
    if msg.Y >= shellTop {
        m.shellFocused = true
    } else {
        m.shellFocused = false
    }
    return m, nil
```

with:

```go
case tea.MouseMsg:
    if msg.Action == tea.MouseActionPress && msg.Button == tea.MouseButtonLeft {
        shellTop := m.height - panels.ShellPaneH
        if msg.Y >= shellTop {
            m.shellFocused = true
        } else {
            m.shellFocused = false
        }
        return m, nil
    }
    // Mouse wheel scrolling for diffs tab.
    if !m.shellFocused && m.activeTab == panels.TabDiffs {
        switch msg.Button {
        case tea.MouseButtonWheelUp:
            if m.diffScroll > 0 {
                m.diffScroll--
            }
        case tea.MouseButtonWheelDown:
            m.diffScroll++
        }
    }
    return m, nil
```

**Step 2: Add Enter key re-center for diffs tab**

In the diffs tab key handling block (the `switch msg.String()` inside `if m.activeTab == panels.TabDiffs`), add a case after `"k", "up"`:

```go
case "enter":
    m.diffNeedsCenter = true
```

**Step 3: Update h/l navigation to set centering flag and manage cache**

In the existing diffs tab h/l handling block, replace:

```go
case "h", "left":
    if m.diffIdx > 0 {
        m.diffIdx--
        m.diffScroll = 0
    }
case "l", "right":
    if m.diffIdx < maxIdx {
        m.diffIdx++
    }
    m.diffScroll = 0
```

with:

```go
case "h", "left":
    if m.diffIdx > 0 {
        m.diffIdx--
        m.diffScroll = 0
        m.diffNeedsCenter = true
        m.diffFileView = nil // invalidate cache, let View rebuild
    }
case "l", "right":
    if m.diffIdx < maxIdx {
        m.diffIdx++
        m.diffScroll = 0
        m.diffNeedsCenter = true
        m.diffFileView = nil
    }
```

**Step 3: Verify build**

Run: `go build ./...`
Expected: clean

---

### Task 11: Rewrite renderDiffsTab to use file viewer

**Files:**
- Modify: `internal/ui/panels/diffs.go`

**Step 1: Replace the entire file**

```go
package panels

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/trentjhn/viridian/internal/diff"
	"github.com/trentjhn/viridian/internal/store"
	"github.com/trentjhn/viridian/internal/ui/styles"
)

type diffEvent struct {
	event    store.Event
	payloads []diff.DiffPayload
}

// RenderDiffsResult is returned by renderDiffsTab so the caller can
// update cached state (file viewer, scroll offset, centering flag).
type RenderDiffsResult struct {
	Output       string
	FileView     *FileView // cache this in AppModel for next frame
	ScrollOffset int       // actual scroll offset used (may differ from input)
}

// renderDiffsTab renders the full-file viewer with change highlighting.
// Falls back to unified diff hunk if the file can't be read.
// cached may be nil — a new FileView will be created and returned in the result.
// needsCenter triggers viewport centering on the edit's anchor line.
func renderDiffsTab(innerW, innerH int, events []store.Event, selectedIdx, scrollOffset int, cached *FileView, needsCenter bool) RenderDiffsResult {
	empty := RenderDiffsResult{Output: ""}
	if innerH < 1 {
		return empty
	}

	diffEvents := filterDiffEvents(events)
	if len(diffEvents) == 0 {
		return RenderDiffsResult{Output: emptyDiffsState(innerW, innerH)}
	}

	if selectedIdx < 0 {
		selectedIdx = 0
	}
	if selectedIdx >= len(diffEvents) {
		selectedIdx = len(diffEvents) - 1
	}

	de := diffEvents[selectedIdx]

	// Reserve 1 line for the bottom nav bar.
	bodyH := innerH - 1
	if bodyH < 1 {
		bodyH = 1
	}

	// Reuse cached FileView or create a new one.
	filePath := de.payloads[0].FilePath
	fv := cached
	if fv == nil {
		built := NewFileView(filePath, de.payloads)
		fv = &built
	}

	var body string
	anchorLine := de.payloads[0].AnchorLine
	toolType := de.event.ToolName

	if fv.Err != nil {
		body = renderDiffFallback(de, innerW, bodyH, scrollOffset)
		anchorLine = 0
	} else {
		// Center on the edit's anchor line when requested.
		if needsCenter && anchorLine > 0 {
			scrollOffset = anchorLine - bodyH/2
			if scrollOffset < 0 {
				scrollOffset = 0
			}
		}
		body = fv.Render(innerW, bodyH, scrollOffset)
	}

	nav := renderNavBar(innerW, selectedIdx, len(diffEvents), de, anchorLine, toolType)

	return RenderDiffsResult{
		Output:       lipgloss.JoinVertical(lipgloss.Left, body, nav),
		FileView:     fv,
		ScrollOffset: scrollOffset,
	}
}

func filterDiffEvents(events []store.Event) []diffEvent {
	var result []diffEvent
	for _, e := range events {
		payloads, err := diff.Extract(e)
		if err != nil || len(payloads) == 0 {
			continue
		}
		result = append(result, diffEvent{event: e, payloads: payloads})
	}
	return result
}

func emptyDiffsState(innerW, innerH int) string {
	if innerW < 1 {
		innerW = 1
	}
	if innerH < 1 {
		innerH = 1
	}
	return lipgloss.Place(
		innerW, innerH,
		lipgloss.Center, lipgloss.Center,
		styles.Dim.Render("no file edits yet in this session"),
	)
}

// renderDiffFallback renders the old-style unified diff hunk when the
// full file can't be read.
func renderDiffFallback(de diffEvent, width, height, scrollOffset int) string {
	header := styles.Dim.Render("(file view unavailable — showing diff)")

	var sections []string
	for i, p := range de.payloads {
		rendered := diff.Render(p, width)
		if rendered == "" {
			rendered = styles.Dim.Render("(no changes)")
		}
		if i > 0 {
			sep := styles.Dim.Render(strings.Repeat("─", width))
			sections = append(sections, sep)
		}
		sections = append(sections, rendered)
	}

	full := header + "\n\n" + strings.Join(sections, "\n")
	allLines := strings.Split(full, "\n")

	if scrollOffset > 0 {
		if scrollOffset >= len(allLines) {
			scrollOffset = len(allLines) - 1
		}
		if scrollOffset < 0 {
			scrollOffset = 0
		}
		allLines = allLines[scrollOffset:]
	}

	if len(allLines) > height {
		allLines = allLines[:height]
	}

	for len(allLines) < height {
		allLines = append(allLines, "")
	}

	return lipgloss.NewStyle().Width(width).Render(strings.Join(allLines, "\n"))
}

func renderNavBar(width, idx, total int, de diffEvent, anchorLine int, toolType string) string {
	filePath := de.payloads[0].FilePath
	dir := filepath.Dir(filePath)
	base := filepath.Base(filePath)
	relPath := filepath.Join(dir, base)

	leftArrow := styles.Dim.Render("◂")
	rightArrow := styles.Dim.Render("▸")
	if idx > 0 {
		leftArrow = styles.Primary.Render("◂")
	}
	if idx < total-1 {
		rightArrow = styles.Primary.Render("▸")
	}
	counter := fmt.Sprintf("%s %d / %d %s", leftArrow, idx+1, total, rightArrow)

	pathStr := styles.Dim.Render(relPath)

	var lineInfo string
	if anchorLine > 0 {
		lineInfo = styles.Dim.Render(fmt.Sprintf("L%d", anchorLine))
	}

	typeStr := styles.Dim.Render(toolType)

	parts := []string{counter, pathStr}
	if lineInfo != "" {
		parts = append(parts, lineInfo)
	}
	parts = append(parts, typeStr)

	nav := strings.Join(parts, "   ")

	navWidth := lipgloss.Width(nav)
	pad := (width - navWidth) / 2
	if pad < 0 {
		pad = 0
	}

	return strings.Repeat(" ", pad) + nav
}
```

**Step 2: Add new fields to State struct**

In `internal/ui/panels/layout.go`, add to the State struct (after `DiffScroll int`, line 36):

```go
DiffFileView    *FileView
DiffNeedsCenter bool
```

**Step 3: Update the call site in layout.go**

In `internal/ui/panels/layout.go`, the renderDiffsTab call (line 84) currently is:

```go
body = renderDiffsTab(contentW, innerH, state.Events, state.DiffIdx, state.DiffScroll)
```

Replace the entire `TabDiffs` case with:

```go
case TabDiffs:
    result := renderDiffsTab(contentW, innerH, state.Events, state.DiffIdx, state.DiffScroll, state.DiffFileView, state.DiffNeedsCenter)
    body = result.Output
    // Note: result.FileView and result.ScrollOffset are returned to the
    // caller via State — but State is read-only in Render. The caller
    // (app.go View) must handle caching by reading these from the result.
    // See Step 5 for how app.go wires this up.
```

Since `panels.Render` is a pure function (returns a string), it can't mutate state. Instead, we handle caching at the `app.go` level.

**Step 4: Restructure — move renderDiffsTab call to app.go Update**

Actually, the clean approach is to build the FileView in `app.go`'s Update (on navigation events) and pass the pre-built view through State. This avoids trying to return data from a render function.

In `app.go`, add a helper method:

```go
func (m *AppModel) ensureDiffFileView(events []store.Event) {
    diffEvents := panels.FilterDiffEvents(events)
    if len(diffEvents) == 0 || m.diffIdx >= len(diffEvents) {
        return
    }
    de := diffEvents[m.diffIdx]
    filePath := de.Payloads[0].FilePath
    if m.diffFileView != nil && m.diffFilePath == filePath {
        return // cache hit
    }
    fv := panels.NewFileView(filePath, de.Payloads)
    m.diffFileView = &fv
    m.diffFilePath = filePath
}
```

Call `m.ensureDiffFileView(m.events)` in View() before building State.

**Important:** This requires exporting `FilterDiffEvents` and the `DiffEvent` type from diffs.go — rename `filterDiffEvents` → `FilterDiffEvents` and `diffEvent` → `DiffEvent`, and add exported `Payloads` and `Event` fields. The executing agent should handle these renames.

**Step 5: Pass state from app.go View()**

In `internal/ui/app.go` View(), before the `panels.Render` call, add:

```go
m.ensureDiffFileView(m.events)
```

And add to the State literal (after `DiffScroll`):

```go
DiffFileView:    m.diffFileView,
DiffNeedsCenter: m.diffNeedsCenter,
```

After the `panels.Render` call, clear the centering flag:

```go
m.diffNeedsCenter = false
```

**Step 6: Simplify renderDiffsTab — remove caching logic**

Since caching is now handled in `app.go`, `renderDiffsTab` always receives a
pre-built `*FileView` (or nil for first frame). The function signature simplifies to:

```go
func renderDiffsTab(innerW, innerH int, events []store.Event, selectedIdx, scrollOffset int, fv *FileView, needsCenter bool) string
```

And the function returns a plain `string` (no `RenderDiffsResult`). The centering
math stays the same — if `needsCenter && anchorLine > 0`, compute the centered
scroll offset.

**Step 7: Verify build**

Run: `go build ./...`
Expected: clean

---

### Task 12: Verify Phase C

Run: `go build ./... && go vet ./... && go test ./... -count=1`
Expected: all pass

---

## Phase D: Verification + Review (Agent Delta)

> **Prerequisite:** Phases A, B, C all complete.

### Task 13: Run full test suite

Run: `go test ./... -count=1 -v`
Expected: all tests pass

Run: `go vet ./...`
Expected: clean

---

### Task 14: Build binary

Run: `go build -o ./vir .`
Expected: binary built

---

### Task 15: Manual smoke test checklist

Launch: `./vir watch` (or just `./vir`)

File viewer:
- [ ] Press `4` to switch to Diffs tab
- [ ] Full file displayed with syntax highlighting
- [ ] Line numbers in left gutter (dim)
- [ ] Changed lines have emerald `│` gutter marker
- [ ] Changed lines have subtle amber background tint
- [ ] `h`/`l` navigates between edits chronologically
- [ ] Viewport centers on the edit when navigating
- [ ] `j`/`k` scrolls freely within the file
- [ ] Mouse wheel scrolls within the file
- [ ] `Enter` re-centers viewport on current edit
- [ ] Nav bar shows `◂ 3 / 12 ▸  path/file.go  L84  Edit`
- [ ] Arrow indicators dim at first/last edit

Fallback:
- [ ] If file was deleted, shows `(file view unavailable — showing diff)` with hunk

Focus system (regression check):
- [ ] Ctrl+S toggles focus
- [ ] Double/rounded borders still work
- [ ] Shell pane still functional

---

### Task 16: Code review

Deploy **go-reviewer** agent to review:
- `hooks/pre_tool_use.py`
- `internal/diff/parse.go`
- `internal/ui/panels/fileview.go`
- `internal/ui/panels/diffs.go`
- `internal/ui/app.go`
- `internal/ui/styles/palette.go`
- `internal/ui/panels/layout.go`

Check for:
- Idiomatic Go patterns
- Error handling correctness
- ANSI escape correctness (24-bit color codes)
- Unused imports or variables
- Race conditions on file reads

---

### Task 17: Deslop pass

Run **deslop** skill across all modified files. Remove:
- "What" comments (keep only "why" comments)
- Unnecessary blank lines
- Over-verbose variable names
