package stream

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/ChrAlpha/tuidoc/internal/vt/internal/ansi"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/charset"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/kitty"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/mode"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/mouse"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/osc"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/parser"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/report"
)

// rec records the actions as text. Text and strings are recorded by character,
// so that the input can be split anywhere.
type rec struct {
	log []string

	// The calls with more than one character.
	slices, ascii int
	apcPuts       int
}

func (r *rec) add(name string, args ...any) {
	s := name
	for _, a := range args {
		s += fmt.Sprintf(" %v", a)
	}
	r.log = append(r.log, s)
}

func (r *rec) text(f func(string) bool) (s string) {
	for _, l := range r.log {
		if f(l) {
			s += l + "\n"
		}
	}
	return s
}

// has returns the actions with a name and without it.
func (r *rec) has(name string) (args []string) {
	for _, l := range r.log {
		if n, a, _ := strings.Cut(l, " "); n == name {
			args = append(args, a)
		}
	}
	return args
}

func (r *rec) printed() (cps []uint32) {
	for _, a := range r.has("Print") {
		var cp uint32
		fmt.Sscan(a, &cp)
		cps = append(cps, cp)
	}
	return cps
}

func (r *rec) apc() (s []byte) {
	for _, a := range r.has("APCPut") {
		var c byte
		fmt.Sscan(a, &c)
		s = append(s, c)
	}
	return s
}

func (r *rec) PrintSlice(cps []uint32) {
	r.slices++
	for _, cp := range cps {
		r.add("Print", cp)
	}
}

func (r *rec) PrintASCII(b []byte) {
	r.ascii++
	for _, c := range b {
		if c < 0x20 || c > 0x7F {
			panic("not printable ASCII")
		}
		r.add("Print", c)
	}
}

func (r *rec) APCPut(b []byte) {
	r.apcPuts++
	for _, c := range b {
		r.add("APCPut", c)
	}
}

func (r *rec) SetAttributes(a Attributes) {
	r.add("SetAttributes", slices.Clone(a.Params), a.ParamsSep)
}

func (r *rec) DCSHook(d parser.DCS) {
	r.add("DCSHook", string(d.Intermediates), slices.Clone(d.Params), string(d.Final))
}

