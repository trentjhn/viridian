package animation

import (
	"testing"
	"time"
)

func TestPhaseAtWatchProfile(t *testing.T) {
	p := WatchProfile

	tests := []struct {
		elapsed time.Duration
		want    Phase
	}{
		{0, PhaseSliding},
		{300 * time.Millisecond, PhaseSliding},
		{700 * time.Millisecond, PhaseScaleWipe},
		{1400 * time.Millisecond, PhaseEyeOpen},
		{1700 * time.Millisecond, PhaseTitleIn},
		{2000 * time.Millisecond, PhaseDone},
		{10 * time.Second, PhaseDone},
	}

	for _, tc := range tests {
		got, _ := p.PhaseAt(tc.elapsed)
		if got != tc.want {
			t.Errorf("WatchProfile.PhaseAt(%v) = %v, want %v",
				tc.elapsed, got, tc.want)
		}
	}
}

func TestPhaseAtIntroProfile(t *testing.T) {
	p := IntroProfile

	// IntroProfile must include phases that WatchProfile collapses.
	got, _ := p.PhaseAt(3 * time.Second)
	if got != PhaseEyeOpen && got != PhaseHold && got != PhaseBlink {
		t.Errorf("IntroProfile at 3s = %v, expected one of Hold/EyeOpen/Blink", got)
	}

	// Total duration is ~6s; just past should be Done.
	gotDone, _ := p.PhaseAt(7 * time.Second)
	if gotDone != PhaseDone {
		t.Errorf("IntroProfile at 7s = %v, want PhaseDone", gotDone)
	}
}

func TestPhaseAtReturnsPhaseElapsed(t *testing.T) {
	p := WatchProfile
	// 200ms into the Sliding phase (which starts at t=0).
	_, phaseElapsed := p.PhaseAt(200 * time.Millisecond)
	if phaseElapsed != 200*time.Millisecond {
		t.Errorf("phaseElapsed = %v, want 200ms", phaseElapsed)
	}
}

func TestTotalDurationMatchesSpec(t *testing.T) {
	if WatchProfile.Total() > 2*time.Second {
		t.Errorf("WatchProfile.Total() = %v, spec target ~1.8s, max 2.0s",
			WatchProfile.Total())
	}
	intro := IntroProfile.Total()
	if intro < 5*time.Second || intro > 7*time.Second {
		t.Errorf("IntroProfile.Total() = %v, spec target ~6s",
			intro)
	}
}
