package terminal

import (
	"fmt"
	"strings"
	"testing"

	"github.com/ChrAlpha/tuidoc/internal/vt/internal/ansi"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/color"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/mode"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/osc"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/page"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/pagelist"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/point"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/report"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/screen"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/sgr"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/stream"
)

// host has a terminal, its handler, and a stream.
type host struct {
	t  *testing.T
	tm *Terminal
	h  *Handler
	s  *stream.Stream

	out    []byte // what was written to the PTY
	writes int
}

// newHost returns a terminal that nothing can be written to.
func newHost(t *testing.T, cols, rows int) *host {
	t.Helper()
	return newHostOpts(t, cols, rows, stream.Options{})
}

func newHostOpts(t *testing.T, cols, rows int, o stream.Options) *host {
	t.Helper()
	h := &host{t: t, tm: newTerm(t, cols, rows)}
	h.h = NewHandler(h.tm)
	h.s = stream.New(h.h, o)
	return h
}

// newPTY returns a terminal that collects what is written.
func newPTY(t *testing.T, cols, rows int) *host {
	t.Helper()
	h := newHost(t, cols, rows)
	h.h.Effects.WritePTY = h.write
	return h
}

func (h *host) write(b []byte) {
	h.out = append(h.out, b...)
	h.writes++
}

func (h *host) feed(list ...string) {
	for _, s := range list {
		h.s.NextSlice([]byte(s))
	}
}

// sent checks what was written since the last call.
func (h *host) sent(want ...string) {
	h.t.Helper()
	expectEq(h.t, string(h.out), strings.Join(want, ""))
	h.out, h.writes = nil, 0
}

// asks feeds input and checks what is written.
func (h *host) asks(in string, want ...string) {
	h.t.Helper()
	h.feed(in)
	h.sent(want...)
}

func (h *host) at(x, y int) {
	h.t.Helper()
	expectEq(h.t, h.tm.cursor().X, x)
	expectEq(h.t, h.tm.cursor().Y, y)
}

func (h *host) text(want string) {
	h.t.Helper()
	expectEq(h.t, h.tm.PlainString(), want)
}

func (h *host) content(want page.SemanticContent) {
	h.t.Helper()
	expectEq(h.t, h.tm.cursor().SemanticContent, want)
}

func (h *host) ok() {
	h.t.Helper()
	expect(h.t, !h.h.Failed)
}

// holds records the calls of an effect.
func (h *host) holds() *[]bool {
	var list []bool
	h.h.Effects.RenderHold = func(v bool) { list = append(list, v) }
	return &list
}

// zig: terminal/stream_terminal.zig: render hold effect fires on synchronized output transitions only
func TestRenderHold(t *testing.T) {
	h := newHost(t, 80, 24)
	list := h.holds()
	check := func(want ...bool) {
		t.Helper()
		expectSlice(t, *list, want)
		*list = nil
	}
	h.feed("\x1b[?2026l")
	check()
	h.feed("\x1b[?2026hA\x1b[?2026hB\x1b[?2026l\x1b[?2026l")
	check(true, false)

	// Saved modes.
	h.feed("\x1b[?2026s\x1b[?2026h\x1b[?2026r\x1b[?2026r")
	check(true, false)
	expect(t, !h.tm.Modes.Get(mode.SynchronizedOutput))

	h.feed("\x1b[?2026h\x1bc\x1bc")
	check(true, false)

	h.feed("\x1b[?2026h")
	noErr(t, h.h.Resize(Resize{Cols: 80, Rows: 24}))
	noErr(t, h.h.Resize(Resize{Cols: 80, Rows: 24}))
	check(true, false)

	// The source does not test a resize that is not valid.
	h.feed("\x1b[?2026h")
	expectErr(t, h.h.Resize(Resize{Cols: 0, Rows: 24}), ErrInvalidSize)
	check(true)
}

// The source reads the screen with its renderer.
//
// zig: terminal/stream_terminal.zig: render hold effect can snapshot the frame when the hold begins
func TestRenderHoldFrame(t *testing.T) {
	h := newHost(t, 10, 3)
	var frames []string
	h.h.Effects.RenderHold = func(held bool) {
		if held {
			frames = append(frames, h.tm.PlainString())
		}
	}
	h.feed("AB\x1b[?2026h\x1b[HXY")
	expectSlice(t, frames, []string{"AB"})
	h.feed("Z\x1b[?2026l\x1b[?2026h\x1b[H123")
	expectSlice(t, frames, []string{"AB", "XYZ"})
}

// zig: terminal/stream_terminal.zig: resize clears synchronized output on unchanged cell dimensions
func TestResizeSynchronizedOutput(t *testing.T) {
	h := newHost(t, 80, 24)
	h.tm.Modes.Set(mode.SynchronizedOutput, true)
	noErr(t, h.h.Resize(Resize{80, 24, &CellSize{9, 18}}))
	expect(t, !h.tm.Modes.Get(mode.SynchronizedOutput))
	expectEq(t, h.tm.WidthPx, 720)
	expectEq(t, h.tm.HeightPx, 432)
}

// No APC protocol is implemented: Kitty graphics, glyphs, and others are
// consumed without an answer, so programs see that they are not supported.
func TestAPCIgnored(t *testing.T) {
	h := newPTY(t, 10, 2)
	h.h.Effects.UnknownOSC = func(osc.Unknown) { t.Error("OSC") }
	h.asks("\x1b_Ga=q,i=1,s=1,v=1,f=24;AAAA\x1b\\a")
	h.asks("\x1b_25a1;s\x1b\\b")
	h.asks("\x1b_abcd;payload\x18c")
	h.text("abc")
}

// zig: terminal/stream_terminal.zig: unknown OSC effect callback
func TestUnknownOSC(t *testing.T) {
	h := newHostOpts(t, 80, 24, stream.Options{UnknownOSCMaxBytes: 24})
	var list []osc.Unknown
	h.h.Effects.UnknownOSC = func(u osc.Unknown) { list = append(list, u) }
	check := func(n int, content string, term osc.Terminator) {
		t.Helper()
		expectEq(t, len(list), n)
		expectEq(t, list[n-1].Content, content)
		expectEq(t, list[n-1].Terminator, term)
	}
	h.feed("\x1b]7400;status=busy\x1b\\")
	check(1, "7400;status=busy", osc.ST)
	h.feed("\x1b]7400;?\x07")
	check(2, "7400;?", osc.BEL)
	h.feed("\x1b]74", "00;a", "b\x07")
	check(3, "7400;ab", osc.BEL)
	for _, c := range []byte("\x1b]7400;cd\x1b\\") {
		h.s.Next(c)
	}
	check(4, "7400;cd", osc.ST)
	h.feed("\x1b]7400;x\x18", "\x1b]7400;x\x1a", "\x1b]2;title\x07")
	expectEq(t, len(list), 4)
	expectEq(t, h.tm.Title, "title")

	// Without a limit nothing is reported.
	h = newHost(t, 80, 24)
	h.h.Effects.UnknownOSC = func(osc.Unknown) { t.Error("OSC") }
	h.feed("\x1b]7400;x\x07")
}

