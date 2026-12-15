package terminal

import (
	"strings"
	"testing"

	"github.com/ChrAlpha/tuidoc/internal/vt/internal/ansi"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/formatter"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/mode"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/page"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/point"
)

// Text for the status line is discarded in all ways to print.
func TestStatusLine(t *testing.T) {
	h := newHost(t, 10, 2)
	h.feed("\x1b[1$}", "abc", "é中", "\x1b[3b")
	h.text("")
	h.at(0, 0)
	h.feed("\x1b[0$}x")
	h.text("x")
}

// A wide character that wrapped and is overwritten takes its spacer head with it.
func TestOverwriteWrapped(t *testing.T) {
	for x := range 2 {
		for _, s := range []string{"x", "中"} {
			h := newHost(t, 5, 3)
			h.feed("abcd中")
			expectEq(t, cellAt(h.tm, point.Active.At(4, 0)).Cell.Wide(), page.SpacerHead)
			h.tm.SetCursorPos(2, x+1)
			h.feed(s)
			want := page.Narrow
			if x == 0 && s == "中" {
				want = page.SpacerHead // it is still there
			}
			expectEq(t, cellAt(h.tm, point.Active.At(4, 0)).Cell.Wide(), want)
		}
	}
}

func TestFreshLineBeforeMargin(t *testing.T) {
	h := newHost(t, 10, 3)
	h.feed("\x1b[?69h\x1b[4;8s\x1b[1;1H\x1b]133;L\x07")
	h.at(0, 0)
	h.feed("\x1b[1;2H\x1b]133;L\x07")
	h.at(0, 1)
	h.feed("\x1b[1;4H\x1b]133;L\x07")
	h.at(3, 0)
	h.feed("\x1b[1;5H\x1b]133;L\x07")
	h.at(3, 1)
}

// All flags for a renderer that the source does not test.
func TestDirtyFlags(t *testing.T) {
	h := newHost(t, 5, 4)
	d := &h.tm.Flags.Dirty
	clean := func() { *d = Dirty{} }
	for _, s := range []string{"\x1b[2J", "\x1b[?1049h", "\x1b[?1049l", "\x1bc"} {
		clean()
		h.feed(s)
		expect(t, d.Clear)
	}
	for _, r := range []Resize{{Cols: 6, Rows: 4}, {Cols: 6, Rows: 5}, {Cols: 6, Rows: 5}} {
		old := [2]int{h.tm.Cols, h.tm.Rows}
		clean()
		noErr(t, h.tm.Resize(r))
		expectEq(t, d.Clear, old != [2]int{r.Cols, r.Rows})
	}
	for _, s := range []string{"\x1b]4;1;red\x07", "\x1b]104;1\x07", "\x1b]4;1;red\x07", "\x1b]104\x07"} {
		clean()
		h.feed(s)
		expect(t, d.Palette)
	}

	// A row that does not wrap any longer is drawn again.
	h = newHost(t, 5, 4)
	h.feed("abcdefgh\r\nijklmnop\x1b[2;1H")
	h.tm.Screen().Pages.ClearDirty()
	h.tm.InsertLines(1)
	expect(t, isDirty(h.tm, point.Active.At(0, 0)))
}

func TestErasePendingWrap(t *testing.T) {
	for _, e := range []ansi.EraseDisplay{
		ansi.EraseDisplayComplete, ansi.EraseDisplayScrollComplete, ansi.EraseDisplayBelow, ansi.EraseDisplayAbove,
	} {
		tm := newTerm(t, 3, 2)
		tm.each("abc")
		expect(t, tm.cursor().PendingWrap)
		tm.EraseDisplay(e, false)
		expect(t, !tm.cursor().PendingWrap)
	}
	tm := newTerm(t, 3, 2)
	tm.each("abc")
	tm.EraseDisplay(ansi.EraseDisplayScrollback, false)
	expect(t, tm.cursor().PendingWrap)
}

// Every edge of the region is a part of it.
func TestRegionEdges(t *testing.T) {
	for _, c := range []struct {
		x, y   int
		inside bool
	}{
		{1, 1, true}, {3, 1, true}, {1, 3, true}, {3, 3, true}, {2, 2, true},
		{0, 1, false}, {4, 1, false}, {1, 0, false}, {1, 4, false}, {0, 3, false}, {4, 3, false}, {3, 0, false}, {3, 4, false},
	} {
		for _, op := range []string{"\x1b[L", "\x1b[M", "\x1b['}", "\x1b['~"} {
			h := newHost(t, 5, 5)
			for y := range 5 {
				h.tm.SetCursorPos(y+1, 1)
				h.tm.each("abcde")
			}
			h.feed("\x1b[?69h\x1b[2;4r\x1b[2;4s")
			h.tm.SetCursorPos(c.y+1, c.x+1)
			old := h.tm.PlainString()
			h.feed(op)
			expectEq(t, h.tm.PlainString() != old, c.inside)
		}
	}
}

