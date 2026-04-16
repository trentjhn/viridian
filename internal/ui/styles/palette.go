// Package styles defines the Viridian color palette and base Lipgloss styles.
// Theme: Abronia alligator lizard — deep forest, emerald scales, amber eye.
package styles

import "github.com/charmbracelet/lipgloss"

// Palette — all hex values defined in session design doc (2026-04-11)
const (
	ColorBackground = "#0d2a1e" // Deep forest — almost black, green-tinted
	ColorPanel        = "#112920" // Slightly lighter for panel contrast
	ColorPanelFocused = "#152f24" // Focused pane — one step brighter than panel
	ColorChangeBG     = "#4d3414" // Amber highlight — changed lines in file viewer
	ColorPrimary      = "#95d5b2" // Sage mint — labels, active text
	ColorEmerald    = "#52b788" // Deeper green — borders
	ColorAmber      = "#f4a261" // Lizard eye — costs, alerts, warnings
	ColorLavender   = "#c9b1e8" // Secondary info, timestamps
	ColorText       = "#e0f2ea" // Soft mint-white
	ColorDim        = "#6b9e82" // Muted green — secondary labels
	ColorError      = "#f28b82" // Soft coral
)

// Base styles — reused across all panels
var (
	Base = lipgloss.NewStyle().
		Background(lipgloss.Color(ColorBackground)).
		Foreground(lipgloss.Color(ColorText))

	Primary = lipgloss.NewStyle().
		Foreground(lipgloss.Color(ColorPrimary))

	Amber = lipgloss.NewStyle().
		Foreground(lipgloss.Color(ColorAmber))

	Dim = lipgloss.NewStyle().
		Foreground(lipgloss.Color(ColorDim))

	Error = lipgloss.NewStyle().
		Foreground(lipgloss.Color(ColorError))

	Border = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(ColorEmerald))
)