// zig: terminal/stream_terminal.zig: resize reports mode 2048 geometry
func TestResizeReport(t *testing.T) {
	h := newPTY(t, 80, 24)
	h.tm.Modes.Set(mode.InBandSizeReports, true)
	noErr(t, h.h.Resize(Resize{100, 40, &CellSize{9, 18}}))
	h.sent("\x1b[48;40;100;720;900t")
}

// zig: terminal/stream_terminal.zig: resize suppresses mode 2048 reports
func TestResizeNoReport(t *testing.T) {
	h := newPTY(t, 80, 24)
	noErr(t, h.h.Resize(Resize{80, 24, &CellSize{9, 18}}))
	h.sent()
	h.tm.Modes.Set(mode.InBandSizeReports, true)
	noErr(t, h.h.Resize(Resize{Cols: 80, Rows: 24}))
	h.sent()

	h = newHost(t, 80, 24)
	h.tm.Modes.Set(mode.InBandSizeReports, true)
	noErr(t, h.h.Resize(Resize{80, 24, &CellSize{9, 18}}))
}

// zig: terminal/stream_terminal.zig: resize effects do not change canonical terminal state
func TestResizeSame(t *testing.T) {
	a, b := newPTY(t, 10, 5), newHost(t, 10, 5)
	for _, h := range []*host{a, b} {
		h.tm.Modes.Set(mode.InBandSizeReports, true)
		noErr(t, h.h.Resize(Resize{20, 10, &CellSize{9, 18}}))
	}
	expectEq(t, a.tm.Cols, b.tm.Cols)
	expectEq(t, a.tm.Rows, b.tm.Rows)
	expectEq(t, a.tm.WidthPx, b.tm.WidthPx)
	expectEq(t, a.tm.HeightPx, b.tm.HeightPx)
	expectEq(t, a.tm.Modes, b.tm.Modes)
	expectEq(t, a.tm.Region, b.tm.Region)
}

// zig: terminal/stream_terminal.zig: basic print
func TestStreamPrint(t *testing.T) {
	h := newHost(t, 10, 10)
	h.feed("Hello")
	h.at(5, 0)
	h.text("Hello")
}

// fillCursorPage fills the styles of a page that can not grow or be split.
func fillCursorPage(tm *Terminal) {
	for tm.cursor().Pin.Node.Capacity().Styles < 0xFFFF {
		if _, err := tm.Screen().IncreaseCapacity(tm.cursor().Pin.Node, pagelist.Styles); err != nil {
			break
		}
	}
	pg := tm.cursor().Page()
	pg.PauseIntegrityChecks(true)
	for n := 1; n < pg.Styles.Cap(); n++ {
		c := color.RGB{R: uint8(n), G: uint8(n >> 8), B: uint8(n >> 16)}
		if _, err := pg.Styles.Add(page.Style{Bg: page.RGBColor(c)}); err != nil {
			break
		}
	}
	pg.PauseIntegrityChecks(false)
}

// The source fails an allocation. Here the page has no more room for styles.
//
// zig: terminal/stream_terminal.zig: semantic failure is sticky while processing continues
func TestFailed(t *testing.T) {
	h := newHost(t, 10, 1)
	h.ok()
	fillCursorPage(h.tm)
	h.feed("\x1b[1m")
	expect(t, h.h.Failed)

	h.feed("ignored", "\x1bc", "OK")
	expect(t, h.h.Failed)
	h.text("OK")
	expect(t, !NewHandler(h.tm).Failed)
}

// zig: terminal/stream_terminal.zig: cursor movement
func TestStreamCursor(t *testing.T) {
	h := newHost(t, 10, 10)
	h.feed("Hello\x1b[1;1H")
	h.at(0, 0)
	h.feed("\x1b[2;3H")
	h.at(2, 1)
}

// zig: terminal/stream_terminal.zig: erase operations
func TestStreamErase(t *testing.T) {
	h := newHost(t, 20, 10)
	h.feed("Hello World")
	h.at(11, 0)
	h.feed("\x1b[1;6H", "\x1b[K")
	h.text("Hello")
}

// zig: terminal/stream_terminal.zig: tabs
func TestStreamTabs(t *testing.T) {
	h := newHost(t, 80, 10)
	h.feed("A\tB")
	h.at(9, 0)
	h.text("A       B")
}

// zig: terminal/stream_terminal.zig: modes
func TestStreamModes(t *testing.T) {
	h := newHost(t, 80, 24)
	expect(t, h.tm.Modes.Get(mode.Wraparound))
	h.feed("\x1b[?7l")
	expect(t, !h.tm.Modes.Get(mode.Wraparound))
	h.feed("\x1b[?7h")
	expect(t, h.tm.Modes.Get(mode.Wraparound))
}

// zig: terminal/stream_terminal.zig: scrolling regions
func TestStreamRegion(t *testing.T) {
	h := newHost(t, 80, 24)
	h.feed("\x1b[5;20r")
	expectEq(t, h.tm.Region, point.Region{Top: 4, Bottom: 19, Right: 79})
}

// zig: terminal/stream_terminal.zig: charsets
func TestStreamCharsets(t *testing.T) {
	h := newHost(t, 80, 24)
	h.feed("\x1b(0", "`")
	h.text("◆")
}

// zig: terminal/stream_terminal.zig: alt screen
func TestStreamAlternate(t *testing.T) {
	h := newHost(t, 10, 5)
	h.feed("Primary")
	expectEq(t, h.tm.Screens.ActiveKey(), screen.Primary)
	h.feed("\x1b[?1049h")
	expectEq(t, h.tm.Screens.ActiveKey(), screen.Alternate)
	h.feed("Alt", "\x1b[?1049l")
	expectEq(t, h.tm.Screens.ActiveKey(), screen.Primary)
	h.text("Primary")
}

// zig: terminal/stream_terminal.zig: cursor save and restore
func TestStreamSaveCursor(t *testing.T) {
	h := newHost(t, 80, 24)
	h.feed("\x1b[10;15H")
	h.at(14, 9)
	h.feed("\x1b7", "\x1b[1;1H")
	h.at(0, 0)
	h.feed("\x1b8")
	h.at(14, 9)
}

