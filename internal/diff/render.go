package diff

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/formatters"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/alecthomas/chroma/v2/styles"
	gotextdiff "github.com/hexops/gotextdiff"
	"github.com/hexops/gotextdiff/myers"
	"github.com/hexops/gotextdiff/span"
)

// Render produces a unified diff string with syntax highlighting.
// Width controls line wrapping. Returns a styled string ready for
// lipgloss rendering (ANSI escapes included).
func Render(payload DiffPayload, width int) string {
	edits := myers.ComputeEdits(span.URIFromPath(payload.FilePath), payload.Before, payload.After)
	unified := gotextdiff.ToUnified(
		"a/"+payload.FilePath,
		"b/"+payload.FilePath,
		payload.Before,
		edits,
	)

	diffText := fmt.Sprint(unified)
	if diffText == "" {
		return ""
	}

	diffText = truncateLines(diffText, width)
	return highlight(diffText, payload.Language)
}

func truncateLines(text string, width int) string {
	if width <= 0 {
		return text
	}
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		if len(line) > width {
			lines[i] = line[:width]
		}
	}
	return strings.Join(lines, "\n")
}

func highlight(diffText, language string) string {
	l := lexers.Get("diff")
	if l == nil {
		l = lexers.Fallback
	}
	l = chroma.Coalesce(l)

	f := formatters.Get("terminal16m")
	if f == nil {
		f = formatters.Fallback
	}

	s := styles.Get("monokai")
	if s == nil {
		s = styles.Fallback
	}

	it, err := l.Tokenise(nil, diffText)
	if err != nil {
		// On tokenize failure, return the raw diff text.
		return diffText
	}

	var buf bytes.Buffer
	if err := f.Format(&buf, s, it); err != nil {
		return diffText
	}

	return buf.String()
}
