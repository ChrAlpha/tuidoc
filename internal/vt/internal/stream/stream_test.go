package stream

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/ChrAlpha/tuidoc/internal/vt/internal/mode"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/osc"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/sgr"
)

// The handlers of the source record one kind of actions. Here all actions are
// compared, and each input is also tried byte by byte and with a RawHandler.

// zig: terminal/stream.zig: stream: print
func TestPrint(t *testing.T) {
	s, r := newRec()
	s.Next('x')
	eq(t, r.log[0], "Print 120")
}

// zig: terminal/stream.zig: simd: print invalid utf-8
func TestPrintInvalidUTF8(t *testing.T) { want(t, "\xff", "Print 65533") }

// zig: terminal/stream.zig: simd: complete incomplete utf-8
func TestPrintIncompleteUTF8(t *testing.T) {
	s, r := newRec()
	feed(s, "\xe0")
	eq(t, len(r.log), 0)
	feed(s, "\xa0")
	eq(t, len(r.log), 0)
	feed(s, "\x80")
	eq(t, r.log[0], "Print 2048")
}

func printed(t *testing.T, in, want string) {
	t.Helper()
	s, r := newRec()
	feed(s, in)
	if got := r.printed(); !slices.Equal(got, codepoints(want)) {
		t.Fatalf("%q: got %v", in, got)
	}
	s, r = newRec()
	for _, c := range []byte(in) {
		s.Next(c)
	}
	if got := r.printed(); !slices.Equal(got, codepoints(want)) {
		t.Fatalf("%q by bytes: got %v", in, got)
	}
}

func codepoints(s string) (cps []uint32) {
	for _, r := range s {
		cps = append(cps, uint32(r))
	}
	return cps
}

// zig: terminal/stream.zig: stream: ground state C0 controls are executed, not printed
func TestGroundC0(t *testing.T) {
	as := strings.Repeat("A", 32)
	for c := range 0x20 {
		if c == 0x1B {
			continue
		}
		printed(t, "A"+string(rune(c))+"B", "AB")
		printed(t, "AB"+string(rune(c))+"CD", "ABCD")
		printed(t, as+string(rune(c))+as, as+as)
	}
}

// zig: terminal/stream.zig: stream: ground state UTF-8-decoded C1 controls are ignored
func TestGroundC1(t *testing.T) {
	as := strings.Repeat("A", 32)
	for c := rune(0x80); c < 0xA0; c++ {
		printed(t, "A"+string(c)+"B", "AB")
		printed(t, "AB"+string(c)+"CD", "ABCD")
		printed(t, as+string(c)+as, as+as)
	}
	printed(t, "\u00a0", "\u00a0")
	printed(t, "Ü", "Ü")
	printed(t, "\x9b", "\ufffd")
}

// zig: terminal/stream.zig: stream: cursor right (CUF)
func TestCursorRight(t *testing.T) {
	want(t, "\x1b[C", "CursorRight 1")
	want(t, "\x1b[5C", "CursorRight 5")
	want(t, "\x1b[5;4C")
	want(t, "\x1b[?3C")
}

func m(name string, m mode.Mode) string { return fmt.Sprint(name, " ", m) }

// zig: terminal/stream.zig: stream: dec set mode (SM) and reset mode (RM)
func TestDECMode(t *testing.T) {
	want(t, "\x1b[?6h", m("SetMode", mode.Origin))
	want(t, "\x1b[?6l", m("ResetMode", mode.Origin))
	want(t, "\x1b[6 h")
}

// zig: terminal/stream.zig: stream: ansi set mode (SM) and reset mode (RM)
func TestANSIMode(t *testing.T) {
	want(t, "\x1b[4h", m("SetMode", mode.Insert))
	want(t, "\x1b[4l", m("ResetMode", mode.Insert))
	want(t, "\x1b[>5h")
}

// zig: terminal/stream.zig: stream: DECSTR dispatch
func TestDECSTR(t *testing.T) {
	want(t, "\x1b[!p", "SoftReset")
	want(t, "\x1b[1!p")
	want(t, "\x1b[?!p")
	want(t, "\x1b[$p")
}