// Colors of the palette, the modes, and more that a reset brings back.
func TestResetState(t *testing.T) {
	h := newHost(t, 10, 4)
	old := *h.tm.Colors.Palette
	h.feed("\x1b]4;1;#010203\x07\x1b[4h\x1b[>4;2m\x1b[1$}\x1b]2;t\x07\x1b]7;p\x07x\x1b[3g\x1b[?1000h\x1b[?1006h\x1b[>1s\x1b[5 q\x1b]133;A;redraw=0\x07\x1b[2;3r")
	tm := h.tm
	tm.Flags.Focused, tm.Flags.Visible, tm.Flags.KeepScrollback = false, false, true
	tm.FullReset()
	expectEq(t, tm.Flags, Flags{Focused: true, KeepScrollback: true, Dirty: Dirty{Clear: true}})
	expectEq(t, *tm.Colors.Palette, old)
	expectEq(t, tm.Modes, newTerm(t, 1, 1).Modes)
	expectEq(t, tm.PreviousChar, 0)
	expectEq(t, tm.Title+tm.Pwd, "")
	expect(t, tm.Tabstops.Get(8))
	expectEq(t, tm.StatusDisplay, ansi.StatusDisplayMain)
	expectEq(t, tm.Region, point.Region{Bottom: 3, Right: 9})
	expect(t, tm.Cursor.IsDefault)
	expect(t, tm.Modes.Get(mode.Wraparound))
}

// Input ends with the line, and the next one is not input.
func TestInputEndsWithLine(t *testing.T) {
	h := newHost(t, 10, 5)
	h.feed("\x1b]133;I\x07\n")
	expect(t, !h.tm.cursor().SemanticContentClearEOL)
	h.feed("\n\x1b]133;B\x07\n")
	h.content(page.SemanticInput)
}

// The row below the region, which lost the row before it, is drawn again.
func TestLinesDirtyBelowRegion(t *testing.T) {
	for _, op := range []func(*Terminal){
		func(tm *Terminal) { tm.InsertLines(1) },
		func(tm *Terminal) { tm.DeleteLines(1) },
	} {
		h := newHost(t, 5, 5)
		h.feed("\r\nabcdefgh\x1b[1;2r\x1b[1;1H")
		h.tm.Screen().Pages.ClearDirty()
		expect(t, activeRow(h.tm, 2).WrapContinuation())
		op(h.tm)
		expect(t, !activeRow(h.tm, 2).WrapContinuation())
		expect(t, activeRow(h.tm, 2).Dirty())
		expect(t, !activeRow(h.tm, 3).Dirty())
	}
}

// There is no room for a wide character in one column.
func TestPrintSliceOneColumn(t *testing.T) {
	a, b := newTerm(t, 1, 3), newTerm(t, 1, 3)
	cps := []uint32{0x4E00, 0x4E8C, 'a', 0x4E09, 'b'}
	a.put(cps...)
	noErr(t, b.PrintSlice(cps))
	sameCursor(t, a, b)
	sameRows(t, a, b)
}

// DECCOLM also erases protected cells, unless they are ISO ones.
func TestDeccolmProtected(t *testing.T) {
	for _, c := range []struct{ protect, want string }{{"\x1b[1\"q", ""}, {"\x1bV", "x"}} {
		h := newHost(t, 10, 2)
		h.feed("\x1b[?40h" + c.protect + "x\x1b[?3h")
		h.text(c.want)
	}
}

// Nothing is written for what is the default.
func TestFormatTerminalDefaults(t *testing.T) {
	f := NewFormatter(newTerm(t, 10, 4), formatter.Default(formatter.VT))
	f.Extra = Extra{Modes: true, Region: true, Pwd: true, Keyboard: true}
	expectEq(t, string(f.Append(nil)), "")

	h := newHost(t, 10, 4)
	h.feed("\x1b[1;3r\x1b]7;x\x07")
	f = NewFormatter(h.tm, formatter.Default(formatter.VT))
	f.Extra = Extra{Region: true}
	expectEq(t, string(f.Append(nil)), "\x1b[1;3r")
	f.Extra = ExtraAll
	f.Extra.Palette = false
	out := string(f.Append(nil))
	expect(t, strings.Contains(out, "\x1b]7;x\x1b\\"))
}

// Nothing is tracked after an operation.
func TestLinesPins(t *testing.T) {
	tm := newTerm(t, 5, 5)
	n := len(tm.Screen().Pages.TrackedPins())
	tm.InsertLines(2)
	tm.DeleteLines(2)
	expectEq(t, len(tm.Screen().Pages.TrackedPins()), n)
}
