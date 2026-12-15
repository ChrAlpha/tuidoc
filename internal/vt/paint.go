package vt

// PaintANSI returns control sequences that paint the terminal onto another one
// of the same size, such as an xterm.js that attaches to a running program,
// without replaying the output of the program. They reset that terminal
// first, then paint the active area of the screen with its styles, links, and
// soft wraps (and the primary screen beneath the alternate one), the colors
// that programs changed, the modes, the scrolling region, the tab stops, and
// the cursor, so that the output of the program continues from there. When
// the output so far ends inside an escape sequence or a UTF-8 character, the
// paint ends with what came of it, so that the other terminal reads the rest
// as this one does.
// Synchronized output (mode 2026) is not painted: it would hold the display of
// that terminal until the program ends its frame.
func (t *Terminal) PaintANSI() []byte { return append(t.terminal.AppendPaint(nil), t.open...) }
