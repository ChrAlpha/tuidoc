package stream

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/ChrAlpha/tuidoc/internal/vt/internal/ansi"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/charset"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/mode"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/mouse"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/osc"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/parser"
)

// The tests in this file are not from Ghostty.

// TestOneParam has the sequences with one parameter that is 1 by default.
func TestOneParam(t *testing.T) {
	for final, names := range map[string]string{
		"A": "CursorUp", "k": "CursorUp", "B": "CursorDown", "C": "CursorRight",
		"D": "CursorLeft", "j": "CursorLeft",
		"E": "CursorDown CarriageReturn", "F": "CursorUp CarriageReturn",
		"G": "CursorCol", "`": "CursorCol", "I": "HorizontalTab", "L": "InsertLines",
		"M": "DeleteLines", "P": "DeleteChars", "S": "ScrollUp", "T": "ScrollDown",
		"X": "EraseChars", "Z": "HorizontalTabBack", "a": "CursorColRelative",
		"b": "PrintRepeat", "d": "CursorRow", "e": "CursorRowRelative",
	} {
		name, after, _ := strings.Cut(names, " ")
		for in, n := range map[string]int{"": 1, "0": 0, "1": 1, "7": 7, "70000": 65535, ";": 0, "1;2": -1, "?1": -1} {
			var w []string
			if n >= 0 {
				w = append(w, fmt.Sprint(name, " ", n))
				if after != "" {
					w = append(w, after)
				}
			}
			want(t, "\x1b["+in+final, w...)
		}
	}
}

func TestClampedParam(t *testing.T) {
	for final, name := range map[string]string{"@": "InsertBlanks", "'}": "InsertColumns", "'~": "DeleteColumns"} {
		for in, n := range map[string]int{"": 1, "0": 1, "1": 1, "9": 9} {
			want(t, "\x1b["+in+final, fmt.Sprint(name, " ", n))
		}
		want(t, "\x1b[1;2"+final)
		want(t, "\x1b[?1"+final)
	}
	want(t, "\x1b[1 @")
}

