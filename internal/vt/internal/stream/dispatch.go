// Ported from Ghostty src/terminal/stream.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package stream

import (
	"unicode/utf8"

	"github.com/ChrAlpha/tuidoc/internal/vt/internal/ansi"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/charset"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/kitty"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/mode"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/mouse"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/osc"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/parser"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/report"
)

// execute runs a control character.
func (s *Stream) execute(c byte) {
	h := s.Handler
	// C1 is the same as ESC and a byte.
	if c > 0x7F {
		s.esc(parser.ESC{Final: c - 0x40})
		return
	}
	switch ansi.C0(c) {
	case ansi.ENQ:
		h.Enquiry()
	case ansi.BEL:
		h.Bell()
	case ansi.BS:
		h.Backspace()
	case ansi.HT:
		h.HorizontalTab(1)
	case ansi.LF, ansi.VT, ansi.FF:
		h.Linefeed()
	case ansi.CR:
		h.CarriageReturn()
	case ansi.SO:
		h.InvokeCharset(charset.GL, charset.G1, false)
	case ansi.SI:
		h.InvokeCharset(charset.GL, charset.G0, false)
	}
}

// csi runs a control sequence. Invalid ones are ignored.
func (s *Stream) csi(in parser.CSI) {
	h, p := s.Handler, in.Params

	// inter is the intermediate, 0 if there is none, or 0xFF if there are more.
	inter := byte(0xFF)
	switch len(in.Intermediates) {
	case 0:
		inter = 0
	case 1:
		inter = in.Intermediates[0]
	}

	// Many sequences have one parameter, which is 1 by default, and no
	// intermediates.
	one, ok := uint16(1), inter == 0 && len(p) <= 1
	if len(p) == 1 {
		one = p[0]
	}
	n := int(one)

	switch in.Final {
	case 'A', 'k': // CUU
		if ok {
			h.CursorUp(one)
		}
	case 'B': // CUD
		if ok {
			h.CursorDown(one)
		}
	case 'C': // CUF
		if ok {
			h.CursorRight(one)
		}
	case 'D', 'j': // CUB
		if ok {
			h.CursorLeft(one)
		}
	case 'E': // CNL
		if ok {
			h.CursorDown(one)
			h.CarriageReturn()
		}
	case 'F': // CPL
		if ok {
			h.CursorUp(one)
			h.CarriageReturn()
		}
	case 'G', '`': // HPA
		if ok {
			h.CursorCol(one)
		}

	case 'H', 'f': // CUP
		switch {
		case inter != 0:
		case len(p) == 0:
			h.CursorPos(1, 1)
		case len(p) == 1:
			h.CursorPos(p[0], 1)
		case len(p) == 2:
			h.CursorPos(p[0], p[1])
		}

	case 'I': // CHT
		if ok {
			h.HorizontalTab(one)
		}

	case 'J': // ED
		if inter != 0 && inter != '?' || len(p) > 1 {
			return
		}
		e := ansi.EraseDisplayBelow
		if len(p) == 1 {
			e = ansi.EraseDisplay(p[0])
		}
		switch e {
		case ansi.EraseDisplayBelow, ansi.EraseDisplayAbove, ansi.EraseDisplayComplete,
			ansi.EraseDisplayScrollback, ansi.EraseDisplayScrollComplete:
			h.EraseDisplay(e, inter == '?')
		}

	case 'K': // EL
		if inter != 0 && inter != '?' || len(p) > 1 {
			return
		}
		e := ansi.EraseLineRight
		if len(p) == 1 {
			e = ansi.EraseLine(p[0])
		}
		// The source does not accept EraseLineRightUnlessPendingWrap here.
		if e <= ansi.EraseLineComplete {
			h.EraseLine(e, inter == '?')
		}

	case 'L': // IL
		if ok {
			h.InsertLines(n)
		}
	case 'M': // DL
		if ok {
			h.DeleteLines(n)
		}
	case 'P': // DCH
		if ok {
			h.DeleteChars(n)
		}
	case 'S': // SU
		if ok {
			h.ScrollUp(n)
		}
	case 'T': // SD
		if ok {
			h.ScrollDown(n)
		}

	case 'W': // CTC
		switch {
		case inter == 0 && (len(p) == 0 || len(p) == 1 && p[0] == 0):
			h.TabSet()
		case inter == 0 && len(p) == 1 && p[0] == 2:
			h.TabClearCurrent()
		case inter == 0 && len(p) == 1 && p[0] == 5:
			h.TabClearAll()
		case inter == '?' && len(p) == 1 && p[0] == 5:
			h.TabReset()
		}

	case 'X': // ECH
		if ok {
			h.EraseChars(n)
		}
	case 'Z': // CBT
		if ok {
			h.HorizontalTabBack(one)
		}
	case 'a': // HPR
		if ok {
			h.CursorColRelative(one)
		}
	case 'b': // REP
		if ok {
			h.PrintRepeat(n)
		}

	case 'c': // DA
		switch inter {
		case 0:
			h.DeviceAttributes(report.DAPrimary)
		case '>':
			h.DeviceAttributes(report.DASecondary)
		case '=':
			h.DeviceAttributes(report.DATertiary)
		}

	case 'd': // VPA
		if ok {
			h.CursorRow(one)
		}
	case 'e': // VPR
		if ok {
			h.CursorRowRelative(one)
		}

	case 'g': // TBC
		if !ok {
			return
		}
		switch t := ansi.TabClear(one); {
		case len(p) == 0 || t == ansi.TabClearCurrent:
			h.TabClearCurrent()
		case t == ansi.TabClearAll:
			h.TabClearAll()
		}

	case 'h', 'l': // SM, RM
		if inter != 0 && inter != '?' {
			return
		}
		for _, v := range p {
			m, ok := mode.FromInt(v, inter == 0)
			switch {
			case !ok:
			case in.Final == 'h':
				h.SetMode(m)
			default:
				h.ResetMode(m)
			}
		}

	case 'm':
		switch inter {
		case 0: // SGR
			h.SetAttributes(Attributes{p, in.ParamsSep})
		case '>': // XTMODKEYS
			s.modifyKeys(p)
		}

	case 'n':
		switch {
		case inter == 0 || inter == '?': // DSR
			if len(p) != 1 {
				return
			}
			if r, ok := report.ParseStatusRequest(p[0], inter == '?'); ok {
				h.DeviceStatus(r)
			}
		case inter == '>':
			// The parameters say what is disabled, but only this is supported.
			h.ModifyKeyFormat(ansi.ModifyKeyOtherKeysNumericExcept)
		}

	case 'p':
		ansiMode := false
		switch string(in.Intermediates) {
		case "!": // DECSTR
			if len(p) == 0 {
				h.SoftReset()
			}
			return
		case "$": // DECRQM
			ansiMode = true
		case "?$":
		default:
			return
		}
		if len(p) != 1 {
			return
		}
		if m, ok := mode.FromInt(p[0], ansiMode); ok {
			h.RequestMode(m)
		} else {
			h.RequestUnknownMode(mode.Tag{Value: p[0], ANSI: ansiMode})
		}

	case 'q':
		switch inter {
		case ' ': // DECSCUSR
			switch {
			case len(p) == 0:
				h.CursorStyle(ansi.CursorDefault)
			case len(p) == 1 && p[0] <= uint16(ansi.CursorSteadyBar):
				h.CursorStyle(ansi.CursorStyle(p[0]))
			}
		case '"': // DECSCA
			switch {
			case len(p) == 0 || len(p) == 1 && (p[0] == 0 || p[0] == 2):
				h.ProtectedMode(ansi.ProtectedOff)
			case len(p) == 1 && p[0] == 1:
				h.ProtectedMode(ansi.ProtectedDEC)
			}
		case '>': // XTVERSION
			h.XTVersion()
		}

	case 'r':
		switch {
		case inter == 0 && len(p) <= 2: // DECSTBM
			a, b := margins(p)
			h.TopAndBottomMargin(a, b)
		case inter == '?': // XTRESTORE
			for _, v := range p {
				if m, ok := mode.FromInt(v, false); ok {
					h.RestoreMode(m)
				}
			}
		}

	case 's':
		switch inter {
		case 0: // DECSLRM or SCOSC
			switch {
			case len(p) == 0:
				h.LeftAndRightMarginAmbiguous()
			case len(p) <= 2:
				a, b := margins(p)
				h.LeftAndRightMargin(a, b)
			}
		case '?': // XTSAVE
			for _, v := range p {
				if m, ok := mode.FromInt(v, false); ok {
					h.SaveMode(m)
				}
			}
		case '>': // XTSHIFTESCAPE
			switch {
			case len(p) == 0:
				h.MouseShiftCapture(false)
			case len(p) == 1 && p[0] <= 1:
				h.MouseShiftCapture(p[0] == 1)
			}
		}

	case 't':
		if inter == 0 && len(p) > 0 {
			s.windowOp(p)
		}

	case 'u':
		switch inter {
		case 0: // SCORC
			h.RestoreCursor()
		case '?', '>', '<', '=':
			s.kittyKeyboard(inter, p)
		}

	case '@': // ICH
		if ok {
			h.InsertBlanks(max(n, 1))
		}

	case '}':
		switch {
		case inter == '\'' && len(p) <= 1: // DECIC
			h.InsertColumns(max(n, 1))
		case inter == '$' && len(p) == 1 && p[0] <= 1: // DECSASD
			h.ActiveStatusDisplay(ansi.StatusDisplay(p[0]))
		}

	case '~': // DECDC
		if inter == '\'' && len(p) <= 1 {
			h.DeleteColumns(max(n, 1))
		}
	}
}

