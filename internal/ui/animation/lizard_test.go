package animation

import "testing"

// The lizard must fit within an 80-column terminal with margin to
// spare for the slide-in offset. Tail underscores can technically
// extend the visible width past the art width during rendering;
// keep the static art under 60 cols so a 20-col slide path remains.
func TestLizardWidthFitsTerminal(t *testing.T) {
	const maxWidth = 60
	if LizardWidth > maxWidth {
		t.Errorf("LizardWidth = %d, want <= %d (must leave room for slide path in 80-col terminals)",
			LizardWidth, maxWidth)
	}
}

func TestLizardHeightReasonable(t *testing.T) {
	const maxHeight = 12
	if len(LizardLines) > maxHeight {
		t.Errorf("len(LizardLines) = %d, want <= %d", len(LizardLines), maxHeight)
	}
	if len(LizardLines) < 4 {
		t.Errorf("lizard art seems empty — got %d lines", len(LizardLines))
	}
}

// glyphRole must classify the eye glyph correctly — it's the
// climactic visual beat.
func TestEyeGlyphHasEyeRole(t *testing.T) {
	if got := glyphRole('◉'); got != RoleEye {
		t.Errorf("glyphRole('◉') = %v, want RoleEye", got)
	}
}

// Whitespace must not get a color.
func TestSpaceHasNoneRole(t *testing.T) {
	if got := glyphRole(' '); got != RoleNone {
		t.Errorf("glyphRole(' ') = %v, want RoleNone", got)
	}
}
