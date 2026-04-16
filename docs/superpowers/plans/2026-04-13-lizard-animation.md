# Lizard Animation Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Replace the current 22-frame hand-drawn lizard animation with a procedurally-rendered, spring-physics-driven animation that has two surfaces: a fast `~1.8s` daily-driver shown on `vir watch`, and a `~6s` showcase shown on the new `vir intro` command (and on first run of `vir watch`).

**Architecture:** One static lizard art string. One phase machine. One renderer. Two `Profile` configs (daily / showcase) parameterize timing. Spring physics via `harmonica` drive the slide-in and eye dilation. Color is determined per-rune by a glyph→role map. The animation lives entirely in `internal/ui/animation/` and the rest of the app does not change beyond `cmd/watch.go` picking a profile.

**Tech Stack:** Go 1.26, BubbleTea v1.3, Lipgloss v1.1, harmonica (new dependency), modernc.org/sqlite (already present).

**Spec reference:** `docs/superpowers/specs/2026-04-13-lizard-animation-design.md` — read this first.

**Priority context:** This is polish work. The Viridian core feature is the live TUI (Activity panel, Stats panel, hooks pipeline). Do not let animation work consume implementation time that should go to core panels. Each task should be self-contained — do not refactor anything outside `internal/ui/animation/`, `internal/store/firstrun.go`, `cmd/watch.go`, and `cmd/intro.go`.

---

## File structure

**Created:**
- `internal/ui/animation/lizard.go` — static lizard art constant + glyph→role mapping
- `internal/ui/animation/profiles.go` — `Profile` struct, `Phase` enum, `PhaseAt()` function, `WatchProfile`, `IntroProfile`
- `internal/ui/animation/spring.go` — thin wrappers around `harmonica.Spring` for slide-in and eye dilation
- `internal/ui/animation/render.go` — pure function: `(profile, elapsed, lizardX, eyeRadius) → string`
- `internal/ui/animation/engine.go` — BubbleTea `Model` that owns spring state + elapsed time + calls `render`
- `internal/ui/animation/profiles_test.go` — table tests for `PhaseAt()`
- `internal/ui/animation/lizard_test.go` — width/height bound assertions
- `internal/store/firstrun.go` — `IsFirstRun()` and `MarkFirstRunComplete()`
- `internal/store/firstrun_test.go` — temp-dir based test
- `cmd/intro.go` — new Cobra subcommand

**Modified:**
- `cmd/watch.go` — uses new animation package, picks profile based on first-run marker
- `go.mod`, `go.sum` — adds `github.com/charmbracelet/harmonica`

**Deleted:**
- `internal/ui/animation.go` — old hand-drawn 22-frame animation (entire file)

**Untouched:** Everything in `internal/store/` other than the new `firstrun.go`. Everything in `internal/ui/` other than the animation package and the deleted file. Everything in `internal/ui/panels/`. `cmd/root.go` only gets one new line (registering `intro`).

---

## Task 1: Add harmonica dependency and delete the old animation file

**Files:**
- Modify: `go.mod`, `go.sum`
- Delete: `internal/ui/animation.go`

- [ ] **Step 1: Add harmonica to go.mod**

Run from the repo root:
```bash
cd /Users/t-rawww/Projects/viridian
go get github.com/charmbracelet/harmonica@latest
```

Expected: `go: added github.com/charmbracelet/harmonica vX.Y.Z` and `go.mod` / `go.sum` updated.

- [ ] **Step 2: Verify the import resolves**

```bash
go list github.com/charmbracelet/harmonica
```

Expected: prints `github.com/charmbracelet/harmonica` with no error.

- [ ] **Step 3: Delete the old animation file**

```bash
rm /Users/t-rawww/Projects/viridian/internal/ui/animation.go
```

This file (~280 lines of hand-drawn frames) is being fully replaced by the new package. Note: `cmd/watch.go` currently imports symbols from this file (`NewAnimationModel`, `AnimationModel`); the build will break at this step. That's expected — Task 8 wires in the replacement. We delete now so no stale code lingers.

- [ ] **Step 4: Verify the build is now broken in the expected place**

```bash
go build ./... 2>&1 | head -20
```

Expected: errors mentioning `cmd/watch.go` cannot find `ui.NewAnimationModel` (or similar). This confirms the deletion is the only thing that broke. Do **not** try to fix this now — it gets fixed in Task 8.

- [ ] **Step 5: Commit**

