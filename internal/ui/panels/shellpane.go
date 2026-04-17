package panels

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/trentjhn/viridian/internal/ui/styles"
)

func renderShellPane(width, height int, content string, focused bool, exited bool, scrollOffset, totalLines int) string {
	if exited {
		innerH := height - 2
		innerW := width - 2
		if innerH < 1 {
			innerH = 1
		}
		if innerW < 1 {
			innerW = 1
		}
		msg := styles.Dim.Render("shell exited · ctrl+s to restart")
		exitedContent := lipgloss.Place(innerW, innerH, lipgloss.Center, lipgloss.Center, msg)
		return lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color(styles.ColorDim)).
			BorderBackground(lipgloss.Color(styles.ColorBackground)).
			Background(lipgloss.Color(styles.ColorPanel)).
			Width(innerW).
			Height(innerH).
			Render(exitedContent)
	}

	var border lipgloss.Border
	var borderColor string
	if focused {
		border = lipgloss.DoubleBorder()
		borderColor = styles.ColorEmerald
	} else {
		border = lipgloss.RoundedBorder()
		borderColor = styles.ColorDim
	}

	bg := styles.ColorPanel
	if focused {
		bg = styles.ColorPanelFocused
	}

	innerH := height - 2
	innerW := width - 2
	if innerH < 1 {
		innerH = 1
	}
	if innerW < 1 {
		innerW = 1
	}

	if scrollOffset > 0 {
		indicator := lipgloss.NewStyle().
			Foreground(lipgloss.Color(styles.ColorDim)).
			Background(lipgloss.Color(bg)).
			Render(fmt.Sprintf("  ↑ %d lines above · scroll down to return", scrollOffset))

		// Prepend indicator to content (replaces first line)
		lines := strings.Split(content, "\n")
		if len(lines) > 0 {
			lines[0] = indicator
			content = strings.Join(lines, "\n")
		}
	}

	return lipgloss.NewStyle().
		Border(border).
		BorderForeground(lipgloss.Color(borderColor)).
		BorderBackground(lipgloss.Color(styles.ColorBackground)).
		Background(lipgloss.Color(bg)).
		Width(innerW).
		Height(innerH).
		Render(content)
}
