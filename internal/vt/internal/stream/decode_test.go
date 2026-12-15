package stream

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/ChrAlpha/tuidoc/internal/vt/internal/parser"
)

// dec returns the result of decode. For ASCII, the codepoints are the input.
func dec(in string) (consumed int, cps []uint32, ascii bool) {
	out := make([]uint32, len(in))
	n, d, ascii := decode([]byte(in), out)
	if ascii {
		return n, codepoints(in[:n]), true
	}
	return n, out[:d], false
}

// decoded checks the number of bytes and the codepoints as text.
func decoded(t *testing.T, in string, consumed int, want string) {
	t.Helper()
	n, cps, _ := dec(in)
	eq(t, n, consumed)
	if !slices.Equal(cps, codepoints(want)) {
		t.Fatalf("%q: got %x", in, cps)
	}
}

// reference decodes by bytes.
func reference(in string) (consumed int, cps []uint32) {
	text, _, esc := strings.Cut(in, "\x1b")
	var d parser.UTF8Decoder
	put := func(c byte) {
		for {
			r, ok, used := d.Next(c)
			if ok {
				cps = append(cps, uint32(r))
			}
			if used {
				return
			}
		}
	}
	start := 0
	for i := range len(text) {
		put(text[i])
		if !d.Pending() {
			start = i + 1
		} else if text[i] >= 0xC0 {
			start = i
		}
	}
	if d.Pending() && esc {
		put(0x1B)
		cps = cps[:len(cps)-1]
		return len(text), cps
	}
	if d.Pending() {
		return start, cps
	}
	return len(text), cps
}

// The source compares the SIMD implementation with the scalar one. There is no
// SIMD here, so it is compared with the decoder for single bytes.
//
// zig: simd/vt.zig: decode simd matches scalar
func TestDecodeRandom(t *testing.T) {
	r := rand.New(rand.NewPCG(0xf00dface, 0))
	between := func(lo, hi int) byte { return byte(lo + r.IntN(hi-lo+1)) }
	for range 10_000 {
		in := make([]byte, r.IntN(258))
		style := r.IntN(3)
		for i := range in {
			switch style {
			case 0:
				switch r.IntN(21) {
				case 0:
					in[i] = 0x1B
				case 1:
					in[i] = between(0, 0x1F)
				case 2:
					in[i] = between(0, 0xFF)
				default:
					in[i] = between(0x20, 0x7E)
				}
			case 1:
				switch r.IntN(4) {
				case 0:
					in[i] = between(0x80, 0xBF)
				case 1:
					in[i] = between(0xC0, 0xFF)
				case 2:
					in[i] = 0x1B
				default:
					in[i] = between(0x20, 0x7E)
				}
			default:
				in[i] = between(0, 0xFF)
			}
		}
		n, cps, ascii := dec(string(in))
		wn, wcps := reference(string(in))
		text, _, _ := strings.Cut(string(in), "\x1b")
		wascii := strings.IndexFunc(text, func(r rune) bool { return r >= 0x80 }) < 0
		if n != wn || !slices.Equal(cps, wcps) || ascii != wascii {
			t.Fatalf("%q:\ngot  %d %x %v\nwant %d %x %v", in, n, cps, ascii, wn, wcps, wascii)
		}
	}
}

// zig: simd/vt.zig: decode no escape
func TestDecodeNoEscape(t *testing.T) {
	in := strings.Repeat("hello", 128)
	decoded(t, in, len(in), in)
	_, _, ascii := dec(in)
	eq(t, ascii, true)
}

// zig: simd/vt.zig: decode ASCII to escape
func TestDecodeToEscape(t *testing.T) {
	in := strings.Repeat("hello", 64)
	decoded(t, in+"\x1b"+strings.Repeat("world", 64), len(in), in)
	_, _, ascii := dec(in + "\x1b")
	eq(t, ascii, true)
}

// zig: simd/vt.zig: decode ASCII ends at ESC and non-ASCII
func TestDecodeEnds(t *testing.T) {
	for _, i := range []int{0, 1, 15, 16, 17, 31, 32, 33, 63, 64, 65, 127, 128} {
		in := make([]byte, 130)
		for j := range in {
			in[j] = byte(j % 0x80)
			if j < i && in[j] == 0x1B {
				in[j] = 'x'
			}
		}
		in[i] = 0x1B
		n, cps, ascii := dec(string(in))
		eq(t, n, i)
		eq(t, len(cps), i)
		eq(t, ascii, true)

		in[i] = 0x80
		end := len(in)
		for j := i; j < len(in); j++ {
			if in[j] == 0x1B {
				end = j
				break
			}
		}
		n, cps, ascii = dec(string(in))
		eq(t, n, end)
		eq(t, len(cps), end)
		eq(t, ascii, false)
		for j, cp := range cps {
			want := uint32(in[j])
			if j == i {
				want = 0xFFFD
			}
			eq(t, cp, want)
		}
	}
}