func (r *rec) Print(a uint32)             { r.add("Print", a) }
func (r *rec) PrintRepeat(a int)          { r.add("PrintRepeat", a) }
func (r *rec) Bell()                      { r.add("Bell") }
func (r *rec) Backspace()                 { r.add("Backspace") }
func (r *rec) HorizontalTab(a uint16)     { r.add("HorizontalTab", a) }
func (r *rec) HorizontalTabBack(a uint16) { r.add("HorizontalTabBack", a) }
func (r *rec) Linefeed()                  { r.add("Linefeed") }
func (r *rec) CarriageReturn()            { r.add("CarriageReturn") }
func (r *rec) Enquiry()                   { r.add("Enquiry") }
func (r *rec) InvokeCharset(a charset.ActiveSlot, b charset.Slot, c bool) {
	r.add("InvokeCharset", a, b, c)
}
func (r *rec) ConfigureCharset(a charset.Slot, b charset.Charset) { r.add("ConfigureCharset", a, b) }
func (r *rec) CursorUp(a uint16)                                  { r.add("CursorUp", a) }
func (r *rec) CursorDown(a uint16)                                { r.add("CursorDown", a) }
func (r *rec) CursorLeft(a uint16)                                { r.add("CursorLeft", a) }
func (r *rec) CursorRight(a uint16)                               { r.add("CursorRight", a) }
func (r *rec) CursorCol(a uint16)                                 { r.add("CursorCol", a) }
func (r *rec) CursorRow(a uint16)                                 { r.add("CursorRow", a) }
func (r *rec) CursorColRelative(a uint16)                         { r.add("CursorColRelative", a) }
func (r *rec) CursorRowRelative(a uint16)                         { r.add("CursorRowRelative", a) }
func (r *rec) CursorPos(a uint16, b uint16)                       { r.add("CursorPos", a, b) }
func (r *rec) CursorStyle(a ansi.CursorStyle)                     { r.add("CursorStyle", a) }
func (r *rec) SaveCursor()                                        { r.add("SaveCursor") }
func (r *rec) RestoreCursor()                                     { r.add("RestoreCursor") }
func (r *rec) EraseDisplay(a ansi.EraseDisplay, b bool)           { r.add("EraseDisplay", a, b) }
func (r *rec) EraseLine(a ansi.EraseLine, b bool)                 { r.add("EraseLine", a, b) }
func (r *rec) EraseChars(a int)                                   { r.add("EraseChars", a) }
func (r *rec) DeleteChars(a int)                                  { r.add("DeleteChars", a) }
func (r *rec) DeleteLines(a int)                                  { r.add("DeleteLines", a) }
func (r *rec) DeleteColumns(a int)                                { r.add("DeleteColumns", a) }
func (r *rec) InsertBlanks(a int)                                 { r.add("InsertBlanks", a) }
func (r *rec) InsertLines(a int)                                  { r.add("InsertLines", a) }
func (r *rec) InsertColumns(a int)                                { r.add("InsertColumns", a) }
func (r *rec) ScrollUp(a int)                                     { r.add("ScrollUp", a) }
func (r *rec) ScrollDown(a int)                                   { r.add("ScrollDown", a) }
func (r *rec) Index()                                             { r.add("Index") }
func (r *rec) NextLine()                                          { r.add("NextLine") }
func (r *rec) ReverseIndex()                                      { r.add("ReverseIndex") }
func (r *rec) BackIndex()                                         { r.add("BackIndex") }
func (r *rec) ForwardIndex()                                      { r.add("ForwardIndex") }
func (r *rec) Decaln()                                            { r.add("Decaln") }
func (r *rec) TabClearCurrent()                                   { r.add("TabClearCurrent") }
func (r *rec) TabClearAll()                                       { r.add("TabClearAll") }
func (r *rec) TabSet()                                            { r.add("TabSet") }
func (r *rec) TabReset()                                          { r.add("TabReset") }
func (r *rec) FullReset()                                         { r.add("FullReset") }
func (r *rec) SoftReset()                                         { r.add("SoftReset") }
func (r *rec) SetMode(a mode.Mode)                                { r.add("SetMode", a) }
func (r *rec) ResetMode(a mode.Mode)                              { r.add("ResetMode", a) }
func (r *rec) SaveMode(a mode.Mode)                               { r.add("SaveMode", a) }
func (r *rec) RestoreMode(a mode.Mode)                            { r.add("RestoreMode", a) }
func (r *rec) RequestMode(a mode.Mode)                            { r.add("RequestMode", a) }
func (r *rec) RequestUnknownMode(a mode.Tag)                      { r.add("RequestUnknownMode", a) }
func (r *rec) ModifyKeyFormat(a ansi.ModifyKeyFormat)             { r.add("ModifyKeyFormat", a) }
func (r *rec) MouseShiftCapture(a bool)                           { r.add("MouseShiftCapture", a) }
func (r *rec) ProtectedMode(a ansi.ProtectedMode)                 { r.add("ProtectedMode", a) }
func (r *rec) ActiveStatusDisplay(a ansi.StatusDisplay)           { r.add("ActiveStatusDisplay", a) }
func (r *rec) TopAndBottomMargin(a uint16, b uint16)              { r.add("TopAndBottomMargin", a, b) }
func (r *rec) LeftAndRightMargin(a uint16, b uint16)              { r.add("LeftAndRightMargin", a, b) }
func (r *rec) LeftAndRightMarginAmbiguous()                       { r.add("LeftAndRightMarginAmbiguous") }
func (r *rec) SizeReport(a ansi.SizeReport)                       { r.add("SizeReport", a) }
func (r *rec) TitlePush(a uint16)                                 { r.add("TitlePush", a) }
func (r *rec) TitlePop(a uint16)                                  { r.add("TitlePop", a) }
func (r *rec) ResizeWindow(a uint16, b uint16)                    { r.add("ResizeWindow", a, b) }
func (r *rec) XTVersion()                                         { r.add("XTVersion") }
func (r *rec) DeviceAttributes(a report.DARequest)                { r.add("DeviceAttributes", a) }
func (r *rec) DeviceStatus(a report.StatusRequest)                { r.add("DeviceStatus", a) }
func (r *rec) KittyKeyboardQuery()                                { r.add("KittyKeyboardQuery") }
func (r *rec) KittyKeyboardPush(a kitty.Flags)                    { r.add("KittyKeyboardPush", a) }
func (r *rec) KittyKeyboardPop(a uint16)                          { r.add("KittyKeyboardPop", a) }
func (r *rec) KittyKeyboardSet(a kitty.SetMode, b kitty.Flags)    { r.add("KittyKeyboardSet", a, b) }
func (r *rec) DCSPut(a byte)                                      { r.add("DCSPut", a) }
func (r *rec) DCSUnhook()                                         { r.add("DCSUnhook") }
func (r *rec) APCStart()                                          { r.add("APCStart") }
func (r *rec) APCEnd(a bool)                                      { r.add("APCEnd", a) }
func (r *rec) WindowTitle(a string)                               { r.add("WindowTitle", a) }
func (r *rec) ReportPwd(a string)                                 { r.add("ReportPwd", a) }
func (r *rec) ShowDesktopNotification(a string, b string)         { r.add("ShowDesktopNotification", a, b) }
func (r *rec) ProgressReport(a osc.ConEmuProgressReport)          { r.add("ProgressReport", a) }
func (r *rec) StartHyperlink(a string, b string)                  { r.add("StartHyperlink", a, b) }
func (r *rec) EndHyperlink()                                      { r.add("EndHyperlink") }
func (r *rec) MouseShape(a mouse.Shape)                           { r.add("MouseShape", a) }
func (r *rec) MouseShapeReset()                                   { r.add("MouseShapeReset") }
func (r *rec) ColorOperation(a osc.ColorOperation)                { r.add("ColorOperation", a) }
func (r *rec) SemanticPrompt(a osc.SemanticPrompt)                { r.add("SemanticPrompt", a) }
func (r *rec) ProgramStatusQuery(a osc.ProgramStatusQuery)        { r.add("ProgramStatusQuery", a) }
func (r *rec) ProgramStatusReport(a osc.ProgramStatusReport)      { r.add("ProgramStatusReport", a) }
func (r *rec) UnknownOSC(a osc.Unknown)                           { r.add("UnknownOSC", a) }