func TestCSI(t *testing.T) {
	for in, w := range map[string]string{
		"H": "CursorPos 1 1", "5H": "CursorPos 5 1", "5;6H": "CursorPos 5 6", "f": "CursorPos 1 1",
		";6f": "CursorPos 0 6", "5;6;7H": "", "?H": "",

		"22J": "EraseDisplay 22 false", "?22J": "EraseDisplay 22 true",
		"4J": "", "21J": "", "65535J": "", "0;1J": "", "??J": "",
		// The source does not accept 4.
		"3K": "", "4K": "", "0;1K": "", "??K": "",

		"c": "DeviceAttributes 0", "0c": "DeviceAttributes 0", ">c": "DeviceAttributes 1",
		"=c": "DeviceAttributes 2", "?c": "", "?>c": "",

		"1g": "", "3;3g": "", "?3g": "", "65539g": "",
		"?W": "", "2;2W": "", "??5W": "",

		"m": "SetAttributes [] 0", "1;4:3m": "SetAttributes [1 4 3] 2", "?m": "", "$1m": "",
		">m":      m("ModifyKeyFormat", mode.Mode(ansi.ModifyKeyLegacy)),
		">0m":     m("ModifyKeyFormat", mode.Mode(ansi.ModifyKeyLegacy)),
		">1m":     m("ModifyKeyFormat", mode.Mode(ansi.ModifyKeyCursorKeys)),
		">2m":     m("ModifyKeyFormat", mode.Mode(ansi.ModifyKeyFunctionKeys)),
		">2;2m":   m("ModifyKeyFormat", mode.Mode(ansi.ModifyKeyFunctionKeys)),
		">4m":     m("ModifyKeyFormat", mode.Mode(ansi.ModifyKeyOtherKeysNone)),
		">4;1m":   m("ModifyKeyFormat", mode.Mode(ansi.ModifyKeyOtherKeysNone)),
		">4;2m":   m("ModifyKeyFormat", mode.Mode(ansi.ModifyKeyOtherKeysNumeric)),
		">4;2;2m": "", ">3m": "", ">5m": "",

		"5n": "DeviceStatus 0", "6n": "DeviceStatus 1", "?6n": "DeviceStatus 2",
		"?996n": "DeviceStatus 3", "?998n": "DeviceStatus 4",
		"?5n": "", "996n": "", "n": "", "5;6n": "", "??6n": "", "=5n": "",
		">n":   m("ModifyKeyFormat", mode.Mode(ansi.ModifyKeyOtherKeysNumericExcept)),
		">4n":  m("ModifyKeyFormat", mode.Mode(ansi.ModifyKeyOtherKeysNumericExcept)),
		">>4n": "",

		"p": "", "!$p": "", "?$!p": "",
		"1\"p": "",

		"2\"q": "ProtectedMode 0", "3\"q": "", "1;1\"q": "",
		"2 q": "CursorStyle 2", "6 q": "CursorStyle 6", "7 q": "", "1;1 q": "",
		">q": "XTVersion", ">0q": "XTVersion", "?q": "",

		"r": "TopAndBottomMargin 0 0", "3r": "TopAndBottomMargin 3 0",
		"3;4r": "TopAndBottomMargin 3 4", "3;4;5r": "", ">r": "", "??r": "",
		"?6;99;7r": "RestoreMode 8|RestoreMode 9",
		"3s":       "LeftAndRightMargin 3 0", "3;4s": "LeftAndRightMargin 3 4", "3;4;5s": "",
		"?6;99;7s": "SaveMode 8|SaveMode 9", ">0;1s": "", ">2s": "", "=s": "", "??s": "",

		"?6;99;7h": "SetMode 8|SetMode 9", "4;99;20h": "SetMode 1|SetMode 3",
		"?6;99;7l": "ResetMode 8|ResetMode 9", "4;99;20l": "ResetMode 1|ResetMode 3",
		"??6h": "", "h": "", "l": "",

		"t": "", "?14t": "", "14;1t": "", "15t": "", "16;1t": "", "18;1t": "", "19;1t": "", "21;1t": "",
		"22t": "", "22;0;1;2t": "", "22;3t": "", "23;2;7t": "TitlePop 7",

		"?u": "KittyKeyboardQuery", ">u": "KittyKeyboardPush 0", ">31u": "KittyKeyboardPush 31",
		">32u": "", ">1;2u": "KittyKeyboardPush 0", "<3u": "KittyKeyboardPop 3",
		"<3;4u": "KittyKeyboardPop 1", "<0u": "KittyKeyboardPop 0",
		"=u": "KittyKeyboardSet 0 0", "=5u": "KittyKeyboardSet 0 5", "=5;1u": "KittyKeyboardSet 0 5",
		"=5;2u": "KittyKeyboardSet 1 5", "=5;3;9u": "KittyKeyboardSet 2 5",
		"=5;0u": "", "=5;4u": "", "=32u": "", "$u": "", "??u": "",

		"y": "", "1y": "", "1$y": "", "1*#y": "", "1;1;1;1;1;1*y": "", "255#y": "",

		"0$}": "ActiveStatusDisplay 0", "1$}": "ActiveStatusDisplay 1", "2$}": "", "$}": "",
		"0;0$}": "", "0}": "", "0\"}": "", "0\"~": "", "3~": "",
		"N": "", "x": "", "5;6x": "",
	} {
		var ws []string
		if w != "" {
			ws = strings.Split(w, "|")
		}
		want(t, "\x1b["+in, ws...)
	}
}

func TestESC(t *testing.T) {
	for in, w := range map[string]string{
		"7": "SaveCursor", "8": "RestoreCursor", "#8": "Decaln", "6": "BackIndex", "9": "ForwardIndex",
		"D": "Index", "E": "NextLine", "H": "TabSet", "M": "ReverseIndex",
		"N": "InvokeCharset 0 2 true", "O": "InvokeCharset 0 3 true",
		"V": "ProtectedMode 1", "W": "ProtectedMode 0", "Z": "DeviceAttributes 0", "c": "FullReset",
		"n": "InvokeCharset 0 2 false", "o": "InvokeCharset 0 3 false",
		"~": "InvokeCharset 1 1 false", "}": "InvokeCharset 1 2 false", "|": "InvokeCharset 1 3 false",
		"=": fmt.Sprint("SetMode ", mode.KeypadKeys), ">": fmt.Sprint("ResetMode ", mode.KeypadKeys),
		"\\": "", "B": "", "A": "", "0": "", "-B": "", "((B": "", "(C": "", "##8": "", "(8": "", "a": "",
	} {
		var ws []string
		if w != "" {
			ws = []string{w}
		}
		want(t, "\x1b"+in, ws...)
		if len(in) == 1 {
			want(t, "\x1b "+in)
		}
	}
	for i, slot := range "()*+" {
		for c, set := range map[string]charset.Charset{"A": charset.British, "B": charset.ASCII, "0": charset.DECSpecial} {
			want(t, "\x1b"+string(slot)+c, fmt.Sprint("ConfigureCharset ", i, " ", set))
		}
	}
}