```bash
git add go.mod go.sum
git rm internal/ui/animation.go
git commit -m "chore(animation): add harmonica dep, remove old frame-based animation

Prepares for the procedural animation rewrite. The build will
remain broken until Task 8 wires in the replacement engine."
```

---

## Task 2: Create the lizard art and glyph→role mapping

**Files:**
- Create: `internal/ui/animation/lizard.go`
- Create: `internal/ui/animation/lizard_test.go`

- [ ] **Step 1: Create the package directory and write `lizard.go`**

```bash
mkdir -p /Users/t-rawww/Projects/viridian/internal/ui/animation
```

Create `internal/ui/animation/lizard.go` with this exact content:

```go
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
const LizardArt = `              ╭──────╮
            ╱        ╲────────────╮
           ╱   ◉                   ╰────────────╮
          ╱  ◇◆◇◆◇◆◇◆◇◆◇◆◇◆◇◆◇◆◇    ╰─────────────╮
          ╲  ◇◆◇◆◇◆◇◆◇◆◇◆◇◆◇◆◇◆◇    ╭────────────────_____
            ╲╱  ╲╱        ╲╱  ╲╱╯`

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
```

A few things to know if you're new to Go:
- `Package animation renders ...` is a *package doc comment*. It must immediately precede `package animation` with no blank line between, and `go doc` will display it.
- The `var LizardWidth = func() int { ... }()` pattern is an immediately-invoked function — it computes a value at package init. We do this so width is computed once, not every render.
- `for range line` iterates by rune (unicode code point), not byte. Important for unicode-heavy strings.

- [ ] **Step 2: Write the bound test**

Create `internal/ui/animation/lizard_test.go`:

```go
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
```

- [ ] **Step 3: Run the tests**

```bash
cd /Users/t-rawww/Projects/viridian
go test ./internal/ui/animation/ -v
```

Expected: all four tests PASS. If `TestLizardWidthFitsTerminal` fails, the art was authored too wide — trim a few columns from the body or tail.

- [ ] **Step 4: Commit**

```bash
git add internal/ui/animation/lizard.go internal/ui/animation/lizard_test.go
git commit -m "feat(animation): add lizard art and glyph-role mapping

Single static lizard string with per-rune role classification.
Roles drive coloring at render time, so changing the art
automatically updates colors without a parallel grid."
```

---

## Task 3: Phase machine and timing profiles

**Files:**
- Create: `internal/ui/animation/profiles.go`
- Create: `internal/ui/animation/profiles_test.go`

- [ ] **Step 1: Write the failing test first**

Create `internal/ui/animation/profiles_test.go`:

```go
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
```

- [ ] **Step 2: Run the tests to verify they fail**

```bash
go test ./internal/ui/animation/ -run TestPhase -v
```

Expected: compilation error — `Profile`, `Phase`, `WatchProfile`, etc. undefined. This is correct. If anything else fails, stop and investigate.

- [ ] **Step 3: Create `profiles.go`**

```go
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
}

// Total returns the sum of all phase durations.
func (p Profile) Total() time.Duration {
	return p.Sliding + p.ScaleWipe + p.Hold + p.EyeOpen +
		p.Blink + p.TitleIn + p.SubtitleIn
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
// watch`. Total ~6.0s.
var IntroProfile = Profile{
	Sliding:    1200 * time.Millisecond,
	ScaleWipe:  1300 * time.Millisecond,
	Hold:       500 * time.Millisecond,
	EyeOpen:    400 * time.Millisecond,
	Blink:      600 * time.Millisecond,
	TitleIn:    1000 * time.Millisecond,
	SubtitleIn: 1000 * time.Millisecond,
}
```

- [ ] **Step 4: Run the tests — they should now pass**

```bash
go test ./internal/ui/animation/ -run TestPhase -v
go test ./internal/ui/animation/ -run TestTotalDuration -v
```

Expected: all PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/ui/animation/profiles.go internal/ui/animation/profiles_test.go
git commit -m "feat(animation): add phase machine and timing profiles

WatchProfile (~1.8s) for daily startup, IntroProfile (~6s) for
the showcase command and first-run experience. Phases with zero
duration are skipped, so both profiles share one phase machine."
```

---

## Task 4: Spring physics wrappers

**Files:**
- Create: `internal/ui/animation/spring.go`

This is a thin, untested wrapper. Springs are physics objects — easier to validate visually in the smoke test (Task 10) than to unit-test in isolation.

- [ ] **Step 1: Create `spring.go`**

```go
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
```

- [ ] **Step 2: Verify it compiles**

