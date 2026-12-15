// Ported from Ghostty src/terminal/stream_terminal.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package terminal

import (
	"fmt"

	"github.com/ChrAlpha/tuidoc/internal/vt/internal/ansi"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/charset"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/kitty"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/mode"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/mouse"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/osc"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/parser"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/report"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/stream"
)

// Handler is a [stream.Handler] that changes a terminal. Without effects it only
// changes the state of the terminal and answers nothing.
type Handler struct {
	Terminal *Terminal

	// Failed is set after an action on the terminal failed because a page has
	// no more room. Everything continues. Responses and the like do not set
	// it.
	Failed bool

	Effects Effects

	// TitleReport allows to report the title. Programs control it, so this can
	// be used to send input to other programs.
	TitleReport bool
}

// Effects are called for what is not only a state of the terminal. Each can be
// nil. They are called while the stream handles input, and must not feed it.
// Slices are only valid during the call.
type Effects struct {
	// WritePTY gets the answers to programs.
	WritePTY func([]byte)

	// Bell is called for BEL.
	Bell func()

	// DesktopNotification is called for OSC 9 and OSC 777.
	DesktopNotification func(title, body string)

	// ColorScheme answers CSI ? 996 n. ok is false to ignore it.
	ColorScheme func() (_ report.ColorScheme, ok bool)

	// DeviceAttributes answers DA.
	DeviceAttributes func() report.Attributes

	// Enquiry answers ENQ, with less than 256 bytes.
	Enquiry func() string

	// Size answers reports of the size. ok is false to ignore them.
	Size func() (_ report.Size, ok bool)

	// TitleChanged and PwdChanged are called after programs changed the title
	// or the working directory.
	TitleChanged func()
	PwdChanged   func()

	// ProgressReport is called for OSC 9;4.
	ProgressReport func(osc.ConEmuProgressReport)

	// ProgramStatus is called for OSC 7501. If it is set, the query of support
	// is answered. After a full reset it is called to remove everything.
	ProgramStatus func(osc.ProgramStatusReport)

	// SemanticPrompt is called for steps of a command, after the terminal
	// changed.
	SemanticPrompt func(SemanticPrompt)

	// Reset is called after a full reset, also of the title and the working
	// directory. ProgressReport and ProgramStatus are called before it.
	Reset func()

	// ResizeWindow is called if a program wants another size, in cells. 0 keeps
	// a dimension.
	ResizeWindow func(rows, cols uint16)

	// XTVersion is the name and version, up to 256 bytes. Without it they are
	// those of the source, because programs use them to detect features.
	XTVersion func() string

	// EraseScrollback is called for ED 3, which erases the scrollback.
	EraseScrollback func()

	// RenderHold is called with true if the program asks not to update the
	// screen, and with false at the end: with the mode 2026, a full reset, or
	// [Handler.Resize]. The terminal then has the frame that should be shown.
	// There is no time limit, so there must be one for the display.
	RenderHold func(bool)

	// UnknownOSC is called for other operating system commands, if there is a
	// limit for them, see [stream.Options]. Canceled ones are not reported.
	UnknownOSC func(osc.Unknown)
}

// SemanticPrompt is a step of a command, which a shell reports with OSC 133.
// Shells can repeat or skip steps.
type SemanticPrompt struct {
	Kind SemanticPromptKind

	// Prompt is which prompt starts.
	Prompt osc.PromptKind

	// ExitCode is the one of a command that ended, if HasExitCode is set.
	ExitCode    int32
	HasExitCode bool

	// Command is the command line before the output, if it is known.
	Command string

	// Err describes an error of a command that ended, if the shell does.
	Err string
}

// SemanticPromptKind is the kind of a step.
type SemanticPromptKind uint8

// Steps of a command.
const (
	SemanticPromptStart SemanticPromptKind = iota + 1
	SemanticInputStart
	SemanticOutputStart
	SemanticCommandEnd
)

var _ stream.Handler = (*Handler)(nil)

// NewHandler returns a handler.
func NewHandler(t *Terminal) *Handler {
	return &Handler{Terminal: t}
}

// Resize changes the size of the terminal, and reports it to a program that
// wants it.
func (h *Handler) Resize(r Resize) error {
	held := h.Terminal.Modes.Get(mode.SynchronizedOutput)
	if err := h.Terminal.Resize(r); err != nil {
		return err
	}
	if held {
		h.renderHold(false)
	}
	if r.Cell != nil && h.Terminal.Modes.Get(mode.InBandSizeReports) {
		h.writePTY(report.Size{
			Rows:       uint16(r.Rows),
			Columns:    uint16(r.Cols),
			CellWidth:  r.Cell.Width,
			CellHeight: r.Cell.Height,
		}.Append(nil, report.SizeMode2048))
	}
	return nil
}

