package mode

import (
	"testing"
	"unsafe"
)

func eq[T comparable](t *testing.T, got, want T) {
	t.Helper()
	if got != want {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func fromInt(v uint16, ansi bool) int {
	m, ok := FromInt(v, ansi)
	if !ok {
		return -1
	}
	return int(m)
}

// zig: terminal/modes.zig: (anonymous 1)
func TestSize(t *testing.T) {
	eq(t, unsafe.Sizeof(Set(0)), 8)
	if count > 64 {
		t.Fatal("too many modes")
	}
}

// zig: terminal/modes.zig: modeFromInt
func TestFromInt(t *testing.T) {
	eq(t, fromInt(4, true), int(Insert))
	eq(t, fromInt(9, true), -1)
	eq(t, fromInt(9, false), int(MouseEventX10))
	eq(t, fromInt(14, true), -1)

	// Numbers too large for the tag must not be mistaken for an ANSI mode.
	eq(t, fromInt(4|0x8000, false), -1)
	eq(t, fromInt(65535, true), -1)
}

// zig: terminal/modes.zig: modeFromInt matches entries exhaustively
func TestFromIntAll(t *testing.T) {
	for _, a := range []bool{false, true} {
		for v := range 1 << 16 {
			want := -1
			for m, e := range entries {
				if int(e.value) == v && (e.flags&ansi != 0) == a {
					want = m
				}
			}
			eq(t, fromInt(uint16(v), a), want)
		}
	}
}

// zig: terminal/modes.zig: ModeState
func TestState(t *testing.T) {
	s := NewState()

	// Normal set/get
	eq(t, s.Get(CursorKeys), false)
	s.Set(CursorKeys, true)
	eq(t, s.Get(CursorKeys), true)

	// Save/restore
	s.Save(CursorKeys)
	s.Set(CursorKeys, false)
	eq(t, s.Get(CursorKeys), false)
	eq(t, s.Restore(CursorKeys), true)
	eq(t, s.Get(CursorKeys), true)
}

// zig: terminal/modes.zig: ModeState set default updates current and reset value
func TestSetDefault(t *testing.T) {
	s := NewState()

	s.SetDefault(GraphemeCluster, true)
	eq(t, s.Get(GraphemeCluster), true)
	eq(t, s.GetDefault(GraphemeCluster), true)

	s.Set(GraphemeCluster, false)
	eq(t, s.Get(GraphemeCluster), false)
	eq(t, s.GetDefault(GraphemeCluster), true)

	s.SetDefault(GraphemeCluster, true)
	eq(t, s.Get(GraphemeCluster), true)

	s.Set(GraphemeCluster, false)
	s.Reset()
	eq(t, s.Get(GraphemeCluster), true)
}

// zig: terminal/modes.zig: default configurable modes
func TestDefaultConfigurable(t *testing.T) {
	eq(t, GraphemeCluster.DefaultConfigurable(), true)
	eq(t, Wraparound.DefaultConfigurable(), true)
	eq(t, AltScreen.DefaultConfigurable(), false)
	eq(t, CursorBlinking.DefaultConfigurable(), false)
}

// zig: terminal/modes.zig: getReport known DEC mode
func TestReportDEC(t *testing.T) {
	s := NewState()
	eq(t, s.Report(Tag{Value: 1}), Report{Tag{1, false}, IsReset})
	s.Set(CursorKeys, true)
	eq(t, s.Report(Tag{Value: 1}).State, IsSet)
}

// zig: terminal/modes.zig: getReport known ANSI mode
func TestReportANSI(t *testing.T) {
	s := NewState()
	s.Set(Insert, true)
	r := s.Report(Tag{4, true})
	eq(t, r.State, IsSet)
	eq(t, r.Tag.ANSI, true)
}

// zig: terminal/modes.zig: getReport DECECM permanently reset
func TestReportDECECM(t *testing.T) {
	s := NewState()
	r := s.Report(Tag{117, false})
	eq(t, r.State, PermanentlyReset)
	eq(t, r.Tag.ANSI, false)
}

// zig: terminal/modes.zig: getReport unsupported ANSI modes permanently reset
func TestReportUnsupportedANSI(t *testing.T) {
	s := NewState()
	for _, v := range []uint16{1, 5, 7, 10, 11, 13, 14, 15, 16, 17, 18, 19} {
		eq(t, fromInt(v, true), -1)
		eq(t, s.Report(Tag{v, true}), Report{Tag{v, true}, PermanentlyReset})
	}

	// An unlisted ANSI mode is still unknown, not permanently reset.
	eq(t, s.Report(Tag{9, true}).State, NotRecognized)
}

// zig: terminal/modes.zig: getReport unknown mode
func TestReportUnknown(t *testing.T) {
	s := NewState()
	eq(t, s.Report(Tag{Value: 9999}).State, NotRecognized)
}

func encode(r Report) string { return string(r.Append(nil)) }

// zig: terminal/modes.zig: Report.encode DEC mode set
func TestEncodeDECSet(t *testing.T) {
	eq(t, encode(Report{Tag{1, false}, IsSet}), "\x1b[?1;1$y")
}

// zig: terminal/modes.zig: Report.encode DEC mode reset
func TestEncodeDECReset(t *testing.T) {
	eq(t, encode(Report{Tag{1, false}, IsReset}), "\x1b[?1;2$y")
}

// zig: terminal/modes.zig: Report.encode ANSI mode
func TestEncodeANSI(t *testing.T) {
	eq(t, encode(Report{Tag{4, true}, IsSet}), "\x1b[4;1$y")
}

// zig: terminal/modes.zig: Report.encode not recognized
func TestEncodeNotRecognized(t *testing.T) {
	eq(t, encode(Report{Tag{9999, false}, NotRecognized}), "\x1b[?9999;0$y")
}

// zig: terminal/modes.zig: getReport large unknown modes
func TestReportLarge(t *testing.T) {
	s := NewState()
	// These would alias ANSI insert mode and fixed-status DEC mode 117.
	for _, tag := range []Tag{{32772, true}, {32885, false}} {
		eq(t, s.Report(tag), Report{tag, NotRecognized})
	}
}

// The source also checks that its buffer for a report has exactly this size.
//
// zig: terminal/modes.zig: Report.encode maximum size
func TestEncodeMax(t *testing.T) {
	eq(t, encode(Report{Tag{65535, false}, PermanentlyReset}), "\x1b[?65535;4$y")
}
