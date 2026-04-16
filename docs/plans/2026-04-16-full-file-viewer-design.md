# Full-File Diff Viewer Design — 2026-04-16

Brainstormed with TJ after the UX fixes session. This replaces the current
unified-diff-hunk view with a full-file code viewer that highlights changes
inline, turning the Diffs tab into a proper code review tool.

## Context

- Current diffs tab shows isolated hunks (just the changed lines ± 3 context)
- TJ wants to see the **whole file** with changes highlighted in place
- Navigation should be chronological — each edit is a stop, arrow keys move
  through the timeline
- This fills a real gap: Claude Code tells you what it changed, but there's
  no good way to review those changes in context without leaving the terminal

---

## 1. Data Pipeline — Hook Enhancement

### Problem

The current hook stores `old_string`/`new_string` fragments but not where in
the file the edit landed. At render time, finding the edit location requires
searching the file, which fails when edits are overwritten or `new_string` is
ambiguous.

### Solution

Enhance `hooks/pre_tool_use.py` to store the **line number** where the edit
occurs. At PreToolUse time, the file is in its pre-edit state and `old_string`
is guaranteed to exist (Claude Code validates this before firing the tool).

**For Edit events:**
- Read the file from disk
- Find `old_string` position
- Store as `_viridian_line` inside the existing `input_json` field

**For Write events:**
- `_viridian_line = 1` (entire file is new)

**For MultiEdit events:**
- Read the file once
- Find each `old_string` position
- Store as `_viridian_lines: [line1, line2, ...]`

**Safety:** All file reading is inside the existing try/except. If anything
fails (file missing, permission error), the event is stored without a line
number and the viewer falls back to search. Zero risk to Claude Code.

**Performance:** `open + read + find` on a typical source file is microseconds.
Runs at PreToolUse time — no user-visible latency impact.

**Backward compatibility:** Events already in the DB won't have `_viridian_line`.
The viewer falls back to search-only for old events.

**No schema change needed** — line number piggybacks on the existing `input_json`
JSON blob in SQLite.

---

## 2. File Viewer Component

New file: `internal/ui/panels/fileview.go`

### Rendering Pipeline

1. `os.ReadFile(filePath)` → raw source
2. Chroma tokenize + format (`terminal16m` formatter, theme complementing
   the forest palette)
3. Prepend line numbers in the gutter (dim, right-aligned, 4-char width)
4. Apply change highlighting on relevant lines:
   - Emerald `│` gutter marker on changed lines
   - Amber background tint (`#2a2118`) on changed lines

### Edit Location

1. Parse `_viridian_line` from the event's stored JSON (anchor)
2. Search near the anchor for `new_string` in the current file (confirmation)
3. If found → highlight those lines inline in the full file view
4. If not found → fall back to unified diff hunk at the top of the view

### Fallback Rendering

When the file can't be read (deleted, moved, permission error) or
`new_string` isn't found near the anchor:

- Show the current unified diff hunk (what `diff.Render()` produces today)
- Dim label: `(file view unavailable — showing diff)`
- Degrades to current behavior — user always sees what changed

### Viewport

- On navigate to edit: center the edit's anchor line vertically in the viewport
- j/k adjusts scroll offset freely (clamped to `0..totalLines-viewportHeight`)
- Mouse wheel maps to same scroll logic as j/k
- Scroll position resets on h/l (new edit)
- `Enter` re-centers viewport on the current edit's location

---

## 3. Navigation Model

### Edit List

`filterDiffEvents` stays the same — flat chronological list of diff-able
events. Each event now also carries `_viridian_line` (parsed from stored JSON).

### Keybindings

| Key | Action |
|-----|--------|
| `h` / `left` | Previous edit (chronological) |
| `l` / `right` | Next edit (chronological) |
| `j` / `down` / mouse wheel down | Scroll down in current file |
| `k` / `up` / mouse wheel up | Scroll up in current file |
| `Enter` | Re-center viewport on current edit |

### File Transitions

On h/l navigation:
- If file path changed → read new file from disk, re-highlight, center on edit
- If same file → reuse cached content, just re-center on new edit's line

### Caching

One `FileView` held in memory at a time. Built once on h/l navigation (not
on every render frame — BubbleTea calls View() every ~16ms). When h/l
navigates to a different file, the cached FileView is discarded and rebuilt.

### Centering

Use a `diffNeedsCenter bool` flag — NOT `scrollOffset == 0`. The user can
legitimately scroll to line 0 with k/k/k, which must not trigger re-centering.
Set the flag on h/l navigation and Enter, consume it in the render, clear after.

