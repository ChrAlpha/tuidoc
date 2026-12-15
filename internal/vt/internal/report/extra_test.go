package report

import "testing"

// The tests in this file are not from Ghostty.

func TestAttributes(t *testing.T) {
	a := DefaultAttributes()
	eq(t, string(a.Append(nil, DAPrimary)), "\x1b[?62;22c")
	eq(t, string(a.Append(nil, DASecondary)), "\x1b[>1;0;0c")
	eq(t, string(a.Append(nil, DATertiary)), "\x1bP!|00000000\x1b\\")
}

func TestParseStatusRequest(t *testing.T) {
	want := map[[2]uint16]StatusRequest{
		{5, 0}: OperatingStatus, {6, 0}: CursorPosition, {6, 1}: CursorPositionExtended,
		{996, 1}: ColorSchemeStatus, {998, 1}: VisibilityStatus,
	}
	for v := range 1 << 16 {
		for q := range 2 {
			r, ok := ParseStatusRequest(uint16(v), q == 1)
			w, wantOK := want[[2]uint16{uint16(v), uint16(q)}]
			if r != w || ok != wantOK {
				t.Fatal(v, q, r, ok)
			}
		}
	}
}

// TestConstants has the values of the source.
func TestConstants(t *testing.T) {
	for _, c := range []struct{ got, want uint16 }{
		{uint16(Columns132), 1},
		{uint16(Printer), 2},
		{uint16(ReGIS), 3},
		{uint16(Sixel), 4},
		{uint16(SelectiveErase), 6},
		{uint16(UserDefinedKeys), 8},
		{uint16(NationalReplacement), 9},
		{uint16(TechnicalCharacters), 15},
		{uint16(Locator), 16},
		{uint16(TerminalState), 17},
		{uint16(Windowing), 18},
		{uint16(HorizontalScrolling), 21},
		{uint16(ANSIColor), 22},
		{uint16(RectangularEditing), 28},
		{uint16(ANSITextLocator), 29},
		{uint16(Clipboard), 52},
		{uint16(VT100), 1},
		{uint16(VT132), 4},
		{uint16(VT102), 6},
		{uint16(VT131), 7},
		{uint16(VT125), 12},
		{uint16(Level2), 62},
		{uint16(Level3), 63},
		{uint16(Level4), 64},
		{uint16(Level5), 65},
		{uint16(DeviceVT100), 0},
		{uint16(DeviceVT220), 1},
		{uint16(DeviceVT240), 2},
		{uint16(DeviceVT330), 18},
		{uint16(DeviceVT340), 19},
		{uint16(DeviceVT320), 24},
		{uint16(DeviceVT382), 32},
		{uint16(DeviceVT420), 41},
		{uint16(DeviceVT510), 61},
		{uint16(DeviceVT520), 64},
		{uint16(DeviceVT525), 65},
		{uint16(VT101), 1}, {uint16(VT220), 62}, {uint16(VT240), 62}, {uint16(VT320), 63},
		{uint16(VT340), 63}, {uint16(VT420), 64}, {uint16(VT510), 65}, {uint16(VT520), 65},
		{uint16(VT525), 65},
	} {
		eq(t, c.got, c.want)
	}
}
