// Ported from Ghostty src/terminal/Parser.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

// Package parser implements the VT escape and control sequence state machine
// described at https://vt100.net/emu/dec_ansi_parser.
package parser

import (
	"math/bits"

	"github.com/ChrAlpha/tuidoc/internal/vt/internal/osc"
)

// State is a state of the state machine.
type State uint8

// States of the state machine.
const (
	StateGround State = iota
	StateEscape
	StateEscapeIntermediate
	StateCsiEntry
	StateCsiIntermediate
	StateCsiParam
	StateCsiIgnore
	StateDcsEntry
	StateDcsParam
	StateDcsIntermediate
	StateDcsPassthrough
	StateDcsIgnore
	StateOscString
	StateSosPmApcString
	numStates = iota
)

// transitionAction is the internal action taken during a state transition.
type transitionAction uint8

const (
	actNone transitionAction = iota
	actIgnore
	actPrint
	actExecute
	actCollect
	actParam
	actEscDispatch
	actCsiDispatch
	actPut
	actOscPut
	actApcPut
)

// Action tells the caller of [Parser.Next] what to do.
type Action uint8

// Actions. The payload of each one is the byte given to Next or is read from
// the parser, and is only valid until the next call to Next.
const (
	// ActionNone means there is nothing to do.
	ActionNone Action = iota
	// ActionPrint draws the byte.
	ActionPrint
	// ActionExecute runs the C0 or C1 function named by the byte.
	ActionExecute
	// ActionCsiDispatch runs the command in [Parser.CSI].
	ActionCsiDispatch
	// ActionEscDispatch runs the command in [Parser.ESC].
	ActionEscDispatch
	// ActionOscDispatch runs the command in [Parser.OSC].
	ActionOscDispatch
	// ActionDcsHook starts the device control string in [Parser.DCS].
	ActionDcsHook
	// ActionDcsPut adds the byte to the device control string.
	ActionDcsPut
	// ActionDcsUnhook ends the device control string.
	ActionDcsUnhook
	// ActionApcStart starts an application program command.
	ActionApcStart
	// ActionApcPut adds the byte to the application program command.
	ActionApcPut
	// ActionApcEnd ends the application program command.
	ActionApcEnd
)

const (
	// MaxIntermediates is the most intermediate characters kept.
	MaxIntermediates = 4

	// MaxParams is the most CSI parameters kept. Sequences with more are
	// dropped. Kakoune sends SGR commands with 17 parameters, and 24 is a
	// reasonable limit based on empirical data.
	MaxParams = 24
)

// SepList records which CSI parameters are followed by a colon rather than a
// semicolon. Bit i is set for "i:".
type SepList uint32

// IsSet reports whether parameter i is followed by a colon.
func (s SepList) IsSet(i int) bool { return i >= 0 && i < 32 && s&(1<<i) != 0 }

// Set marks parameter i as followed by a colon.
func (s *SepList) Set(i int) { *s |= 1 << i }

// Count is the number of colons.
func (s SepList) Count() int { return bits.OnesCount32(uint32(s)) }

// CSI is a control sequence. Its slices belong to the parser.
type CSI struct {
	Intermediates []byte
	Params        []uint16
	ParamsSep     SepList
	Final         byte
}

// ESC is an escape sequence. Its slice belongs to the parser.
type ESC struct {
	Intermediates []byte
	Final         byte
}

// DCS is the start of a device control string. Its slices belong to the
// parser.
type DCS struct {
	Intermediates []byte
	Params        []uint16
	Final         byte
}

// Parser is the state machine. The zero value is not ready, use [New].
type Parser struct {
	state State

	intermediates    [MaxIntermediates]byte
	intermediatesIdx uint8

	params      [MaxParams]uint16
	paramsSep   SepList
	paramsIdx   uint8
	paramAcc    uint16
	paramAccIdx uint8

	final byte
	cmd   osc.Command

	osc *osc.Parser
}

// New returns a parser in the ground state.
func New() *Parser { return &Parser{osc: osc.NewParser()} }

// State returns the current state.
func (p *Parser) State() State { return p.state }

// OSCParser returns the parser for operating system commands, so that its
// limits can be configured.
func (p *Parser) OSCParser() *osc.Parser { return p.osc }

