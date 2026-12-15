package vt

import (
	"bytes"
	"unicode/utf8"

	"github.com/ChrAlpha/tuidoc/internal/vt/internal/osc"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/report"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/stream"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/terminal"
)

// Size is the size of a terminal.
type Size struct {
	// Cols and Rows must be from 1 to 65535.
	Cols, Rows int

	// CellWidth and CellHeight are the size of a cell in pixels, or 0 if it is
	// not known.
	CellWidth, CellHeight int
}

// Options are the options of a terminal.
type Options struct {
	Size Size

	// Events are called by the terminal.
	Events Events
}

// Events are functions that a terminal calls. Each can be nil, and then nothing
// happens.
//
// They are called during [Terminal.Write] and [Terminal.Resize], in the order of
// the output of the program. They can read the terminal, but must not call these
// two methods, which panic then.
type Events struct {
	// Reply gets what the terminal answers to the program, and must write it to
	// its input. The slice is only valid during the call. Without it programs
	// get no answers.
	Reply func([]byte)

	// ProgramStatus is called for each valid report of the program status
	// protocol (OSC 7501), and with ProgramClear by a full reset. Once it is
	// set, programs that ask whether the protocol is supported are told it is.
	ProgramStatus func(ProgramStatus)

	// Sealed gets the rows that leave the top of the primary screen, oldest
	// first, which a terminal with scrollback (xterm) keeps there: those that
	// a line feed at the bottom margin or CSI S scrolls out of the whole
	// screen, or out of a region that starts at its first row and has all
	// columns. Erasing or deleting rows seals none, and nor does the
	// alternate screen. The lines are copies.
	Sealed func([]Line)

	// EraseScrollback is called when the program erases the scrollback (CSI
	// 3 J), which takes the rows sealed so far away from a terminal that
	// keeps them.
	EraseScrollback func()
}

// name is what the terminal answers to XTVERSION (CSI > q), which programs
// tell terminals by.
const name = "vtcore"

// Terminal is a terminal: programs write to it, and it keeps the screen. It
// keeps no scrollback, because nothing but the active area is painted; the
// rows that would go there are handed to [Events.Sealed].
//
// It is not safe for concurrent use, also not for reading while it is written
// to. Programs with more goroutines need a mutex around all methods. [Events]
// are called with that mutex held.
type Terminal struct {
	terminal *terminal.Terminal
	handler  *terminal.Handler
	stream   *stream.Stream
	size     Size
	busy     bool
	open     []byte // what came of the sequence or character the output ends inside
}

// New returns a terminal. It fails if the size is not valid.
func New(o Options) (*Terminal, error) {
	to := terminal.DefaultOptions(o.Size.Cols, o.Size.Rows)
	none := 0
	to.MaxScrollbackBytes, to.MaxScrollbackLines = &none, &none
	inner, err := terminal.New(to)
	if err != nil {
		return nil, err
	}
	t := &Terminal{
		terminal: inner,
		handler:  terminal.NewHandler(inner),
		size:     Size{Cols: inner.Cols, Rows: inner.Rows},
	}
	e := &t.handler.Effects
	e.WritePTY = o.Events.Reply
	e.XTVersion = func() string { return name }
	e.DeviceAttributes = report.DefaultAttributes
	e.Size = t.reportedSize
	if f := o.Events.ProgramStatus; f != nil {
		e.ProgramStatus = func(r osc.ProgramStatusReport) { f(programStatusOf(r)) }
	}
	if f := o.Events.Sealed; f != nil {
		inner.ScrollOut = func(n int) { f(t.lines(n)) }
	}
	e.EraseScrollback = o.Events.EraseScrollback
	t.stream = stream.New(t.handler, stream.Options{})
	if err := t.Resize(o.Size); err != nil {
		return nil, err
	}
	return t, nil
}

// reportedSize has no pixels if the size of a cell is not known.
func (t *Terminal) reportedSize() (report.Size, bool) {
	s := t.Size()
	return report.Size{
		Columns:    uint16(s.Cols),
		Rows:       uint16(s.Rows),
		CellWidth:  uint32(s.CellWidth),
		CellHeight: uint32(s.CellHeight),
	}, true
}

// begin is called by methods that call events. It returns a function for the end.
func (t *Terminal) begin() func() {
	if t.busy {
		panic("vt: terminal changed by an event")
	}
	t.busy = true
	return func() { t.busy = false }
}

// Write handles output of a program. It can be split anywhere. It always handles
// all of it, and returns no error.
func (t *Terminal) Write(p []byte) (int, error) {
	defer t.begin()()
	t.stream.NextSlice(p)
	t.keepOpen(p)
	return len(p), nil
}

// maxOpen is the most bytes of an unfinished sequence that a paint carries.
// Input is untrusted, so the copy is limited; the start of a longer sequence
// still puts the other terminal inside the same kind of sequence.
const maxOpen = 4 << 10

// keepOpen keeps, after p, what came of the escape sequence or UTF-8
// character that the output ends inside. A sequence starts at its ESC, since
// an ESC starts a new one in every state, and a character at its lead byte;
// either may have started in an earlier Write.
func (t *Terminal) keepOpen(p []byte) {
	seq, char := t.stream.Open()
	start := -1
	switch {
	case seq:
		start = bytes.LastIndexByte(p, 0x1B)
	case char:
		start = len(p) - 1
		for start >= 0 && !utf8.RuneStart(p[start]) {
			start--
		}
	default:
		t.open = t.open[:0]
		return
	}
	if start >= 0 {
		t.open, p = t.open[:0], p[start:]
	}
	t.open = append(t.open, p[:min(len(p), maxOpen-len(t.open))]...)
}

// Resize changes the size. Wrapped lines are wrapped again, except on the
// alternate screen. A program that wants it gets the new size as a reply, if the
// size of a cell is known. If the size is not valid, it fails and nothing
// changes.
func (t *Terminal) Resize(s Size) error {
	defer t.begin()()
	if s.CellWidth < 0 || s.CellHeight < 0 {
		return terminal.ErrInvalidSize
	}
	r := terminal.Resize{Cols: s.Cols, Rows: s.Rows}
	if s.CellWidth > 0 && s.CellHeight > 0 {
		r.Cell = &terminal.CellSize{Width: uint32(s.CellWidth), Height: uint32(s.CellHeight)}
	}
	old := t.size
	t.size = s
	if err := t.handler.Resize(r); err != nil {
		t.size = old
		return err
	}
	return nil
}

// Size returns the size. Programs can change the number of columns, if they
// allow it themselves.
func (t *Terminal) Size() Size {
	s := t.size
	s.Cols, s.Rows = t.terminal.Cols, t.terminal.Rows
	return s
}

// KittyKeyboardFlags returns the flags of the Kitty keyboard protocol that the
// program set for the active screen, 0 for none. Flag 1 disambiguates escape
// codes: Esc is then sent as CSI 27 u.
func (t *Terminal) KittyKeyboardFlags() uint8 {
	return uint8(t.terminal.Screen().KittyKeyboard.Current())
}