// zig: simd/vt.zig: decode immediate esc sequence
func TestDecodeImmediateEscape(t *testing.T) {
	decoded(t, "\x1b[?5s", 0, "")
	_, _, ascii := dec("\x1b[?5s")
	eq(t, ascii, true)
}

// zig: simd/vt.zig: decode incomplete UTF-8
func TestDecodeIncomplete(t *testing.T) {
	decoded(t, "hello\xc2", 5, "hello")
	_, _, ascii := dec("hello\xc2")
	eq(t, ascii, false)
	decoded(t, "hello\xe0\x00", 7, "hello\ufffd\x00")
	decoded(t, "hello\xf0\x90", 5, "hello")
	_, _, ascii = dec("hello\xf0\x90")
	eq(t, ascii, false)
}

// zig: simd/vt.zig: decode invalid UTF-8
func TestDecodeInvalid(t *testing.T) {
	decoded(t, "hello\xc2\x01", 7, "hello\ufffd\x01")
	_, _, ascii := dec("hello\xc2\x01")
	eq(t, ascii, false)
}

// zig: simd/vt.zig: decode invalid leading byte is replaced
func TestDecodeInvalidLead(t *testing.T) { decoded(t, "hello\xff", 6, "hello\ufffd") }

// zig: simd/vt.zig: decode invalid continuation in 3-byte sequence
func TestDecodeInvalid3(t *testing.T) { decoded(t, "hello\xe2\x28world", 12, "hello\ufffd(world") }

// zig: simd/vt.zig: decode invalid continuation in 4-byte sequence
func TestDecodeInvalid4(t *testing.T) { decoded(t, "hello\xf0\x90\x28world", 13, "hello\ufffd(world") }

// zig: simd/vt.zig: decode multiple consecutive invalid bytes
func TestDecodeInvalidMany(t *testing.T) {
	decoded(t, "a\x80\x80b", 4, "a\ufffd\ufffdb")
	decoded(t, "a\xc0\xc0b", 4, "a\ufffd\ufffdb")
}

// zig: simd/vt.zig: decode unexpected continuation byte as lead
func TestDecodeContinuationLead(t *testing.T) { decoded(t, "a\x80b", 3, "a\ufffdb") }

// zig: simd/vt.zig: decode overlong 2-byte encoding
func TestDecodeOverlong(t *testing.T) { decoded(t, "a\xc0\xafb", 4, "a\ufffd\ufffdb") }

// zig: simd/vt.zig: decode surrogate half
func TestDecodeSurrogate(t *testing.T) { decoded(t, "a\xed\xa0\x80b", 5, "a\ufffd\ufffd\ufffdb") }

// zig: simd/vt.zig: decode valid multibyte surrounded by invalid
func TestDecodeValidInInvalid(t *testing.T) { decoded(t, "\x80\xc3\xa9\x80", 4, "\ufffdé\ufffd") }

// zig: simd/vt.zig: decode partial UTF-8 before escape
func TestDecodePartialBeforeEscape(t *testing.T) {
	decoded(t, "hi\xc2\x1b[0m", 3, "hi\ufffd")
	decoded(t, "\xe0\xa0\x1bX", 2, "\ufffd")
}

// zig: simd/vt.zig: decode invalid byte before escape
func TestDecodeInvalidBeforeEscape(t *testing.T) { decoded(t, "hi\x80\x1b[0m", 3, "hi\ufffd") }

// zig: simd/vt.zig: Table 3-8: non-shortest form sequences
func TestDecodeTable38(t *testing.T) {
	decoded(t, "\xC0\xAF\xE0\x80\xBF\xF0\x81\x82\x41", 9, strings.Repeat("\ufffd", 8)+"A")
}

// zig: simd/vt.zig: Table 3-9: surrogate sequences
func TestDecodeTable39(t *testing.T) {
	decoded(t, "\xED\xA0\x80\xED\xBF\xBF\xED\xAF\x41", 9, strings.Repeat("\ufffd", 8)+"A")
}

// zig: simd/vt.zig: Table 3-10: other ill-formed sequences
func TestDecodeTable310(t *testing.T) {
	decoded(t, "\xF4\x91\x92\x93\xFF\x41\x80\xBF\x42", 9,
		strings.Repeat("\ufffd", 5)+"A\ufffd\ufffdB")
}

// zig: simd/vt.zig: Table 3-11: truncated sequences
func TestDecodeTable311(t *testing.T) {
	decoded(t, "\xE1\x80\xE2\xF0\x91\x92\xF1\xBF\x41", 9, strings.Repeat("\ufffd", 4)+"A")
}
