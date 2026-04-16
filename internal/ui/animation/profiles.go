package animation

import "time"

// Phase enumerates the discrete beats of the animation. Both
// profiles step through these in order; profiles with a zero
// duration for a given phase simply skip it.
type Phase int

const (
	PhaseSliding   Phase = iota // lizard slides in from the right
	PhaseScaleWipe              // sage wipe sweeps left to right across the body
	PhaseHold                   // anticipation beat (intro only)
	PhaseEyeOpen                // amber eye dilates open
	PhaseBlink                  // single blink (intro only)
	PhaseTitleIn                // "viridian" materializes
	PhaseSubtitleIn             // "session intelligence" fades in (intro only)
	PhaseDisplay                // hold the completed scene before exiting
	PhaseDone                   // animation complete
)

// Profile holds per-phase durations. A zero value for a phase means
// "skip it entirely." The phases run in declaration order.
type Profile struct {
	Sliding    time.Duration
	ScaleWipe  time.Duration
	Hold       time.Duration
	EyeOpen    time.Duration
	Blink      time.Duration
	TitleIn    time.Duration
	SubtitleIn time.Duration
	Display    time.Duration
}

// Total returns the sum of all phase durations.
func (p Profile) Total() time.Duration {
	return p.Sliding + p.ScaleWipe + p.Hold + p.EyeOpen +
		p.Blink + p.TitleIn + p.SubtitleIn + p.Display
}

// PhaseAt reports the active phase at a given elapsed offset, plus
// how far into that phase we are. Phases with zero duration are
// skipped. After the total duration, returns PhaseDone with an
// elapsed of 0.
func (p Profile) PhaseAt(elapsed time.Duration) (Phase, time.Duration) {
	phases := []struct {
		phase Phase
		dur   time.Duration
	}{
		{PhaseSliding, p.Sliding},
		{PhaseScaleWipe, p.ScaleWipe},
		{PhaseHold, p.Hold},
		{PhaseEyeOpen, p.EyeOpen},
		{PhaseBlink, p.Blink},
		{PhaseTitleIn, p.TitleIn},
		{PhaseSubtitleIn, p.SubtitleIn},
		{PhaseDisplay, p.Display},
	}

	cursor := time.Duration(0)
	for _, ph := range phases {
		if ph.dur == 0 {
			continue
		}
		next := cursor + ph.dur
		if elapsed < next {
			return ph.phase, elapsed - cursor
		}
		cursor = next
	}
	return PhaseDone, 0
}

// WatchProfile is the daily-driver budget — fast and lean.
// Skips Hold, Blink, and SubtitleIn. Total ~1.8s.
var WatchProfile = Profile{
	Sliding:   600 * time.Millisecond,
	ScaleWipe: 700 * time.Millisecond,
	EyeOpen:   300 * time.Millisecond,
	TitleIn:   200 * time.Millisecond,
}

// IntroProfile is the showcase budget — full sequence with all
// dramatic beats. Used by `vir intro` and on first run of `vir
// watch`. Total ~7.7s.
var IntroProfile = Profile{
	Sliding:    1200 * time.Millisecond,
	ScaleWipe:  1300 * time.Millisecond,
	Hold:       500 * time.Millisecond,
	EyeOpen:    400 * time.Millisecond,
	Blink:      600 * time.Millisecond,
	TitleIn:    1000 * time.Millisecond,
	SubtitleIn: 1000 * time.Millisecond,
	Display:    700 * time.Millisecond,
}
