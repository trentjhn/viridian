package panels

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/trentjhn/viridian/internal/diff"
	"github.com/trentjhn/viridian/internal/store"
	"github.com/trentjhn/viridian/internal/ui/styles"
)

// DiffEvent pairs a raw store event with its parsed diff payloads.
type DiffEvent struct {
	Event    store.Event
	Payloads []diff.DiffPayload
}

// FilterDiffEvents returns only events that contain edit payloads.
// If cwd is non-empty, only events with file paths under that directory are included.
func FilterDiffEvents(events []store.Event, cwd string) []DiffEvent {
	var result []DiffEvent
	for _, e := range events {
		payloads, err := diff.Extract(e)
		if err != nil || len(payloads) == 0 {
			continue
		}
		if cwd != "" && !isUnderCWD(payloads[0].FilePath, cwd) {
			continue
		}
		result = append(result, DiffEvent{Event: e, Payloads: payloads})
	}
	return result
}


// renderDiffsTab renders the full-file viewer with change highlighting.
// Falls back to unified diff hunk if the file can't be read.
// Centering is handled by app.go's applyCenterScroll — scrollOffset
// arrives pre-centered when needed.
func renderDiffsTab(innerW, innerH int, events []store.Event, selectedIdx, scrollOffset int, fv *FileView, cwd string) string {
	if innerH < 1 {
		return ""
	}

	diffEvents := FilterDiffEvents(events, cwd)
	if len(diffEvents) == 0 {
		return emptyDiffsState(innerW, innerH)
	}

	if selectedIdx < 0 {
		selectedIdx = 0
	}
	if selectedIdx >= len(diffEvents) {
		selectedIdx = len(diffEvents) - 1
	}

	de := diffEvents[selectedIdx]

	bodyH := innerH - 1
	if bodyH < 1 {
		bodyH = 1
	}

	anchorLine := de.Payloads[0].AnchorLine
	toolType := de.Event.ToolName

	var body string
	if fv == nil || fv.Err != nil {
		body = renderDiffFallback(de, innerW, bodyH, scrollOffset)
		anchorLine = 0
	} else {
		body = fv.Render(innerW, bodyH, scrollOffset)
	}

	nav := renderNavBar(innerW, selectedIdx, len(diffEvents), de, anchorLine, toolType)

	return lipgloss.JoinVertical(lipgloss.Left, body, nav)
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
func renderDiffFallback(de DiffEvent, width, height, scrollOffset int) string {
	header := styles.Dim.Render("(file view unavailable — showing diff)")

	var sections []string
	for i, p := range de.Payloads {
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

func renderNavBar(width, idx, total int, de DiffEvent, anchorLine int, toolType string) string {
	filePath := de.Payloads[0].FilePath

	leftArrow := styles.Dim.Render("◂")
	rightArrow := styles.Dim.Render("▸")
	if idx > 0 {
		leftArrow = styles.Amber.Render("◂")
	}
	if idx < total-1 {
		rightArrow = styles.Amber.Render("▸")
	}
	counter := leftArrow + " " + styles.Amber.Render(fmt.Sprintf("%d / %d", idx+1, total)) + " " + rightArrow

	pathStr := styles.Primary.Render(filePath)

	lavender := lipgloss.NewStyle().Foreground(lipgloss.Color(styles.ColorLavender))

	var lineInfo string
	if anchorLine > 0 {
		lineInfo = styles.Amber.Render(fmt.Sprintf("L%d", anchorLine))
	}

	typeStr := lavender.Render(toolType)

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
