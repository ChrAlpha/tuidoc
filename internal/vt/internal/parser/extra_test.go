package parser

import (
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/ChrAlpha/tuidoc/internal/vt/internal/osc"
)

// The tests in this file are not from Ghostty. They cover behavior of the
// source that its own tests do not.

func feed(p *Parser, s string) (last [3]Action) {
	for _, c := range []byte(s) {
		last = p.Next(c)
	}
	return last
}

func TestParamSaturates(t *testing.T) {
	for in, want := range map[string]uint16{
		"65535":  65535,
		"65536":  65535,
		"99999":  65535,
		"655350": 65535,
	} {
		p := New()
		eq(t, feed(p, "\x1b["+in+"H")[1], ActionCsiDispatch)
		slicesEq(t, p.CSI().Params, want)
	}
}

// The digit counter is 8 bits and wraps, so a parameter of exactly 256 digits
// is not finalized.
func TestParamDigitCounterWraps(t *testing.T) {
	p := New()
	eq(t, feed(p, "\x1b["+strings.Repeat("1", 256)+"H")[1], ActionCsiDispatch)
	slicesEq(t, p.CSI().Params)

	p = New()
	eq(t, feed(p, "\x1b["+strings.Repeat("1", 257)+"H")[1], ActionCsiDispatch)
	slicesEq(t, p.CSI().Params, 65535)
}

func TestExtraIntermediatesAreDropped(t *testing.T) {
	p := New()
	eq(t, feed(p, "\x1b[?!\"#$%p")[1], ActionCsiDispatch)
	eq(t, string(p.CSI().Intermediates), `?!"#`)
}

func TestOSCCancelled(t *testing.T) {
	p := New()
	eq(t, feed(p, "\x1b]2;title\x18"), [3]Action{ActionNone, ActionExecute, ActionNone})
	eq(t, p.State(), StateGround)
	eq(t, feed(p, "\x1b]2;title\x07")[0], ActionOscDispatch)
	eq(t, p.OSC(), osc.Command(osc.ChangeWindowTitle("title")))
}

// TestRandomInput checks that no input panics or leaves the parser in a state
// that can't be recovered from.
func TestRandomInput(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	const alphabet = "\x1b\x1b\x1b[]P_^X\\;:0123456789?mhlABCq \x07\x18\x1a\x7f\x80\x90\x9b\x9c\x9d\xff"
	p := New()
	p.OSCParser().UnknownMaxBytes = 16
	p.OSCParser().MaxAllocatingBytes = 64
	for range 1 << 20 {
		c := alphabet[r.IntN(len(alphabet))]
		for _, a := range p.Next(c) {
			switch a {
			case ActionCsiDispatch:
				if n := len(p.CSI().Params); n > MaxParams {
					t.Fatalf("%d parameters", n)
				}
			case ActionEscDispatch:
				p.ESC()
			case ActionDcsHook:
				p.DCS()
			case ActionOscDispatch:
				if p.OSC() == nil {
					t.Fatal("no command")
				}
			}
		}
	}
	p.Next(0x18)
	eq(t, p.State(), StateGround)
}

func TestNextDoesNotAllocate(t *testing.T) {
	p := New()
	input := []byte("plain text \x1b[38;2;1;2;3m\x1b[H\x1b(B\x1bP+q544e\x1b\\")
	if n := testing.AllocsPerRun(100, func() {
		for _, c := range input {
			p.Next(c)
		}
	}); n != 0 {
		t.Fatalf("%v allocations", n)
	}
}