```bash
go build ./internal/ui/animation/
```

Expected: no output, no error.

- [ ] **Step 3: Commit**

```bash
git add internal/ui/animation/spring.go
git commit -m "feat(animation): add harmonica spring wrappers

Tuned springs for slide-in (responsive, mild overshoot) and eye
dilation (snappier, larger overshoot for the pop)."
```

---

## Task 5: Renderer

**Files:**
- Create: `internal/ui/animation/render.go`

This is the largest file in the package — roughly 150 lines. It's a pure function: given the profile, elapsed time, lizard X position, and eye dilation, return a string ready to print. No mutation, no I/O.

The renderer is hard to unit test because the output is visual. We rely on the Task 10 smoke test to validate it.

- [ ] **Step 1: Create `render.go`**

```go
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
```

A few things to know:
- The grid is allocated fresh every frame. This is *deliberately* simple — premature optimization here is YAGNI. At 13 fps with a 78×14 grid, that's ~14k cells/sec, which is nothing.
- `renderGrid` groups consecutive same-role cells before applying styles. This is the same trick GitHub Copilot CLI uses to minimize ANSI escape sequences and reduce flicker.
- `styleFor` references the existing palette in `internal/ui/styles/palette.go` — we are not introducing new colors.

- [ ] **Step 2: Verify it compiles**

```bash
go build ./internal/ui/animation/
```

Expected: no output. If you see import errors for `styles`, double-check the import path matches the existing package: `github.com/trentjhn/viridian/internal/ui/styles`.

- [ ] **Step 3: Commit**

```bash
git add internal/ui/animation/render.go
git commit -m "feat(animation): add procedural renderer

Pure function that takes (profile, elapsed, x, eyeDilation) and
returns the styled frame string. Uses a cell grid with per-role
coloring and groups consecutive same-role cells into single
Lipgloss segments to minimize ANSI escape overhead."
```

---

## Task 6: BubbleTea engine

**Files:**
- Create: `internal/ui/animation/engine.go`

This is the BubbleTea `Model` that wires everything together. It owns the spring state, elapsed time, and produces frames on each tick.

- [ ] **Step 1: Create `engine.go`**

```go
package animation

import (
	"math"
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
	// visible area). It targets a column that horizontally
	// centers the lizard inside the canvas, matching the centered
	// title and subtitle below it.
	startX := float64(canvasWidth)
	targetX := float64((canvasWidth - LizardWidth) / 2)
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
		case PhaseEyeOpen, PhaseTitleIn, PhaseSubtitleIn:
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
	return lipgloss.NewStyle().
		Width(e.width).
		Height(e.height).
		Align(lipgloss.Center, lipgloss.Center).
		Background(lipgloss.Color(styles.ColorBackground)).
		Render(frame)
}
```

- [ ] **Step 2: Verify it compiles**

```bash
go build ./internal/ui/animation/
```

Expected: no output. If you see "imported and not used: math" or similar, remove unused imports — these can creep in during edits.

- [ ] **Step 3: Commit**

```bash
git add internal/ui/animation/engine.go
git commit -m "feat(animation): add BubbleTea engine

Owns spring state, elapsed time, and the active profile. Steps
the slide and eye springs each tick. Quits on completion or any
keypress."
```

---

## Task 7: First-run detection helper

**Files:**
- Create: `internal/store/firstrun.go`
- Create: `internal/store/firstrun_test.go`

- [ ] **Step 1: Write the failing test first**

Create `internal/store/firstrun_test.go`:

```go
package store

import (
	"path/filepath"
	"testing"
)

func TestIsFirstRunTrueWhenMarkerAbsent(t *testing.T) {
	dir := t.TempDir()
	marker := filepath.Join(dir, ".first_run_complete")

	got, err := isFirstRunAt(marker)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !got {
		t.Errorf("isFirstRunAt with no marker = false, want true")
	}
}

func TestMarkFirstRunCompleteCreatesMarker(t *testing.T) {
	dir := t.TempDir()
	marker := filepath.Join(dir, ".first_run_complete")

	if err := markFirstRunCompleteAt(marker); err != nil {
		t.Fatalf("markFirstRunCompleteAt: %v", err)
	}

	got, err := isFirstRunAt(marker)
	if err != nil {
		t.Fatalf("isFirstRunAt: %v", err)
	}
	if got {
		t.Errorf("after marking, isFirstRunAt = true, want false")
	}
}

func TestIsFirstRunIsIdempotent(t *testing.T) {
	dir := t.TempDir()
	marker := filepath.Join(dir, ".first_run_complete")

	if err := markFirstRunCompleteAt(marker); err != nil {
		t.Fatalf("first mark: %v", err)
	}
	// Marking twice must not error — `vir watch` may crash and
	// retry, and we don't want that to fail.
	if err := markFirstRunCompleteAt(marker); err != nil {
		t.Fatalf("second mark: %v", err)
	}
}
```