### State Additions to AppModel

```go
diffFileView    *panels.FileView // cached file viewer (rebuilt on navigation)
diffFilePath    string           // path of the cached file
diffNeedsCenter bool             // true = snap viewport to edit on next render
```

---

## 4. Change Highlighting

### Two Visual Signals

**Gutter marker:** Emerald `│` replaces the dim line number on changed lines.
Visible when scrolling fast — you can spot the green bar in the margin without
reading the code.

**Background tint:** Changed lines get a subtle amber background (`#2a2118` —
warm but not loud). Distinct from `ColorPanelFocused` green tint so it reads
as "this changed" rather than "this is focused."

### Line Categorization

- **Edit events:** Lines matching `new_string` content → highlighted
- **Write events:** Every line highlighted (whole file is new)
- **MultiEdit events:** Each sub-edit's `new_string` region → highlighted
- **Everything else:** Normal syntax highlighting

### Color Rationale

Amber tint for changes keeps semantic color roles consistent — amber is
already "attention/alert" in the palette (costs, warnings, active tab).
Emerald gutter marker is "system positive" (borders, primary actions).
Together: "look here, this is what changed."

---

## 5. Nav Bar

Bottom of the viewer, centered:

```
◂ 3 / 12 ▸   internal/ui/app.go   L84   Edit
```

- Arrow indicators dim at boundaries (first/last edit)
- Relative file path (not absolute, not just basename)
- Line number of the edit anchor
- Tool type (Edit / Write / MultiEdit)

---

## 6. Implementation Strategy

### Files to Create

- `internal/ui/panels/fileview.go` — file viewer component

### Files to Modify

- `hooks/pre_tool_use.py` — add line number capture
- `internal/ui/panels/diffs.go` — integrate file viewer, update renderDiffsTab
- `internal/ui/app.go` — new state fields, mouse wheel handler, Enter keybinding
- `internal/ui/styles/palette.go` — add `ColorChangeBG = "#2a2118"`
- `internal/diff/parse.go` — parse `_viridian_line` from DiffPayload

### Agent Deployment

**Execution method:** Subagent-driven development (same pattern used for the
UX fixes session — see `docs/plans/2026-04-16-ux-fixes-implementation.md`).

All phases are serial — this feature has tight coupling across files. Each
phase is one subagent dispatch with spec + code quality review after.

**Phase A — Hook + Parse (Agent Alpha)**
- Modify `hooks/pre_tool_use.py` — add line number capture
- Modify `internal/diff/parse.go` — parse `_viridian_line` from JSON
- Add `AnchorLine int` field to `DiffPayload` struct
- Verify: `go build ./... && go test ./internal/diff/... -count=1`

**Phase B — File Viewer Component (Agent Beta)**
- Create `internal/ui/panels/fileview.go` — full rendering pipeline
- Add `ColorChangeBG = "#2a2118"` to `internal/ui/styles/palette.go`
- Chroma syntax highlighting for full files
- Line numbers in gutter, change highlighting (emerald marker + amber bg)
- Fallback to unified diff hunk when file unavailable
- Verify: `go build ./...`

**Phase C — Integration (Agent Gamma)**
- Modify `internal/ui/panels/diffs.go` — wire file viewer into renderDiffsTab
- Modify `internal/ui/app.go` — new state fields (`diffFileContent`,
  `diffFilePath`, `diffAnchorLine`), mouse wheel scroll handler, Enter
  re-center keybinding, file caching logic on h/l navigation
- Update nav bar format: `◂ 3 / 12 ▸  path  L84  Edit`
- Verify: `go build ./... && go test ./... -count=1`

**Phase D — Verification + Review (Agent Delta)**
- Run full test suite: `go test ./... -count=1 -v`
- Run `go vet ./...`
- Build binary: `go build -o ./vir .`
- Deploy **go-reviewer** agent for idiomatic Go review
- Run **deslop** skill across modified files
- Manual smoke test checklist for TJ

### Skill Activation

- `deslop` — after each phase, clean up AI-generated comments
- `session-handoff` — at end of build session

### How to Run This Plan

Start a new Claude Code session in `/Users/t-rawww/Projects/viridian` and say:

```
Implement the full-file diff viewer using subagent-driven execution. Read:
1. docs/plans/2026-04-16-full-file-viewer-design.md
2. docs/plans/2026-04-16-full-file-viewer-implementation.md
Execute all 4 phases (A→B→C→D serial) using subagents. Do NOT commit.
```

The implementation plan (`*-implementation.md`) should be generated first
using the planning skill — this design doc feeds into it.