func (h *Handler) writePTY(b []byte) {
	if h.Effects.WritePTY != nil && len(b) > 0 {
		h.Effects.WritePTY(b)
	}
}

func (h *Handler) writef(format string, args ...any) { h.writePTY(fmt.Appendf(nil, format, args...)) }

func (h *Handler) check(err error) {
	if err != nil {
		h.Failed = true
	}
}

func (h *Handler) Print(cp uint32)         { h.check(h.Terminal.Print(cp)) }
func (h *Handler) PrintSlice(cps []uint32) { h.check(h.Terminal.PrintSlice(cps)) }
func (h *Handler) PrintASCII(b []byte)     { h.check(h.Terminal.PrintASCII(b)) }
func (h *Handler) PrintRepeat(n int)       { h.check(h.Terminal.PrintRepeat(n)) }

func (h *Handler) Bell() {
	if h.Effects.Bell != nil {
		h.Effects.Bell()
	}
}

func (h *Handler) Backspace()      { h.Terminal.Backspace() }
func (h *Handler) Linefeed()       { h.Terminal.Linefeed() }
func (h *Handler) CarriageReturn() { h.Terminal.CarriageReturn() }

func (h *Handler) HorizontalTab(n uint16)     { h.tab(n, h.Terminal.HorizontalTab) }
func (h *Handler) HorizontalTabBack(n uint16) { h.tab(n, h.Terminal.HorizontalTabBack) }

func (h *Handler) tab(n uint16, f func()) {
	for range n {
		x := h.Terminal.cursor().X
		f()
		if h.Terminal.cursor().X == x {
			return
		}
	}
}

func (h *Handler) Enquiry() {
	if h.Effects.Enquiry == nil {
		return
	}
	if s := h.Effects.Enquiry(); len(s) < 256 {
		h.writePTY([]byte(s))
	}
}

func (h *Handler) InvokeCharset(bank charset.ActiveSlot, slot charset.Slot, locking bool) {
	// The source calls it locking, but it is set for single shifts.
	h.Terminal.InvokeCharset(bank, slot, locking)
}

func (h *Handler) ConfigureCharset(slot charset.Slot, c charset.Charset) {
	h.Terminal.ConfigureCharset(slot, c)
}

func (h *Handler) CursorUp(n uint16)              { h.Terminal.CursorUp(int(n)) }
func (h *Handler) CursorDown(n uint16)            { h.Terminal.CursorDown(int(n)) }
func (h *Handler) CursorLeft(n uint16)            { h.Terminal.CursorLeft(int(n)) }
func (h *Handler) CursorRight(n uint16)           { h.Terminal.CursorRight(int(n)) }
func (h *Handler) CursorCol(col uint16)           { h.Terminal.SetCursorCol(int(col)) }
func (h *Handler) CursorRow(row uint16)           { h.Terminal.SetCursorRow(int(row)) }
func (h *Handler) CursorColRelative(n uint16)     { h.Terminal.CursorColRelative(int(n)) }
func (h *Handler) CursorRowRelative(n uint16)     { h.Terminal.CursorRowRelative(int(n)) }
func (h *Handler) CursorPos(row, col uint16)      { h.Terminal.SetCursorPos(int(row), int(col)) }
func (h *Handler) CursorStyle(s ansi.CursorStyle) { h.Terminal.SetCursorStyle(s) }
func (h *Handler) SaveCursor()                    { h.Terminal.SaveCursor() }
func (h *Handler) RestoreCursor()                 { h.Terminal.RestoreCursor() }

func (h *Handler) EraseDisplay(e ansi.EraseDisplay, protected bool) {
	h.Terminal.EraseDisplay(e, protected)
	if e == ansi.EraseDisplayScrollback && h.Effects.EraseScrollback != nil {
		h.Effects.EraseScrollback()
	}
}

func (h *Handler) EraseLine(e ansi.EraseLine, protected bool) { h.Terminal.EraseLine(e, protected) }