// CSI returns the sequence of the last [ActionCsiDispatch].
func (p *Parser) CSI() CSI {
	return CSI{
		Intermediates: p.intermediates[:p.intermediatesIdx],
		Params:        p.params[:p.paramsIdx],
		ParamsSep:     p.paramsSep,
		Final:         p.final,
	}
}

// ESC returns the sequence of the last [ActionEscDispatch].
func (p *Parser) ESC() ESC {
	return ESC{Intermediates: p.intermediates[:p.intermediatesIdx], Final: p.final}
}

// DCS returns the sequence of the last [ActionDcsHook].
func (p *Parser) DCS() DCS {
	return DCS{
		Intermediates: p.intermediates[:p.intermediatesIdx],
		Params:        p.params[:p.paramsIdx],
		Final:         p.final,
	}
}

// OSC returns the command of the last [ActionOscDispatch].
func (p *Parser) OSC() osc.Command { return p.cmd }

// Next consumes c and returns the actions to execute in order: the exit action
// of the old state, the transition action, and the entry action of the new
// state.
func (p *Parser) Next(c byte) [3]Action {
	effect := table[c][p.state]
	if effect.state == p.state {
		return [3]Action{ActionNone, p.doAction(effect.action, c), ActionNone}
	}

	var actions [3]Action

	switch p.state {
	case StateOscString:
		if p.cmd = p.osc.End(c); p.cmd != nil {
			actions[0] = ActionOscDispatch
		}
	case StateDcsPassthrough:
		actions[0] = ActionDcsUnhook
	case StateSosPmApcString:
		actions[0] = ActionApcEnd
	}

	actions[1] = p.doAction(effect.action, c)

	switch effect.state {
	case StateEscape, StateDcsEntry, StateCsiEntry:
		p.clear()
	case StateOscString:
		p.osc.Reset()
	case StateDcsPassthrough:
		// Too many parameters drop the hook.
		if p.paramsIdx < MaxParams {
			p.finishParam()
			p.final = c
			actions[2] = ActionDcsHook
		}
	case StateSosPmApcString:
		actions[2] = ActionApcStart
	}

	p.state = effect.state
	return actions
}

// collect keeps an intermediate character. Extra ones are dropped.
func (p *Parser) collect(c byte) {
	if p.intermediatesIdx >= MaxIntermediates {
		return
	}
	p.intermediates[p.intermediatesIdx] = c
	p.intermediatesIdx++
}

// finishParam stores the parameter being accumulated, if there is one. The
// caller must have checked that there is room.
func (p *Parser) finishParam() {
	if p.paramAccIdx > 0 {
		p.params[p.paramsIdx] = p.paramAcc
		p.paramsIdx++
	}
}

func (p *Parser) doAction(a transitionAction, c byte) Action {
	switch a {
	case actPrint:
		return ActionPrint
	case actExecute:
		return ActionExecute
	case actCollect:
		p.collect(c)
	case actParam:
		p.param(c)
	case actOscPut:
		p.osc.Next(c)
	case actCsiDispatch:
		if p.paramsIdx >= MaxParams {
			return ActionNone
		}
		p.finishParam()
		p.final = c
		// Colons are only allowed for the 'm' command.
		if c != 'm' && p.paramsSep != 0 {
			return ActionNone
		}
		return ActionCsiDispatch
	case actEscDispatch:
		p.final = c
		return ActionEscDispatch
	case actPut:
		return ActionDcsPut
	case actApcPut:
		return ActionApcPut
	}
	return ActionNone
}

func (p *Parser) param(c byte) {
	if c == ';' || c == ':' {
		if p.paramsIdx >= MaxParams {
			return
		}
		p.params[p.paramsIdx] = p.paramAcc
		if c == ':' {
			p.paramsSep.Set(int(p.paramsIdx))
		}
		p.paramsIdx++
		p.paramAcc = 0
		p.paramAccIdx = 0
		return
	}

	p.paramAcc = uint16(min(uint32(p.paramAcc)*10+uint32(c-'0'), 0xFFFF))

	// This wraps after 256 digits, as it does in Ghostty.
	p.paramAccIdx++
}

func (p *Parser) clear() {
	p.intermediatesIdx = 0
	p.paramsIdx = 0
	p.paramsSep = 0
	p.paramAcc = 0
	p.paramAccIdx = 0
}