func margins(p []uint16) (a, b uint16) {
	if len(p) > 0 {
		a = p[0]
	}
	if len(p) > 1 {
		b = p[1]
	}
	return a, b
}

func (s *Stream) modifyKeys(p []uint16) {
	if len(p) == 0 {
		s.Handler.ModifyKeyFormat(ansi.ModifyKeyLegacy)
		return
	}
	var f ansi.ModifyKeyFormat
	switch p[0] {
	case 0:
		f = ansi.ModifyKeyLegacy
	case 1:
		f = ansi.ModifyKeyCursorKeys
	case 2:
		f = ansi.ModifyKeyFunctionKeys
	case 4:
		f = ansi.ModifyKeyOtherKeysNone
		// Only the numeric form is supported.
		if len(p) == 2 && p[1] == 2 {
			f = ansi.ModifyKeyOtherKeysNumeric
		}
	default:
		return
	}
	if len(p) <= 2 {
		s.Handler.ModifyKeyFormat(f)
	}
}

// windowOp runs XTWINOPS.
func (s *Stream) windowOp(p []uint16) {
	h := s.Handler
	switch p[0] {
	case 8:
		if len(p) <= 3 {
			h.ResizeWindow(margins(p[1:]))
		}
	case 14, 16, 18, 19, 21:
		if len(p) == 1 {
			h.SizeReport(ansi.SizeReport(p[0]))
		}
	case 22, 23:
		// Only the window title is supported.
		if len(p) != 2 && len(p) != 3 || p[1] != 0 && p[1] != 2 {
			return
		}
		var i uint16
		if len(p) == 3 {
			i = p[2]
		}
		if p[0] == 22 {
			h.TitlePush(i)
		} else {
			h.TitlePop(i)
		}
	}
}

