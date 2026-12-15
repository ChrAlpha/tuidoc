// Ported from Ghostty src/terminal/osc/encoding.zig and src/os/string_encoding.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package osc

import (
	"errors"
	"strings"
	"unicode/utf8"
)

// isSafeUTF8 reports whether s is what kitty calls escape code safe UTF-8:
// valid, and without C0, DEL, and C1 control characters.
func isSafeUTF8(s string) bool {
	if !utf8.ValidString(s) {
		return false
	}
	for _, r := range s {
		if r <= 0x1F || r >= 0x7F && r <= 0x9F {
			return false
		}
	}
	return true
}

var errDecode = errors.New("osc: invalid encoding")

// decodePrintfQ decodes a string encoded by the printf %q of bash.
func decodePrintfQ(s string) (string, error) {
	for _, quote := range []string{"$'", "'"} {
		if rest, ok := strings.CutPrefix(s, quote); ok {
			if s, ok = strings.CutSuffix(rest, "'"); !ok {
				return "", errDecode
			}
			break
		}
	}

	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' {
			b.WriteByte(s[i])
			continue
		}
		if i++; i == len(s) {
			return "", errDecode
		}
		switch s[i] {
		case ' ', '\\', '"', '\'', '$':
			b.WriteByte(s[i])
		case 'e':
			b.WriteByte(0x1B)
		case 'n':
			b.WriteByte('\n')
		case 'r':
			b.WriteByte('\r')
		case 't':
			b.WriteByte('\t')
		case 'v':
			b.WriteByte('\v')
		default:
			return "", errDecode
		}
	}
	return b.String(), nil
}

// decodePercent decodes URL percent encoding.
func decodePercent(s string) (string, error) {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '%' {
			b.WriteByte(s[i])
			continue
		}
		if i+2 >= len(s) {
			return "", errDecode
		}
		hi, ok1 := hexDigit(s[i+1])
		lo, ok2 := hexDigit(s[i+2])
		if !ok1 || !ok2 {
			return "", errDecode
		}
		b.WriteByte(hi<<4 | lo)
		i += 2
	}
	return b.String(), nil
}

func hexDigit(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	}
	return 0, false
}
