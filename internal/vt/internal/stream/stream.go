// Ported from Ghostty src/terminal/stream.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

// Package stream turns the output of programs into actions.
package stream

import (
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/parser"
)

// Options are the options of a stream.
type Options struct {
	// UnknownOSCMaxBytes is the most bytes to keep from each OSC with a number
	// that is not known. 0 discards them.
	UnknownOSCMaxBytes int
}

// Stream turns the output of programs into actions of a handler.
type Stream struct {
	Handler Handler

	raw    RawHandler // nil if the handler has no Raw
	parser *parser.Parser
	utf8   parser.UTF8Decoder

	cps  []uint32
	byte [1]byte
}

// chunk is how many bytes are decoded at once.
const chunk = 4096

// New returns a stream.
func New(h Handler, o Options) *Stream {
	s := &Stream{Handler: h, parser: parser.New(), cps: make([]uint32, chunk)}
	s.raw, _ = h.(RawHandler)
	s.parser.OSCParser().UnknownMaxBytes = o.UnknownOSCMaxBytes
	return s
}

// Next handles a byte. [Stream.NextSlice] is faster.
func (s *Stream) Next(c byte) {
	if s.parser.State() == parser.StateGround {
		s.nextUTF8(c)
	} else {
		s.nextVT(c)
	}
}

// NextSlice handles bytes.
func (s *Stream) NextSlice(in []byte) {
	s.next(in)
}

// Open reports whether the output so far ends inside an escape sequence
// (seq) or inside a UTF-8 character (char).
func (s *Stream) Open() (seq, char bool) {
	return s.parser.State() != parser.StateGround, s.utf8.Pending()
}

func (s *Stream) next(in []byte) {
	for i := 0; i < len(in); {
		end := min(i+chunk, len(in))
		s.nextChunk(in[:end], i)
		i = end
	}
}

// nextChunk handles in from i. The other functions with these parameters do the
// same, until something, and return the next index.
func (s *Stream) nextChunk(in []byte, i int) {
	// Complete a sequence that was started before.
	for s.utf8.Pending() {
		if i >= len(in) {
			return
		}
		s.nextUTF8(in[i])
		i++
	}
	if i >= len(in) {
		return
	}

	i = s.untilGround(in, i)
	if i >= len(in) {
		return
	}
	i = s.escapes(in, i)

	for s.parser.State() == parser.StateGround && i < len(in) {
		consumed, decoded, ascii := decode(in[i:], s.cps)
		if ascii {
			s.printASCII(in[i : i+consumed])
		} else {
			s.printCodepoints(s.cps[:decoded])
		}
		i += consumed
		if i >= len(in) {
			return
		}

		// An incomplete sequence.
		if in[i] != 0x1B {
			for _, c := range in[i:] {
				s.nextUTF8(c)
			}
			return
		}

		i = s.escapes(in, i)
	}
}

// isControl reports whether a codepoint is C0 or C1: it has no bits outside of
// 0x9F.
func isControl(cp uint32) bool { return cp&^0x9F == 0 }

func (s *Stream) printASCII(b []byte) {
	for i := 0; i < len(b); {
		if b[i] < 0x20 {
			s.execute(b[i])
			i++
			continue
		}
		end := i + 1
		for end < len(b) && b[end] >= 0x20 {
			end++
		}
		s.Handler.PrintASCII(b[i:end])
		i = end
	}
}

func (s *Stream) printCodepoints(cps []uint32) {
	for i := 0; i < len(cps); {
		if cp := cps[i]; isControl(cp) {
			// C1 as UTF-8 is ignored, like in xterm.
			if cp <= 0x1F {
				s.execute(byte(cp))
			}
			i++
			continue
		}
		end := i + 1
		for end < len(cps) && !isControl(cps[end]) {
			end++
		}
		s.Handler.PrintSlice(cps[i:end])
		i = end
	}
}

// escapes handles escape sequences until there is something else.
func (s *Stream) escapes(in []byte, i int) int {
	for in[i] == 0x1B {
		s.parser.StartEscape()
		i = s.untilGround(in, i+1)
		if i >= len(in) {
			return i
		}
	}
	return i
}