- [ ] **Step 2: Run the test to verify it fails**

```bash
cd /Users/t-rawww/Projects/viridian
go test ./internal/store/ -run TestIsFirstRun -v
```

Expected: compile error — `isFirstRunAt` and `markFirstRunCompleteAt` undefined. Correct.

- [ ] **Step 3: Create `firstrun.go`**

```go
package store

import (
	"errors"
	"os"
	"path/filepath"
)

// firstRunMarker is the filename whose presence indicates that
// the user has run `vir watch` at least once. We use a marker
// file rather than a config flag so it survives `rm -rf
// ~/.config/...` without requiring user intervention.
const firstRunMarker = ".first_run_complete"

// IsFirstRun reports whether this is the first invocation of
// `vir watch` on this machine. Errors (permission, etc.) are
// reported as a non-first-run so we never block startup on a
// filesystem hiccup — degrading gracefully matters more than
// always showing the showcase.
func IsFirstRun() bool {
	path, err := markerPath()
	if err != nil {
		return false
	}
	first, err := isFirstRunAt(path)
	if err != nil {
		return false
	}
	return first
}

// MarkFirstRunComplete records that the first-run experience has
// been shown. Called by `vir watch` after the animation completes.
func MarkFirstRunComplete() error {
	path, err := markerPath()
	if err != nil {
		return err
	}
	return markFirstRunCompleteAt(path)
}

// markerPath returns the marker location, derived from the same
// data directory as session.db. Reusing DBPath() is intentional —
// it keeps the data-dir layout in one place.
func markerPath() (string, error) {
	dbPath, err := DBPath()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(dbPath), firstRunMarker), nil
}

// isFirstRunAt is the testable core: marker absent → first run.
func isFirstRunAt(path string) (bool, error) {
	_, err := os.Stat(path)
	if err == nil {
		return false, nil
	}
	if errors.Is(err, os.ErrNotExist) {
		return true, nil
	}
	return false, err
}

// markFirstRunCompleteAt is the testable core: ensures the parent
// directory exists, then touches the marker file. Idempotent.
func markFirstRunCompleteAt(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	return f.Close()
}
```

Two design notes:
1. **The public `IsFirstRun()` / `MarkFirstRunComplete()` reuse the existing `DBPath()` from `reader.go`**, deriving the marker location from the same data directory. The test-only `isFirstRunAt(path)` / `markFirstRunCompleteAt(path)` accept an explicit path so tests can use `t.TempDir()`. This is a standard Go idiom for testing functions that touch the filesystem — public API is convenient, internal API is injectable.
2. **No `// Package store ...` doc comment** in this file. The package doc already lives on `reader.go`; adding a second one would be a Go style smell. Just plain comments here.

- [ ] **Step 4: Run the tests to verify they pass**

```bash
go test ./internal/store/ -run TestIsFirstRun -v
go test ./internal/store/ -run TestMarkFirstRun -v
```

Expected: all PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/store/firstrun.go internal/store/firstrun_test.go
git commit -m "feat(store): add first-run marker for vir watch

Detects whether vir watch has been run before. Marker lives at
~/.local/share/viridian/.first_run_complete alongside session.db.
Filesystem errors degrade to 'not first run' so a hiccup never
blocks startup."
```

---

## Task 8: Wire the new engine into `cmd/watch.go`

**Files:**
- Modify: `cmd/watch.go` (full rewrite — file is short)

This is where the build comes back to life. The current `cmd/watch.go` imports `ui.NewAnimationModel` which no longer exists. The new file is largely the same shape, with the animation source swapped and first-run logic added.

- [ ] **Step 1: Replace `cmd/watch.go` with the new version**

The existing file is 51 lines and self-contained. Replace it entirely with:

```go
package cmd

import (
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/term"
	"github.com/spf13/cobra"

	"github.com/trentjhn/viridian/internal/store"
	"github.com/trentjhn/viridian/internal/ui"
	"github.com/trentjhn/viridian/internal/ui/animation"
)

