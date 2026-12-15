// Ported from Ghostty src/terminal/parse_table.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package parser

import "testing"

// zig: terminal/parse_table.zig: (anonymous 1)
func TestTable(t *testing.T) {
	if table == nil {
		t.Fatal("no table")
	}
}

// zig: terminal/parse_table.zig: dcs_passthrough: high bytes are payload data
func TestTableDcsPassthroughHighBytes(t *testing.T) {
	for c := 0x80; c < 0x100; c++ {
		eq(t, table[c][StateDcsPassthrough], transition{StateDcsPassthrough, actPut})
	}
}

// zig: terminal/parse_table.zig: dcs_ignore: high bytes are ignored payload data
func TestTableDcsIgnoreHighBytes(t *testing.T) {
	for c := 0x80; c < 0x100; c++ {
		eq(t, table[c][StateDcsIgnore], transition{StateDcsIgnore, actIgnore})
	}
}

// zig: terminal/parse_table.zig: dcs_passthrough: ESC, CAN, and SUB still exit
func TestTableDcsPassthroughExit(t *testing.T) {
	eq(t, table[0x1B][StateDcsPassthrough].state, StateEscape)
	eq(t, table[0x18][StateDcsPassthrough].state, StateGround)
	eq(t, table[0x1A][StateDcsPassthrough].state, StateGround)
}