func TestExecute(t *testing.T) {
	names := map[byte]string{
		5: "Enquiry", 7: "Bell", 8: "Backspace", 9: "HorizontalTab 1", 10: "Linefeed", 11: "Linefeed",
		12: "Linefeed", 13: "CarriageReturn", 14: "InvokeCharset 0 1 false", 15: "InvokeCharset 0 0 false",
	}
	for c := range byte(0x20) {
		if c == 0x1B {
			continue
		}
		var w []string
		if n := names[c]; n != "" {
			w = []string{n}
		}
		want(t, string(rune(c)), w...)
		if c == 0x18 || c == 0x1A {
			want(t, "\x1b["+string(rune(c)))
			want(t, "\x1b[1"+string(rune(c))+"m", "Print 109")
			continue
		}
		// Control characters run inside of sequences.
		want(t, "\x1b["+string(rune(c))+"5C", append(slices.Clone(w), "CursorRight 5")...)
		want(t, "\x1b[5"+string(rune(c))+"C", append(slices.Clone(w), "CursorRight 5")...)
	}
	want(t, "\x1b[5\x7fC", "CursorRight 5")
	// C1 in a sequence is the same as ESC and a byte.
	want(t, "\x1b[5\x84", "Index")
	want(t, "\x1b[\x8d", "ReverseIndex")
}

func TestOSC(t *testing.T) {
	for in, cmd := range map[string]any{
		"0;a":             "WindowTitle a",
		"1;a":             "",
		"7;file:///a":     "ReportPwd file:///a",
		"8;id=x;http://a": "StartHyperlink http://a x",
		"8;;":             "EndHyperlink",
		"9;hi":            "ShowDesktopNotification  hi",
		"777;notify;a;b":  "ShowDesktopNotification a b",
		"22;pointer":      fmt.Sprint("MouseShape ", mouse.Pointer),
		"22;nope":         "",
		"22;":             "MouseShapeReset",
		"52;c;?":          "",
		"9;4;1;50":        osc.ConEmuProgressReport{State: 1, Progress: 50, HasProgress: true},
		"9;1;100":         "ShowDesktopNotification  1;100",
		"99;;x":           "",
		"66;;x":           "",
		"3008;start=a":    "",
		"5522;type=read":  "",
		"72;t=a":          "",
	} {
		got := run(t, "\x1b]"+in+"\x07")
		w, text := cmd.(string)
		switch {
		case text && w == "":
			eq(t, len(got), 0)
		case text:
			eq(t, strings.Join(got, "|"), w)
		default:
			eq(t, len(got), 1)
			_, arg, _ := strings.Cut(got[0], " ")
			eq(t, arg, fmt.Sprint(cmd))
		}
	}
	for in, name := range map[string]string{
		"4;1;?": "ColorOperation", "133;A": "SemanticPrompt",
	} {
		got := run(t, "\x1b]"+in+"\x07")
		eq(t, len(got), 1)
		if !strings.HasPrefix(got[0], name+" ") {
			t.Fatal(got)
		}
	}
}

func TestUnknownOSC(t *testing.T) {
	r := &rec{}
	feed(New(r, Options{UnknownOSCMaxBytes: 5}), "\x1b]9999;abc\x07")
	eq(t, strings.Join(r.log, "|"), fmt.Sprint("UnknownOSC ", osc.Unknown{Content: "9999;", Truncated: true, Terminator: osc.BEL}))
	want(t, "\x1b]9999;abc\x07")
}

func TestDCS(t *testing.T) {
	want(t, "\x1bP1;2$qm\x1b\\", "DCSHook $ [1 2] q", "DCSPut 109", "DCSUnhook")
	want(t, "\x1bPq\x9c\x18", "DCSHook  [] q", "DCSPut 156", "DCSUnhook")
}