// zig: terminal/stream_terminal.zig: attributes
func TestStreamAttributes(t *testing.T) {
	h := newHost(t, 80, 24)
	h.feed("\x1b[1mBold\x1b[0m")
	h.text("Bold")
}

// zig: terminal/stream_terminal.zig: SGR with several attributes interns one style
func TestStreamStyles(t *testing.T) {
	h := newHost(t, 80, 24)
	c := h.tm.cursor()
	count := func(n int) {
		t.Helper()
		expectEq(t, c.Page().Styles.Count(), n)
	}
	h.feed("\x1b[31mA")
	count(1)
	const many = "\x1b[0;1;3;4;38;2;10;20;30;48;5;200m"
	h.feed(many + "BC")
	count(2)
	id := c.StyleID
	want := *c.Page().Styles.Get(id)
	expectEq(t, want, c.Style)
	expect(t, want.Flags&page.Bold != 0)
	expect(t, want.Flags&page.Italic != 0)
	expectEq(t, want.Flags.Underline(), sgr.UnderlineSingle)
	expectEq(t, want.Fg, page.RGBColor(color.RGB{R: 10, G: 20, B: 30}))
	expectEq(t, want.Bg, page.PaletteColor(200))
	for x := 1; x < 3; x++ {
		expectEq(t, cellAt(h.tm, point.Active.At(x, 0)).Cell.StyleID(), id)
	}
	a := cellAt(h.tm, point.Active.At(0, 0))
	expect(t, a.Cell.StyleID() != id)
	expectEq(t, a.Style().Fg, page.PaletteColor(1))

	h.feed(many)
	expectEq(t, c.StyleID, id)
	count(2)
	h.feed("\x1b[1;0m")
	expectEq(t, c.StyleID, 0)
	count(2)
}

func hexName(s string) string { return fmt.Sprintf("%X", s) }

// DECRQSS and XTGETTCAP are not answered, and the strings leave nothing behind.
func TestDCSNotAnswered(t *testing.T) {
	h := newPTY(t, 80, 24)
	h.asks("\x1b[1m\x1bP$qm\x1b\\")
	h.asks("\x1bP+q" + hexName("Co") + ";" + hexName("TN") + "\x1b\\")
	h.asks("x")
	h.text("x")
	h.ok()
}

// zig: terminal/stream_terminal.zig: DECALN screen alignment
func TestStreamDECALN(t *testing.T) {
	h := newHost(t, 10, 3)
	h.feed("\x1b#8")
	h.text("EEEEEEEEEE\nEEEEEEEEEE\nEEEEEEEEEE")
	h.at(0, 0)
}

// zig: terminal/stream_terminal.zig: full reset
func TestStreamFullReset(t *testing.T) {
	h := newHost(t, 80, 24)
	h.feed("Hello", "\x1b[10;20H", "\x1b[5;20r", "\x1b[?7l")
	h.feed("\x1bc")
	h.at(0, 0)
	expectEq(t, h.tm.Region, point.Region{Bottom: 23, Right: 79})
	expect(t, h.tm.Modes.Get(mode.Wraparound))
}

// zig: terminal/stream_terminal.zig: ignores query actions
func TestStreamReadOnly(t *testing.T) {
	h := newHost(t, 80, 24)
	h.feed(
		"\x1b[c", "\x1b[5n", "\x1b[6n",
		"\x1b]4;0;?\x1b\\",
		"\x1b]21;foreground=?\x1b\\",
		"\x1b]52;c;%%%invalid-base64%%%\x1b\\",
		"\x1b_Ga=p,i=999\x1b\\",
		"\x1b_25a1;r;cp=41;%%%invalid%%%\x1b\\",
	)
	h.ok()
	h.feed("Test")
	h.text("Test")
}

func (h *host) palette(i uint8, want color.RGB, set bool) {
	h.t.Helper()
	expectEq(h.t, h.tm.Colors.Palette.Current[i], want)
	m := h.tm.Colors.Palette.Mask()
	expectEq(h.t, m.IsSet(i), set)
}

// zig: terminal/stream_terminal.zig: OSC 4 set and reset palette
func TestOSC4(t *testing.T) {
	h := newHost(t, 10, 10)
	old := h.tm.Colors.Palette.Original()[0]
	h.feed("\x1b]4;0;rgb:ff/00/00\x1b\\")
	h.palette(0, color.RGB{R: 0xFF}, true)
	h.feed("\x1b]104;0\x1b\\")
	h.palette(0, old, false)
}

// zig: terminal/stream_terminal.zig: OSC 104 reset all palette colors
func TestOSC104(t *testing.T) {
	h := newHost(t, 10, 10)
	h.feed("\x1b]4;0;rgb:ff/00/00\x1b\\", "\x1b]4;1;rgb:00/ff/00\x1b\\", "\x1b]4;2;rgb:00/00/ff\x1b\\")
	h.palette(0, color.RGB{R: 0xFF}, true)
	h.palette(1, color.RGB{G: 0xFF}, true)
	h.palette(2, color.RGB{B: 0xFF}, true)
	h.feed("\x1b]104\x1b\\")
	for i := range uint8(3) {
		h.palette(i, h.tm.Colors.Palette.Original()[i], false)
	}

	// The source does not test that nothing changes.
	h.tm.Flags.Dirty.Palette = false
	h.feed("\x1b]104\x1b\\")
	expect(t, !h.tm.Flags.Dirty.Palette)
}

func (h *host) dynamic(d *color.DynamicRGB, want color.RGB) {
	h.t.Helper()
	c, ok := d.Get()
	expect(h.t, ok)
	expectEq(h.t, c, want)
}

// zig: terminal/stream_terminal.zig: OSC 10 set and reset foreground color
func TestOSC10(t *testing.T) {
	h := newHost(t, 10, 10)
	fg := &h.tm.Colors.Foreground
	_, ok := fg.Get()
	expect(t, !ok)
	h.feed("\x1b]10;rgb:ff/00/00\x1b\\")
	h.dynamic(fg, color.RGB{R: 0xFF})
	h.feed("\x1b]110\x1b\\")
	_, ok = fg.Get()
	expect(t, !ok)
}

// zig: terminal/stream_terminal.zig: OSC 11 set and reset background color
func TestOSC11(t *testing.T) {
	h := newHost(t, 10, 10)
	bg := &h.tm.Colors.Background
	bg.Default, bg.HasDefault = color.RGB{R: 0x10, G: 0x20, B: 0x30}, true
	h.feed("\x1b]11;rgb:00/ff/00\x1b\\")
	h.dynamic(bg, color.RGB{G: 0xFF})
	h.feed("\x1b]111\x1b\\")
	h.dynamic(bg, bg.Default)
	expect(t, !bg.HasOverride)
	bg.Default = color.RGB{R: 0x40, G: 0x50, B: 0x60}
	h.dynamic(bg, bg.Default)
}

