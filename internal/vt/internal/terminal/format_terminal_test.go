package terminal

import (
	"fmt"
	"strings"
	"testing"

	"github.com/ChrAlpha/tuidoc/internal/vt/internal/formatter"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/mode"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/page"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/pagelist"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/point"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/screen"
)

func newFormatter(tm *Terminal, f formatter.Format) Formatter {
	return NewFormatter(tm, formatter.Default(f))
}

// cursorOnly formats the contents and the position of the cursor.
func cursorOnly(tm *Terminal) Formatter {
	f := newFormatter(tm, formatter.VT)
	f.Extra = Extra{Screen: screen.Extra{Cursor: true}}
	return f
}

// replay formats a terminal and feeds another one of the same size.
func replay(t *testing.T, f Formatter) (*host, string) {
	t.Helper()
	out := string(f.Append(nil))
	h := newHost(t, f.Terminal.Cols, f.Terminal.Rows)
	h.feed(out)
	return h, out
}

func fedHost(t *testing.T, cols, rows int, in ...string) *host {
	t.Helper()
	h := newHost(t, cols, rows)
	h.feed(in...)
	return h
}

func (h *host) sameCursor(o *host) {
	h.t.Helper()
	expectEq(h.t, o.tm.cursor().X, h.tm.cursor().X)
	expectEq(h.t, o.tm.cursor().Y, h.tm.cursor().Y)
	expectEq(h.t, o.tm.cursor().PendingWrap, h.tm.cursor().PendingWrap)
}

// continues checks that both do the same with the next character.
func (h *host) continues(o *host) {
	h.t.Helper()
	h.feed("X")
	o.feed("X")
	expectEq(h.t, dump(o.tm, point.Screen, false), dump(h.tm, point.Screen, false))
}

// zig: terminal/formatter.zig: TerminalFormatter plain no selection
func TestFormatTerminal(t *testing.T) {
	h := fedHost(t, 80, 24, "hello\r\nworld")
	expectEq(t, string(newFormatter(h.tm, formatter.Plain).Append(nil)), "hello\nworld")
}

const threeColors = "\x1b]4;0;rgb:12/34/56\x1b\\\x1b]4;1;rgb:ab/cd/ef\x1b\\\x1b]4;255;rgb:ff/00/ff\x1b\\"

// zig: terminal/formatter.zig: TerminalFormatter vt with palette
func TestFormatTerminalPalette(t *testing.T) {
	h := fedHost(t, 80, 24, threeColors, "test")
	o, _ := replay(t, newFormatter(h.tm, formatter.VT))
	expectEq(t, o.tm.Colors.Palette.Current, h.tm.Colors.Palette.Current)
}

func line2(tm *Terminal) *screen.Selection {
	at := func(x int) pagelist.Pin { return must(tm.Screen().Pages.Pin(point.Active.At(x, 1))) }
	s := screen.NewSelection(at(0), at(4), false)
	return &s
}

// zig: terminal/formatter.zig: TerminalFormatter with selection
func TestFormatTerminalSelection(t *testing.T) {
	h := fedHost(t, 80, 24, "line1\r\nline2\r\nline3")
	f := newFormatter(h.tm, formatter.Plain)
	f.Selection = line2(h.tm)
	expectEq(t, string(f.Append(nil)), "line2")
}

// The source does not test that there are no contents.
func TestFormatTerminalNoContent(t *testing.T) {
	h := fedHost(t, 80, 24, "test\x1b]7;x\x1b\\")
	f := newFormatter(h.tm, formatter.VT)
	f.NoContent = true
	f.Extra.Pwd, f.Extra.Screen.Cursor = true, true
	out := string(f.Append(nil))
	expect(t, strings.Contains(out, "\x1b]7;x\x1b\\") && !strings.Contains(out, "test"))
}

// zig: terminal/formatter.zig: Terminal vt cursor preserves pending wrap
func TestFormatTerminalPendingWrap(t *testing.T) {
	h := fedHost(t, 4, 2, "abcd")
	expect(t, h.tm.cursor().PendingWrap)
	o, _ := replay(t, cursorOnly(h.tm))
	h.sameCursor(o)
	h.continues(o)
}

// zig: terminal/formatter.zig: Terminal vt cursor preserves pending wrap over a blank cell
func TestFormatTerminalPendingWrapBlank(t *testing.T) {
	// Erasing clears a pending wrap, but it can be restored.
	h := fedHost(t, 4, 2, "abcd\x1b7\x1b[2K\x1b8")
	expect(t, h.tm.cursor().PendingWrap)
	expect(t, !h.tm.cursor().Cell().HasText())
	o, out := replay(t, cursorOnly(h.tm))
	h.sameCursor(o)
	expect(t, !o.tm.cursor().Cell().HasText())
	expectEq(t, string(cursorOnly(o.tm).Append(nil)), out)
	h.continues(o)
}

