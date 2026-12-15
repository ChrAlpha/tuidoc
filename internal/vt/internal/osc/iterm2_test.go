// Ported from Ghostty src/terminal/osc/parsers/iterm2.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package osc

import (
	"testing"
)

// zig: terminal/osc/parsers/iterm2.zig: OSC: 1337: test valid unimplemented key with no value
func TestOSC1337TestValidUnimplementedKeyWithNoValue(t *testing.T) {
	p := NewParser()
	input := "1337;SetBadgeFormat"
	feed(p, input)
	wantNil(t, p.End(0x1B))
}

// zig: terminal/osc/parsers/iterm2.zig: OSC: 1337: test valid unimplemented key with empty value
func TestOSC1337TestValidUnimplementedKeyWithEmptyValue(t *testing.T) {
	p := NewParser()
	input := "1337;SetBadgeFormat="
	feed(p, input)
	wantNil(t, p.End(0x1B))
}

// zig: terminal/osc/parsers/iterm2.zig: OSC: 1337: test valid unimplemented key with non-empty value
func TestOSC1337TestValidUnimplementedKeyWithNonEmptyValue(t *testing.T) {
	p := NewParser()
	input := "1337;SetBadgeFormat=abc123"
	feed(p, input)
	wantNil(t, p.End(0x1B))
}

// zig: terminal/osc/parsers/iterm2.zig: OSC: 1337: test valid key with lower case and with no value
func TestOSC1337TestValidKeyWithLowerCaseAndWithNoValue(t *testing.T) {
	p := NewParser()
	input := "1337;setbadgeformat"
	feed(p, input)
	wantNil(t, p.End(0x1B))
}

// zig: terminal/osc/parsers/iterm2.zig: OSC: 1337: test valid key with lower case and with empty value
func TestOSC1337TestValidKeyWithLowerCaseAndWithEmptyValue(t *testing.T) {
	p := NewParser()
	input := "1337;setbadgeformat="
	feed(p, input)
	wantNil(t, p.End(0x1B))
}

// zig: terminal/osc/parsers/iterm2.zig: OSC: 1337: test valid key with lower case and with non-empty value
func TestOSC1337TestValidKeyWithLowerCaseAndWithNonEmptyValue(t *testing.T) {
	p := NewParser()
	input := "1337;setbadgeformat=abc123"
	feed(p, input)
	wantNil(t, p.End(0x1B))
}

// zig: terminal/osc/parsers/iterm2.zig: OSC: 1337: test invalid key with no value
func TestOSC1337TestInvalidKeyWithNoValue(t *testing.T) {
	p := NewParser()
	input := "1337;BobrKurwa"
	feed(p, input)
	wantNil(t, p.End(0x1B))
}

// zig: terminal/osc/parsers/iterm2.zig: OSC: 1337: test invalid key with empty value
func TestOSC1337TestInvalidKeyWithEmptyValue(t *testing.T) {
	p := NewParser()
	input := "1337;BobrKurwa="
	feed(p, input)
	wantNil(t, p.End(0x1B))
}

// zig: terminal/osc/parsers/iterm2.zig: OSC: 1337: test invalid key with non-empty value
func TestOSC1337TestInvalidKeyWithNonEmptyValue(t *testing.T) {
	p := NewParser()
	input := "1337;BobrKurwa=abc123"
	feed(p, input)
	wantNil(t, p.End(0x1B))
}

// zig: terminal/osc/parsers/iterm2.zig: OSC: 1337: test CurrentDir with no value
func TestOSC1337TestCurrentDirWithNoValue(t *testing.T) {
	p := NewParser()
	input := "1337;CurrentDir"
	feed(p, input)
	wantNil(t, p.End(0x1B))
}

// zig: terminal/osc/parsers/iterm2.zig: OSC: 1337: test CurrentDir with empty value
func TestOSC1337TestCurrentDirWithEmptyValue(t *testing.T) {
	p := NewParser()
	input := "1337;CurrentDir="
	feed(p, input)
	wantNil(t, p.End(0x1B))
}

// zig: terminal/osc/parsers/iterm2.zig: OSC: 1337: test CurrentDir with non-empty value
func TestOSC1337TestCurrentDirWithNonEmptyValue(t *testing.T) {
	p := NewParser()
	input := "1337;CurrentDir=abc123"
	feed(p, input)
	cmd := as[ReportPwd](t, p.End(0x1B))
	eq(t, cmd.Value, "abc123")
}