// zig: terminal/stream_terminal.zig: OSC 12 set and reset cursor color
func TestOSC12(t *testing.T) {
	h := newHost(t, 10, 10)
	h.feed("\x1b]12;rgb:00/00/ff\x1b\\")
	h.dynamic(&h.tm.Colors.Cursor, color.RGB{B: 0xFF})
	h.feed("\x1b]112\x1b\\")
	// The source does not check the reset.
	expect(t, !h.tm.Colors.Cursor.HasOverride)
}

// zig: terminal/stream_terminal.zig: OSC color query responses
func TestColorQuery(t *testing.T) {
	h := newPTY(t, 10, 10)
	h.asks("\x1b]10;?\x1b\\")
	h.asks("\x1b]11;?\x1b\\")
	h.asks("\x1b]4;2;rgb:12/34/56;2;?\x1b\\", "\x1b]4;2;rgb:1212/3434/5656\x1b\\")
	h.feed("\x1b]10;rgb:01/02/03\x1b\\", "\x1b]11;rgb:04/05/06\x1b\\", "\x1b]12;rgb:07/08/09\x1b\\")
	h.feed("\x1b]10;?;?;?\x1b\\")
	expectEq(t, h.writes, 1)
	h.sent("\x1b]10;rgb:0101/0202/0303\x1b\\", "\x1b]11;rgb:0404/0505/0606\x1b\\", "\x1b]12;rgb:0707/0808/0909\x1b\\")

	// The cursor has the color of the foreground.
	h.feed("\x1b]112\x1b\\")
	h.asks("\x1b]12;?\x07", "\x1b]12;rgb:0101/0202/0303\x07")

	// The source does not test colors that are not supported.
	h.asks("\x1b]13;rgb:01/02/03;?\x1b\\")
	h.asks("\x1b]13;?\x1b\\")
	h.asks("\x1b]5;0;?\x1b\\")
	h.asks("\x1b]113\x1b\\")
}

// zig: terminal/stream_terminal.zig: palette dirty flag set on color change
func TestPaletteDirty(t *testing.T) {
	h := newHost(t, 10, 10)
	for _, s := range []string{"\x1b]4;0;rgb:ff/00/00\x1b\\", "\x1b]104;0\x1b\\"} {
		h.tm.Flags.Dirty.Palette = false
		h.feed(s)
		expect(t, h.tm.Flags.Dirty.Palette)
	}
}

// zig: terminal/stream_terminal.zig: semantic prompt fresh line
func TestPromptFreshLine(t *testing.T) {
	h := newHost(t, 10, 10)
	h.feed("Hello", "\x1b]133;L\x07")
	h.at(0, 1)
}

// zig: terminal/stream_terminal.zig: semantic prompt fresh line new prompt
func TestPromptNewPrompt(t *testing.T) {
	h := newHost(t, 10, 10)
	h.feed("Hello", "\x1b]133;A\x07")
	h.at(0, 1)
	h.content(page.SemanticPromptContent)
	h.feed("prompt$ ", "\x1b]133;A;redraw=1\x07")
	expectEq(t, h.tm.Flags.ShellRedrawsPrompt, osc.RedrawTrue)
}

// zig: terminal/stream_terminal.zig: semantic prompt end of input, then start output
func TestPromptOutput(t *testing.T) {
	h := newHost(t, 10, 10)
	h.feed("Hello", "\x1b]133;A\x07", "prompt$ ", "\x1b]133;B\x07")
	h.content(page.SemanticInput)
	h.feed("\x1b]133;C\x07")
	h.content(page.SemanticOutput)
}

// zig: terminal/stream_terminal.zig: semantic prompt prompt_start
func TestPromptStart(t *testing.T) {
	h := newHost(t, 10, 10)
	h.feed("Hello", "\x1b]133;P\x07")
	h.content(page.SemanticPromptContent)
	h.at(5, 0)
}

// zig: terminal/stream_terminal.zig: semantic prompt new_command
func TestPromptNewCommand(t *testing.T) {
	h := newHost(t, 10, 10)
	h.feed("Hello", "\x1b]133;N\x07")
	h.at(0, 1)
	h.content(page.SemanticPromptContent)
}

// zig: terminal/stream_terminal.zig: semantic prompt new_command at column zero
func TestPromptNewCommandFirstColumn(t *testing.T) {
	h := newHost(t, 10, 10)
	h.feed("\x1b]133;N\x07")
	h.at(0, 0)
	h.content(page.SemanticPromptContent)
}

// zig: terminal/stream_terminal.zig: semantic prompt end_prompt_start_input_terminate_eol clears on linefeed
func TestPromptInputEOL(t *testing.T) {
	h := newHost(t, 10, 10)
	h.feed("\x1b]133;I\x07")
	h.content(page.SemanticInput)
	h.feed("\n")
	h.content(page.SemanticOutput)
}

// zig: terminal/stream_terminal.zig: bell effect callback
func TestBell(t *testing.T) {
	h := newHost(t, 80, 24)
	h.feed("\x07", "AfterBell")
	h.text("AfterBell")
	h.tm.FullReset()

	n := 0
	h.h.Effects.Bell = func() { n++ }
	h.feed("\x07")
	expectEq(t, n, 1)
	h.feed("\x07\x07")
	expectEq(t, n, 3)
}

// zig: terminal/stream_terminal.zig: desktop_notification effect callback
func TestDesktopNotification(t *testing.T) {
	h := newHost(t, 80, 24)
	h.feed("\x1b]9;Ignored\x1b\\AfterNotification")
	h.text("AfterNotification")

	var list []string
	h.h.Effects.DesktopNotification = func(title, body string) { list = append(list, title+"|"+body) }
	h.feed("\x1b]9;Build ")
	expectEq(t, len(list), 0)
	h.feed("complete\x1b\\")
	expectSlice(t, list, []string{"|Build complete"})
	h.feed("\x1b]777;notify;Codex;Needs attention\x07")
	expectSlice(t, list, []string{"|Build complete", "Codex|Needs attention"})
}

// zig: terminal/stream_terminal.zig: resize_window effect callback
// zig: terminal/stream_terminal.zig: resize_window without effect
func TestResizeWindow(t *testing.T) {
	h := newHost(t, 80, 24)
	h.feed("\x1b[8;30;100t")
	var list [][2]uint16
	h.h.Effects.ResizeWindow = func(rows, cols uint16) { list = append(list, [2]uint16{rows, cols}) }
	h.feed("\x1b[8;30;100t", "\x1b[8;;120t")
	expectSlice(t, list, [][2]uint16{{30, 100}, {0, 120}})
	expectEq(t, h.tm.Cols, 80)
	expectEq(t, h.tm.Rows, 24)
}