// zig: terminal/formatter.zig: Terminal vt cursor preserves pending wrap after a wide character
func TestFormatTerminalPendingWrapWide(t *testing.T) {
	h := fedHost(t, 4, 2, "ab\U0001F600")
	expect(t, h.tm.cursor().PendingWrap)
	expectEq(t, h.tm.cursor().Cell().Wide(), page.SpacerTail)
	o, _ := replay(t, cursorOnly(h.tm))
	h.sameCursor(o)
	h.continues(o)
}

// zig: terminal/formatter.zig: Terminal vt restores hyperlinks of cells
func TestFormatTerminalHyperlinks(t *testing.T) {
	h := fedHost(t, 20, 3, "\x1b]8;;https://a.example\x1b\\aa\x1b]8;;\x1b\\ "+
		"\x1b]8;id=x;https://b.example\x1b\\bb\x1b[5Gbb\x1b]8;;\x1b\\\r\n"+
		"\x1b]8;;https://a.example\x1b\\\x1b[1mcc\x1b[0m\x1b]8;;\x1b\\ plain")
	o, _ := replay(t, newFormatter(h.tm, formatter.VT))
	for y := range 3 {
		for x := range 20 {
			a, b := cellAt(h.tm, point.Active.At(x, y)), cellAt(o.tm, point.Active.At(x, y))
			expectEq(t, b.Cell.Hyperlink(), a.Cell.Hyperlink())
			if a.Cell.Hyperlink() {
				la, lb := a.Node.Page().Hyperlink(linkOf(a)), b.Node.Page().Hyperlink(linkOf(b))
				expectEq(t, lb.URI, la.URI)
				expectEq(t, lb.Explicit, la.Explicit)
				expectEq(t, lb.ID, la.ID)
			}
		}
	}
}

// zig: terminal/formatter.zig: Terminal vt without trim keeps blank rows at the bottom
func TestFormatTerminalNoTrim(t *testing.T) {
	h := fedHost(t, 10, 5, "1\r\n2\r\n3\r\n4\r\n5\r\n6\r\n7\r\n8", "\x1b[3;1H\x1b[J")
	f := cursorOnly(h.tm)
	f.Options.Trim = false
	o, _ := replay(t, f)
	expectEq(t, dump(o.tm, point.Active, false), dump(h.tm, point.Active, false))
	expectEq(t, o.tm.cursor().Y, h.tm.cursor().Y)
}

// zig: terminal/formatter.zig: Terminal vt with scrolling region
func TestFormatTerminalRegion(t *testing.T) {
	h := fedHost(t, 80, 24, "\x1b[6;21rhello")
	f := newFormatter(h.tm, formatter.VT)
	f.Extra.Region = true
	o, _ := replay(t, f)
	expectEq(t, o.tm.Region, h.tm.Region)
}

// zig: terminal/formatter.zig: Terminal vt with cursor in origin mode
func TestFormatTerminalOrigin(t *testing.T) {
	for _, in := range []string{
		"\x1b[3;8r\x1b[?6h\x1b[2;5H",
		"\x1b[?69h\x1b[3;8r\x1b[4;15s\x1b[?6h\x1b[2;3H",
		"\x1b[3;8r\x1b[?6h\x1b[2;20Hx",
	} {
		h := fedHost(t, 20, 10, in)
		f := newFormatter(h.tm, formatter.VT)
		f.Extra = ExtraAll
		o, _ := replay(t, f)
		expect(t, o.tm.Modes.Get(mode.Origin))
		h.sameCursor(o)
	}
}

// zig: terminal/formatter.zig: Terminal vt cursor preserves pending wrap at the right margin
func TestFormatTerminalPendingWrapMargin(t *testing.T) {
	for _, in := range []string{
		"\x1b[?69h\x1b[;2s00",
		"\x1b[?69h\x1b[3;6s\x1b[1;5H\U0001F600",
		"\x1b[?69h\x1b[3;6s\x1b[1;20Hx",
	} {
		h := fedHost(t, 20, 4, in)
		expect(t, h.tm.cursor().PendingWrap)
		f := newFormatter(h.tm, formatter.VT)
		f.Extra = ExtraAll
		o, _ := replay(t, f)
		h.sameCursor(o)
		h.continues(o)
	}
}

// zig: terminal/formatter.zig: Terminal vt with cursor in origin mode without the region
func TestFormatTerminalOriginNoRegion(t *testing.T) {
	h := fedHost(t, 20, 10, "\x1b[3;8r\x1b[?6h\x1b[2;5H")
	f := newFormatter(h.tm, formatter.VT)
	f.Extra = ExtraAll
	f.Extra.Region = false
	expect(t, strings.Contains(string(f.Append(nil)), "\x1b[4;5H"))
}