func (s *Stream) kittyKeyboard(inter byte, p []uint16) {
	h := s.Handler
	var flags, n uint16 = 0, 1
	switch inter {
	case '?':
		h.KittyKeyboardQuery()
	case '>':
		if len(p) == 1 {
			flags = p[0]
		}
		if flags <= uint16(kitty.AllFlags) {
			h.KittyKeyboardPush(kitty.Flags(flags))
		}
	case '<':
		if len(p) == 1 {
			n = p[0]
		}
		h.KittyKeyboardPop(n)
	case '=':
		if len(p) >= 1 {
			flags = p[0]
		}
		if len(p) >= 2 {
			n = p[1]
		}
		if flags <= uint16(kitty.AllFlags) && n >= 1 && n <= 3 {
			h.KittyKeyboardSet([...]kitty.SetMode{kitty.Set, kitty.Or, kitty.Not}[n-1], kitty.Flags(flags))
		}
	}
}

// osc runs an operating system command.
func (s *Stream) osc(cmd osc.Command) {
	h := s.Handler
	switch c := cmd.(type) {
	case osc.SemanticPrompt:
		h.SemanticPrompt(c)
	case osc.ChangeWindowTitle:
		if utf8.ValidString(string(c)) {
			h.WindowTitle(string(c))
		}
	case osc.ReportPwd:
		h.ReportPwd(c.Value)
	case osc.MouseShape:
		if c.Value == "" {
			h.MouseShapeReset()
		} else if v, ok := mouse.ParseShape(c.Value); ok {
			h.MouseShape(v)
		}
	case osc.ColorOperation:
		h.ColorOperation(c)
	case osc.ShowDesktopNotification:
		h.ShowDesktopNotification(c.Title, c.Body)
	case osc.HyperlinkStart:
		h.StartHyperlink(c.URI, c.ID)
	case osc.HyperlinkEnd:
		h.EndHyperlink()
	case osc.ConEmuProgressReport:
		h.ProgressReport(c)
	case osc.ProgramStatusQuery:
		h.ProgramStatusQuery(c)
	case osc.ProgramStatusReport:
		h.ProgramStatusReport(c)
	case osc.Unknown:
		h.UnknownOSC(c)
	}
	// The source does not handle the icon name.
}

