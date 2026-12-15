// Ported from Ghostty src/terminal/osc/parsers/iterm2.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package osc

import "strings"

// parseITerm2 parses OSC 1337. Only CurrentDir is implemented. Keys
// ignore ASCII case. See https://iterm2.com/documentation-escape-codes.html.
func (p *Parser) parseITerm2(byte) Command {
	data, ok := p.terminated()
	if !ok {
		return nil
	}
	key, value, _ := strings.Cut(string(data), "=")
	switch asciiLower(key) {
	case "currentdir":
		if value == "" {
			return nil
		}
		return ReportPwd{value}
	}
	return nil
}

// asciiLower lowers ASCII letters only, unlike strings.ToLower, which maps
// some other letters to ASCII.
func asciiLower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 'a' - 'A'
		}
	}
	return string(b)
}
