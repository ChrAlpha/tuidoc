// Ported from Ghostty src/terminal/parse_table.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package parser

// transition is the next state and the action to take on the way there.
type transition struct {
	state  State
	action transitionAction
}

// parseTable is indexed by input byte and then by state.
type parseTable [256][numStates]transition

// table is the state transition table for VT emulation.
//
// It is based on the state machine at https://vt100.net/emu/dec_ansi_parser,
// except that csi_param accepts the colon character since the SGR command
// accepts colon as a valid parameter separator.
var table = genTable()

func (t *parseTable) single(c byte, from, to State, a transitionAction) {
	t[c][from] = transition{to, a}
}

func (t *parseTable) span(lo, hi byte, from, to State, a transitionAction) {
	for c := int(lo); c <= int(hi); c++ {
		t.single(byte(c), from, to, a)
	}
}

func genTable() *parseTable {
	t := new(parseTable)
	for c := range t {
		for s := range t[c] {
			t[c][s] = transition{State(s), actNone}
		}
	}

	for source := range State(numStates) {
		// anywhere => ground
		t.single(0x18, source, StateGround, actExecute)
		t.single(0x1A, source, StateGround, actExecute)
		t.span(0x80, 0x8F, source, StateGround, actExecute)
		t.span(0x91, 0x97, source, StateGround, actExecute)
		t.single(0x99, source, StateGround, actExecute)
		t.single(0x9A, source, StateGround, actExecute)
		t.single(0x9C, source, StateGround, actNone)

		// anywhere => escape
		t.single(0x1B, source, StateEscape, actNone)

		// anywhere => sos_pm_apc_string
		t.single(0x98, source, StateSosPmApcString, actNone)
		t.single(0x9E, source, StateSosPmApcString, actNone)
		t.single(0x9F, source, StateSosPmApcString, actNone)

		// anywhere => csi_entry
		t.single(0x9B, source, StateCsiEntry, actNone)

		// anywhere => dcs_entry
		t.single(0x90, source, StateDcsEntry, actNone)

		// anywhere => osc_string
		t.single(0x9D, source, StateOscString, actNone)

	}

	// ground
	{
		// events
		t.single(0x19, StateGround, StateGround, actExecute)
		t.span(0, 0x17, StateGround, StateGround, actExecute)
		t.span(0x1C, 0x1F, StateGround, StateGround, actExecute)
		t.span(0x20, 0x7F, StateGround, StateGround, actPrint)
	}

	// escape_intermediate
	{
		source := StateEscapeIntermediate

		t.single(0x19, source, source, actExecute)
		t.span(0, 0x17, source, source, actExecute)
		t.span(0x1C, 0x1F, source, source, actExecute)
		t.span(0x20, 0x2F, source, source, actCollect)
		t.single(0x7F, source, source, actIgnore)

		// => ground
		t.span(0x30, 0x7E, source, StateGround, actEscDispatch)
	}

	// sos_pm_apc_string
	{
		source := StateSosPmApcString

		// events
		t.single(0x19, source, source, actApcPut)
		t.span(0, 0x17, source, source, actApcPut)
		t.span(0x1C, 0x1F, source, source, actApcPut)
		t.span(0x20, 0x7F, source, source, actApcPut)
	}

	// escape
	{
		source := StateEscape

		// events
		t.single(0x19, source, source, actExecute)
		t.span(0, 0x17, source, source, actExecute)
		t.span(0x1C, 0x1F, source, source, actExecute)
		t.single(0x7F, source, source, actIgnore)

		// => ground
		t.span(0x30, 0x4F, source, StateGround, actEscDispatch)
		t.span(0x51, 0x57, source, StateGround, actEscDispatch)
		t.span(0x60, 0x7E, source, StateGround, actEscDispatch)
		t.single(0x59, source, StateGround, actEscDispatch)
		t.single(0x5A, source, StateGround, actEscDispatch)
		t.single(0x5C, source, StateGround, actEscDispatch)

		// => escape_intermediate
		t.span(0x20, 0x2F, source, StateEscapeIntermediate, actCollect)

		// => sos_pm_apc_string
		t.single(0x58, source, StateSosPmApcString, actNone)
		t.single(0x5E, source, StateSosPmApcString, actNone)
		t.single(0x5F, source, StateSosPmApcString, actNone)

		// => dcs_entry
		t.single(0x50, source, StateDcsEntry, actNone)

		// => csi_entry
		t.single(0x5B, source, StateCsiEntry, actNone)

		// => osc_string
		t.single(0x5D, source, StateOscString, actNone)
	}

	// dcs_entry
	{
		source := StateDcsEntry

		// events
		t.single(0x19, source, source, actIgnore)
		t.span(0, 0x17, source, source, actIgnore)
		t.span(0x1C, 0x1F, source, source, actIgnore)
		t.single(0x7F, source, source, actIgnore)

		// => dcs_intermediate
		t.span(0x20, 0x2F, source, StateDcsIntermediate, actCollect)

		// => dcs_ignore
		t.single(0x3A, source, StateDcsIgnore, actNone)

		// => dcs_param
		t.span(0x30, 0x39, source, StateDcsParam, actParam)
		t.single(0x3B, source, StateDcsParam, actParam)
		t.span(0x3C, 0x3F, source, StateDcsParam, actCollect)

		// => dcs_passthrough
		t.span(0x40, 0x7E, source, StateDcsPassthrough, actNone)
	}

	// dcs_intermediate
	{
		source := StateDcsIntermediate

		// events
		t.single(0x19, source, source, actIgnore)
		t.span(0, 0x17, source, source, actIgnore)
		t.span(0x1C, 0x1F, source, source, actIgnore)
		t.span(0x20, 0x2F, source, source, actCollect)
		t.single(0x7F, source, source, actIgnore)

		// => dcs_ignore
		t.span(0x30, 0x3F, source, StateDcsIgnore, actNone)

		// => dcs_passthrough
		t.span(0x40, 0x7E, source, StateDcsPassthrough, actNone)
	}

	// dcs_ignore
	{
		source := StateDcsIgnore

		// events
		t.single(0x19, source, source, actIgnore)
		t.span(0, 0x17, source, source, actIgnore)
		t.span(0x1C, 0x1F, source, source, actIgnore)

		// High bytes are ignored payload data, overriding the
		// "anywhere" C1 transitions. See dcs_passthrough below for more.
		// In dcs_ignore the additional concern is that a UTF-8 payload in
		// an ignored DCS could otherwise begin a live sequence mid-string
		// (e.g. 0x9B => csi_entry).
		t.span(0x80, 0xFF, source, source, actIgnore)
	}

	// dcs_param
	{
		source := StateDcsParam

		// events
		t.single(0x19, source, source, actIgnore)
		t.span(0, 0x17, source, source, actIgnore)
		t.span(0x1C, 0x1F, source, source, actIgnore)
		t.span(0x30, 0x39, source, source, actParam)
		t.single(0x3B, source, source, actParam)
		t.single(0x7F, source, source, actIgnore)

		// => dcs_ignore
		t.single(0x3A, source, StateDcsIgnore, actNone)
		t.span(0x3C, 0x3F, source, StateDcsIgnore, actNone)

		// => dcs_intermediate
		t.span(0x20, 0x2F, source, StateDcsIntermediate, actCollect)

		// => dcs_passthrough
		t.span(0x40, 0x7E, source, StateDcsPassthrough, actNone)
	}

	// dcs_passthrough
	{
		source := StateDcsPassthrough

		// events
		t.single(0x19, source, source, actPut)
		t.span(0, 0x17, source, source, actPut)
		t.span(0x1C, 0x1F, source, source, actPut)
		t.span(0x20, 0x7E, source, source, actPut)
		t.single(0x7F, source, source, actIgnore)

		// High bytes are payload data, overriding the "anywhere" C1
		// transitions, matching how osc_string handles them below.
		// Ghostty is UTF-8 only, and DCS payloads carry UTF-8 text
		// (e.g. tmux control mode pane content): without this, a
		// UTF-8 continuation byte in the C1 range terminates or
		// corrupts the string and 0xA0-0xFF are silently dropped.
		//
		// This includes 0x9C (8-bit ST) on purpose: a raw 0x9C is
		// indistinguishable from a UTF-8 continuation byte ("Ü" is
		// 0xC3 0x9C), and Ghostty doesn't honor 8-bit C1 controls in
		// the ground state either (they go through UTF-8 decoding).
		// DCS strings terminate via 7-bit ST (ESC \) and abort via
		// CAN/SUB, which are unaffected here.
		t.span(0x80, 0xFF, source, source, actPut)
	}

	// csi_param
	{
		source := StateCsiParam

		// events
		t.single(0x19, source, source, actExecute)
		t.span(0, 0x17, source, source, actExecute)
		t.span(0x1C, 0x1F, source, source, actExecute)
		t.span(0x30, 0x39, source, source, actParam)
		t.single(0x3A, source, source, actParam)
		t.single(0x3B, source, source, actParam)
		t.single(0x7F, source, source, actIgnore)

		// => ground
		t.span(0x40, 0x7E, source, StateGround, actCsiDispatch)

		// => csi_ignore
		t.span(0x3C, 0x3F, source, StateCsiIgnore, actNone)

		// => csi_intermediate
		t.span(0x20, 0x2F, source, StateCsiIntermediate, actCollect)
	}

	// csi_ignore
	{
		source := StateCsiIgnore

		// events
		t.single(0x19, source, source, actExecute)
		t.span(0, 0x17, source, source, actExecute)
		t.span(0x1C, 0x1F, source, source, actExecute)
		t.span(0x20, 0x3F, source, source, actIgnore)
		t.single(0x7F, source, source, actIgnore)

		// => ground
		t.span(0x40, 0x7E, source, StateGround, actNone)
	}

	// csi_intermediate
	{
		source := StateCsiIntermediate

		// events
		t.single(0x19, source, source, actExecute)
		t.span(0, 0x17, source, source, actExecute)
		t.span(0x1C, 0x1F, source, source, actExecute)
		t.span(0x20, 0x2F, source, source, actCollect)
		t.single(0x7F, source, source, actIgnore)

		// => ground
		t.span(0x40, 0x7E, source, StateGround, actCsiDispatch)

		// => csi_ignore
		t.span(0x30, 0x3F, source, StateCsiIgnore, actNone)
	}

	// csi_entry
	{
		source := StateCsiEntry

		// events
		t.single(0x19, source, source, actExecute)
		t.span(0, 0x17, source, source, actExecute)
		t.span(0x1C, 0x1F, source, source, actExecute)
		t.single(0x7F, source, source, actIgnore)

		// => ground
		t.span(0x40, 0x7E, source, StateGround, actCsiDispatch)

		// => csi_ignore
		t.single(0x3A, source, StateCsiIgnore, actNone)

		// => csi_intermediate
		t.span(0x20, 0x2F, source, StateCsiIntermediate, actCollect)

		// => csi_param
		t.span(0x30, 0x39, source, StateCsiParam, actParam)
		t.single(0x3B, source, StateCsiParam, actParam)
		t.span(0x3C, 0x3F, source, StateCsiParam, actCollect)
	}

	// osc_string
	{
		source := StateOscString

		// events
		t.single(0x19, source, source, actIgnore)
		t.span(0, 0x06, source, source, actIgnore)
		t.span(0x08, 0x17, source, source, actIgnore)
		t.span(0x1C, 0x1F, source, source, actIgnore)
		t.span(0x20, 0xFF, source, source, actOscPut)

		// XTerm accepts either BEL  or ST  for terminating OSC
		// sequences, and when returning information, uses the same
		// terminator used in a query.
		t.single(0x07, source, StateGround, actNone)
	}

	return t
}
