package vt

import (
	"testing"
)

func TestEncodePaste(t *testing.T) {
	var replies []byte
	tm := openWith(t, 80, 24, Events{Reply: func(b []byte) { replies = append(replies, b...) }})
	encode := func(text string) string {
		t.Helper()
		b, err := tm.EncodePaste(text)
		eq(t, err, nil)
		return string(b)
	}
	// ESC and the other control characters that could act become spaces.
	eq(t, encode("a\x1b[Ab\x03\x15\x7f\tc"), "a [Ab   \tc")
	_, err := tm.EncodePaste("a\nb")
	eq(t, err, ErrUnsafePaste)

	write(t, tm, "\x1b[?2004h")
	eq(t, encode("a\nb\x1bc"), "\x1b[200~a\nb c\x1b[201~")
	// Text that would end the bracketed paste is refused as well.
	_, err = tm.EncodePaste("a\x1b[201~b")
	eq(t, err, ErrUnsafePaste)

	// Nothing is sent.
	eq(t, replies, []byte(nil))
}

// The flags follow the pushes, pops and sets of the program, per screen.
func TestKittyKeyboardFlags(t *testing.T) {
	tm := open(t, 80, 24)
	flags := func(want uint8) {
		t.Helper()
		eq(t, tm.KittyKeyboardFlags(), want)
	}
	flags(0)
	write(t, tm, "\x1b[>5u") // push, as Claude Code does
	flags(5)
	write(t, tm, "\x1b[>7u") // push, as Codex does
	flags(7)
	write(t, tm, "\x1b[=8;2u") // set bits
	flags(15)
	write(t, tm, "\x1b[=2;3u") // clear bits
	flags(13)
	write(t, tm, "\x1b[=1u") // replace
	flags(1)
	write(t, tm, "\x1b[<u") // pop
	flags(5)

	write(t, tm, "\x1b[?1049h")
	flags(0)
	write(t, tm, "\x1b[>1u")
	flags(1)
	write(t, tm, "\x1b[?1049l")
	flags(5)
	write(t, tm, "\x1b[<u")
	flags(0)
}
