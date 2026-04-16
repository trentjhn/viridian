package panels

import (
	"github.com/charmbracelet/lipgloss"
	"github.com/trentjhn/viridian/internal/ui/styles"
)

func renderShellPane(width, height int, content string, focused bool, exited bool) string {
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

	return lipgloss.NewStyle().
		Border(border).
		BorderForeground(lipgloss.Color(borderColor)).
		BorderBackground(lipgloss.Color(styles.ColorBackground)).
		Background(lipgloss.Color(bg)).
		Width(innerW).
		Height(innerH).
		Render(content)
}