var watchCmd = &cobra.Command{
	Use:   "watch",
	Short: "Watch Claude Code sessions in real time",
	Long:  `Opens the Viridian TUI and displays live tool call activity from your Claude Code sessions.`,
	RunE:  runWatch,
}

func init() {
	rootCmd.AddCommand(watchCmd)
}

func runWatch(_ *cobra.Command, _ []string) error {
	w, h, err := term.GetSize(os.Stdout.Fd())
	if err != nil {
		w, h = 80, 24
	}

	// First-run gets the long-form showcase; everyone else gets
	// the fast daily-driver animation.
	profile := animation.WatchProfile
	if store.IsFirstRun() {
		profile = animation.IntroProfile
	}

	anim := animation.NewEngine(profile, w, h)
	finalModel, err := tea.NewProgram(anim, tea.WithAltScreen()).Run()
	if err != nil {
		return fmt.Errorf("animation: %w", err)
	}

	// Mark first-run complete even if the user skipped the
	// animation — the intent is "they've launched at least once."
	if engine, ok := finalModel.(animation.Engine); ok && engine.Done() {
		_ = store.MarkFirstRunComplete()
	} else {
		// Animation didn't reach a clean Done state (e.g. window
		// closed). Don't transition to the main TUI.
		return nil
	}

	app, err := ui.NewAppModel(w, h)
	if err != nil {
		return fmt.Errorf("init app: %w", err)
	}
	if _, err := tea.NewProgram(app, tea.WithAltScreen()).Run(); err != nil {
		return fmt.Errorf("watch: %w", err)
	}
	return nil
}
```

Three things changed from the old file:
1. Imports: removed nothing, added `internal/store` and `internal/ui/animation`.
2. The `anim := ui.NewAnimationModel(w, h)` line became the four-line profile-selection block plus `animation.NewEngine(...)`.
3. After the animation program runs, we call `store.MarkFirstRunComplete()` if the engine reports `Done()`.

The `internal/ui` import is still needed for `ui.NewAppModel`. Don't remove it.

- [ ] **Step 2: Verify the build**

```bash
cd /Users/t-rawww/Projects/viridian
go build ./...
```

Expected: clean build, no errors. If you see "imported and not used: ui" or similar, double-check that `ui.NewAppModel` is still being called in the file.

- [ ] **Step 3: Commit**

```bash
git add cmd/watch.go
git commit -m "feat(watch): wire new animation engine with first-run detection

vir watch now uses the procedural animation package. First run
on a machine plays IntroProfile (~6s); subsequent runs play
WatchProfile (~1.8s). Marker file at
~/.local/share/viridian/.first_run_complete tracks this."
```

---

## Task 9: Create the `vir intro` command

**Files:**
- Create: `cmd/intro.go`

Note: this project's pattern is for each command file to register itself in its own `init()` function (see `cmd/watch.go`). We follow that pattern — `cmd/root.go` does NOT need to be modified.

- [ ] **Step 1: Create `cmd/intro.go`**

```go
package cmd

import (
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/term"
	"github.com/spf13/cobra"

	"github.com/trentjhn/viridian/internal/ui/animation"
)

var introCmd = &cobra.Command{
	Use:   "intro",
	Short: "Play the full Viridian showcase animation",
	Long: `Plays the long-form Viridian startup animation (~6 seconds).

This is the same animation shown on first run of vir watch. Use it
for screenshots, demo recordings, or to show off the brand mark.

Press any key to skip.`,
	RunE: runIntro,
}

func init() {
	rootCmd.AddCommand(introCmd)
}

func runIntro(_ *cobra.Command, _ []string) error {
	w, h, err := term.GetSize(os.Stdout.Fd())
	if err != nil {
		w, h = 80, 24
	}

	engine := animation.NewEngine(animation.IntroProfile, w, h)
	if _, err := tea.NewProgram(engine, tea.WithAltScreen()).Run(); err != nil {
		return fmt.Errorf("intro: %w", err)
	}
	return nil
}
```

This file is structurally identical to `cmd/watch.go`'s shell — same import style, same `init()` registration, same `term.GetSize(os.Stdout.Fd())` call with the same fallback dimensions, same error-wrapping pattern. Consistency matters.

- [ ] **Step 2: Verify the build**

```bash
cd /Users/t-rawww/Projects/viridian
go build ./...
```

Expected: clean build.

- [ ] **Step 3: Commit**

```bash
git add cmd/intro.go
git commit -m "feat(cmd): add vir intro showcase command