// rawRec is a rec that makes every byte go through the state table.
type rawRec struct{ rec }

func (*rawRec) Raw(parser.Action, byte, *parser.Parser) bool { return false }

func newRec() (*Stream, *rec) {
	r := &rec{}
	return New(r, Options{}), r
}

func newRaw() (*Stream, *rec) {
	r := &rawRec{}
	return New(r, Options{}), &r.rec
}

// run returns the actions of input, which must be the same byte by byte.
func run(t *testing.T, in string) []string {
	t.Helper()
	s, r := newRec()
	s.NextSlice([]byte(in))
	s2, r2 := newRec()
	for _, c := range []byte(in) {
		s2.Next(c)
	}
	s3, r3 := newRaw()
	s3.NextSlice([]byte(in))
	if !slices.Equal(r.log, r2.log) || !slices.Equal(r.log, r3.log) {
		t.Fatalf("%q:\nslice %q\nbytes %q\nraw   %q", in, r.log, r2.log, r3.log)
	}
	return r.log
}

// want checks the actions of input.
func want(t *testing.T, in string, actions ...string) {
	t.Helper()
	if got := run(t, in); !slices.Equal(got, actions) {
		t.Fatalf("%q: got %q, want %q", in, got, actions)
	}
}

func eq[T comparable](t *testing.T, got, want T) {
	t.Helper()
	if got != want {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func feed(s *Stream, in string) { s.NextSlice([]byte(in)) }
