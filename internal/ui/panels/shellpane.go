package panels

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/trentjhn/viridian/internal/ui/styles"
)

// hexToBGSGR converts a hex color like "#112920" to an SGR background
// parameter like "48;2;17;41;32" for use in ANSI escape sequences.
func hexToBGSGR(hex string) string {
	hex = strings.TrimPrefix(hex, "#")
	if len(hex) != 6 {
		return "49" // default bg
	}
	r, _ := strconv.ParseInt(hex[0:2], 16, 64)
	g, _ := strconv.ParseInt(hex[2:4], 16, 64)
	b, _ := strconv.ParseInt(hex[4:6], 16, 64)
	return fmt.Sprintf("48;2;%d;%d;%d", r, g, b)
}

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

	// Fix SGR resets in shell content — same pattern as fillBackground().
	// Claude Code (and other TUI apps) emit \x1b[0m which clears our panel
	// background. Replace resets so they re-apply the panel bg color.
	bgSGR := hexToBGSGR(bg)
	content = strings.ReplaceAll(content, "\x1b[0m", "\x1b[0;"+bgSGR+"m")
	content = strings.ReplaceAll(content, "\x1b[m", "\x1b[0;"+bgSGR+"m")
	content = strings.ReplaceAll(content, "\x1b[49m", "\x1b["+bgSGR+"m")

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