Runs the IntroProfile animation manually for screenshots, demos,
and brand moments. Same engine as the first-run experience."
```

---

## Task 10: Manual smoke test and glyph tuning

**Files:**
- Likely: `internal/ui/animation/lizard.go` (tuning only)

This task is iterative. Run the binary, look at it, adjust, repeat. The art was authored blind in Task 2 — now we eyeball it in a real terminal and tune the glyphs.

- [ ] **Step 1: Test `vir intro` (full showcase)**

```bash
cd /Users/t-rawww/Projects/viridian
go run . intro
```

Watch the full 6-second sequence. Look for:
- Lizard slides in from the right with a visible spring overshoot (not linear). At t=0 it should be fully offscreen; the first character should appear to enter from the right edge, not pop into view mid-canvas.
- Lizard settles into a position that is **horizontally centered** in the canvas, directly above where the title and subtitle will appear. If it ends left-aligned or off to one side, the targetX calculation in Engine.NewEngine is wrong — verify it's `(canvasWidth - LizardWidth) / 2`.
- Body fills with sage color left-to-right (the wipe — this is the implicit progress bar)
- Brief hold before the eye opens
- Amber `◉` pops on (this is the only amber in the whole animation)
- Single blink
- Title `viridian` appears below, **centered under the lizard**
- Subtitle `session intelligence` fades in, **also centered**
- Animation exits cleanly

Press a key partway through to verify skip works.

- [ ] **Step 2: Test `vir watch` first-run path**

Delete the marker so we get the first-run experience:
```bash
rm -f ~/.local/share/viridian/.first_run_complete
go run . watch
```

The full IntroProfile should play, then the main TUI should appear (Activity / Stats panels).

- [ ] **Step 3: Test `vir watch` daily-driver path**

Marker should now exist. Run again:
```bash
go run . watch
```

This time the fast WatchProfile (~1.8s) should play, then the main TUI.

- [ ] **Step 4: Tune glyphs if needed**

If the lizard looks wrong (proportions off, head not triangular, scales noisy, tail too short), edit `internal/ui/animation/lizard.go` and adjust the `LizardArt` constant. Common tuning moves:
- **Head too round:** add more `╱` and `╲` rows, fewer body rows
- **Scales look like noise:** try `▰▱▰▱` instead of `◇◆◇◆`, or `◊` alone
- **Tail too short:** add more underscores `_` after the body's right edge
- **Body too thin:** add a third body row

After each edit, re-run `go run . intro` to see the change. Keep iterating until it reads as a lizard at first glance.

- [ ] **Step 5: Test in multiple terminals**

If you have access to them, run `vir intro` in:
- iTerm2
- macOS Terminal.app
- VS Code's integrated terminal

Look for: flicker, color rendering, glyph fallback. If any glyph renders as a `?` or a box, replace it with an ASCII alternative.

- [ ] **Step 6: Run the full test suite**

```bash
go test ./...
go vet ./...
```

Expected: all tests pass, no vet warnings. If any test from earlier tasks failed because of a tuning change, fix it before committing.

- [ ] **Step 7: Commit any tuning changes**

```bash
git add internal/ui/animation/lizard.go
git commit -m "polish(animation): tune lizard glyphs after visual review"
```

---

## Verification checklist (run before declaring done)

- [ ] `go build ./...` — clean
- [ ] `go vet ./...` — clean
- [ ] `go test ./...` — all pass
- [ ] `vir intro` plays the full ~6s sequence with spring motion, color wipe, amber eye pop, blink, title, subtitle
- [ ] `vir watch` (with marker absent) plays the full intro then transitions to the main TUI
- [ ] `vir watch` (with marker present) plays the fast ~1.8s sequence then transitions to the main TUI
- [ ] Any keypress skips the animation cleanly in both modes
- [ ] No flicker in iTerm2 / Terminal.app / VS Code terminal
- [ ] The amber color appears nowhere except the eye glyph
- [ ] The lizard reads as a lizard at first glance to a fresh viewer

---

## What this plan deliberately does not do

- **No accessibility modes** (reduced motion, screen reader). Note for v2.
- **No new tests for the renderer.** Visual; smoke-tested only.
- **No changes to `internal/ui/panels/` or `internal/ui/app.go`.** The animation hands off to the existing `AppModel` flow unchanged.
- **No refactor of the existing palette or style definitions.** We use the colors that already exist in `internal/ui/styles/palette.go`.
- **No generic animation framework.** This is two specific sequences sharing one engine. Resist abstracting further.