// untilGround handles bytes until the parser is in the ground state.
func (s *Stream) untilGround(in []byte, i int) int {
	p := s.parser
	for {
		st := p.State()
		if st == parser.StateGround || i >= len(in) {
			return i
		}
		if st == parser.StateEscape && in[i] == '[' {
			p.StartCSI()
			i++
			continue
		}
		if s.raw == nil {
			switch st {
			case parser.StateCsiEntry:
				handled, final := p.CSIEntry(in[i])
				if final {
					s.endCSI(in[i])
				}
				if handled {
					i++
					continue
				}

			case parser.StateCsiParam:
				n, final := p.CSIParams(in[i:])
				i += n
				if final {
					s.endCSI(in[i-1])
					continue
				}
				if i >= len(in) {
					return i
				}

			case parser.StateSosPmApcString:
				n := apcLen(in[i:])
				if n > 0 {
					s.Handler.APCPut(in[i : i+n])
				}
				if i += n; i >= len(in) {
					return i
				}
				c := in[i]
				if c == 0x1B || c == 0x9C {
					if c == 0x1B {
						p.StartEscape()
					} else {
						p.Ground()
					}
					s.Handler.APCEnd(true)
					i++
					continue
				}

			case parser.StateOscString:
				n := oscLen(in[i:])
				if n > 0 {
					p.OSCParser().NextSlice(in[i : i+n])
				}
				if i += n; i >= len(in) {
					return i
				}
				c := in[i]
				if c == 0x1B || c == 0x07 {
					if cmd := p.OSCParser().End(c); cmd != nil {
						s.osc(cmd)
					}
					if c == 0x1B {
						p.StartEscape()
					} else {
						p.Ground()
					}
					i++
					continue
				}
			}
		}
		s.nextVT(in[i])
		i++
	}
}

// apcLen returns how many bytes are the contents of an APC. From 0xA0 they are
// ignored, and the other ones end it.
func apcLen(b []byte) int {
	for i, c := range b {
		if c >= 0x80 || c == 0x18 || c == 0x1A || c == 0x1B {
			return i
		}
	}
	return len(b)
}

// oscLen returns how many bytes are the contents of an OSC. The others end it
// or are ignored.
func oscLen(b []byte) int {
	for i, c := range b {
		if c < 0x20 {
			return i
		}
	}
	return len(b)
}

// nextUTF8 handles a byte in the ground state.
func (s *Stream) nextUTF8(c byte) {
	cp, ok, consumed := s.utf8.Next(c)
	if ok {
		s.codepoint(uint32(cp))
	}
	if !consumed {
		// The second time it is always consumed.
		if cp, ok, _ := s.utf8.Next(c); ok {
			s.codepoint(uint32(cp))
		}
	}
}

func (s *Stream) codepoint(cp uint32) {
	switch {
	case cp == 0x1B:
		s.parser.StartEscape()
	case !isControl(cp):
		s.Handler.Print(cp)
	case cp <= 0x1F:
		s.execute(byte(cp))
	}
}

// nextVT handles a byte outside of the ground state.
func (s *Stream) nextVT(c byte) {
	p := s.parser
	switch st := p.State(); {
	case st == parser.StateEscape && c == '[':
		p.StartCSI()
		return

	case st == parser.StateCsiParam:
		if s.raw != nil && c >= 0x40 && c <= 0x7E {
			break
		}
		handled, execute, final := p.CSIParam(c)
		switch {
		case execute:
			s.execute(c)
		case final:
			s.endCSI(c)
		}
		if handled {
			return
		}

	case st == parser.StateCsiEntry && s.raw == nil:
		handled, final := p.CSIEntry(c)
		if final {
			s.endCSI(c)
		}
		if handled {
			return
		}
	}

	actions := p.Next(c)

	for _, a := range actions {
		if a == parser.ActionNone || s.raw != nil && s.raw.Raw(a, c, p) {
			continue
		}
		switch a {
		case parser.ActionPrint:
			s.Handler.Print(uint32(c))
		case parser.ActionExecute:
			s.execute(c)
		case parser.ActionCsiDispatch:
			s.csi(p.CSI())
		case parser.ActionEscDispatch:
			s.esc(p.ESC())
		case parser.ActionOscDispatch:
			s.osc(p.OSC())
		case parser.ActionDcsHook:
			s.Handler.DCSHook(p.DCS())
		case parser.ActionDcsPut:
			s.Handler.DCSPut(c)
		case parser.ActionDcsUnhook:
			s.Handler.DCSUnhook()
		case parser.ActionApcStart:
			s.Handler.APCStart()
		case parser.ActionApcPut:
			s.byte[0] = c
			s.Handler.APCPut(s.byte[:])
		case parser.ActionApcEnd:
			s.Handler.APCEnd(c == 0x1B || c == 0x9C)
		}
	}
}

func (s *Stream) endCSI(c byte) {
	if s.parser.EndCSI(c) {
		s.csi(s.parser.CSI())
	}
}