func TestAPCEnd(t *testing.T) {
	for end, term := range map[string]bool{"\x1b": true, "\x9c": true, "\x18": false, "\x1a": false, "\x85": false, "\x9b": false} {
		got := run(t, "\x1b_a"+end)
		eq(t, got[2], fmt.Sprint("APCEnd ", term))
	}
}

// TestMaxParams checks that the fast paths drop what the parser drops.
func TestMaxParams(t *testing.T) {
	for n := 22; n <= 27; n++ {
		for _, sep := range []string{";", ":"} {
			in := "\x1b[" + strings.TrimSuffix(strings.Repeat("1"+sep, n), sep) + "m"
			if got := run(t, in); (len(got) == 1) != (n <= parser.MaxParams) {
				t.Fatal(n, got)
			}
			run(t, "\x1b["+strings.Repeat(sep, n)+"m")
		}
	}
	// Colons are only for m.
	want(t, "\x1b[1:2H")
	want(t, "\x1b[1;2:3H")
}

// TestLongParams differs from the parser, whose counter of digits wraps at 256.
func TestLongParams(t *testing.T) {
	for _, n := range []int{255, 256, 257, 512} {
		for _, d := range "19" {
			in := "\x1b[" + strings.Repeat(string(d), n) + "C"
			s, r := newRec()
			feed(s, in)
			eq(t, strings.Join(r.log, "|"), "CursorRight 65535")
			s, r = newRec()
			for _, c := range []byte(in) {
				s.Next(c)
			}
			eq(t, strings.Join(r.log, "|"), "CursorRight 65535")
		}
	}
}

type skipper struct{ rec }

func (*skipper) Raw(a parser.Action, c byte, p *parser.Parser) bool {
	return a == parser.ActionCsiDispatch && p.CSI().Final == 'H' && c == 'H'
}

func TestRawSkip(t *testing.T) {
	h := &skipper{}
	feed(New(h, Options{}), "\x1b[1H\x1b[1A\x1b[H\x1b[A")
	eq(t, strings.Join(h.log, "|"), "CursorUp 1|CursorUp 1")
}

// TestBulk checks that text and strings are passed in runs.
func TestBulk(t *testing.T) {
	s, r := newRec()
	feed(s, "hello\nworld é\x1b_abc\x1b\\")
	eq(t, r.ascii, 0)
	eq(t, r.slices, 2)
	eq(t, r.apcPuts, 1)
	s, r = newRec()
	feed(s, "hello\nwo rld")
	eq(t, r.ascii, 2)
	eq(t, r.slices, 0)
	s, r = newRec()
	feed(s, "é ü\u00a0")
	eq(t, r.slices, 1)
	s, r = newRec()
	feed(s, "\x1b_\x1b\\")
	eq(t, r.apcPuts, 0)
}

// TestRandom compares the paths with random input that has many sequences.
func TestRandom(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	const alphabet = "\x1b\x1b\x1b\x1b[[[]P_^X\\;:;:0123456789?><=mhlABCq$ ! \"'#*\x07\x18\x1a\x7f\x80\x90\x9b\x9c\x9d\x9f\xff\xc3\xa9\n"
	for range 3000 {
		in := make([]byte, r.IntN(200))
		for i := range in {
			in[i] = alphabet[r.IntN(len(alphabet))]
		}
		// The digit counter of the parser wraps, but there are not that many
		// digits.
		ref := run(t, string(in))
		i := r.IntN(len(in) + 1)
		s, rr := newRec()
		s.NextSlice(in[:i])
		s.NextSlice(in[i:])
		if !slices.Equal(rr.log, ref) {
			t.Fatalf("%q at %d", in, i)
		}
	}
}

// rawFinals has the final bytes that Raw gets.
type rawFinals struct {
	Nop
	finals string
}

func (r *rawFinals) Raw(a parser.Action, c byte, p *parser.Parser) bool {
	if a == parser.ActionCsiDispatch {
		r.finals += string(p.CSI().Final)
	}
	return true
}

func TestRawFinals(t *testing.T) {
	for c := byte(0x40); c <= 0x7E; c++ {
		for _, p := range []string{"", "1", "?1"} {
			h := &rawFinals{}
			feed(New(h, Options{}), "\x1b["+p+string(c))
			eq(t, h.finals, string(c))
		}
	}
}
