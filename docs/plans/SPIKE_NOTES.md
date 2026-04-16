# PTY Spike -- Findings
Date: 2026-04-15
Result: PARTIAL (compiles and builds; runtime behavior needs manual terminal testing)

## What worked
- `creack/pty` + `hinshun/vt10x` + BubbleTea v1.3.10 compose cleanly -- no import conflicts, all APIs are compatible
- Binary compiles to ~4.4MB single binary with all deps
- `pty.StartWithSize()` correctly spawns zsh under a pseudo-terminal with initial size
- `vt10x.New(vt10x.WithSize(cols, rows))` creates a terminal emulator that implements `io.Writer`
- `vt.Write(data)` consumes raw PTY output and updates the internal cell grid
- `vt.Cell(x, y)` returns a `Glyph{Char, Mode, FG, BG}` for rendering
- `vt.Resize(cols, rows)` handles size changes (internally handles scroll/realloc)
- BubbleTea's `tea.KeyMsg` can be mapped back to raw escape sequences for all standard keys (arrows, ctrl, function keys, shift combos)
- Coalescing channel pattern (capacity 1, non-blocking send) naturally prevents frame pile-up from fast PTY output
- External mutex around vt10x access avoids race between read goroutine and View() calls

## What didn't work / risks identified
- **Cannot be fully tested programmatically** -- requires a real terminal session to validate rendering, colors, cursor positioning
- **BubbleTea KeyMsg loses raw bytes** -- KeyMsg is a parsed representation; we must reconstruct escape sequences in `keyToBytes()`. This mapping covers ~95% of keys but edge cases exist (custom terminal key mappings, IME input beyond basic runes)
- **vt10x has no true-color (24-bit RGB) support in its Color type for rendering** -- `Color` is `uint32` and can hold RGB values (`r<<16 | g<<8 | b`), but the `setAttr` code path stores them this way. Our renderer currently handles 256-color but not the RGB case -- an RGB color would produce `38;5;<giant number>` which is wrong. Fix: detect `c > 255` and emit `38;2;r;g;b` instead.
- **vt10x internal locking vs external locking** -- `terminal.Write()` and `terminal.Resize()` both acquire the internal mutex. `Cell()` and `Size()` do NOT lock. We use an external mutex to serialize all access. The vt10x internal lock is redundant but not harmful. Key insight: never mix `vt.Lock()/Unlock()` (the public View interface methods) with the external mutex or you risk double-locking.
- **BubbleTea value-copy semantics** -- `Model` methods use value receivers, so the model struct is copied on every Update call. Any mutable shared state (mutex, vt10x terminal) MUST live behind a pointer. We solved this with a `*shared` struct.
- **No Ctrl+Backslash passthrough** -- we intercept `Ctrl+\` as the exit chord. Programs inside the PTY that use this key will not receive it. Could use a double-tap pattern or a different exit chord.

## Performance
- Frame rate: capped at 30fps via `tea.WithFPS(30)` + tick timer at 33ms intervals
- Coalescing pattern: PTY output channel has capacity 1; rapid output is naturally batched
- Read buffer: 32KB -- large enough to batch multiple screen updates from fast-scrolling commands
- CPU idle: expected low -- only the 30fps tick timer fires, View() renders a string from cell grid
- CPU with active output: dominated by the cell-to-ANSI conversion in renderVT(). For a 200x50 terminal, that's 10,000 cells per frame. String building should be sub-millisecond.
- Optimization available: track dirty lines (vt10x exposes dirty flags) and only re-render changed rows. Not implemented in this spike.

## Alt-screen nesting
- Result: EXPECTED ISSUE -- needs manual verification
- Details: The outer BubbleTea program enters alt-screen mode via `tea.WithAltScreen()`. If a program running inside the PTY (e.g. `claude`, `vim`, `htop`) also enters alt-screen mode, vt10x will process the escape sequences and swap its internal line buffers (`swapScreen()`). The outer BubbleTea should correctly render whatever vt10x shows. However:
  - Cursor positioning may conflict (outer BubbleTea positions cursor for its own render, inner program expects cursor at its own position)
  - Mouse events, if enabled by the inner program, will be captured by vt10x but NOT forwarded
  - The double alt-screen transition (enter outer -> enter inner -> exit inner -> exit outer) needs testing for clean restore

## vt10x API findings
- **Creation**: `vt10x.New(vt10x.WithSize(cols, rows), vt10x.WithWriter(w))` -- WithWriter sets where responses go (e.g., terminal identification queries); defaults to ioutil.Discard
- **Write**: `vt.Write([]byte)` -- standard io.Writer, internally locked, parses VT100/VT220 sequences
- **Parse**: `vt.Parse(bufio.Reader)` -- alternative to Write; blocks on reader, locks only when data available. Could be used instead of Write for the read loop.
- **Cell access**: `vt.Cell(x, y)` returns `Glyph{Char rune, Mode int16, FG Color, BG Color}` -- NOT locked, caller must hold lock
- **Size**: `vt.Size()` returns `(cols, rows int)` -- NOT locked
- **Resize**: `vt.Resize(cols, rows)` -- internally locked, handles scroll/realloc
- **Cursor**: `vt.Cursor()` returns `Cursor{Attr Glyph, X int, Y int, State uint8}`
- **CursorVisible**: `vt.CursorVisible()` returns bool (checks ModeHide flag)
- **Mode**: `vt.Mode()` returns `ModeFlag` -- bitfield including `ModeAltScreen`, `ModeAppCursor`, etc.
- **String**: `vt.String()` -- dumps plain text (no colors), useful for debugging
- **Lock/Unlock**: `vt.Lock()` / `vt.Unlock()` -- public mutex methods; Unlock also resets dirty flags
- **Gotcha**: `Unlock()` resets dirty flags and the change mask. If you Lock/Unlock just to read, you lose the dirty tracking. The spike's external mutex approach avoids this issue.
- **Limitation**: No scrollback buffer. Only the visible screen is tracked. This means `less`, `man`, etc. work fine (they use alt-screen), but scrolling up in a shell to see history is not supported by vt10x.
- **Limitation**: No sixel/image protocol support.
- **Limitation**: The package dates from 2022 and uses `ioutil.Discard` (deprecated). Works fine, but signals low maintenance.

## Glyph Mode bit layout (from state.go)
```
Bit 0: attrReverse
Bit 1: attrUnderline
Bit 2: attrBold
Bit 3: attrGfx (line drawing characters)
Bit 4: attrItalic
Bit 5: attrBlink
Bit 6: attrWrap (internal, marks line wrap point)
```

## Color handling
- Colors 0-15: standard ANSI colors
- Colors 16-255: xterm 256-color palette
- DefaultFG = 1<<24 + 0 (16777216) -- sentinel value, NOT a real color
- DefaultBG = 1<<24 + 1 (16777217) -- sentinel value
- RGB colors stored as `r<<16 | g<<8 | b` -- these overlap with the 256-color range but are distinguishable because they exceed 255
- BUG in spike renderer: does not handle RGB colors (values > 255) correctly. Fix: check `c > 255 && c < DefaultFG` and emit `38;2;r;g;b`

## Recommended approach for integration

### Architecture for Viridian wrapper mode
1. **Keep creack/pty + vt10x stack** -- it works. The alternative (ActiveState/vt10x fork or danielgatis/go-vte) would only be needed if vt10x's VT100 emulation proves insufficient for real-world usage.
2. **Split-pane layout**: BubbleTea outer shell renders a split view: left pane = PTY shell rendered via vt10x, right pane = Viridian panels. PTY gets (width - panelWidth) columns.
3. **Locking strategy**: Single external mutex protecting all vt10x state reads. Write and Resize take it before calling vt10x methods. renderVT takes it for the duration of cell grid reading.
4. **Dirty-line optimization**: After calling vt.Lock(), check which lines are dirty and only re-render those. Call vt.Unlock() to reset dirty flags. This is more efficient than the external mutex approach for rendering but requires careful integration with vt10x's dirty tracking.
5. **Key forwarding**: The `keyToBytes()` mapping in this spike covers all standard keys. For production, consider intercepting raw stdin bytes instead of BubbleTea's parsed KeyMsg to avoid lossy round-tripping. BubbleTea may support `tea.WithInputTTY()` + raw mode access in future versions.
6. **Exit handling**: Use a configurable exit chord (default Ctrl+\). Double-tap pattern would be more user-friendly.
7. **RGB color fix**: Before integration, update the renderer to detect Color values > 255 and < DefaultFG, emitting `\x1b[38;2;r;g;bm` for truecolor.
8. **Consider Parse() over Write()**: vt10x's `Parse(bufio.Reader)` blocks until data is available and locks only while processing. This could replace the read loop + Write pattern, but gives less control over the read buffer size and error handling.

### Alternative if vt10x proves insufficient
- `github.com/ActiveState/vt10x` -- more maintained fork, same API surface
- `github.com/danielgatis/go-vte` -- VTE parser only (no state tracking), would require building cell grid management ourselves
- `github.com/charmbracelet/x/cellbuf` -- already in go.mod as indirect dep; Charm's own cell buffer abstraction. Worth investigating for native Lipgloss integration.