// zig: terminal/stream.zig: stream: DECRQM dispatch
func TestDECRQM(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"\x1b[4$p", m("RequestMode", mode.Insert)},
		{"\x1b[?4$p", m("RequestMode", mode.SlowScroll)},
		{"\x1b[9999$p", "RequestUnknownMode {9999 true}"},
		{"\x1b[?9999$p", "RequestUnknownMode {9999 false}"},
		{"\x1b[4p", ""},
		{"\x1b[?4p", ""},
		{"\x1b[4!p", ""},
		{"\x1b[4 p", ""},
		{"\x1b[>4$p", ""},
		{"\x1b[?4!p", ""},
		{"\x1b[$p", ""},
		{"\x1b[?$p", ""},
		{"\x1b[4;20$p", ""},
		{"\x1b[?4;7$p", ""},
		{"\x1b[4:20$p", ""},
	} {
		for i := range len(c.in) + 1 {
			s, r := newRec()
			feed(s, c.in[:i])
			if i < len(c.in) {
				eq(t, len(r.log), 0)
			}
			feed(s, c.in[i:])
			eq(t, strings.Join(r.log, ","), c.want)
		}
	}
}

// zig: terminal/stream.zig: stream: ansi set mode (SM) and reset mode (RM) with unknown value
func TestANSIModeUnknown(t *testing.T) {
	want(t, "\x1b[6h")
	want(t, "\x1b[6l")
}

// zig: terminal/stream.zig: stream: restore mode
func TestRestoreMode(t *testing.T) { want(t, "\x1b[?42r") }

// zig: terminal/stream.zig: stream: pop kitty keyboard with no params defaults to 1
func TestKittyKeyboardPop(t *testing.T) { want(t, "\x1b[<u", "KittyKeyboardPop 1") }

// zig: terminal/stream.zig: stream: DECSCA
func TestDECSCA(t *testing.T) {
	want(t, "\x1b[\"q", "ProtectedMode 0")
	want(t, "\x1b[0\"q", "ProtectedMode 0")
	want(t, "\x1b[2\"q", "ProtectedMode 0")
	want(t, "\x1b[1\"q", "ProtectedMode 2")
}

// zig: terminal/stream.zig: stream: DECED, DECSED
func TestEraseDisplay(t *testing.T) {
	for _, q := range []bool{true, false} {
		p := ""
		if q {
			p = "?"
		}
		want(t, "\x1b["+p+"J", fmt.Sprint("EraseDisplay 0 ", q))
		for i := range 4 {
			want(t, fmt.Sprintf("\x1b[%s%dJ", p, i), fmt.Sprint("EraseDisplay ", i, " ", q))
		}
	}
	want(t, "\x1b[>0J")
}

// zig: terminal/stream.zig: stream: DECEL, DECSEL
func TestEraseLine(t *testing.T) {
	for _, q := range []bool{true, false} {
		p := ""
		if q {
			p = "?"
		}
		want(t, "\x1b["+p+"K", fmt.Sprint("EraseLine 0 ", q))
		for i := range 3 {
			want(t, fmt.Sprintf("\x1b[%s%dK", p, i), fmt.Sprint("EraseLine ", i, " ", q))
		}
	}
	want(t, "\x1b[<1K")
}

// zig: terminal/stream.zig: stream: DECSCUSR
func TestDECSCUSR(t *testing.T) {
	want(t, "\x1b[ q", "CursorStyle 0")
	want(t, "\x1b[1 q", "CursorStyle 1")
	want(t, "\x1b[?0 q")
}

// zig: terminal/stream.zig: stream: DECSCUSR without space
func TestDECSCUSRWithoutSpace(t *testing.T) {
	want(t, "\x1b[q")
	want(t, "\x1b[1q")
}

// zig: terminal/stream.zig: stream: XTSHIFTESCAPE
func TestXTSHIFTESCAPE(t *testing.T) {
	want(t, "\x1b[>2s")
	want(t, "\x1b[>s", "MouseShiftCapture false")
	want(t, "\x1b[>0s", "MouseShiftCapture false")
	want(t, "\x1b[>1s", "MouseShiftCapture true")
	want(t, "\x1b[1 s")
}

// zig: terminal/stream.zig: stream: change window title with invalid utf-8
func TestWindowTitle(t *testing.T) {
	want(t, "\x1b]2;abc\x1b\\", "WindowTitle abc")
	want(t, "\x1b]2;abc\xc0\x1b\\")
}

