package mouse

import "testing"

// zig: terminal/mouse.zig: cursor shape from string
func TestParseShape(t *testing.T) {
	if s, ok := ParseShape("default"); !ok || s != Default {
		t.Fatal(s, ok)
	}
}