func (h *Handler) EraseChars(n int)    { h.Terminal.EraseChars(n) }
func (h *Handler) DeleteChars(n int)   { h.Terminal.DeleteChars(n) }
func (h *Handler) DeleteLines(n int)   { h.Terminal.DeleteLines(n) }
func (h *Handler) DeleteColumns(n int) { h.Terminal.DeleteColumns(n) }
func (h *Handler) InsertBlanks(n int)  { h.Terminal.InsertBlanks(n) }
func (h *Handler) InsertLines(n int)   { h.Terminal.InsertLines(n) }
func (h *Handler) InsertColumns(n int) { h.Terminal.InsertColumns(n) }
func (h *Handler) ScrollUp(n int)      { h.Terminal.ScrollUp(n) }
func (h *Handler) ScrollDown(n int)    { h.Terminal.ScrollDown(n) }
func (h *Handler) Index()              { h.Terminal.Index() }

func (h *Handler) NextLine() {
	h.Terminal.Index()
	h.Terminal.CarriageReturn()
}

func (h *Handler) ReverseIndex() { h.Terminal.ReverseIndex() }
func (h *Handler) BackIndex()    { h.Terminal.BackIndex() }
func (h *Handler) ForwardIndex() { h.Terminal.ForwardIndex() }
func (h *Handler) Decaln()       { h.check(h.Terminal.Decaln()) }

func (h *Handler) TabClearCurrent() { h.Terminal.TabClear(ansi.TabClearCurrent) }
func (h *Handler) TabClearAll()     { h.Terminal.TabClear(ansi.TabClearAll) }
func (h *Handler) TabSet()          { h.Terminal.TabSet() }
func (h *Handler) TabReset()        { h.Terminal.TabReset() }

func (h *Handler) FullReset() {
	held := h.Terminal.Modes.Get(mode.SynchronizedOutput)
	h.Terminal.FullReset()
	if held {
		h.renderHold(false)
	}
	h.ProgressReport(osc.ConEmuProgressReport{State: osc.ProgressRemove})
	h.ProgramStatusReport(osc.ProgramStatusReport{State: osc.ProgramClear})
	if h.Effects.Reset != nil {
		h.Effects.Reset()
	}
}

func (h *Handler) SoftReset() { h.Terminal.SoftReset() }

func (h *Handler) renderHold(held bool) {
	if h.Effects.RenderHold != nil {
		h.Effects.RenderHold(held)
	}
}

func (h *Handler) SetMode(m mode.Mode)   { h.setMode(m, true) }
func (h *Handler) ResetMode(m mode.Mode) { h.setMode(m, false) }
func (h *Handler) SaveMode(m mode.Mode)  { h.Terminal.Modes.Save(m) }

func (h *Handler) RestoreMode(m mode.Mode) {
	s := &h.Terminal.Modes
	old := s.Get(m)
	v := s.Restore(m)
	if m == mode.SynchronizedOutput {
		// So that the change is noticed.
		s.Set(m, old)
	}
	h.setMode(m, v)
}

func (h *Handler) setMode(m mode.Mode, v bool) {
	t := h.Terminal
	if m == mode.SynchronizedOutput && t.Modes.Get(m) == v {
		// During a hold the screen is not ready to be shown.
		return
	}
	t.Modes.Set(m, v)

	event := func(e mouse.Event) {
		if !v {
			e = mouse.EventNone
		}
		t.Flags.MouseEvent = e
	}
	format := func(f mouse.Format) {
		if !v {
			f = mouse.FormatX10
		}
		t.Flags.MouseFormat = f
	}
	switch m {
	case mode.SynchronizedOutput:
		h.renderHold(v)
	case mode.Origin:
		t.SetCursorPos(1, 1)
	case mode.EnableLeftAndRightMargin:
		if !v {
			t.Region.Left, t.Region.Right = 0, t.Cols-1
		}
	case mode.AltScreenLegacy:
		t.SwitchScreenMode(Switch47, v)
	case mode.AltScreen:
		t.SwitchScreenMode(Switch1047, v)
	case mode.AltScreenSaveCursorClearEnter:
		t.SwitchScreenMode(Switch1049, v)
	case mode.SaveCursor:
		if v {
			t.SaveCursor()
		} else {
			t.RestoreCursor()
		}
	case mode.Columns132:
		h.check(t.Deccolm(v))
	case mode.InBandSizeReports:
		// A program that enables it late needs the size now.
		if v {
			h.reportSize(report.SizeMode2048)
		}
	case mode.ReportVisibility:
		if v {
			h.reportVisibility()
		}
	case mode.MouseEventX10:
		event(mouse.EventX10)
	case mode.MouseEventNormal:
		event(mouse.EventNormal)
	case mode.MouseEventButton:
		event(mouse.EventButton)
	case mode.MouseEventAny:
		event(mouse.EventAny)
	case mode.MouseFormatUTF8:
		format(mouse.FormatUTF8)
	case mode.MouseFormatSGR:
		format(mouse.FormatSGR)
	case mode.MouseFormatURXVT:
		format(mouse.FormatURXVT)
	case mode.MouseFormatSGRPixels:
		format(mouse.FormatSGRPixels)
	}
}

