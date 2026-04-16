package animation

import "github.com/charmbracelet/harmonica"

// Frame rate for the animation loop. 13 fps (~75ms per frame) is
// the rate GitHub Copilot CLI uses — higher rates cause flicker in
// some terminals (iTerm2, Windows Terminal, VS Code each behave
// differently). Do not raise this without testing in all three.
const FrameRate = 13

// newSlideSpring returns a spring tuned for the lizard's horizontal
// slide-in. Angular frequency 5.0 (responsive but not snappy),
// damping 0.7 (one tiny overshoot, then settles).
func newSlideSpring() harmonica.Spring {
	return harmonica.NewSpring(harmonica.FPS(FrameRate), 5.0, 0.7)
}

// newEyeSpring returns a spring tuned for the eye dilation.
// Slightly higher frequency and lower damping than the slide so
// the eye opens with a satisfying pop.
func newEyeSpring() harmonica.Spring {
	return harmonica.NewSpring(harmonica.FPS(FrameRate), 7.0, 0.5)
}