// zig: terminal/formatter.zig: Terminal vt with modes
func TestFormatTerminalModes(t *testing.T) {
	h := fedHost(t, 80, 24, "\x1b[?2004h", "\x1b[?1000h", "\x1b[?7l", "\x1b[4h", "hello")
	f := newFormatter(h.tm, formatter.VT)
	f.Extra.Modes = true
	o, _ := replay(t, f)
	for m := range mode.All {
		expectEq(t, o.tm.Modes.Get(m), h.tm.Modes.Get(m))
	}
	expect(t, o.tm.Modes.Get(mode.BracketedPaste) && o.tm.Modes.Get(mode.MouseEventNormal))
	expect(t, o.tm.Modes.Get(mode.Insert) && !o.tm.Modes.Get(mode.Wraparound))
}

// zig: terminal/formatter.zig: Terminal vt with tabstops
func TestFormatTerminalTabstops(t *testing.T) {
	h := fedHost(t, 80, 24, "\x1b[3g", "\x1b[5G\x1bH", "\x1b[15G\x1bH", "\x1b[30G\x1bH", "\x1b[Hhello")
	f := newFormatter(h.tm, formatter.VT)
	f.Extra.Tabstops = true
	f.Extra.Screen.Cursor = true
	o, _ := replay(t, f)
	for x := range 80 {
		expectEq(t, o.tm.Tabstops.Get(x), x == 4 || x == 14 || x == 29)
	}
	o.text("hello")
	h.sameCursor(o)
}

// zig: terminal/formatter.zig: Terminal vt with keyboard modes
func TestFormatTerminalKeyboard(t *testing.T) {
	h := fedHost(t, 80, 24, "\x1b[>4;2m", "hello")
	f := newFormatter(h.tm, formatter.VT)
	f.Extra.Keyboard = true
	o, _ := replay(t, f)
	expect(t, o.tm.Flags.ModifyOtherKeys2)
}

// zig: terminal/formatter.zig: Terminal vt with pwd
func TestFormatTerminalPwd(t *testing.T) {
	h := fedHost(t, 80, 24, "\x1b]7;file://host/home/user\x1b\\hello")
	f := newFormatter(h.tm, formatter.VT)
	f.Extra.Pwd = true
	o, out := replay(t, f)
	expectEq(t, o.tm.Pwd, "file://host/home/user")
	expect(t, !strings.Contains(out, "\x00"))
}

// The source does not test that plain text has no palette, and that other
// state is only for VT.
func TestFormatTerminalPlain(t *testing.T) {
	h := fedHost(t, 80, 24, threeColors, "test")
	f := newFormatter(h.tm, formatter.Plain)
	f.Extra = ExtraAll
	expectEq(t, string(f.Append(nil)), "test")
}

// zig: terminal/formatter.zig: Terminal vt restores gaps and cells that only have a background
func TestFormatTerminalBackground(t *testing.T) {
	h := fedHost(t, 20, 4, "\x1b[41mred\x1b[0m\x1b[10Gplain\r\n"+
		"\x1b[44m\x1b[K\x1b[0m\r\n"+
		"CPU:\x1b[42m\x1b[K\x1b[48;2;1;2;3m\x1b[15G\x1b[3X\x1b[0m\x1b[19Gx\r\n"+
		"  spaces  \x1b[1mbold\x1b[0m")
	o, _ := replay(t, newFormatter(h.tm, formatter.VT))
	for y := range 4 {
		for x := range 20 {
			a, b := cellAt(h.tm, point.Active.At(x, y)), cellAt(o.tm, point.Active.At(x, y))
			expectEq(t, page.MaskCellStyle.Strip(*b.Cell), page.MaskCellStyle.Strip(*a.Cell))
			expectEq(t, b.Style(), a.Style())
		}
	}
}

// Everything at once, which the source does not test.
func TestFormatTerminalAll(t *testing.T) {
	h := fedHost(t, 20, 6, threeColors, "\x1b]7;x\x1b\\\x1b[>4;2m\x1b[3g\x1b[7G\x1bH",
		"\x1b[?69h\x1b[2;5r\x1b[2;15s\x1b[1;3Hab\x1b[1;31m\x1b[=5u\x1b)0\x0e\x1b[1\"q")
	f := newFormatter(h.tm, formatter.VT)
	f.Extra = ExtraAll
	o, out := replay(t, f)
	g := newFormatter(o.tm, formatter.VT)
	g.Extra = ExtraAll
	expectEq(t, string(g.Append(nil)), out)
	expectEq(t, o.tm.Region, h.tm.Region)
	h.sameCursor(o)
	expectEq(t, fmt.Sprint(o.tm.cursor().Style), fmt.Sprint(h.tm.cursor().Style))
}