// A large OSC payload fed in chunks arrives whole. Ghostty tests this with
// OSC 52, which this terminal does not implement, so an unknown OSC carries it.
func TestOSCLarge(t *testing.T) {
	var b strings.Builder
	for i := range 150_000 {
		b.WriteByte('A' + byte(i%26))
	}
	in := []byte("\x1b]9999;" + b.String() + "\x1b\\")
	r := &rec{}
	s := New(r, Options{UnknownOSCMaxBytes: len(in)})
	for c := range slices.Chunk(in, 4093) {
		s.NextSlice(c)
	}
	eq(t, len(r.log), 1)
	eq(t, r.log[0], fmt.Sprint("UnknownOSC ", osc.Unknown{
		Content: "9999;" + b.String(), Terminator: osc.ST,
	}))
}

// The source records some of the actions.
//
// zig: terminal/stream.zig: stream: osc bulk path matches per-byte path
func TestOSCBulk(t *testing.T) {
	ys, xs := strings.Repeat("y", 3000), strings.Repeat("x", 3000)
	for _, in := range []string{
		"\x1b]7501;state=working\x1b\\",
		"\x1b]7501;state=working\x07",
		"\x1b]52;;aGVsbG8=\x07",
		"\x1b]52;c;aGVs\x01bG8=\x07",
		"\x1b]52;c;aGVsbG8=\x18",
		"\x1b]52;c;aGVsbG8=\x1a",
		"\x1b]0;ab\x9ccd\x07",
		"\x1b]0;a title\x07x",
		"\x1b]2;another title\x1b\\\x1b]0;t2\x07",
		"\x1b]99;;hello\x1b\\",
		"\x1b]999;junk\x07",
		"\x1b]99;;" + ys + "\x1b\\",
		"\x1b]0;" + xs + "\x07",
	} {
		ref := run(t, in)
		for i := range len(in) + 1 {
			s, r := newRec()
			feed(s, in[:i])
			feed(s, in[i:])
			if !slices.Equal(r.log, ref) {
				t.Fatalf("%.40q at %d: got %q, want %q", in, i, r.log, ref)
			}
		}
	}
}

// zig: terminal/stream.zig: stream: printable ASCII with C0 controls matches per-byte path
func TestASCIIWithC0(t *testing.T) {
	in := make([]byte, 4096*2+64)
	for i := range in {
		in[i] = 0x20 + byte(i%0x60)
	}
	splits := []int{len(in)}
	for _, c := range []struct {
		i int
		s string
	}{
		{0, "\x07"}, {1, "\x08"}, {15, "\t"}, {16, "\r\n"}, {31, "\n"}, {33, "\r"},
		{63, "\x07"}, {64, "\x08"}, {100, "\r\x1b[m"}, {200, "\n\xc3\xa9"},
		{4094, "\r\n"}, {4096, "\t"}, {4097, "\n"}, {4096*2 - 1, "\r"}, {len(in) - 1, "\n"},
	} {
		copy(in[c.i:], c.s)
		for d := range 3 {
			splits = append(splits, min(len(in), max(c.i+d-1, 0)))
		}
	}
	s, ref := newRec()
	for _, c := range in {
		s.Next(c)
	}
	for _, i := range splits {
		s, r := newRec()
		s.NextSlice(in[:i])
		s.NextSlice(in[i:])
		if r.ascii == 0 {
			t.Fatal("no PrintASCII")
		}
		if !slices.Equal(r.log, ref.log) {
			t.Fatal("split", i)
		}
	}
}

// zig: terminal/stream.zig: stream: insert characters
func TestICH(t *testing.T) {
	want(t, "\x1b[42@", "InsertBlanks 42")
	want(t, "\x1b[?42@")
}

// zig: terminal/stream.zig: stream: insert characters explicit zero clamps to 1
func TestICHZero(t *testing.T) { want(t, "\x1b[0@", "InsertBlanks 1") }

