# Lizard Animation Redesign

**Status:** Draft for review
**Date:** 2026-04-13
**Author:** brainstorming session with Claude
**Replaces:** the 22-frame hand-drawn animation in `internal/ui/animation.go`

---

## Goals

1. Replace the current 22-frame animation with one that *unambiguously reads as a lizard* and *looks like a professional team built it*.
2. Two distinct surfaces with different time budgets:
   - `vir watch` — daily driver. **~1.8 seconds.** Skippable. Never gets in the user's way.
   - `vir intro` — new Cobra subcommand. **~6 seconds.** The brand showcase, used for screenshots, README assets, demo recordings.
3. **First-run experience:** the very first time `vir watch` is invoked on a machine, it plays the `IntroProfile` instead of the `WatchProfile`. Detected via a marker file under `~/.local/share/viridian/`.
4. Use spring physics (via `harmonica`) so motion settles instead of stepping. This is the single biggest "amateur → professional" lever in terminal animation.
5. Reserve **amber for the eye only** — the entire rest of the animation is sage / emerald / dim. The amber pop is the climactic beat.
6. **The lizard is its own progress bar.** No separate loading bar. The scale wipe filling left-to-right *is* the loading indicator; when the lizard is fully lit, "loading" is conceptually complete and the eye opening is the "ready" signal.
7. Keep the implementation smaller than the current code (~280 lines of frame art today; target <200 lines including the showcase variant).

## Priority context

This is **polish work, not core product**. The main feature of Viridian is the live TUI — Activity panel, Stats panel, hooks pipeline. The animation matters for first impressions but it must not consume implementation time or architectural complexity that should go to the core TUI. If a tradeoff emerges between "make the animation slightly better" and "ship a working core panel," the core panel always wins. Implementation should be self-contained inside `internal/ui/animation/` and require zero changes to the rest of the app.

## Non-goals

- Not building a generic animation engine. This is two specific sequences.
- Not building accessibility modes (screen reader, reduced motion) in v1 — note as future work.
- Not animating during the main TUI session. The animation is *only* the startup ritual.
- Not 30 seconds. Industry-standard splash screens are <3 seconds for a reason.

---

## Visual design

### The lizard (single static asset)

One profile lizard, authored once as a string constant. Roughly 7 rows × 50 columns:

```
              _____
            ╱       ╲___________
           ╱  ◉                  ╲___________________
          ╱    ◇◆◇◆◇◆◇◆◇◆◇◆◇◆◇◆◇◆◇◆◇◆◇◆               ╲___
          ╲___◇◆◇◆◇◆◇◆◇◆◇◆◇◆◇◆◇◆◇◆◇◆◇◆◇                    ╲___
              ╲╱  ╲╱           ╲╱  ╲╱                          ‾‾─────_____
```

Anatomy:
- **Triangular head** at the left, ~10% of width. The amber `◉` glyph is the eye.
- **Diamond-pattern body** (`◇◆◇◆`) — discrete, repeating scale glyphs. *Not* gradient bands.
- **Four legs** as `╲╱` feet under the body.
- **Long tapering tail** of underscores trailing right, ~50% of total width — alligator lizards have absurdly long tails, leaning into this is what reads as "lizard."

The exact glyphs and column counts are subject to refinement during implementation; we'll iterate by viewing it at typical terminal widths.

### Color roles (semantic, not hex)

Following the GitHub Copilot CLI pattern (semantic role → palette color):

| Role           | Color                  | Used for                              |
|----------------|------------------------|---------------------------------------|
| `eye`          | `ColorAmber`           | The `◉` glyph only                    |
| `body_lit`     | `ColorPrimary` (sage)  | Lizard body once the wipe has passed  |
| `body_unlit`   | `ColorDim`             | Lizard body before the wipe arrives   |
| `tail`         | `ColorEmerald`         | Tail underscores (slightly deeper)    |
| `title`        | `ColorPrimary`         | "viridian" title text                 |
| `subtitle`     | `ColorDim`             | "session intelligence" tagline        |
| `bg`           | `ColorBackground`      | Always                                |

The renderer maps `(row, col)` coordinates of the static lizard to roles, then applies Lipgloss styles per segment. This means the art is authored once, recolored procedurally per frame — no duplicated frame strings.

---

## Architecture

### Two surfaces, one engine

```
                 ┌──────────────────────────┐
                 │  package ui/animation    │
                 │                          │
                 │  type Engine struct {    │
                 │    art      Lizard        │
                 │    spring   harmonica.Spring │
                 │    phase    Phase          │
                 │    elapsed  time.Duration  │
                 │    profile  Profile        │
                 │  }                        │
                 └────────────┬─────────────┘
                              │
              ┌───────────────┴───────────────┐
              ▼                               ▼
   ┌──────────────────┐            ┌────────────────────┐
   │  WatchProfile    │            │  IntroProfile       │
   │  (~1.8s, daily)  │            │  (~6.5s, showcase)  │
   └──────────────────┘            └────────────────────┘
        │                                   │
        │                                   │
   used by cmd/watch.go              used by cmd/intro.go
```

A single `Engine` owns the spring, phase machine, and rendering. Two `Profile` configs (daily vs showcase) parameterize timing and which beats are included. This is what keeps the codebase under 200 lines and the two surfaces consistent.

### Phase machine

Both profiles step through the same phase enum, just with different durations:

```
Hidden → Sliding → ScaleWipe → Hold → EyeOpen → Blink → TitleIn → SubtitleIn → Done
```

`WatchProfile` collapses some phases (no separate `Hold`, no `Blink`). `IntroProfile` runs all of them with longer holds.

### Spring physics