// zig: terminal/stream_terminal.zig: progress_report effect callback
func TestProgressReport(t *testing.T) {
	h := newHost(t, 80, 24)
	h.feed("\x1b]9;4;1;25\x1b\\")
	var list []osc.ConEmuProgressReport
	h.h.Effects.ProgressReport = func(r osc.ConEmuProgressReport) { list = append(list, r) }
	var want []osc.ConEmuProgressReport
	for _, c := range []struct {
		in string
		r  osc.ConEmuProgressReport
	}{
		{"\x1b]9;4;0;\x1b\\", osc.ConEmuProgressReport{State: osc.ProgressRemove}},
		{"\x1b]9;4;1;42\x07", osc.ConEmuProgressReport{State: osc.ProgressSet, Progress: 42, HasProgress: true}},
		{"\x1b]9;4;2;7\x1b\\", osc.ConEmuProgressReport{State: osc.ProgressError, Progress: 7, HasProgress: true}},
		{"\x1b]9;4;3\x1b\\", osc.ConEmuProgressReport{State: osc.ProgressIndeterminate}},
		{"\x1b]9;4;4;75\x1b\\", osc.ConEmuProgressReport{State: osc.ProgressPause, Progress: 75, HasProgress: true}},
		{"\x1b]9;4;1;50\x1b\\", osc.ConEmuProgressReport{State: osc.ProgressSet, Progress: 50, HasProgress: true}},
		{"\x1bc", osc.ConEmuProgressReport{State: osc.ProgressRemove}},
	} {
		half := len(c.in) / 2
		h.feed(c.in[:half])
		expectSlice(t, list, want)
		h.feed(c.in[half:])
		want = append(want, c.r)
		expectSlice(t, list, want)
	}
}

// zig: terminal/stream_terminal.zig: program_status effect callback
func TestProgramStatus(t *testing.T) {
	h := newPTY(t, 80, 24)
	h.asks("\x1b]7501;?\x1b\\\x1b]7501;state=idle\x1b\\")

	var list []osc.ProgramStatusReport
	h.h.Effects.ProgramStatus = func(r osc.ProgramStatusReport) { list = append(list, r) }
	const reply = "\x1b]7501;?:states=idle,working,done,blocked,error:kinds=permission,question,auth"
	h.asks("\x1b]7501;?\x1b\\", reply+"\x1b\\")
	h.asks("\x1b]7501;?\x07", reply+"\x07")
	expectEq(t, len(list), 0)

	h.feed("\x1b]7501;state=working:id=sync:msg=U3lu")
	expectEq(t, len(list), 0)
	h.feed("Y2luZyBwaG90b3M=\x1b\\")
	expectEq(t, len(list), 1)
	expectEq(t, list[0].State, osc.ProgramWorking)
	id, _ := list[0].ID()
	expectEq(t, id, "sync")
	msg, _ := list[0].Msg()
	expectEq(t, msg, "Syncing photos")

	h.feed("\x1bc")
	expectEq(t, len(list), 2)
	expectEq(t, list[1].State, osc.ProgramClear)
	_, ok := list[1].ID()
	expect(t, !ok)
	_, ok = list[1].Msg()
	expect(t, !ok)
	h.sent()
}

// zig: terminal/stream_terminal.zig: semantic_prompt effect callback
func TestSemanticPromptEffect(t *testing.T) {
	h := newHost(t, 80, 24)
	h.feed("\x1b]133;C;cmdline_url=ls\x1b\\")
	var list []SemanticPrompt
	x := -1
	h.h.Effects.SemanticPrompt = func(p SemanticPrompt) {
		list = append(list, p)
		x = h.tm.cursor().X
	}
	check := func(in string, want ...SemanticPrompt) {
		t.Helper()
		list = nil
		h.feed(in)
		expectSlice(t, list, want)
	}
	start := SemanticPrompt{Kind: SemanticPromptStart}
	output := SemanticPrompt{Kind: SemanticOutputStart}

	// The terminal has already changed.
	h.feed("abc")
	check("\x1b]133;A\x07", start)
	expectEq(t, x, 0)
	for k, want := range map[string]osc.PromptKind{
		"r": osc.PromptRight, "c": osc.PromptContinuation, "s": osc.PromptSecondary, "x": osc.PromptInitial,
	} {
		check("\x1b]133;P;k="+k+"\x07", SemanticPrompt{Kind: SemanticPromptStart, Prompt: want})
	}
	check("\x1b]133;N\x07", start)
	check("\x1b]133;B\x07", SemanticPrompt{Kind: SemanticInputStart})
	check("\x1b]133;I\x07", SemanticPrompt{Kind: SemanticInputStart})
	for in, want := range map[string]string{
		"cmdline_url=ls%20-la": "ls -la", "cmdline='echo hi'": "echo hi", "cmdline='bad": "",
	} {
		check("\x1b]133;C;"+in+"\x07", SemanticPrompt{Kind: SemanticOutputStart, Command: want})
	}
	check("\x1b]133;C\x07", output)
	check("\x1b]133;D;1\x07", SemanticPrompt{Kind: SemanticCommandEnd, ExitCode: 1, HasExitCode: true})
	check("\x1b]133;D\x07", SemanticPrompt{Kind: SemanticCommandEnd})
	check("\x1b]133;D;-2;err=boom\x07",
		SemanticPrompt{Kind: SemanticCommandEnd, ExitCode: -2, HasExitCode: true, Err: "boom"})
	check("\x1b]133;L\x07")
	check("\x1b]133;Lx\x07")
	check("\x1b]133;Z\x07")
}

// zig: terminal/stream_terminal.zig: reset effect callback
func TestReset(t *testing.T) {
	h := newHost(t, 80, 24)
	events := ""
	h.h.Effects.ProgressReport = func(osc.ConEmuProgressReport) { events += "p" }
	h.h.Effects.Reset = func() {
		events += "r"
		h.at(0, 0)
	}
	h.feed("\x1b[!p")
	expectEq(t, events, "")
	h.feed("abc\x1bc")
	expectEq(t, events, "pr")
}

// zig: terminal/stream_terminal.zig: request mode DECRQM with write_pty callback
func TestRequestMode(t *testing.T) {
	h := newHost(t, 80, 24)
	h.feed("\x1b[?7$p", "\x1b[4$p")

	h = newPTY(t, 80, 24)
	h.asks("\x1b[?7$p", "\x1b[?7;1$y")
	h.feed("\x1b[?7l")
	h.asks("\x1b[?7$p", "\x1b[?7;2$y")
	old := h.tm.Modes
	h.asks("\x1b[?32775$p", "\x1b[?32775;0$y")
	expectEq(t, h.tm.Modes, old)
	h.asks("\x1b[?9999$p", "\x1b[?9999;0$y")
	h.asks("\x1b[?117$p", "\x1b[?117;4$y")
}