func (h *Handler) RequestMode(m mode.Mode) {
	h.writePTY(h.Terminal.Modes.Report(m.Tag()).Append(nil))
}

func (h *Handler) RequestUnknownMode(m mode.Tag) {
	h.writePTY(h.Terminal.Modes.Report(m).Append(nil))
}

func (h *Handler) ModifyKeyFormat(f ansi.ModifyKeyFormat) {
	h.Terminal.Flags.ModifyOtherKeys2 = f == ansi.ModifyKeyOtherKeysNumeric
}

func (h *Handler) MouseShiftCapture(v bool) {
	h.Terminal.Flags.MouseShiftCapture = ShiftCaptureFalse
	if v {
		h.Terminal.Flags.MouseShiftCapture = ShiftCaptureTrue
	}
}

func (h *Handler) ProtectedMode(m ansi.ProtectedMode)       { h.Terminal.SetProtectedMode(m) }
func (h *Handler) ActiveStatusDisplay(d ansi.StatusDisplay) { h.Terminal.StatusDisplay = d }

func (h *Handler) TopAndBottomMargin(top, bottom uint16) {
	h.Terminal.SetTopAndBottomMargin(int(top), int(bottom))
}

func (h *Handler) LeftAndRightMargin(left, right uint16) {
	h.Terminal.SetLeftAndRightMargin(int(left), int(right))
}

func (h *Handler) LeftAndRightMarginAmbiguous() {
	if h.Terminal.Modes.Get(mode.EnableLeftAndRightMargin) {
		h.Terminal.SetLeftAndRightMargin(0, 0)
	} else {
		h.Terminal.SaveCursor()
	}
}

func (h *Handler) SetAttributes(a stream.Attributes) {
	h.check(h.Terminal.SetAttributes(a.Parser()))
}

func (h *Handler) SizeReport(r ansi.SizeReport) {
	switch r {
	case ansi.SizeReport14:
		h.reportSize(report.SizeCSI14t)
	case ansi.SizeReport16:
		h.reportSize(report.SizeCSI16t)
	case ansi.SizeReport18:
		h.reportSize(report.SizeCSI18t)
	case ansi.SizeReport19:
		h.reportSize(report.SizeCSI19t)
	case ansi.SizeReport21:
		if h.TitleReport {
			h.writef("\x1b]l%s\x1b\\", h.Terminal.Title)
		}
	}
}

func (h *Handler) reportSize(style report.SizeStyle) {
	if h.Effects.Size == nil {
		return
	}
	if s, ok := h.Effects.Size(); ok {
		h.writePTY(s.Append(nil, style))
	}
}

func (h *Handler) TitlePush(uint16) {}
func (h *Handler) TitlePop(uint16)  {}

func (h *Handler) ResizeWindow(rows, cols uint16) {
	if h.Effects.ResizeWindow != nil {
		h.Effects.ResizeWindow(rows, cols)
	}
}

// maxXTVersion is the limit of the answer to XTVERSION.
const maxXTVersion = 281

func (h *Handler) XTVersion() {
	v := ""
	if h.Effects.XTVersion != nil {
		v = h.Effects.XTVersion()
	}
	if v == "" {
		v = "libghostty"
	}
	if len(v) <= maxXTVersion {
		h.writef("\x1bP>|%s\x1b\\", v)
	}
}

func (h *Handler) DeviceAttributes(r report.DARequest) {
	if h.Effects.DeviceAttributes != nil {
		h.writePTY(h.Effects.DeviceAttributes().Append(nil, r))
	}
}

// DeviceStatus answers with the position of the cursor, which is relative to the
// region in origin mode. There is only one page.
func (h *Handler) DeviceStatus(r report.StatusRequest) {
	row, col := h.Terminal.cursorPos()
	switch r {
	case report.OperatingStatus:
		h.writef("\x1b[0n")
	case report.CursorPosition:
		h.writef("\x1b[%d;%dR", row, col)
	case report.CursorPositionExtended:
		h.writef("\x1b[?%d;%d;1R", row, col)
	case report.ColorSchemeStatus:
		if h.Effects.ColorScheme == nil {
			return
		}
		if c, ok := h.Effects.ColorScheme(); ok {
			h.writePTY(c.Append(nil))
		}
	case report.VisibilityStatus:
		h.reportVisibility()
	}
}