// zig: terminal/stream.zig: stream: DECIC and DECDC
func TestDECIC(t *testing.T) {
	want(t, "\x1b['}", "InsertColumns 1")
	want(t, "\x1b[3'}", "InsertColumns 3")
	want(t, "\x1b[0'~", "DeleteColumns 1")
	want(t, "\x1b[5'~", "DeleteColumns 5")
	want(t, "\x1b[3}\x1b[3~")
}

// zig: terminal/stream.zig: stream: DECBI and DECFI
func TestDECBI(t *testing.T) {
	want(t, "\x1b6\x1b9\x1b9", "BackIndex", "ForwardIndex", "ForwardIndex")
}

// zig: terminal/stream.zig: stream: SCOSC
func TestSCOSC(t *testing.T) { want(t, "\x1b[s", "LeftAndRightMarginAmbiguous") }

// zig: terminal/stream.zig: stream: SCORC
func TestSCORC(t *testing.T) { want(t, "\x1b[u", "RestoreCursor") }

// zig: terminal/stream.zig: stream: too many csi params
func TestTooManyParams(t *testing.T) { want(t, "\x1b[1;1;1;1;1;1;1;1;1;1;1;1;1;1;1;1;1C") }

// zig: terminal/stream.zig: stream: csi param too long
func TestLongParam(t *testing.T) {
	want(t, "\x1b["+strings.Repeat("1", 251)+"C", "CursorRight 65535")
}

// zig: terminal/stream.zig: stream: send report with CSI t
func TestSizeReport(t *testing.T) {
	for _, n := range []int{14, 16, 18, 19, 21} {
		want(t, fmt.Sprintf("\x1b[%dt", n), fmt.Sprint("SizeReport ", n))
	}
}

// zig: terminal/stream.zig: stream: CSI 8 t resize window
func TestResizeWindow(t *testing.T) {
	want(t, "\x1b[8;40;120t", "ResizeWindow 40 120")
	want(t, "\x1b[8;;100t", "ResizeWindow 0 100")
	want(t, "\x1b[8;30t", "ResizeWindow 30 0")
	want(t, "\x1b[8t", "ResizeWindow 0 0")
	want(t, "\x1b[8;30;100;1t")
}

// The source has a handler that ignores the action, so nothing is tested but
// that it does not crash.
//
// zig: terminal/stream.zig: stream: invalid CSI t
func TestInvalidWindowOp(t *testing.T) {
	s := New(Nop{}, Options{})
	feed(s, "\x1b[19t")
}

// zig: terminal/stream.zig: stream: CSI t push title
func TestTitlePush(t *testing.T) { want(t, "\x1b[22;0t", "TitlePush 0") }

// zig: terminal/stream.zig: stream: CSI t push title with explicit window
func TestTitlePushWindow(t *testing.T) { want(t, "\x1b[22;2t", "TitlePush 0") }

// zig: terminal/stream.zig: stream: CSI t push title with explicit icon
func TestTitlePushIcon(t *testing.T) { want(t, "\x1b[22;1t") }

// zig: terminal/stream.zig: stream: CSI t push title with index
func TestTitlePushIndex(t *testing.T) { want(t, "\x1b[22;0;5t", "TitlePush 5") }

// zig: terminal/stream.zig: stream: CSI t pop title
func TestTitlePop(t *testing.T) { want(t, "\x1b[23;0t", "TitlePop 0") }

// zig: terminal/stream.zig: stream: CSI t pop title with explicit window
func TestTitlePopWindow(t *testing.T) { want(t, "\x1b[23;2t", "TitlePop 0") }

// zig: terminal/stream.zig: stream: CSI t pop title with explicit icon
func TestTitlePopIcon(t *testing.T) { want(t, "\x1b[23;1t") }

// zig: terminal/stream.zig: stream: CSI t pop title with index
func TestTitlePopIndex(t *testing.T) { want(t, "\x1b[23;0;5t", "TitlePop 5") }

// zig: terminal/stream.zig: stream CSI W clear tab stops
func TestCTCClear(t *testing.T) {
	want(t, "\x1b[2W", "TabClearCurrent")
	want(t, "\x1b[5W", "TabClearAll")
}

// zig: terminal/stream.zig: stream CSI W tab set
func TestCTCSet(t *testing.T) {
	want(t, "\x1b[W", "TabSet")
	want(t, "\x1b[0W", "TabSet")
	want(t, "\x1b[>W")
	want(t, "\x1b[99W")
}