// zig: terminal/stream_terminal.zig: request mode DECRQM ANSI responses
func TestRequestModeANSI(t *testing.T) {
	h := newPTY(t, 80, 24)
	for name, m := range map[string]mode.Mode{
		"2": mode.DisableKeyboard, "4": mode.Insert, "12": mode.SendReceive, "20": mode.Linefeed,
	} {
		for _, on := range []bool{false, true, false} {
			set, answer := "l", ";2$y"
			if on {
				set, answer = "h", ";1$y"
			}
			h.feed("\x1b[" + name + set)
			expectEq(t, h.tm.Modes.Get(m), on)
			query := "\x1b[" + name + "$p"
			for i := range len(query) + 1 {
				h.feed(query[:i])
				if i < len(query) {
					h.sent()
				}
				h.feed(query[i:])
				h.sent("\x1b[" + name + answer)
				expectEq(t, h.tm.Modes.Get(m), on)
			}
		}
	}

	// A mode with the same number is another one.
	h.feed("\x1b[4h\x1b[?4l")
	for in, want := range map[string]string{
		"\x1b[4$p": "\x1b[4;1$y", "\x1b[?4$p": "\x1b[?4;2$y", "\x1b[9999$p": "\x1b[9999;0$y",
		"\x1b[1$p": "\x1b[1;4$y", "\x1b[19$p": "\x1b[19;4$y",
	} {
		h.asks(in, want)
	}
}

// zig: terminal/stream_terminal.zig: stream: CSI W with intermediate but no params
func TestCSIW(t *testing.T) { feed(newTermScrollback(t, 80, 24, 100), "\x1b[?W") }

// zig: terminal/stream_terminal.zig: window_title effect is called
// zig: terminal/stream_terminal.zig: window_title effect with empty title
func TestTitleChanged(t *testing.T) {
	h := newHost(t, 80, 24)
	n := 0
	h.h.Effects.TitleChanged = func() { n++ }
	h.feed("\x1b]2;Hello World\x1b\\")
	expectEq(t, h.tm.Title, "Hello World")
	expectEq(t, n, 1)
	h.feed("\x1b]2;\x1b\\")
	expectEq(t, h.tm.Title, "")
	expectEq(t, n, 2)

	// The source does not test the limits, and the working directory.
	h.feed("\x1b]2;" + strings.Repeat("a", maxTitle+1) + "\x1b\\")
	expectEq(t, h.tm.Title, strings.Repeat("a", maxTitle))
	p := 0
	h.h.Effects.PwdChanged = func() { p++ }
	h.feed("\x1b]7;file://host/a%20b\x1b\\")
	expectEq(t, h.tm.Pwd, "file://host/a%20b")
	expectEq(t, p, 1)
}

// zig: terminal/stream_terminal.zig: window_title effect not called without callback
func TestTitleNoEffect(t *testing.T) {
	h := newHost(t, 80, 24)
	h.feed("\x1b]2;Hello World\x1b\\", "Test")
	expectEq(t, h.tm.Title, "Hello World")
	h.text("Test")
}

// zig: terminal/stream_terminal.zig: window_title not changed by cancelled OSC
func TestTitleCanceled(t *testing.T) {
	h := newHost(t, 80, 24)
	n := 0
	h.h.Effects.TitleChanged = func() { n++ }
	h.feed("\x1b]2;before\x07")
	for _, s := range []string{"\x1b]2;can\x18", "\x1b]2;sub\x1a"} {
		h.feed(s)
		for _, c := range []byte(s) {
			h.s.Next(c)
		}
		expectEq(t, h.tm.Title, "before")
		expectEq(t, n, 1)
	}
	h.feed("\x1b]2;after\x1b\\")
	expectEq(t, h.tm.Title, "after")
	expectEq(t, n, 2)
}

// zig: terminal/stream_terminal.zig: kitty_keyboard_query
func TestKittyKeyboard(t *testing.T) {
	h := newPTY(t, 80, 24)
	h.asks("\x1b[?u", "\x1b[?0u")
	h.asks("\x1b[>1u\x1b[?u", "\x1b[?1u")

	// The source does not test the others with a terminal.
	h.asks("\x1b[=2;2u\x1b[?u", "\x1b[?3u")
	h.asks("\x1b[=1;3u\x1b[?u", "\x1b[?2u")
	h.asks("\x1b[=8u\x1b[?u", "\x1b[?8u")
	h.asks("\x1b[<u\x1b[?u", "\x1b[?0u")
}

// zig: terminal/stream_terminal.zig: xtversion default
// zig: terminal/stream_terminal.zig: xtversion with effect
// zig: terminal/stream_terminal.zig: xtversion with empty string effect
func TestXTVersion(t *testing.T) {
	h := newPTY(t, 80, 24)
	h.asks("\x1b[>0q", "\x1bP>|libghostty\x1b\\")
	for _, v := range []string{"ghostty 1.2.3", strings.Repeat("a", maxXTVersion)} {
		h.h.Effects.XTVersion = func() string { return v }
		h.asks("\x1b[>0q", "\x1bP>|"+v+"\x1b\\")
	}
	h.h.Effects.XTVersion = func() string { return "" }
	h.asks("\x1b[>0q", "\x1bP>|libghostty\x1b\\")
	h.h.Effects.XTVersion = func() string { return strings.Repeat("a", maxXTVersion+1) }
	h.asks("\x1b[>0q")
}

func sizeEffect() (report.Size, bool) {
	return report.Size{Rows: 24, Columns: 80, CellWidth: 9, CellHeight: 18}, true
}

// zig: terminal/stream_terminal.zig: size report csi_14_t with effect
// zig: terminal/stream_terminal.zig: size report csi_16_t with effect
// zig: terminal/stream_terminal.zig: size report csi_18_t with effect
// zig: terminal/stream_terminal.zig: size report csi_19_t with effect
func TestSizeReport(t *testing.T) {
	h := newPTY(t, 80, 24)
	h.h.Effects.Size = sizeEffect
	h.asks("\x1b[14t", "\x1b[4;432;720t")
	h.asks("\x1b[16t", "\x1b[6;18;9t")
	h.asks("\x1b[18t", "\x1b[8;24;80t")
	h.asks("\x1b[19t", "\x1b[9;24;80t")

	// The source does not test that the size is not known.
	h.h.Effects.Size = func() (report.Size, bool) { return report.Size{}, false }
	h.asks("\x1b[14t")
}

