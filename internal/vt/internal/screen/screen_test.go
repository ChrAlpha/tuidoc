// Ported from Ghostty src/terminal/Screen.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package screen

import (
	"testing"

	"github.com/ChrAlpha/tuidoc/internal/vt/internal/pagelist"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/point"
)

// zig: terminal/Screen.zig: Screen reset cursor pin is not garbage
func TestResetCursorPinIsNotGarbage(t *testing.T) {
	s := newScreen(t, 80, 24, 1000)
	s.write("hello, world")

	// The page reset marks every tracked pin garbage but the screen
	// keeps using the cursor pin, so it must come back clean: anything
	// that copies it would otherwise be born garbage and reaped.
	s.Reset()
	expect(t, !s.Cursor.Pin.Garbage)
}

// zig: terminal/Screen.zig: Screen read and write
func TestReadAndWrite(t *testing.T) {
	s := newScreen(t, 80, 24, 1000)
	expectEq(t, s.Cursor.StyleID, 0)
	s.write("hello, world")
	str := s.dump(point.Screen)
	expectEq(t, str, "hello, world")
}

// zig: terminal/Screen.zig: Screen read and write newline
func TestReadAndWriteNewline(t *testing.T) {
	s := newScreen(t, 80, 24, 1000)
	expectEq(t, s.Cursor.StyleID, 0)
	s.write("hello\nworld")
	str := s.dump(point.Screen)
	expectEq(t, str, "hello\nworld")
}

// zig: terminal/Screen.zig: Screen: cursorCellEndOfPrev across mixed-width pages
func TestCursorCellEndOfPrevAcrossMixedWidthPages(t *testing.T) {
	s := newScreen(t, 4, 2, 0)
	s.write("ABCDE")
	first := s.Pages.First()
	noErr(t, s.Pages.Split(pagelist.Pin{Node: first, Y: 1}))
	s.CursorReload()
	second := first.Next()
	first.Page().Size.Cols = 2
	expectEq(t, s.Cursor.Pin.Node, second)
	expected := rowAndCell((pagelist.Pin{Node: first, X: 1})).Cell
	expectEq(t, s.CursorCellEndOfPrev(), expected)
}
