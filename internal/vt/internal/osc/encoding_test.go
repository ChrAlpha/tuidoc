// Ported from Ghostty src/terminal/osc/encoding.zig, src/terminal/osc/kitty_metadata.zig and src/os/string_encoding.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package osc

import (
	"fmt"
	"testing"
)

// zig: terminal/osc/encoding.zig: isSafeUtf8
func TestIsSafeUTF8(t *testing.T) {
	eq(t, isSafeUTF8("Hello world!"), true)
	eq(t, isSafeUTF8("安全的ユニコード☀️"), true)
	eq(t, isSafeUTF8("No linebreaks\nallowed"), false)
	eq(t, isSafeUTF8("\x07no bells"), false)
	eq(t, isSafeUTF8("\x1b]9;no OSCs\x1b\\\x1b[m"), false)
	eq(t, isSafeUTF8("\x9f8-bit escapes are clever, but no"), false)
}

// zig: terminal/osc/kitty_metadata.zig: ValueIterator skips malformed and prefix-matching keys
func TestValueIteratorKeys(t *testing.T) {
	it := newValueIterator("id", "", "id-extra=wrong:id: id = first :id=second")
	wantSome(t, opt(it.Next()), "first")
	wantSome(t, opt(it.Next()), "second")
	wantNone(t, opt(it.Next()))
}

// zig: terminal/osc/kitty_metadata.zig: ValueIterator skips values containing disallowed characters
func TestValueIteratorValues(t *testing.T) {
	it := newValueIterator("i", "abc", "i=a?:i=abc")
	wantSome(t, opt(it.Next()), "abc")
	wantNone(t, opt(it.Next()))
}

func decodes(t *testing.T, f func(string) (string, error), in, want string) {
	t.Helper()
	got, err := f(in)
	if err != nil || got != want {
		t.Fatalf("%q: got %q %v, want %q", in, got, err, want)
	}
}

func fails(t *testing.T, f func(string) (string, error), in string) {
	t.Helper()
	if got, err := f(in); err == nil {
		t.Fatalf("%q: got %q, want an error", in, got)
	}
}

// zig: os/string_encoding.zig: printf_q 1
func TestPrintfQ1(t *testing.T) { decodes(t, decodePrintfQ, `bobr\ kurwa`, "bobr kurwa") }

// zig: os/string_encoding.zig: printf_q 2
func TestPrintfQ2(t *testing.T) { decodes(t, decodePrintfQ, `bobr\nkurwa`, "bobr\nkurwa") }

// zig: os/string_encoding.zig: printf_q 3
func TestPrintfQ3(t *testing.T) { fails(t, decodePrintfQ, `bobr\dkurwa`) }

// zig: os/string_encoding.zig: printf_q 4
func TestPrintfQ4(t *testing.T) { fails(t, decodePrintfQ, `bobr kurwa\`) }

// zig: os/string_encoding.zig: printf_q 5
func TestPrintfQ5(t *testing.T) { decodes(t, decodePrintfQ, `$'bobr kurwa'`, "bobr kurwa") }

// zig: os/string_encoding.zig: printf_q 6
func TestPrintfQ6(t *testing.T) { decodes(t, decodePrintfQ, `'bobr kurwa'`, "bobr kurwa") }

// zig: os/string_encoding.zig: printf_q 7
func TestPrintfQ7(t *testing.T) { fails(t, decodePrintfQ, `$'bobr kurwa`) }

// zig: os/string_encoding.zig: printf_q 8
func TestPrintfQ8(t *testing.T) { fails(t, decodePrintfQ, `$'`) }

// zig: os/string_encoding.zig: printf_q 9
func TestPrintfQ9(t *testing.T) { fails(t, decodePrintfQ, `'bobr kurwa`) }

// zig: os/string_encoding.zig: printf_q 10
func TestPrintfQ10(t *testing.T) { fails(t, decodePrintfQ, `'`) }

// zig: os/string_encoding.zig: singles percent
func TestPercentSingles(t *testing.T) {
	for c := range 256 {
		decodes(t, decodePercent, fmt.Sprintf("%%%02x", c), string([]byte{byte(c)}))
		decodes(t, decodePercent, fmt.Sprintf("%%%02X", c), string([]byte{byte(c)}))
	}
}

// zig: os/string_encoding.zig: percent 1
func TestPercent1(t *testing.T) { decodes(t, decodePercent, "bobr%20kurwa", "bobr kurwa") }

// zig: os/string_encoding.zig: percent 2
func TestPercent2(t *testing.T) { fails(t, decodePercent, "bobr%2kurwa") }

// zig: os/string_encoding.zig: percent 3
func TestPercent3(t *testing.T) { fails(t, decodePercent, "bobr%kurwa") }

// zig: os/string_encoding.zig: percent 4
func TestPercent4(t *testing.T) { fails(t, decodePercent, "bobr%%kurwa") }

// zig: os/string_encoding.zig: percent 5
func TestPercent5(t *testing.T) { decodes(t, decodePercent, "bobr%20kurwa%20", "bobr kurwa ") }

// zig: os/string_encoding.zig: percent 6
func TestPercent6(t *testing.T) { fails(t, decodePercent, "bobr%20kurwa%2") }

// zig: os/string_encoding.zig: percent 7
func TestPercent7(t *testing.T) { fails(t, decodePercent, "bobr%20kurwa%") }