// zig: terminal/stream_terminal.zig: mode 2048 enable reports current geometry and disable is silent
func TestMode2048(t *testing.T) {
	h := newPTY(t, 80, 24)
	h.h.Effects.Size = sizeEffect
	h.feed("\x1b[?2048h", "\x1b[?2048h")
	expectEq(t, h.writes, 2)
	h.sent("\x1b[48;24;80;432;720t", "\x1b[48;24;80;432;720t")
	h.asks("\x1b[?2048l")
	expect(t, !h.tm.Modes.Get(mode.InBandSizeReports))
}

// zig: terminal/stream_terminal.zig: mode 2048 enable tolerates missing effects
func TestMode2048NoEffects(t *testing.T) {
	h := newPTY(t, 80, 24)
	h.asks("\x1b[?2048h")
	expect(t, h.tm.Modes.Get(mode.InBandSizeReports))

	h = newHost(t, 80, 24)
	h.h.Effects.Size = sizeEffect
	h.feed("\x1b[?2048h")
	expect(t, h.tm.Modes.Get(mode.InBandSizeReports))
}

// zig: terminal/stream_terminal.zig: size report no effect callback
func TestSizeReportNoEffect(t *testing.T) { newPTY(t, 80, 24).asks("\x1b[14t") }

// zig: terminal/stream_terminal.zig: size report csi_21_t title disabled by default
// zig: terminal/stream_terminal.zig: size report csi_21_t title enabled
func TestTitleReport(t *testing.T) {
	h := newPTY(t, 80, 24)
	h.asks("\x1b]2;My Title\x1b\\\x1b[21t")
	h.h.TitleReport = true
	h.asks("\x1b[21t", "\x1b]lMy Title\x1b\\")
}

// zig: terminal/stream_terminal.zig: enquiry no effect
// zig: terminal/stream_terminal.zig: enquiry with effect
// zig: terminal/stream_terminal.zig: enquiry with empty response
func TestEnquiry(t *testing.T) {
	h := newPTY(t, 80, 24)
	h.asks("\x05")
	for _, c := range [][2]string{
		{"ghostty", "ghostty"}, {"", ""},
		// The source does not test the limit.
		{strings.Repeat("a", 255), strings.Repeat("a", 255)}, {strings.Repeat("a", 256), ""},
	} {
		h.h.Effects.Enquiry = func() string { return c[0] }
		h.asks("\x05", c[1])
	}
}

// zig: terminal/stream_terminal.zig: device status: operating status
// zig: terminal/stream_terminal.zig: device status: cursor position
// zig: terminal/stream_terminal.zig: device status: extended cursor position
func TestDeviceStatus(t *testing.T) {
	h := newPTY(t, 80, 24)
	h.asks("\x1b[5n", "\x1b[0n")
	h.asks("\x1b[6n", "\x1b[1;1R")
	h.asks("\x1b[5;10H\x1b[6n", "\x1b[5;10R")
	h.asks("\x1b[5;3H\x1b[?6n", "\x1b[?5;3;1R")
}

// zig: terminal/stream_terminal.zig: device status: cursor position with origin mode
// zig: terminal/stream_terminal.zig: device status: extended cursor position with origin mode
func TestDeviceStatusOrigin(t *testing.T) {
	h := newPTY(t, 80, 24)
	h.feed("\x1b[5;20r", "\x1b[?6h", "\x1b[3;5H")
	h.asks("\x1b[6n", "\x1b[3;5R")
	h.asks("\x1b[?6n", "\x1b[?3;5;1R")
}

// zig: terminal/stream_terminal.zig: device status: color scheme dark
// zig: terminal/stream_terminal.zig: device status: color scheme light
// zig: terminal/stream_terminal.zig: device status: color scheme without callback
func TestColorScheme(t *testing.T) {
	h := newPTY(t, 80, 24)
	h.asks("\x1b[?996n")
	h.h.Effects.ColorScheme = func() (report.ColorScheme, bool) { return report.Dark, true }
	h.asks("\x1b[?996n", "\x1b[?997;1n")
	h.h.Effects.ColorScheme = func() (report.ColorScheme, bool) { return report.Light, true }
	h.asks("\x1b[?996n", "\x1b[?997;2n")
	h.h.Effects.ColorScheme = func() (report.ColorScheme, bool) { return report.Dark, false }
	h.asks("\x1b[?996n")
}

// zig: terminal/stream_terminal.zig: visibility reports
func TestVisibility(t *testing.T) {
	h := newPTY(t, 80, 24)
	h.asks("\x1b[?2033$p", "\x1b[?2033;2$y")
	h.asks("\x1b[?998n", "\x1b[?999;1n")
	expect(t, !h.tm.Modes.Get(mode.ReportVisibility))
	h.tm.Flags.Visible = false
	h.asks("\x1b[?2033h", "\x1b[?999;2n")
	h.asks("\x1b[?2033h", "\x1b[?999;2n")
	h.asks("\x1b[?2033l")
	h.asks("\x1bc\x1b[?998n", "\x1b[?999;2n")
}

// zig: terminal/stream_terminal.zig: device status: readonly ignores all
// zig: terminal/stream_terminal.zig: device attributes: readonly ignores
func TestDeviceReadOnly(t *testing.T) {
	h := newHost(t, 80, 24)
	h.feed("\x1b[5n", "\x1b[6n", "\x1b[?996n", "\x1b[?998n", "\x1b[c", "\x1b[>c", "\x1b[=c", "Test")
	h.text("Test")
}

// zig: terminal/stream_terminal.zig: device attributes: primary DA
// zig: terminal/stream_terminal.zig: device attributes: secondary DA
// zig: terminal/stream_terminal.zig: device attributes: tertiary DA
// zig: terminal/stream_terminal.zig: device attributes: custom response
func TestDeviceAttributes(t *testing.T) {
	h := newPTY(t, 80, 24)
	h.h.Effects.DeviceAttributes = report.DefaultAttributes
	h.asks("\x1b[c", "\x1b[?62;22c")
	h.asks("\x1b[>c", "\x1b[>1;0;0c")
	h.asks("\x1b[=c", "\x1bP!|00000000\x1b\\")

	h.h.Effects.DeviceAttributes = func() report.Attributes {
		return report.Attributes{
			Primary:   report.PrimaryDA{ConformanceLevel: report.VT420, Features: []report.Feature{report.ANSIColor, report.Clipboard}},
			Secondary: report.SecondaryDA{DeviceType: report.DeviceVT420, FirmwareVersion: 100},
		}
	}
	h.asks("\x1b[c", "\x1b[?64;22;52c")
	h.asks("\x1b[>c", "\x1b[>41;100;0c")
}

