package pty

import (
	"fmt"
	"strings"
	"sync"

	"github.com/hinshun/vt10x"
)

// Mirrored from vt10x/state.go (unexported there).
const (
	attrReverse   = 1 << 0
	attrUnderline = 1 << 1
	attrBold      = 1 << 2
	attrGfx       = 1 << 3
	attrItalic    = 1 << 4
	attrBlink     = 1 << 5
)

const defaultFGColor = 1 << 24 // vt10x sentinel for "no explicit foreground"

type Terminal struct {
	mu      sync.Mutex
	vt      vt10x.Terminal
	capture []byte
}

func NewTerminal(cols, rows int) *Terminal {
	return &Terminal{
		vt: vt10x.New(vt10x.WithSize(cols, rows)),
	}
}

func (t *Terminal) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.capture = append(t.capture, p...)
	return t.vt.Write(p)
}

func (t *Terminal) Resize(cols, rows int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.vt.Resize(cols, rows)
}

func (t *Terminal) Render(width, height int, focused bool) string {
	t.mu.Lock()
	defer t.mu.Unlock()

	cols, rows := t.vt.Size()
	if cols == 0 || rows == 0 {
		return ""
	}

	if cols > width {
		cols = width
	}
	if rows > height {
		rows = height
	}

	cur := t.vt.Cursor()
	cursorVisible := t.vt.CursorVisible()

	var buf strings.Builder
	buf.Grow(cols * rows * 4)

	var prevFG, prevBG vt10x.Color = vt10x.DefaultFG, vt10x.DefaultBG
	var prevMode int16

	for y := 0; y < rows; y++ {
		if y > 0 {
			buf.WriteByte('\n')
		}
		prevFG = vt10x.DefaultFG
		prevBG = vt10x.DefaultBG
		prevMode = 0

		for x := 0; x < cols; x++ {
			cell := t.vt.Cell(x, y)
			ch := cell.Char
			if ch == 0 {
				ch = ' '
			}

			isCursor := focused && cursorVisible && x == cur.X && y == cur.Y

			fg, bg, mode := cell.FG, cell.BG, cell.Mode
			if isCursor {
				mode |= int16(attrReverse)
			}

			needsSGR := fg != prevFG || bg != prevBG || mode != prevMode
			if needsSGR {
				var sgr []string

				if mode&attrBold != 0 {
					sgr = append(sgr, "1")
				}
				if mode&attrItalic != 0 {
					sgr = append(sgr, "3")
				}
				if mode&attrUnderline != 0 {
					sgr = append(sgr, "4")
				}
				if mode&attrBlink != 0 {
					sgr = append(sgr, "5")
				}
				if mode&attrReverse != 0 {
					sgr = append(sgr, "7")
				}
				if fg != vt10x.DefaultFG {
					sgr = append(sgr, ansiColorFG(fg))
				}
				if bg != vt10x.DefaultBG {
					sgr = append(sgr, ansiColorBG(bg))
				}

				if len(sgr) > 0 {
					buf.WriteString("\x1b[0;")
					buf.WriteString(strings.Join(sgr, ";"))
					buf.WriteByte('m')
				} else {
					buf.WriteString("\x1b[0m")
				}

				prevFG = fg
				prevBG = bg
				prevMode = mode
			}

			buf.WriteRune(ch)
		}
	}

	buf.WriteString("\x1b[0m")
	return buf.String()
}

func ansiColorFG(c vt10x.Color) string {
	i := int(c)
	if i >= defaultFGColor {
		return "" // default color, no SGR needed
	}
	if i < 8 {
		return fmt.Sprintf("3%d", i)
	}
	if i < 16 {
		return fmt.Sprintf("9%d", i-8)
	}
	if i <= 255 {
		return fmt.Sprintf("38;5;%d", i)
	}
	r, g, b := (i>>16)&0xFF, (i>>8)&0xFF, i&0xFF
	return fmt.Sprintf("38;2;%d;%d;%d", r, g, b)
}

func ansiColorBG(c vt10x.Color) string {
	i := int(c)
	if i >= defaultFGColor {
		return "" // default color, no SGR needed
	}
	if i < 8 {
		return fmt.Sprintf("4%d", i)
	}
	if i < 16 {
		return fmt.Sprintf("10%d", i-8)
	}
	if i <= 255 {
		return fmt.Sprintf("48;5;%d", i)
	}
	r, g, b := (i>>16)&0xFF, (i>>8)&0xFF, i&0xFF
	return fmt.Sprintf("48;2;%d;%d;%d", r, g, b)
}
