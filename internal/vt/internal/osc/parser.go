// Ported from Ghostty src/terminal/osc.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

// Package osc parses operating system commands, the control sequences that
// start with "ESC ]" and may contain strings.
package osc

const (
	// MaxBuf is the most bytes kept for most commands.
	MaxBuf = 2048

	// MaxAllocatingBuf is the default for [Parser.MaxAllocatingBytes].
	MaxAllocatingBuf = 8 * 1024 * 1024

	// keepBuf is the largest buffer kept between sequences.
	keepBuf = 64 * 1024
)

// Parser parses one command at a time: bytes are given to Next or NextSlice,
// End returns the command, and Reset starts over.
type Parser struct {
	// MaxAllocatingBytes limits the commands that can reasonably be longer
	// than MaxBuf: OSC 7501. Input is untrusted, so there is always a limit.
	MaxAllocatingBytes int

	// UnknownMaxBytes is the most bytes to keep from each sequence whose
	// number is not implemented. Zero, the default, discards them. Otherwise
	// End returns them as [Unknown], cut off at the limit.
	UnknownMaxBytes int

	state     state
	buf       []byte
	limit     int
	capturing bool
}

// state is where the parser is in the number of the command, or a special
// state. Number states are named after the digits read so far, and
// stateNames holds exactly those digits.
type state uint8

// NewParser returns a parser with the default limits.
func NewParser() *Parser {
	return &Parser{MaxAllocatingBytes: MaxAllocatingBuf}
}

// Reset discards the current sequence.
func (p *Parser) Reset() {
	p.state = stateStart
	p.capturing = false
	if cap(p.buf) > keepBuf {
		p.buf = nil
	}
	p.buf = p.buf[:0]
}

// capture starts collecting bytes, up to limit.
func (p *Parser) capture(limit int) {
	p.capturing = true
	p.limit = limit
	p.buf = p.buf[:0]
	if cap(p.buf) > limit {
		p.buf = p.buf[:0:limit]
	}
}

// put appends as much of b as fits and reports whether all of it did.
func (p *Parser) put(b []byte) bool {
	n := min(len(b), p.limit-len(p.buf))
	if need := len(p.buf) + n; need > cap(p.buf) {
		// Grown by hand so that the allocation is limited too.
		grown := make([]byte, len(p.buf), min(p.limit, max(2*cap(p.buf), need)))
		copy(grown, p.buf)
		p.buf = grown
	}
	p.buf = append(p.buf, b[:n]...)
	return n == len(b)
}

func (p *Parser) putByte(c byte) bool {
	if len(p.buf) < cap(p.buf) && len(p.buf) < p.limit {
		p.buf = append(p.buf, c)
		return true
	}
	return p.put([]byte{c})
}

// captureFailed handles reaching the limit. Known commands become invalid,
// unknown ones are kept as truncated.
func (p *Parser) captureFailed() {
	switch p.state {
	case stateUnknown:
		p.state = stateUnknownTruncated
	case stateUnknownTruncated:
	default:
		p.state = stateInvalid
	}
}

// unknownOrInvalid is called when the number is not implemented, either at
// byte c or at the end of the sequence when atEnd is true.
func (p *Parser) unknownOrInvalid(c byte, atEnd bool) {
	if p.UnknownMaxBytes == 0 {
		p.state = stateInvalid
		return
	}
	prefix := stateNames[p.state]
	p.state = stateUnknown
	p.capture(p.UnknownMaxBytes)
	if !p.put([]byte(prefix)) || !atEnd && !p.putByte(c) {
		p.captureFailed()
	}
}

// NextSlice is equivalent to calling Next for each byte, but faster.
func (p *Parser) NextSlice(b []byte) {
	for i := 0; ; i++ {
		if p.state == stateInvalid || i == len(b) {
			return
		}
		if p.capturing {
			if !p.put(b[i:]) {
				p.captureFailed()
			}
			return
		}
		p.Next(b[i])
	}
}

// Next consumes c.
func (p *Parser) Next(c byte) {
	if p.state == stateInvalid {
		return
	}
	if p.capturing {
		if !p.putByte(c) {
			p.captureFailed()
		}
		return
	}

	if c >= '0' && c <= '9' {
		if next := stateNext[p.state][c-'0']; next != stateStart {
			p.state = next
			return
		}
	} else if c == ';' {
		switch stateCapture[p.state] {
		case captureFixed:
			p.capture(MaxBuf)
			return
		case captureAllocating:
			p.capture(p.MaxAllocatingBytes)
			return
		}
	}
	p.unknownOrInvalid(c, false)
}

// End ends the sequence and returns its command, or nil if there is none.
//
// terminator is the byte that ended the sequence, or zero if not known. CAN
// and SUB cancel the sequence, which matches xterm.
func (p *Parser) End(terminator byte) Command {
	const can, sub = 0x18, 0x1A
	if terminator == can || terminator == sub {
		return nil
	}
	switch p.state {
	case stateStart, stateInvalid:
		return nil
	case stateUnknown, stateUnknownTruncated:
		return p.parseUnknown(terminator)
	}

	parse := stateParse[p.state]
	if parse == nil {
		// This state only leads to longer numbers.
		p.unknownOrInvalid(0, true)
		if p.state == stateInvalid {
			return nil
		}
		return p.parseUnknown(terminator)
	}
	cmd := parse(p, terminator)
	return cmd
}

// invalid marks the sequence invalid. It returns nil so that parse functions
// can return its result.
func (p *Parser) invalid() Command {
	p.state = stateInvalid
	return nil
}

// data returns the captured bytes. ok is false, and the sequence is invalid,
// if the sequence had no body.
func (p *Parser) data() (data []byte, ok bool) {
	if !p.capturing {
		p.state = stateInvalid
		return nil, false
	}
	return p.buf, true
}

// terminated is like data, but the body must also leave room for a terminating
// NUL. Nothing is terminated here, but this is the limit that Ghostty has for
// commands whose strings it terminates.
func (p *Parser) terminated() (data []byte, ok bool) {
	if !p.capturing || len(p.buf) >= p.limit {
		p.state = stateInvalid
		return nil, false
	}
	return p.buf, true
}