// zig: terminal/stream.zig: stream CSI ? W reset tab stops
func TestCTCReset(t *testing.T) {
	want(t, "\x1b[?2W")
	want(t, "\x1b[?5W", "TabReset")
	want(t, "\x1b[?1;2;3W")
}

type attrs struct {
	Nop
	n    int
	last sgr.Attribute
}

func (a *attrs) SetAttributes(v Attributes) {
	p := v.Parser()
	for {
		x, ok := p.Next()
		if !ok {
			return
		}
		a.n++
		a.last = x
	}
}

// zig: terminal/stream.zig: stream: SGR with 17+ parameters for underline color
func TestSGRManyParams(t *testing.T) {
	h := &attrs{}
	feed(New(h, Options{}), "\x1b[4:3;38;2;51;51;51;48;2;170;170;170;58;2;255;97;136;0m")
	eq(t, h.n, 5)
	eq(t, h.last.Kind, sgr.Unset)
}

// zig: terminal/stream.zig: stream: tab clear with no param clears the current stop
func TestTabClear(t *testing.T) {
	want(t, "\x1b[g", "TabClearCurrent")
	want(t, "\x1b[0g", "TabClearCurrent")
	want(t, "\x1b[3g", "TabClearAll")
}

// zig: terminal/stream.zig: stream: tab clear with overflowing param
func TestTabClearOverflow(t *testing.T) {
	want(t, "\x1b[388888888888888888888888888888888888g\x1b[0m", "SetAttributes [0] 0")
}

func apc(t *testing.T, r *rec, want string, ended int) {
	t.Helper()
	eq(t, len(r.has("APCStart")), 1)
	eq(t, len(r.has("APCEnd")), ended)
	eq(t, string(r.apc()), want)
}

// zig: terminal/stream.zig: stream: apc bulk slice
func TestAPC(t *testing.T) {
	s, r := newRec()
	feed(s, "\x1b_Gf=24,s=10,v=20;aGVsbG8=\x1b\\")
	apc(t, r, "Gf=24,s=10,v=20;aGVsbG8=", 1)
	eq(t, r.apcPuts, 1)
}

// zig: terminal/stream.zig: stream: apc bulk slice C1 ST
func TestAPCST(t *testing.T) {
	s, r := newRec()
	feed(s, "\x1b_Gpayload\x9c")
	apc(t, r, "Gpayload", 1)
}

// zig: terminal/stream.zig: stream: apc bulk slice split across inputs
func TestAPCSplit(t *testing.T) {
	s, r := newRec()
	feed(s, "\x1b_Gf=24,s=10")
	feed(s, ",v=20;aGVs")
	feed(s, "bG8=\x1b\\")
	apc(t, r, "Gf=24,s=10,v=20;aGVsbG8=", 1)
}

// zig: terminal/stream.zig: stream: apc bulk slice keeps C0 bytes as data
func TestAPCC0(t *testing.T) {
	s, r := newRec()
	feed(s, "\x1b_Gx\x07y\x1b\\")
	apc(t, r, "Gx\x07y", 1)
}

// zig: terminal/stream.zig: stream: apc aborted by CAN
func TestAPCCAN(t *testing.T) {
	s, r := newRec()
	feed(s, "\x1b_Gabcdefghijklmnopqrstuvwxyz0123456789\x18def")
	apc(t, r, "Gabcdefghijklmnopqrstuvwxyz0123456789", 1)
}

// zig: terminal/stream.zig: stream: apc scalar path matches
func TestAPCBytes(t *testing.T) {
	s, r := newRec()
	for _, c := range []byte("\x1b_Gf=24;aGVsbG8=\x1b\\") {
		s.Next(c)
	}
	apc(t, r, "Gf=24;aGVsbG8=", 1)
}

// zig: terminal/stream.zig: stream: apc vector boundaries match scalar path
func TestAPCBoundaries(t *testing.T) {
	for _, n := range []int{15, 16, 17, 31, 32, 33, 63, 64, 65} {
		for _, c := range []string{"\x18", "\x1a", "\x1b", "\x80", "\xff"} {
			run(t, "\x1b_G"+strings.Repeat("a", n)+c+"\\")
		}
	}
}
