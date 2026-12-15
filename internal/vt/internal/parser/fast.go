// Ported from Ghostty src/terminal/stream.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package parser

// The methods in this file are for package stream, which handles common bytes
// without the state table. They must do what Next does.

// StartEscape enters the state after ESC from any state, without its exit
// action.
func (p *Parser) StartEscape() {
	p.clear()
	p.state = StateEscape
}

// Ground enters the ground state, without an exit action.
func (p *Parser) Ground() { p.state = StateGround }

// StartCSI enters the state after ESC [. The state must be StateEscape.
func (p *Parser) StartCSI() { p.state = StateCsiEntry }

// CSIEntry handles a byte in StateCsiEntry. If final is true, the sequence must
// be ended with [Parser.EndCSI]. If handled is false, the byte is for Next.
func (p *Parser) CSIEntry(c byte) (handled, final bool) {
	switch {
	case c >= '0' && c <= '9':
		p.state = StateCsiParam
		// paramAcc is 0, because the escape cleared it.
		p.paramAcc = uint16(c - '0')
		p.paramAccIdx = 1
	case c == ';':
		p.state = StateCsiParam
		p.params[0] = 0
		p.paramsIdx = 1
	case c >= 0x3C && c <= 0x3F:
		p.state = StateCsiParam
		p.collect(c)
	case c >= 0x40 && c <= 0x7E:
		return true, true
	default:
		return false, false
	}
	return true, false
}

// CSIParams handles bytes in StateCsiParam, and returns how many. If final is
// true, the last one is for [Parser.EndCSI]. Otherwise the next one is for Next.
func (p *Parser) CSIParams(b []byte) (n int, final bool) {
	// acc is wider, so that it can be limited only once for each digit.
	acc := uint32(p.paramAcc)
	accIdx, idx := p.paramAccIdx, p.paramsIdx
	for n < len(b) {
		c := b[n]
		if d := c - '0'; d < 10 {
			// Sequences with too many parameters are dropped later.
			acc = min(acc*10+uint32(d), 0xFFFF)
			accIdx |= 1
			n++
			continue
		}
		if c == ';' || c == ':' {
			if idx < MaxParams {
				p.params[idx] = uint16(acc)
				if c == ':' {
					p.paramsSep.Set(int(idx))
				}
				idx++
				acc, accIdx = 0, 0
			}
			n++
			continue
		}
		if c >= 0x40 && c <= 0x7E {
			n++
			final = true
		}
		break
	}
	p.paramAcc, p.paramAccIdx, p.paramsIdx = uint16(acc), accIdx, idx
	return n, final
}

// CSIParam handles a byte in StateCsiParam. A control character is returned as
// execute. If final is true, the byte is for [Parser.EndCSI]. If handled is
// false, the byte is for Next.
func (p *Parser) CSIParam(c byte) (handled, execute, final bool) {
	switch {
	case c <= 0x0F:
		return true, true, false
	case c == 0x18 || c == 0x1A:
		p.state = StateGround
	case c <= 0x1A || c >= 0x1C && c <= 0x1F:
		// Executing these does nothing.
	case c >= '0' && c <= '9':
		if p.paramsIdx < MaxParams {
			p.paramAcc = uint16(min(uint32(p.paramAcc)*10+uint32(c-'0'), 0xFFFF))
			// This only has to be not 0.
			p.paramAccIdx |= 1
		}
	case c == ':' || c == ';':
		if p.paramsIdx < MaxParams {
			p.params[p.paramsIdx] = p.paramAcc
			if c == ':' {
				p.paramsSep.Set(int(p.paramsIdx))
			}
			p.paramsIdx++
			p.paramAcc, p.paramAccIdx = 0, 0
		}
	case c >= 0x40 && c <= 0x7E:
		return true, false, true
	case c == 0x7F:
	default:
		return false, false, false
	}
	return true, false, false
}

// EndCSI ends a control sequence. It reports whether the sequence in
// [Parser.CSI] should be run.
func (p *Parser) EndCSI(final byte) bool {
	p.state = StateGround
	if p.paramsIdx >= MaxParams {
		return false
	}
	p.finishParam()
	p.final = final
	return final == 'm' || p.paramsSep == 0
}