// All actions that the source does not test with a stream.
func TestActions(t *testing.T) {
	h := newHost(t, 10, 5)
	tm := h.tm
	h.feed("ab\x1b[3b")
	h.text("abbbb")
	h.feed("\x1b[2D\x1b[P")
	h.text("abbb")
	h.feed("\x1b[@\x1b[X")
	h.text("abb b")
	h.feed("\x1b[2J\x1b[3;4H\x1b[2A")
	h.at(3, 0)
	h.feed("\x1b[3B\x1b[2C")
	h.at(5, 3)
	h.feed("\x1b[2G\x1b[4d")
	h.at(1, 3)
	h.feed("\x1b[2a\x1b[e")
	h.at(3, 4)
	h.feed("\x1bM\x1bM\x1bE\x08")
	h.at(0, 3)
	h.feed("\x1bD\x1b[2Z\x1b[I")
	h.at(8, 4)
	h.feed("\x1b[3g\x1b[1G\x1b[I")
	h.at(9, 4)
	h.feed("\x1b[?5W\x1b[1G\x1b[I")
	h.at(8, 4)
	h.feed("\x1b[5G\x1bH\x1b[1G\t")
	h.at(4, 4)
	h.feed("\x1b[g\x1b[1G\t")
	h.at(8, 4)

	h.feed("\x1b[2J\x1b[Hab\r\ncd\x1b[H\x1b[L")
	h.text("\nab\ncd")
	h.feed("\x1b[M")
	h.text("ab\ncd")
	h.feed("\x1b[T")
	h.text("\nab\ncd")
	h.feed("\x1b[S")
	h.text("ab\ncd")
	h.feed("\x1b[1;2H\x1b['}")
	h.text("a b\nc d")
	h.feed("\x1b['~")
	h.text("ab\ncd")
	h.feed("\x1b[H\x1b6")
	h.text(" ab\n cd")
	h.feed("\x1b[1;10H\x1b9")
	h.text("ab\ncd")
	h.feed("\x1b[2;1H\x1b[1J")
	h.text("\n d")
	h.feed("\x1b[H\x1b[J")
	h.text("")
	h.feed("abc\x1b[1K")
	h.text("")
	h.feed("abc\x1b[2K")
	h.text("")
	rows := tm.Screen().Pages.TotalRows()
	h.feed("\x1b[Hx\x1b[22J")
	h.text("")
	expectEq(t, tm.Screen().Pages.TotalRows(), rows+1)
	h.feed("\x1b[3J")
	expectEq(t, tm.Screen().Pages.TotalRows(), 5)

	h.feed("\x1b[4 q")
	expectEq(t, tm.cursor().Shape, screen.CursorUnderline)
	h.feed("\x1b[?9h")
	expectEq(t, tm.Flags.MouseEvent, 1)
	for i, m := range []string{"1000", "1002", "1003"} {
		h.feed("\x1b[?" + m + "h")
		expectEq(t, tm.Flags.MouseEvent, i+2)
	}
	h.feed("\x1b[?1003l")
	expectEq(t, tm.Flags.MouseEvent, 0)
	for i, m := range []string{"1005", "1006", "1015", "1016"} {
		h.feed("\x1b[?" + m + "h")
		expectEq(t, tm.Flags.MouseFormat, i+1)
		h.feed("\x1b[?" + m + "l")
		expectEq(t, tm.Flags.MouseFormat, 0)
	}
	h.feed("\x1b[>1s")
	expectEq(t, tm.Flags.MouseShiftCapture, ShiftCaptureTrue)
	h.feed("\x1b[>0s")
	expectEq(t, tm.Flags.MouseShiftCapture, ShiftCaptureFalse)
	h.feed("\x1b[>4;2m")
	expect(t, tm.Flags.ModifyOtherKeys2)
	h.feed("\x1b[>4;1m")
	expect(t, !tm.Flags.ModifyOtherKeys2)
	h.feed("\x1b]22;pointer\x1b\\")
	expectEq(t, tm.MouseShape, 3)
	h.feed("\x1b]22;\x1b\\")
	expectEq(t, tm.MouseShape, 8)
	h.feed("\x1bV")
	expectEq(t, tm.Screen().ProtectedMode, ansi.ProtectedISO)
	h.feed("\x1b[1\"q")
	expectEq(t, tm.Screen().ProtectedMode, ansi.ProtectedDEC)
	expect(t, tm.cursor().Protected)
	h.feed("\x1b[0\"q")
	expect(t, !tm.cursor().Protected)

	h.feed("\x1b[?69h\x1b[2;5s")
	expectEq(t, tm.Region, point.Region{Bottom: 4, Left: 1, Right: 4})
	h.feed("\x1b[s")
	expectEq(t, tm.Region, point.Region{Bottom: 4, Right: 9})
	h.feed("\x1b[2;5s\x1b[?69l")
	expectEq(t, tm.Region, point.Region{Bottom: 4, Right: 9})
	h.feed("\x1b[2;3H\x1b[s\x1b[H\x1b[u")
	h.at(2, 1)
	h.feed("\x1b[?1048h\x1b[H\x1b[?1048l")
	h.at(2, 1)
	h.feed("\x1b[2;4r\x1b[2;2H\x1b[?6h")
	h.at(0, 1)
	h.feed("\x1b[?6l\x1b[r")

	h.feed("\x1b[?47hx\x1b[?47l")
	expectEq(t, tm.Screens.ActiveKey(), screen.Primary)
	h.feed("\x1b[?1047h")
	expectEq(t, tm.Screens.ActiveKey(), screen.Alternate)
	expect(t, tm.PlainString() != "")
	h.feed("\x1b[?1047l\x1b[?1047h")
	h.text("")
	h.feed("\x1b[?1047l")

	h.feed("\x1b]8;id=x;http://a\x1b\\")
	expect(t, tm.cursor().HyperlinkID != 0 && tm.cursor().Hyperlink.Explicit)
	h.feed("\x1b]8;;http://b\x1b\\")
	expect(t, !tm.cursor().Hyperlink.Explicit)
	h.feed("\x1b]8;;\x1b\\")
	expectEq(t, tm.cursor().HyperlinkID, 0)

	h.feed("\x1b[1$}x\x1b[0$}")
	expectEq(t, tm.StatusDisplay, ansi.StatusDisplayMain)
	h.feed("\x1b[22t\x1b[23t")
	h.feed("\x1b[?40h\x1b[?3h")
	expectEq(t, tm.Cols, 132)
	h.feed("\x1b[?3l")
	expectEq(t, tm.Cols, 80)
	h.feed("\x1b[20h\n")
	h.at(0, tm.cursor().Y)
	h.feed("\x1b[2J\x1b[H\x1b)0\x0eq\x0fq\x1b*0\x1bNqq")
	h.text("─q─q")
	h.ok()
}
