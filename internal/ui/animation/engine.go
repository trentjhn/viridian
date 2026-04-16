package animation

import (
	"math"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/harmonica"
	"github.com/charmbracelet/lipgloss"
	"github.com/trentjhn/viridian/internal/ui/styles"
)

// frameMsg is sent on every animation tick.
type frameMsg time.Time

// frameInterval is derived from FrameRate to give consistent
// 75ms-per-tick scheduling.
var frameInterval = time.Second / FrameRate

// tickCmd schedules the next frame.
func tickCmd() tea.Cmd {
	return tea.Tick(frameInterval, func(t time.Time) tea.Msg {
		return frameMsg(t)
	})
}

// Engine is the BubbleTea Model for the startup animation. It
// holds spring state, elapsed time, and the active profile.
type Engine struct {
	profile     Profile
	width       int
	height      int
	startedAt   time.Time
	elapsed     time.Duration
	slideSpring harmonica.Spring
	slideX      float64 // current x of lizard's leftmost column
	slideVel    float64
	targetX     float64 // resting x — centers the lizard horizontally
	eyeSpring   harmonica.Spring
	eyeRadius   float64
	eyeVel      float64
	done        bool
}

// NewEngine creates an animation engine for the given profile.
// Width and height are the terminal dimensions used to center
// the rendered art.
func NewEngine(profile Profile, width, height int) Engine {
	// Slide starts fully offscreen-right (lizard's leftmost column
	// at canvasWidth means even the first character is past the
	// visible area). It targets a column that centers the lizard's
	// *visual* bounding box inside the canvas — not its raw line-length
	// bounding box. The art has asymmetric leading whitespace and a
	// long trailing tail; centering on raw width reads right-shifted.
	startX := float64(canvasWidth)
	visualW := LizardVisualRight - LizardVisualLeft + 1
	targetX := float64((canvasWidth-visualW)/2 - LizardVisualLeft)
	return Engine{
		profile:     profile,
		width:       width,
		height:      height,
		slideSpring: newSlideSpring(),
		slideX:      startX,
		slideVel:    0,
		targetX:     targetX,
		eyeSpring:   newEyeSpring(),
		eyeRadius:   0,
		eyeVel:      0,
	}
}

// Done reports whether the animation has finished or been skipped.
func (e Engine) Done() bool { return e.done }

// Init kicks off the first tick. There's no separate "start"
// message — startedAt is initialized lazily on the first frame
// using the tick's own timestamp, which is more accurate than a
// time.Now() call from Init.
func (e Engine) Init() tea.Cmd {
	return tickCmd()
}

// Update handles tea messages. The animation completes when the
// profile's total duration has elapsed, when any key is pressed,
// or on a Ctrl+C / window close.
func (e Engine) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch m := msg.(type) {
	case tea.WindowSizeMsg:
		e.width = m.Width
		e.height = m.Height
		return e, nil

	case tea.KeyMsg:
		// Any key skips the animation entirely.
		e.done = true
		return e, tea.Quit

	case frameMsg:
		if e.startedAt.IsZero() {
			e.startedAt = time.Time(m)
		}
		e.elapsed = time.Since(e.startedAt)

		// Advance the slide spring toward its centered rest
		// position. The spring overshoots once and settles, which
		// is what makes the entrance feel alive instead of
		// stepped.
		e.slideX, e.slideVel = e.slideSpring.Update(e.slideX, e.slideVel, e.targetX)

		// Advance the eye spring. Capture phaseElapsed once so we
		// can branch on the blink without re-calling PhaseAt.
		phase, phaseElapsed := e.profile.PhaseAt(e.elapsed)
		eyeTarget := 0.0
		switch phase {
		case PhaseEyeOpen, PhaseTitleIn, PhaseSubtitleIn, PhaseDisplay:
			eyeTarget = 1.0
		case PhaseBlink:
			// First half of the blink: target closed (0).
			// Second half: target open (1). The spring smooths
			// the transition so it reads as a real eyelid.
			if phaseElapsed > e.profile.Blink/2 {
				eyeTarget = 1.0
			} else {
				eyeTarget = 0.0
			}
		}
		e.eyeRadius, e.eyeVel = e.eyeSpring.Update(e.eyeRadius, e.eyeVel, eyeTarget)

		if e.elapsed >= e.profile.Total() {
			e.done = true
			return e, tea.Quit
		}
		return e, tickCmd()
	}
	return e, nil
}

// View renders the current frame, centered in the terminal.
func (e Engine) View() string {
	lizardX := int(math.Round(e.slideX))
	frame := Render(e.profile, e.elapsed, lizardX, e.eyeRadius)
	rendered := lipgloss.NewStyle().
		Width(e.width).
		Height(e.height).
		Align(lipgloss.Center, lipgloss.Center).
		Background(lipgloss.Color(styles.ColorBackground)).
		Render(frame)
	// Force forest-green background across every SGR reset so the
	// terminal/IDE background never bleeds through.
	rendered = strings.ReplaceAll(rendered, "\x1b[0m", "\x1b[0;48;2;13;42;30m")
	rendered = strings.ReplaceAll(rendered, "\x1b[m", "\x1b[0;48;2;13;42;30m")
	rendered = strings.ReplaceAll(rendered, "\x1b[49m", "\x1b[48;2;13;42;30m")
	return rendered
}
