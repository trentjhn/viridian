package animation

import (
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/trentjhn/viridian/internal/ui/styles"
)

// title and subtitle are the text labels rendered below the lizard.
const (
	titleText    = "v i r i d i a n"
	subtitleText = "session intelligence"
)

// canvasWidth is the fixed render width. Larger than LizardWidth
// to leave room for the slide-in path on the right side.
const canvasWidth = 78

// canvasHeight is the fixed render height. Big enough for the
// lizard plus title plus subtitle plus padding.
const canvasHeight = 14

// cell is one character on the render grid.
type cell struct {
	r    rune
	role Role
}

// Render returns the string for one frame of the animation.
// `lizardX` is the spring-driven horizontal offset of the lizard's
// leftmost column. `eyeDilation` is in [0, 1] — 0 means closed,
// 1 means fully open.
func Render(p Profile, elapsed time.Duration, lizardX int, eyeDilation float64) string {
	phase, phaseElapsed := p.PhaseAt(elapsed)

	grid := newCanvas()

	// Layer 1: lizard (always present once we're past Hidden).
	if phase < PhaseDone {
		drawLizard(grid, lizardX, phase, phaseElapsed, p, eyeDilation)
	} else {
		// On Done, draw the lizard fully lit so the final hand-off
		// frame is consistent with the last animated frame.
		drawLizard(grid, lizardX, PhaseSubtitleIn, p.SubtitleIn, p, 1.0)
	}

	// Layer 2: title (visible from PhaseTitleIn onward).
	if phase >= PhaseTitleIn {
		titleProgress := 1.0
		if phase == PhaseTitleIn && p.TitleIn > 0 {
			titleProgress = float64(phaseElapsed) / float64(p.TitleIn)
		}
		drawTitle(grid, titleProgress)
	}

	// Layer 3: subtitle (visible from PhaseSubtitleIn onward).
	if phase >= PhaseSubtitleIn && p.SubtitleIn > 0 {
		subProgress := 1.0
		if phase == PhaseSubtitleIn {
			subProgress = float64(phaseElapsed) / float64(p.SubtitleIn)
		}
		drawSubtitle(grid, subProgress)
	}

	return renderGrid(grid)
}

func newCanvas() [][]cell {
	grid := make([][]cell, canvasHeight)
	for i := range grid {
		grid[i] = make([]cell, canvasWidth)
		for j := range grid[i] {
			grid[i][j] = cell{r: ' ', role: RoleNone}
		}
	}
	return grid
}

// drawLizard composites the lizard art onto the grid at the given
// horizontal offset. Body cells beyond the wipe boundary are
// downgraded from RoleBody to RoleBodyDim. The eye is rendered as
// a closed line (colored as outline, NOT amber) until dilation
// crosses 0.5, then snaps to the open amber glyph. This reserves
// amber for the climactic open beat — closed-eye amber would
// dilute the visual payoff.
func drawLizard(grid [][]cell, offsetX int, phase Phase, phaseElapsed time.Duration, p Profile, eyeDilation float64) {
	const startRow = 2 // top padding for the lizard

	wipeBoundary := canvasWidth // default: fully lit
	if phase == PhaseScaleWipe && p.ScaleWipe > 0 {
		wipeProgress := float64(phaseElapsed) / float64(p.ScaleWipe)
		wipeBoundary = offsetX + int(float64(LizardWidth)*wipeProgress)
	} else if phase < PhaseScaleWipe {
		wipeBoundary = offsetX // nothing lit yet
	}

	for lineIdx, line := range LizardLines {
		row := startRow + lineIdx
		if row >= canvasHeight {
			break
		}
		col := offsetX
		for _, ch := range line {
			if col < 0 || col >= canvasWidth {
				col++
				continue
			}
			role := glyphRole(ch)

			// Body cells dim until the wipe arrives.
			if role == RoleBody && col >= wipeBoundary {
				role = RoleBodyDim
			}

			// Eye visibility depends on dilation. Below 0.5 the
			// eye is a closed line rendered with the outline
			// color (emerald) — amber is held in reserve for the
			// open glyph so the transition reads as a real beat.
			if role == RoleEye {
				if eyeDilation < 0.5 {
					grid[row][col] = cell{r: '─', role: RoleOutline}
					col++
					continue
				}
			}

			grid[row][col] = cell{r: ch, role: role}
			col++
		}
	}
}

// drawTitle places the title text on the grid, revealing characters
// progressively based on `progress` (0 → 1).
func drawTitle(grid [][]cell, progress float64) {
	const row = 9
	if row >= canvasHeight {
		return
	}
	startCol := (canvasWidth - len(titleText)) / 2
	visible := int(float64(len(titleText)) * progress)
	for i, ch := range titleText {
		if i >= visible {
			break
		}
		col := startCol + i
		if col >= 0 && col < canvasWidth {
			grid[row][col] = cell{r: ch, role: RoleTitle}
		}
	}
}

// drawSubtitle places the subtitle text on the grid. Progressive
// reveal is left-to-right, same as the title.
func drawSubtitle(grid [][]cell, progress float64) {
	const row = 11
	if row >= canvasHeight {
		return
	}
	startCol := (canvasWidth - len(subtitleText)) / 2
	visible := int(float64(len(subtitleText)) * progress)
	for i, ch := range subtitleText {
		if i >= visible {
			break
		}
		col := startCol + i
		if col >= 0 && col < canvasWidth {
			grid[row][col] = cell{r: ch, role: RoleSubtitle}
		}
	}
}

// renderGrid walks the grid row by row, grouping consecutive cells
// with the same role into Lipgloss-styled segments. This minimizes
// ANSI escape sequences in the output, which reduces flicker.
func renderGrid(grid [][]cell) string {
	var b strings.Builder
	for _, row := range grid {
		var (
			segStart = 0
			segRole  = row[0].role
		)
		for i := 1; i <= len(row); i++ {
			if i == len(row) || row[i].role != segRole {
				// Flush the segment [segStart, i).
				var runes []rune
				for j := segStart; j < i; j++ {
					runes = append(runes, row[j].r)
				}
				b.WriteString(styleFor(segRole).Render(string(runes)))
				if i < len(row) {
					segStart = i
					segRole = row[i].role
				}
			}
		}
		b.WriteByte('\n')
	}
	return b.String()
}

// styleFor maps a role to the Lipgloss style that renders it.
// Reuse the palette already defined in internal/ui/styles.
func styleFor(role Role) lipgloss.Style {
	switch role {
	case RoleEye:
		return lipgloss.NewStyle().Foreground(lipgloss.Color(styles.ColorAmber)).Bold(true)
	case RoleBody:
		return lipgloss.NewStyle().Foreground(lipgloss.Color(styles.ColorPrimary))
	case RoleBodyDim:
		return lipgloss.NewStyle().Foreground(lipgloss.Color(styles.ColorDim))
	case RoleOutline:
		return lipgloss.NewStyle().Foreground(lipgloss.Color(styles.ColorEmerald))
	case RoleTail:
		return lipgloss.NewStyle().Foreground(lipgloss.Color(styles.ColorEmerald))
	case RoleTitle:
		return lipgloss.NewStyle().Foreground(lipgloss.Color(styles.ColorPrimary)).Bold(true)
	case RoleSubtitle:
		return lipgloss.NewStyle().Foreground(lipgloss.Color(styles.ColorDim))
	default:
		return lipgloss.NewStyle()
	}
}
