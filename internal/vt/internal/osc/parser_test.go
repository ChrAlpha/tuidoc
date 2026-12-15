// Ported from Ghostty src/terminal/osc.zig and src/terminal/osc/parsers/unknown.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package osc

import (
	"strings"
	"testing"
)

// zig: terminal/osc.zig: Parser end with CAN or SUB cancels the command
func TestEndCancels(t *testing.T) {
	p := NewParser()

	// A fixed capture (OSC 2) cancelled by CAN.
	feed(p, "2;title")
	wantNil(t, p.End(0x18))

	// An allocating capture (OSC 7501) cancelled by SUB.
	p.Reset()
	feed(p, "7501;state=idle")
	wantNil(t, p.End(0x1A))

	// The parser still works normally after a cancel.
	p.Reset()
	feed(p, "2;title")
	eq(t, as[ChangeWindowTitle](t, p.End(0x07)), "title")
}

// zig: terminal/osc.zig: Parser allocating captures have a hard limit
func TestAllocatingLimit(t *testing.T) {
	const limit = MaxBuf + 1
	p := NewParser()
	p.MaxAllocatingBytes = limit
	feed(p, "7501;")
	feed(p, strings.Repeat("a", limit))
	eq(t, len(p.buf), limit)
	eq(t, cap(p.buf), limit)

	p.Next('a')
	eq(t, p.state, stateInvalid)
	eq(t, len(p.buf), limit)
	eq(t, cap(p.buf), limit)
}

// zig: terminal/osc.zig: Parser nextSlice allocating captures have a hard limit
func TestNextSliceAllocatingLimit(t *testing.T) {
	const limit = MaxBuf + 1
	p := NewParser()
	p.MaxAllocatingBytes = limit

	// Exactly at the limit stays valid and bounded.
	p.NextSlice([]byte("7501;"))
	p.NextSlice([]byte(strings.Repeat("a", limit)))
	eq(t, p.state != stateInvalid, true)
	eq(t, len(p.buf), limit)
	eq(t, cap(p.buf), limit)

	// One more byte overflows.
	p.NextSlice([]byte("a"))
	eq(t, p.state, stateInvalid)
	eq(t, len(p.buf), limit)
	eq(t, cap(p.buf), limit)
	wantNil(t, p.End(0))
}

// zig: terminal/osc.zig: Parser nextSlice overflowing slice is truncated at the limit
func TestNextSliceTruncated(t *testing.T) {
	p := NewParser()
	p.MaxAllocatingBytes = 4
	p.NextSlice([]byte("7501;abcdef"))
	eq(t, p.state, stateInvalid)
	wantNil(t, p.End(0))
	eq(t, string(p.buf), "abcd")
	eq(t, cap(p.buf), 4)
}

// zig: terminal/osc.zig: Parser nextSlice matches per-byte parsing
func TestNextSliceMatchesNext(t *testing.T) {
	const input = "7501;state=working:progress=40"
	for split := range len(input) + 1 {
		p := NewParser()
		p.NextSlice([]byte(input[:split]))
		p.NextSlice([]byte(input[split:]))
		cmd := as[ProgramStatusReport](t, p.End(0))
		eq(t, cmd.State, ProgramWorking)
		wantSome(t, opt(cmd.Progress()), 40)
	}
}

// zig: terminal/osc/parsers/unknown.zig: OSC unknown: prefix state names are the bytes consumed
func TestUnknownStateNames(t *testing.T) {
	for s := firstNumberState; int(s) < len(stateNames); s++ {
		p := NewParser()
		feed(p, stateNames[s])
		eq(t, p.state, s)
	}
}

// zig: terminal/osc/parsers/unknown.zig: OSC unknown: disabled by default
func TestUnknownDisabled(t *testing.T) {
	p := NewParser()
	eq(t, p.UnknownMaxBytes, 0)
	p.NextSlice([]byte("7400;status=busy"))
	eq(t, p.state, stateInvalid)
	eq(t, p.capturing, false)
	wantNil(t, p.End(0x07))

	// A sequence ending on a partial number is dropped too.
	p.Reset()
	p.NextSlice([]byte("77"))
	wantNil(t, p.End(0x07))
}

// zig: terminal/osc/parsers/unknown.zig: OSC unknown: reported
func TestUnknownReported(t *testing.T) {
	for _, c := range []struct {
		input      string
		end        byte
		terminator Terminator
	}{
		// Unsupported number with a body.
		{"7400;status=busy", 0x1B, ST},
		// Unsupported number with no body, BEL terminated.
		{"7400", 0x07, BEL},
		// Bridge states that only lead to longer identifiers.
		{"75;x", 0x1B, ST},
		{"750;x", 0x1B, ST},
		{"55;x", 0x1B, ST},
		{"552;x", 0x1B, ST},
		{"77;x", 0x1B, ST},
		// Bridge states with no body end on the prefix itself.
		{"75", 0x1B, ST},
		{"750", 0x1B, ST},
		{"77", 0x07, BEL},
		// Known number extended by a digit.
		{"1338;x", 0x1B, ST},
		{"1339", 0x1B, ST},
		// Leading zero is not a known number.
		{"0133;x", 0x1B, ST},
		// Non-numeric identifier.
		{"I;name", 0x1B, ST},
		// Known number followed by junk before ';'.
		{"133 x", 0x1B, ST},
		// Empty identifier.
		{";x", 0x1B, ST},
		// No terminator is treated as ST.
		{"7400;x", 0, ST},
	} {
		p := NewParser()
		p.UnknownMaxBytes = 64
		p.NextSlice([]byte(c.input))
		eq(t, as[Unknown](t, p.End(c.end)), Unknown{c.input, false, c.terminator})
	}
}

