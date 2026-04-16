// Package animation renders the Viridian startup animation.
//
// The animation has two surfaces: a fast WatchProfile shown on every
// `vir watch` invocation (~1.8s), and a longer IntroProfile used by
// `vir intro` and on first-run (~6s). Both share the same phase
// machine and renderer; only the per-phase durations differ.
package animation

import "strings"

// Role is a semantic color role assigned per character. The renderer
// maps roles to Lipgloss colors at draw time so themes can change
// without editing the art.
type Role int

const (
	RoleNone     Role = iota // whitespace, no color
	RoleOutline              // body silhouette: slashes, curves
	RoleBody                 // scale glyphs (sage when lit)
	RoleBodyDim              // scale glyphs before the wipe arrives
	RoleEye                  // amber eye glyph
	RoleTail                 // long tail underscores / dashes
	RoleTitle                // "viridian"
	RoleSubtitle             // "session intelligence"
)

// LizardArt is the static profile lizard. The renderer composites
// this onto the screen at a horizontal offset determined by the
// slide-in spring. Each rune's role is determined by glyphRole().
//
// Authoring note: tune the glyphs by running `vir intro` in iTerm2
// and Terminal.app. Any rune used here MUST be single-cell width
// (ASCII or BMP characters that monospace fonts render in one cell).
// Avoid emoji, CJK, and combining marks.
const LizardArt = `            ╭───╮
           ╱     ╲────────────────────────
          │  ◉    ◇◆◇◆◇◆◇◆◇◆◇◆◇◆◇◆◇──────────
           ╲─────◇◆◇◆◇◆◇◆◇◆◇◆◇◆◇◆◇──────────______
              ╲╱  ╲╱       ╲╱  ╲╱`

// LizardLines splits LizardArt into rows once at startup so the
// renderer doesn't re-split on every frame.
var LizardLines = strings.Split(LizardArt, "\n")

// LizardWidth is the maximum column width across all lines.
var LizardWidth = func() int {
	max := 0
	for _, line := range LizardLines {
		// Use rune count, not byte count — these are unicode glyphs.
		n := 0
		for range line {
			n++
		}
		if n > max {
			max = n
		}
	}
	return max
}()

// LizardVisualLeft and LizardVisualRight are the leftmost and rightmost
// non-whitespace column indices across all lines of LizardArt, 0-indexed
// within the art string. Used by the engine to center the lizard's
// *visual* bounding box instead of its raw bounding box — the art has
// asymmetric leading whitespace and a long trailing tail, so the two
// aren't the same and bounding-box centering reads right-shifted.
var LizardVisualLeft, LizardVisualRight = func() (int, int) {
	left, right := -1, -1
	for _, line := range LizardLines {
		col := 0
		for _, r := range line {
			if r != ' ' && r != '\t' {
				if left == -1 || col < left {
					left = col
				}
				if col > right {
					right = col
				}
			}
			col++
		}
	}
	if left == -1 {
		left, right = 0, 0
	}
	return left, right
}()

// glyphRole returns the semantic role for a single rune.
// This is the *only* place where art-character → color logic lives;
// changing the art automatically updates the coloring.
func glyphRole(r rune) Role {
	switch r {
	case '◉':
		return RoleEye
	case '◇', '◆':
		return RoleBody
	case '_', '‾', '─':
		return RoleTail
	case '╭', '╮', '╯', '╰', '╱', '╲', '│', '|', '/', '\\':
		return RoleOutline
	case ' ', '\t':
		return RoleNone
	default:
		return RoleOutline
	}
}