```go
spring := harmonica.NewSpring(harmonica.FPS(13), 5.0, 0.7)
// angular freq 5.0, damping 0.7 → settles with one tiny overshoot
```

Used for two things:
1. **Slide-in:** lizard's `x` position interpolates from offscreen-right to its resting column. Each tick: `x, vel = spring.Update(x, vel, target)`.
2. **Eye dilation:** pupil radius interpolates 0 → 1.0 with the same spring, slightly looser damping for a satisfying overshoot.

The color wipe and title fade are simpler — linear time-based interpolation is fine for those because they're already perceptually smooth (color is not a position).

### Frame loop

```go
const frameDuration = 75 * time.Millisecond  // ~13fps, matches Copilot CLI

func tick() tea.Cmd {
    return tea.Tick(frameDuration, func(t time.Time) tea.Msg {
        return frameMsg(t)
    })
}
```

13 fps is deliberate. Higher framerates cause flicker in some terminals (iTerm2, Windows Terminal, VS Code each behave differently). 75ms is the Copilot CLI value and it's the right answer.

---

## Timing

### `vir watch` — daily driver (~1.8s, ~24 ticks)

| Phase       | Duration | What's happening                                     |
|-------------|----------|------------------------------------------------------|
| Sliding     | 0.6s     | Lizard springs in from right, settles                |
| ScaleWipe   | 0.7s     | Sage wipe sweeps left→right across body              |
| EyeOpen     | 0.3s     | Amber `◉` dilates (spring overshoot)                 |
| TitleIn     | 0.2s     | "viridian" fades in                                  |
| **Total**   | **1.8s** | Skippable on any keypress                            |

No blink, no hold, no subtitle. Lean and respectful of the daily user.

### `vir intro` — showcase (~6.0s, ~80 ticks)

| Phase       | Duration | What's happening                                     |
|-------------|----------|------------------------------------------------------|
| Sliding     | 1.2s     | Slower spring slide-in, more overshoot               |
| ScaleWipe   | 1.3s     | Slower wipe — you can see each scale light up. **This is the visual progress bar.** |
| Hold        | 0.5s     | Anticipation beat before the eye                     |
| EyeOpen     | 0.4s     | Amber dilation                                       |
| Blink       | 0.6s     | Closes 200ms, opens 200ms, holds 200ms               |
| TitleIn     | 1.0s     | Character-by-character materialize, 50ms stagger     |
| SubtitleIn  | 1.0s     | "session intelligence" fades in                      |
| **Total**   | **6.0s** | Skippable on any keypress                            |

No separate loading bar phase. The lizard scaling itself in is the loading metaphor.

---

## File layout

```
internal/ui/animation/
  ├── engine.go      ← Engine type, phase machine, Update/View loop
  ├── lizard.go      ← Static lizard art constant + glyph→role mapping
  ├── profiles.go    ← WatchProfile and IntroProfile config
  ├── render.go      ← Per-frame rendering: phase + elapsed → string
  └── spring.go      ← Thin wrapper around harmonica for the two springs

cmd/
  ├── watch.go       ← Already exists. Pick profile based on first-run marker, then animation.NewEngine(profile)
  └── intro.go       ← New. animation.NewEngine(IntroProfile), then exit

internal/store/
  └── firstrun.go    ← New. IsFirstRun() bool + MarkFirstRunComplete() error. Marker at ~/.local/share/viridian/.first_run_complete
```

The current `internal/ui/animation.go` file gets deleted. We're not preserving its frame strings.

---

## Dependencies

Add to `go.mod`:
- `github.com/charmbracelet/harmonica` — spring physics

That's it. No other new deps.

---

## Skip behavior

Already implemented in current code: any `tea.KeyMsg` sets `done = true` and quits the animation program. This is preserved unchanged. Both profiles honor it.

---

## Testing

This is visual, so the bar is "looks right when you run it" rather than unit-test coverage. But there are some things we *can* test cheaply:

1. **Engine phase progression** — table test: given an elapsed time and a profile, assert the correct phase is active. Pure function, no terminal needed.
2. **Lizard art width fits in 80 cols** — string-length assertion on the static art constant.
3. **Smoke test for both profiles** — instantiate `Engine`, call `Update`/`View` for the full duration, assert it terminates and the final frame contains the title text.

Manual test plan:
- `go run . watch` — animation plays, lizard slides in cleanly, eye pops amber, total under 2s, any key skips.
- `go run . intro` — full 6–7s sequence with blink, holds for the dramatic beats.
- Run both in iTerm2, Terminal.app, and VS Code's integrated terminal. Verify no flicker and colors render correctly.

---

## Resolved decisions

1. **No loading bar.** The lizard's scale wipe IS the progress bar. Removed `LoadingBar` phase from showcase.
2. **Glyph choices** — implementation-time call. Author the lizard, eyeball it in iTerm2 and Terminal.app, pick the glyphs that read cleanest at typical font sizes.
3. **First-run = showcase.** First time `vir watch` runs on a machine, it plays `IntroProfile`. Marker file at `~/.local/share/viridian/.first_run_complete` (touched after the first successful run). Subsequent runs use `WatchProfile`. `vir intro` can still be invoked manually anytime.

---

## What this design explicitly rejects

- **Hand-drawn frame strings.** The current 22-frame approach is fighting the medium. One asset + procedural reveal is the right shape.
- **Linear motion.** Stepping the lizard's position 1 column per tick looks like a slideshow. Spring physics is non-negotiable.
- **Multiple colors competing for attention.** Amber is reserved for the eye. If everything is amber, nothing is.
- **A 30-second startup blocker.** Even with a skip key, this would damage the daily-driver UX. The showcase command is the right home for "long and impressive."
- **Building a generic animation framework.** Two specific sequences. No abstractions beyond what those two need.