// zig: terminal/osc/parsers/unknown.zig: OSC unknown: supported commands are unchanged
func TestUnknownSupportedUnchanged(t *testing.T) {
	p := NewParser()
	p.UnknownMaxBytes = 64

	// A supported command still parses as itself.
	p.NextSlice([]byte("0;title"))
	eq(t, as[ChangeWindowTitle](t, p.End(0x07)), "title")

	for _, input := range []string{
		// A known number with a malformed body.
		"9;4;9",
		// A known number with an unsupported sub-command.
		"1337;SetUserVar=foo=YmFy",
		// A known number without a body.
		"7",
	} {
		p.Reset()
		p.NextSlice([]byte(input))
		if cmd, ok := p.End(0x07).(Unknown); ok {
			t.Fatalf("%s: got %v", input, cmd)
		}
	}

	// An empty OSC has no identifier and is not reported.
	p.Reset()
	wantNil(t, p.End(0x07))
}

// zig: terminal/osc/parsers/unknown.zig: OSC unknown: aborted sequences are dropped
func TestUnknownAborted(t *testing.T) {
	p := NewParser()
	p.UnknownMaxBytes = 64
	p.NextSlice([]byte("7400;x"))
	wantNil(t, p.End(0x18))

	p.Reset()
	p.NextSlice([]byte("7400;x"))
	wantNil(t, p.End(0x1A))

	// Bridge prefixes are dropped on abort too.
	p.Reset()
	p.NextSlice([]byte("77"))
	wantNil(t, p.End(0x18))
}

// zig: terminal/osc/parsers/unknown.zig: OSC unknown: truncated at the limit
func TestUnknownTruncated(t *testing.T) {
	p := NewParser()
	p.UnknownMaxBytes = 8

	// Exactly at the limit is not truncated.
	p.NextSlice([]byte("7400;abc"))
	eq(t, as[Unknown](t, p.End(0x07)), Unknown{"7400;abc", false, BEL})

	// One byte over is truncated but still reported.
	p.Reset()
	p.NextSlice([]byte("7400;abcd"))
	eq(t, as[Unknown](t, p.End(0x07)), Unknown{"7400;abc", true, BEL})

	// Later input is discarded, both by slice and by byte.
	p.Reset()
	p.NextSlice([]byte("7400;abcdef"))
	p.NextSlice([]byte("ghi"))
	p.Next('j')
	eq(t, as[Unknown](t, p.End(0x07)), Unknown{"7400;abc", true, BEL})
}

// zig: terminal/osc/parsers/unknown.zig: OSC unknown: limit smaller than the identifier
func TestUnknownSmallLimit(t *testing.T) {
	p := NewParser()
	p.UnknownMaxBytes = 2

	// The prefix itself overflows while beginning the capture.
	p.NextSlice([]byte("7400;x"))
	eq(t, as[Unknown](t, p.End(0x07)), Unknown{"74", true, BEL})

	// The prefix fits but the unrecognized byte does not.
	p.Reset()
	p.NextSlice([]byte("77x"))
	eq(t, as[Unknown](t, p.End(0x07)), Unknown{"77", true, BEL})

	// A bridge prefix longer than the limit at end.
	p.Reset()
	p.UnknownMaxBytes = 1
	p.NextSlice([]byte("77"))
	eq(t, as[Unknown](t, p.End(0x07)), Unknown{"7", true, BEL})
}

// zig: terminal/osc/parsers/unknown.zig: OSC unknown: allocating tier
func TestUnknownAllocating(t *testing.T) {
	const limit = MaxBuf * 2
	p := NewParser()
	p.UnknownMaxBytes = limit
	p.NextSlice([]byte("7400;"))

	// Fill to exactly the limit, including the 5 identifier bytes.
	p.NextSlice([]byte(strings.Repeat("a", limit-5)))
	eq(t, p.state, stateUnknown)
	eq(t, cap(p.buf), limit)

	// One more byte truncates without growing the allocation.
	p.NextSlice([]byte("a"))
	eq(t, p.state, stateUnknownTruncated)
	eq(t, cap(p.buf), limit)

	cmd := as[Unknown](t, p.End(0x07))
	eq(t, cmd.Truncated, true)
	eq(t, len(cmd.Content), limit)
	eq(t, strings.HasPrefix(cmd.Content, "7400;aaa"), true)
}

// zig: terminal/osc/parsers/unknown.zig: OSC unknown: nextSlice matches per-byte parsing
func TestUnknownNextSliceMatchesNext(t *testing.T) {
	for _, input := range []string{
		"7400;status=busy:jobs=4",
		"I;name",
		"1338;x",
		"77",
		"7400;abcdefghijklmnop",
	} {
		ref := NewParser()
		ref.UnknownMaxBytes = 12
		feed(ref, input)
		want := as[Unknown](t, ref.End(0x07))

		for split := range len(input) + 1 {
			p := NewParser()
			p.UnknownMaxBytes = 12
			p.NextSlice([]byte(input[:split]))
			p.NextSlice([]byte(input[split:]))
			eq(t, as[Unknown](t, p.End(0x07)), want)
		}
	}
}
