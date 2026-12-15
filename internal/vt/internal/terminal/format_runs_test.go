package terminal

import (
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/ChrAlpha/tuidoc/internal/vt/internal/formatter"
)

// TestPlainASCIIRunsMatchTheGeneralPath formats pages of random output as
// plain text, with the copied runs of ASCII and without them
// (a codepoint map that replaces nothing turns them off), and finds the same
// text and trailing state.
func TestPlainASCIIRunsMatchTheGeneralPath(t *testing.T) {
	pieces := []string{
		"hello", "a b", "  ", " ", "x", "~!", "\x7f", "中文", "e\u0301", "\U0001F469\u200d\U0001F4BB",
		"\r\n", "\n", "\r", "\t", "\x1b[41m  \x1b[0m", "\x1b[1mbold\x1b[0m", "\x1b[K", "\x1b[2;5H",
		"\x1b[3C", "\x1b[2X", "\x1b]8;;http://x\x07link\x1b]8;;\x07", "\x1b#8", "\x1b[?7l", "\x1b[?7h",
	}
	r := rand.New(rand.NewPCG(1, 2))
	noop := []formatter.CodepointMap{{First: 0x10FFFF, Last: 0x10FFFF, Codepoint: 0x10FFFF}}
	for round := range 200 {
		cols, rows := 3+r.IntN(20), 2+r.IntN(6)
		term := newFed(t, cols, rows, 10000)
		var in strings.Builder
		for range 20 + r.IntN(200) {
			in.WriteString(pieces[r.IntN(len(pieces))])
		}
		term.feed(in.String())
		for node := term.Pages.First(); node != nil; node = node.Next() {
			pg := node.Page()
			for _, unwrap := range []bool{false, true} {
				for _, trim := range []bool{false, true} {
					o := formatter.Options{Format: formatter.Plain, Unwrap: unwrap, Trim: trim}
					f := formatter.NewPage(pg, o)
					if r.IntN(2) == 0 {
						f.StartY = r.IntN(int(pg.Size.Rows))
						f.StartX = r.IntN(cols)
						f.EndY = f.StartY + r.IntN(int(pg.Size.Rows)-f.StartY)
						f.EndX = f.StartX + r.IntN(cols-f.StartX)
						f.Rectangle = r.IntN(2) == 0
					}
					f.Trailing = formatter.TrailingState{Rows: r.IntN(3), Cells: r.IntN(3)}
					fast, fastState := f.Append([]byte("x"))
					f.Options.CodepointMap = noop
					slow, slowState := f.Append([]byte("x"))
					if string(fast) != string(slow) || fastState != slowState {
						t.Fatalf("round %d, input %q, %+v:\nruns    %q %v\ngeneral %q %v",
							round, in.String(), o, fast, fastState, slow, slowState)
					}
				}
			}
		}
	}
}
