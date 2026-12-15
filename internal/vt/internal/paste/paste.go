// Ported from Ghostty src/input/paste.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

// Package paste encodes text that is pasted.
package paste

import (
	"bytes"
	"strings"
)

// The frame of a bracketed paste, mode 2004.
const (
	Prefix = "\x1b[200~"
	Suffix = "\x1b[201~"
)

// unsafe are characters that xterm replaces with spaces in all inserted text.
// Some could be changed with termios, which is not known here.
const unsafe = "\x00\x08\x05\x04\x1b\x7f" +
	"\x03" + // VINTR, Ctrl+C
	"\x1c" + // VQUIT, Ctrl+\
	"\x15" + // VKILL, Ctrl+U
	"\x1a" + // VSUSP, Ctrl+Z
	"\x11" + // VSTART, Ctrl+Q
	"\x13" + // VSTOP, Ctrl+S
	"\x17" + // VWERASE, Ctrl+W
	"\x16" + // VLNEXT, Ctrl+V
	"\x12" + // VREPRINT, Ctrl+R
	"\x0f" // VDISCARD, Ctrl+O

// Append appends encoded text. Without a frame newlines are changed to carriage
// returns, as in xterm. Use [IsSafe] before, with the same value for bracketed.
func Append[T string | []byte](b []byte, text T, bracketed bool) []byte {
	if bracketed {
		b = append(b, Prefix...)
	}
	for i := range len(text) {
		c := text[i]
		switch {
		case strings.IndexByte(unsafe, c) >= 0:
			c = ' '
		case c == '\n' && !bracketed:
			c = '\r'
		}
		b = append(b, c)
	}
	if bracketed {
		b = append(b, Suffix...)
	}
	return b
}

// IsSafe reports whether text can not run commands. In a frame only the end of
// the frame can, and otherwise also newlines and carriage returns. For a
// stricter rule, bracketed can be false in any case.
func IsSafe[T string | []byte](text T, bracketed bool) bool {
	b := []byte(text)
	return !bytes.Contains(b, []byte(Suffix)) && (bracketed || !bytes.ContainsAny(b, "\r\n"))
}
