package charset

import "testing"

func TestMapping(t *testing.T) {
	for c := range 256 {
		if got := ASCII.Table()[c]; got != uint16(c) {
			t.Errorf("ascii %#x: %#x", c, got)
		}
		if got := British.Table()[c]; (got != uint16(c)) != (c == '#') {
			t.Errorf("british %#x: %#x", c, got)
		}
		if got := DECSpecial.Table()[c]; (got != uint16(c)) != (c >= 0x60 && c <= 0x7E) {
			t.Errorf("special %#x: %#x", c, got)
		}
	}
	if British.Table()['#'] != '£' {
		t.Error("british")
	}
	for c, want := range map[byte]uint16{'`': '◆', 'j': '┘', 'q': '─', 'x': '│', '~': '·'} {
		if got := DECSpecial.Table()[c]; got != want {
			t.Errorf("special %c: %c", c, got)
		}
	}
}

func TestNoTable(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("no panic")
		}
	}()
	UTF8.Table()
}
