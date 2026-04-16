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
	"github.com/charmbracelet/x/ansi"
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

	// Gutter takes gutterW digits + 3 chars (space + separator + space).
	gutterTotal := gutterW + 3
	codeW := width - gutterTotal
	if codeW < 1 {
		codeW = 1
	}

	// Amber highlight background for changed lines — visible, not subtle.
	bgOn := "\x1b[48;2;77;52;20m" // #4d3414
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
			code = ansi.Truncate(fv.Highlighted[i], codeW, "")
		}

		if isChanged {
			gutter := styles.Amber.Render(numStr) + " " + emeraldFG("│") + " "
			// Pad the code to full width so the amber background fills the line.
			padded := code + strings.Repeat(" ", max(0, codeW-lipgloss.Width(code)))
			line := bgOn + gutter + padded + bgOff
			rendered = append(rendered, line)
		} else {
			gutter := styles.Dim.Render(numStr) + "   "
			rendered = append(rendered, gutter+ansi.Truncate(code, codeW, ""))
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
// Tabs are expanded to 4 spaces so width calculations stay accurate.
func highlightFileLines(content, filePath string) []string {
	// Expand tabs before tokenising — Chroma preserves them and terminals
	// render them at variable widths, breaking our truncation math.
	content = strings.ReplaceAll(content, "\t", "    ")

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