func (h *Handler) reportVisibility() {
	v := report.NotVisible
	if h.Terminal.Flags.Visible {
		v = report.PotentiallyVisible
	}
	h.writePTY(v.Append(nil))
}

func (h *Handler) keyboard() *kitty.FlagStack { return &h.Terminal.Screen().KittyKeyboard }

func (h *Handler) KittyKeyboardQuery()             { h.writef("\x1b[?%du", h.keyboard().Current()) }
func (h *Handler) KittyKeyboardPush(f kitty.Flags) { h.keyboard().Push(f) }
func (h *Handler) KittyKeyboardPop(n uint16)       { h.keyboard().Pop(int(n)) }

func (h *Handler) KittyKeyboardSet(m kitty.SetMode, f kitty.Flags) { h.keyboard().Set(m, f) }

// Device control strings are not answered, DECRQSS and XTGETTCAP among them,
// so they are ignored.
func (h *Handler) DCSHook(parser.DCS) {}
func (h *Handler) DCSPut(byte)        {}
func (h *Handler) DCSUnhook()         {}

// The protocols of application program commands, Kitty graphics and glyphs,
// are not implemented, so they are ignored.
func (h *Handler) APCStart()     {}
func (h *Handler) APCPut([]byte) {}
func (h *Handler) APCEnd(bool)   {}

// maxTitle and maxPwd are limits, because titles come from programs. A path can
// have 4096 bytes on Linux.
const (
	maxTitle = 1024
	maxPwd   = 4096
)

func (h *Handler) WindowTitle(s string) {
	h.Terminal.Title = s[:min(len(s), maxTitle)]
	if h.Effects.TitleChanged != nil {
		h.Effects.TitleChanged()
	}
}

func (h *Handler) ReportPwd(url string) {
	h.Terminal.Pwd = url[:min(len(url), maxPwd)]
	if h.Effects.PwdChanged != nil {
		h.Effects.PwdChanged()
	}
}

func (h *Handler) ShowDesktopNotification(title, body string) {
	if h.Effects.DesktopNotification != nil {
		h.Effects.DesktopNotification(title, body)
	}
}

func (h *Handler) ProgressReport(r osc.ConEmuProgressReport) {
	if h.Effects.ProgressReport != nil {
		h.Effects.ProgressReport(r)
	}
}

func (h *Handler) StartHyperlink(uri, id string) {
	h.check(h.Terminal.Screen().StartHyperlink(uri, id, id != ""))
}

func (h *Handler) EndHyperlink() { h.Terminal.Screen().EndHyperlink() }

func (h *Handler) MouseShape(s mouse.Shape) { h.Terminal.MouseShape = s }
func (h *Handler) MouseShapeReset()         { h.Terminal.MouseShape = mouse.Text }

func (h *Handler) SemanticPrompt(p osc.SemanticPrompt) {
	h.Terminal.SemanticPrompt(p)
	if h.Effects.SemanticPrompt == nil {
		return
	}
	var e SemanticPrompt
	switch p.Action {
	case osc.FreshLine:
		return
	case osc.FreshLineNewPrompt, osc.NewCommand, osc.PromptStart:
		e.Kind = SemanticPromptStart
		e.Prompt, _ = p.PromptKind()
	case osc.EndPromptStartInput, osc.EndPromptStartInputTerminateEOL:
		e.Kind = SemanticInputStart
	case osc.EndInputStartOutput:
		e.Kind = SemanticOutputStart
		if s, err := p.CommandLine(); err == nil {
			e.Command = s
		}
	case osc.EndCommand:
		e.Kind = SemanticCommandEnd
		e.ExitCode, e.HasExitCode = p.ExitCode()
		e.Err, _ = p.Err()
	}
	h.Effects.SemanticPrompt(e)
}

func (h *Handler) ProgramStatusQuery(q osc.ProgramStatusQuery) {
	if h.Effects.ProgramStatus != nil {
		h.writef("\x1b]7501;%s%s", osc.StatusQueryReply, q.Terminator)
	}
}

func (h *Handler) ProgramStatusReport(r osc.ProgramStatusReport) {
	if h.Effects.ProgramStatus != nil {
		h.Effects.ProgramStatus(r)
	}
}

func (h *Handler) UnknownOSC(u osc.Unknown) {
	if h.Effects.UnknownOSC != nil {
		h.Effects.UnknownOSC(u)
	}
}