// esc runs an escape sequence.
func (s *Stream) esc(in parser.ESC) {
	h := s.Handler
	switch in.Final {
	case 'B':
		s.designate(in.Intermediates, charset.ASCII)
		return
	case 'A':
		s.designate(in.Intermediates, charset.British)
		return
	case '0':
		s.designate(in.Intermediates, charset.DECSpecial)
		return
	}
	if len(in.Intermediates) != 0 {
		if in.Final == '8' && string(in.Intermediates) == "#" {
			h.Decaln()
		}
		return
	}

	switch in.Final {
	case '7': // DECSC
		h.SaveCursor()
	case '8': // DECRC
		h.RestoreCursor()
	case '6': // DECBI
		h.BackIndex()
	case '9': // DECFI
		h.ForwardIndex()
	case 'D': // IND
		h.Index()
	case 'E': // NEL
		h.NextLine()
	case 'H': // HTS
		h.TabSet()
	case 'M': // RI
		h.ReverseIndex()
	case 'N': // SS2
		h.InvokeCharset(charset.GL, charset.G2, true)
	case 'O': // SS3
		h.InvokeCharset(charset.GL, charset.G3, true)
	case 'V': // SPA
		h.ProtectedMode(ansi.ProtectedISO)
	case 'W': // EPA
		h.ProtectedMode(ansi.ProtectedOff)
	case 'Z': // DECID
		h.DeviceAttributes(report.DAPrimary)
	case 'c': // RIS
		h.FullReset()
	case 'n': // LS2
		h.InvokeCharset(charset.GL, charset.G2, false)
	case 'o': // LS3
		h.InvokeCharset(charset.GL, charset.G3, false)
	case '~': // LS1R
		h.InvokeCharset(charset.GR, charset.G1, false)
	case '}': // LS2R
		h.InvokeCharset(charset.GR, charset.G2, false)
	case '|': // LS3R
		h.InvokeCharset(charset.GR, charset.G3, false)
	case '=': // DECKPAM
		h.SetMode(mode.KeypadKeys)
	case '>': // DECKPNM
		h.ResetMode(mode.KeypadKeys)
	}
}

// designate designates a character set. The slots of - . and / are not
// supported.
func (s *Stream) designate(inter []byte, c charset.Charset) {
	switch string(inter) {
	case "(":
		s.Handler.ConfigureCharset(charset.G0, c)
	case ")":
		s.Handler.ConfigureCharset(charset.G1, c)
	case "*":
		s.Handler.ConfigureCharset(charset.G2, c)
	case "+":
		s.Handler.ConfigureCharset(charset.G3, c)
	}
}
