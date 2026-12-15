package paste

import "testing"

// zig: input/paste.zig: isSafe
// zig: input/paste.zig: isSafeWith
func TestIsSafe(t *testing.T) {
	for _, c := range []struct {
		text             string
		plain, bracketed bool
	}{
		{"hello", true, true},
		{"hello\tworld", true, true},
		{"hello\n", false, true},
		{"hello\nworld", false, true},
		{"he\x1b[201~llo", false, false},
		{"hello\n\x1b[201~", false, false},
		{"hello\r", false, true},
		{"hello\rworld", false, true},
		{"hello\r\nworld", false, true},
		{"\r", false, true},
	} {
		if IsSafe(c.text, false) != c.plain || IsSafe([]byte(c.text), true) != c.bracketed {
			t.Errorf("%q", c.text)
		}
	}
}

// zig: input/paste.zig: encodeWriter bracketed
// zig: input/paste.zig: encodeWriter unbracketed
// zig: input/paste.zig: encodeWriter empty
// zig: input/paste.zig: encodeWriter chunks through a small writer buffer
// zig: input/paste.zig: max_frame_size
// zig: input/paste.zig: encode bracketed
// zig: input/paste.zig: encode unbracketed no newlines
// zig: input/paste.zig: encode unbracketed newlines
// zig: input/paste.zig: encode unbracketed windows-stye newline
// zig: input/paste.zig: encode strip unsafe bytes mutable bracketed
// zig: input/paste.zig: encode strip unsafe bytes mutable unbracketed
// zig: input/paste.zig: encode strip multiple unsafe bytes
func TestAppend(t *testing.T) {
	for _, c := range []struct {
		text      string
		bracketed bool
		want      string
	}{
		{"hel\x1blo\nworld", true, "\x1b[200~hel lo\nworld\x1b[201~"},
		{"hel\x00lo\r\nworld", false, "hel lo\r\rworld"},
		{"", true, "\x1b[200~\x1b[201~"},
		{"", false, ""},
		{"line one\nline\x1btwo\nline three\n", true, "\x1b[200~line one\nline two\nline three\n\x1b[201~"},
		{"hello", true, "\x1b[200~hello\x1b[201~"},
		{"hello", false, "hello"},
		{"hello\nworld", false, "hello\rworld"},
		{"hello\r\nworld", false, "hello\r\rworld"},
		{"hel\x1blo\x00world", true, "\x1b[200~hel lo world\x1b[201~"},
		{"hel\x03lo", false, "hel lo"},
		{"\x00\x08\x7f", true, "\x1b[200~   \x1b[201~"},
	} {
		if got := string(Append(nil, c.text, c.bracketed)); got != c.want {
			t.Errorf("%q: %q", c.text, got)
		}
	}
}

// All characters, which the source does not test.
func TestAppendAll(t *testing.T) {
	const replaced = "\x00\x03\x04\x05\x08\x0f\x11\x12\x13\x15\x16\x17\x1a\x1b\x1c\x7f"
	for c := range 256 {
		want := byte(c)
		for i := range len(replaced) {
			if replaced[i] == byte(c) {
				want = ' '
			}
		}
		if got := Append(nil, []byte{byte(c)}, true); got[len(Prefix)] != want {
			t.Errorf("%#x: %q", c, got)
		}
	}
}
