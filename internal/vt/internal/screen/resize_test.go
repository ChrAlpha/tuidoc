// Ported from Ghostty src/terminal/Screen.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package screen

import (
	"testing"

	"github.com/ChrAlpha/tuidoc/internal/vt/internal/osc"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/page"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/pagelist"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/point"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/sgr"
)

// zig: terminal/Screen.zig: Screen resize erasing the cursor row leaves its pin not garbage
func TestResizeErasingTheCursorRowLeavesItsPinNotGarbage(t *testing.T) {
	s := newScreen(t, 12, 6, 0)

	// Content on the bottom row stops the resize from trimming blank rows,
	// so shrinking pushes the top rows and the cursor into erased history.
	s.CursorAbsolute(0, 5)
	s.write("x")
	s.CursorAbsolute(0, 0)
	s.Resize(Resize{Cols: 12, Rows: 3})
	expect(t, !s.Cursor.Pin.Garbage)
}

// zig: terminal/Screen.zig: Screen: resize (no reflow) more rows
func TestResizeNoReflowMoreRows(t *testing.T) {
	s := newScreen(t, 10, 3, 0)
	str := "1ABCD\n2EFGH\n3IJKL"
	s.write(str)

	// Resize
	s.Resize(Resize{Cols: 10, Rows: 10, NoReflow: true})
	{
		contents := s.dump(point.Viewport)
		expectEq(t, contents, str)
	}
}

// zig: terminal/Screen.zig: Screen: resize (no reflow) less rows
func TestResizeNoReflowLessRows(t *testing.T) {
	s := newScreen(t, 10, 3, 0)
	str := "1ABCD\n2EFGH\n3IJKL"
	s.write(str)
	expectEq(t, s.Cursor.X, 5)
	expectEq(t, s.Cursor.Y, 2)
	s.Resize(Resize{Cols: 10, Rows: 2, NoReflow: true})

	// Since we shrunk, we should adjust our cursor
	expectEq(t, s.Cursor.X, 5)
	expectEq(t, s.Cursor.Y, 1)
	{
		contents := s.dump(point.Viewport)
		expectEq(t, contents, "2EFGH\n3IJKL")
	}
}

// zig: terminal/Screen.zig: Screen: resize (no reflow) less rows trims blank lines
func TestResizeNoReflowLessRowsTrimsBlankLines(t *testing.T) {
	s := newScreen(t, 10, 3, 0)
	str := "1ABCD"
	s.write(str)

	// Write only a background color into the remaining rows
	for y := 1; y < s.Pages.Rows(); y++ {
		listCell := must(s.Pages.GetCell(point.Active.At(0, y)))
		*listCell.Cell = page.NewBgRGBCell(0xFF, 0, 0)
	}
	cursor := s.Cursor
	s.Resize(Resize{Cols: 6, Rows: 2, NoReflow: true})

	// Cursor should not move
	expectEq(t, s.Cursor.X, cursor.X)
	expectEq(t, s.Cursor.Y, cursor.Y)
	{
		contents := s.dump(point.Viewport)
		expectEq(t, contents, "1ABCD")
	}
}

// zig: terminal/Screen.zig: Screen: resize (no reflow) more rows trims blank lines
func TestResizeNoReflowMoreRowsTrimsBlankLines(t *testing.T) {
	s := newScreen(t, 10, 3, 0)
	str := "1ABCD"
	s.write(str)

	// Write only a background color into the remaining rows
	for y := 1; y < s.Pages.Rows(); y++ {
		listCell := must(s.Pages.GetCell(point.Active.At(0, y)))
		*listCell.Cell = page.NewBgRGBCell(0xFF, 0, 0)
	}
	cursor := s.Cursor
	s.Resize(Resize{Cols: 10, Rows: 7, NoReflow: true})

	// Cursor should not move
	expectEq(t, s.Cursor.X, cursor.X)
	expectEq(t, s.Cursor.Y, cursor.Y)
	{
		contents := s.dump(point.Viewport)
		expectEq(t, contents, "1ABCD")
	}
}

// zig: terminal/Screen.zig: Screen: resize (no reflow) more cols
func TestResizeNoReflowMoreCols(t *testing.T) {
	s := newScreen(t, 10, 3, 0)
	str := "1ABCD\n2EFGH\n3IJKL"
	s.write(str)
	s.Resize(Resize{Cols: 20, Rows: 3, NoReflow: true})
	{
		contents := s.dump(point.Viewport)
		expectEq(t, contents, str)
	}
}

// zig: terminal/Screen.zig: Screen: resize (no reflow) less cols
func TestResizeNoReflowLessCols(t *testing.T) {
	s := newScreen(t, 10, 3, 0)
	str := "1ABCD\n2EFGH\n3IJKL"
	s.write(str)
	s.Resize(Resize{Cols: 4, Rows: 3, NoReflow: true})
	{
		contents := s.dump(point.Viewport)
		expected := "1ABC\n2EFG\n3IJK"
		expectEq(t, contents, expected)
	}
}

// zig: terminal/Screen.zig: Screen: resize (no reflow) more rows with scrollback cursor end
func TestResizeNoReflowMoreRowsWithScrollbackCursorEnd(t *testing.T) {
	s := newScreen(t, 7, 3, 2)
	str := "1ABCD\n2EFGH\n3IJKL\n4ABCD\n5EFGH"
	s.write(str)
	s.Resize(Resize{Cols: 7, Rows: 10, NoReflow: true})
	{
		contents := s.dump(point.Viewport)
		expectEq(t, contents, str)
	}
}

// zig: terminal/Screen.zig: Screen: resize (no reflow) more rows no scrollback pull
func TestResizeNoReflowMoreRowsNoScrollbackPull(t *testing.T) {
	s := newScreen(t, 7, 3, 2)
	str := "1ABCD\n2EFGH\n3IJKL\n4ABCD\n5EFGH"
	s.write(str)

	// Cursor is at the bottom so this would normally pull scrollback.
	expectEq(t, s.Cursor.Y, 2)
	s.Resize(Resize{Cols: 7, Rows: 10, NoReflow: true, KeepScrollback: true})
	expectEq(t, s.Cursor.Y, 2)
	{
		contents := s.dump(point.Active)
		expectEq(t, contents, "3IJKL\n4ABCD\n5EFGH")
	}
	{
		contents := s.dump(point.Screen)
		expectEq(t, contents, str)
	}
}

// zig: terminal/Screen.zig: Screen: resize more cols no scrollback pull
func TestResizeMoreColsNoScrollbackPull(t *testing.T) {
	s := newScreen(t, 5, 3, 2)
	s.write("1AAAA\n2BBBB\n3CCCCDD\n4E")
	{
		contents := s.dump(point.Active)
		expectEq(t, contents, "3CCCC\nDD\n4E")
	}

	// The wrapped line in the active area unwraps, freeing up a row. This
	// would normally pull "2BBBB" back but we should get a blank row at
	// the bottom instead.
	s.Resize(Resize{Cols: 10, Rows: 3, KeepScrollback: true})
	expectEq(t, s.Cursor.X, 2)
	expectEq(t, s.Cursor.Y, 1)
	{
		contents := s.dump(point.Active)
		expectEq(t, contents, "3CCCCDD\n4E")
	}
	{
		contents := s.dump(point.Screen)
		expectEq(t, contents, "1AAAA\n2BBBB\n3CCCCDD\n4E")
	}
}

// zig: terminal/Screen.zig: Screen: resize more cols no scrollback pull wrap straddles scrollback
func TestResizeMoreColsNoScrollbackPullWrapStraddlesScrollback(t *testing.T) {
	s := newScreen(t, 5, 3, 2)
	s.write("1AAAA\n2BBBBXX\n3C\n4D")
	{
		contents := s.dump(point.Active)
		expectEq(t, contents, "XX\n3C\n4D")
	}

	// The line isn't fully in scrollback so it is allowed to unwrap
	// back into view, but nothing above it is.
	s.Resize(Resize{Cols: 10, Rows: 3, KeepScrollback: true})
	expectEq(t, s.Cursor.Y, 2)
	{
		contents := s.dump(point.Active)
		expectEq(t, contents, "2BBBBXX\n3C\n4D")
	}
}

// zig: terminal/Screen.zig: Screen: resize more cols and rows no scrollback pull
func TestResizeMoreColsAndRowsNoScrollbackPull(t *testing.T) {
	s := newScreen(t, 5, 3, 2)
	s.write("1AAAA\n2BBBB\n3CCCCDD\n4E")
	s.Resize(Resize{Cols: 10, Rows: 5, KeepScrollback: true})
	expectEq(t, s.Cursor.Y, 1)
	{
		contents := s.dump(point.Active)
		expectEq(t, contents, "3CCCCDD\n4E")
	}
}

// zig: terminal/Screen.zig: Screen: resize less cols no scrollback pull
func TestResizeLessColsNoScrollbackPull(t *testing.T) {
	s := newScreen(t, 10, 3, 2)
	s.write("0Z\n1AAAA\n2BBBBXX\n3C")

	// Wrapping needs more rows than we have so the top of the active
	// area still scrolls off as usual.
	s.Resize(Resize{Cols: 5, Rows: 3, KeepScrollback: true})
	expectEq(t, s.Cursor.Y, 2)
	{
		contents := s.dump(point.Active)
		expectEq(t, contents, "2BBBB\nXX\n3C")
	}
}

// zig: terminal/Screen.zig: Screen: resize (no reflow) less rows with scrollback
func TestResizeNoReflowLessRowsWithScrollback(t *testing.T) {
	s := newScreen(t, 7, 3, 2)
	str := "1ABCD\n2EFGH\n3IJKL\n4ABCD\n5EFGH"
	s.write(str)
	s.Resize(Resize{Cols: 7, Rows: 2, NoReflow: true})
	{
		contents := s.dump(point.Viewport)
		expected := "4ABCD\n5EFGH"
		expectEq(t, contents, expected)
	}
}

// https://github.com/mitchellh/ghostty/issues/1030
//
// zig: terminal/Screen.zig: Screen: resize (no reflow) less rows with empty trailing
func TestResizeNoReflowLessRowsWithEmptyTrailing(t *testing.T) {
	s := newScreen(t, 5, 3, 5)
	str := "1\n2\n3\n4\n5\n6\n7\n8"
	s.write(str)
	s.ScrollClear()
	s.CursorAbsolute(0, 0)
	s.write("A\nB")
	cursor := s.Cursor
	s.Resize(Resize{Cols: 5, Rows: 2, NoReflow: true})
	expectEq(t, s.Cursor.X, cursor.X)
	expectEq(t, s.Cursor.Y, cursor.Y)
	{
		contents := s.dump(point.Viewport)
		expectEq(t, contents, "A\nB")
	}
}

// zig: terminal/Screen.zig: Screen: resize (no reflow) more rows with soft wrapping
func TestResizeNoReflowMoreRowsWithSoftWrapping(t *testing.T) {
	s := newScreen(t, 2, 3, 3)
	str := "1A2B\n3C4E\n5F6G"
	s.write(str)

	// Every second row should be wrapped
	for y := range 6 {
		listCell := must(s.Pages.GetCell(point.Screen.At(0, y)))
		row := listCell.Row
		wrapped := (y%2 == 0)
		expectEq(t, row.Wrap(), wrapped)
	}

	// Resize
	s.Resize(Resize{Cols: 2, Rows: 10, NoReflow: true})
	{
		contents := s.dump(point.Viewport)
		expected := "1A\n2B\n3C\n4E\n5F\n6G"
		expectEq(t, contents, expected)
	}

	// Every second row should be wrapped
	for y := range 6 {
		listCell := must(s.Pages.GetCell(point.Screen.At(0, y)))
		row := listCell.Row
		wrapped := (y%2 == 0)
		expectEq(t, row.Wrap(), wrapped)
	}
}

// zig: terminal/Screen.zig: Screen: resize more rows no scrollback
func TestResizeMoreRowsNoScrollback(t *testing.T) {
	s := newScreen(t, 5, 3, 0)
	str := "1ABCD\n2EFGH\n3IJKL"
	s.write(str)
	cursor := s.Cursor
	s.Resize(Resize{Cols: 5, Rows: 10})

	// Cursor should not move
	expectEq(t, s.Cursor.X, cursor.X)
	expectEq(t, s.Cursor.Y, cursor.Y)
	{
		contents := s.dump(point.Viewport)
		expectEq(t, contents, str)
	}
	{
		contents := s.dump(point.Screen)
		expectEq(t, contents, str)
	}
}

// zig: terminal/Screen.zig: Screen: resize more rows with empty scrollback
func TestResizeMoreRowsWithEmptyScrollback(t *testing.T) {
	s := newScreen(t, 5, 3, 10)
	str := "1ABCD\n2EFGH\n3IJKL"
	s.write(str)
	cursor := s.Cursor
	s.Resize(Resize{Cols: 5, Rows: 10})

	// Cursor should not move
	expectEq(t, s.Cursor.X, cursor.X)
	expectEq(t, s.Cursor.Y, cursor.Y)
	{
		contents := s.dump(point.Viewport)
		expectEq(t, contents, str)
	}
	{
		contents := s.dump(point.Screen)
		expectEq(t, contents, str)
	}
}

// zig: terminal/Screen.zig: Screen: resize more rows with populated scrollback
func TestResizeMoreRowsWithPopulatedScrollback(t *testing.T) {
	s := newScreen(t, 5, 3, 5)
	str := "1ABCD\n2EFGH\n3IJKL\n4ABCD\n5EFGH"
	s.write(str)
	{
		contents := s.dump(point.Viewport)
		expected := "3IJKL\n4ABCD\n5EFGH"
		expectEq(t, contents, expected)
	}

	// Set our cursor to be on the "4"
	s.CursorAbsolute(0, 1)
	s.Cursor.PendingWrap = false
	{
		listCell := must(s.Pages.GetCell(point.Active.At(s.Cursor.X, s.Cursor.Y)))
		expectEq(t, listCell.Cell.Codepoint(), '4')
	}

	// Resize
	s.Resize(Resize{Cols: 5, Rows: 10})

	// Cursor should still be on the "4"
	{
		listCell := must(s.Pages.GetCell(point.Active.At(s.Cursor.X, s.Cursor.Y)))
		expectEq(t, listCell.Cell.Codepoint(), '4')
	}
	{
		contents := s.dump(point.Viewport)
		expected := "3IJKL\n4ABCD\n5EFGH"
		expectEq(t, contents, expected)
	}
}

// zig: terminal/Screen.zig: Screen: resize more cols no reflow
func TestResizeMoreColsNoReflow(t *testing.T) {
	s := newScreen(t, 5, 3, 0)
	str := "1ABCD\n2EFGH\n3IJKL"
	s.write(str)
	cursor := s.Cursor
	s.Resize(Resize{Cols: 10, Rows: 3})

	// Pending wrap becomes the next insertion position.
	expect(t, !s.Cursor.PendingWrap)
	expectEq(t, s.Cursor.X, cursor.X+1)
	expectEq(t, s.Cursor.Y, cursor.Y)
	{
		contents := s.dump(point.Viewport)
		expectEq(t, contents, str)
	}
	{
		contents := s.dump(point.Screen)
		expectEq(t, contents, str)
	}
}

// https://github.com/mitchellh/ghostty/issues/272#issuecomment-1676038963
//
// zig: terminal/Screen.zig: Screen: resize more cols perfect split
func TestResizeMoreColsPerfectSplit(t *testing.T) {
	s := newScreen(t, 5, 3, 0)
	str := "1ABCD2EFGH3IJKL"
	s.write(str)
	s.Resize(Resize{Cols: 10, Rows: 3})
	{
		contents := s.dump(point.Screen)
		expectEq(t, contents, "1ABCD2EFGH\n3IJKL")
	}
}

// https://github.com/mitchellh/ghostty/issues/1159
//
// zig: terminal/Screen.zig: Screen: resize (no reflow) more cols with scrollback scrolled up
func TestResizeNoReflowMoreColsWithScrollbackScrolledUp(t *testing.T) {
	s := newScreen(t, 5, 3, 5)
	str := "1\n2\n3\n4\n5\n6\n7\n8"
	s.write(str)

	// Cursor at bottom
	expectEq(t, s.Cursor.X, 1)
	expectEq(t, s.Cursor.Y, 2)
	s.ScrollDeltaRow(-4)
	{
		contents := s.dump(point.Viewport)
		expectEq(t, contents, "2\n3\n4")
	}
	s.Resize(Resize{Cols: 8, Rows: 3})
	{
		contents := s.dump(point.Screen)
		expectEq(t, contents, str)
	}

	// Cursor remains at bottom
	expectEq(t, s.Cursor.X, 1)
	expectEq(t, s.Cursor.Y, 2)
}

// https://github.com/mitchellh/ghostty/issues/1159
//
// zig: terminal/Screen.zig: Screen: resize (no reflow) less cols with scrollback scrolled up
func TestResizeNoReflowLessColsWithScrollbackScrolledUp(t *testing.T) {
	s := newScreen(t, 5, 3, 5)
	str := "1\n2\n3\n4\n5\n6\n7\n8"
	s.write(str)

	// Cursor at bottom
	expectEq(t, s.Cursor.X, 1)
	expectEq(t, s.Cursor.Y, 2)
	s.ScrollDeltaRow(-4)
	{
		contents := s.dump(point.Viewport)
		expectEq(t, contents, "2\n3\n4")
	}
	s.Resize(Resize{Cols: 4, Rows: 3})
	{
		contents := s.dump(point.Screen)
		expectEq(t, contents, str)
	}
	{
		contents := s.dump(point.Active)
		expectEq(t, contents, "6\n7\n8")
	}

	// Cursor remains at bottom
	expectEq(t, s.Cursor.X, 1)
	expectEq(t, s.Cursor.Y, 2)
	// Old implementation doesn't do this but it makes sense to me:
	//
	//	{
	//	    const contents = try s.dumpStringAlloc(alloc, .{ .viewport = .{} });
	//	    defer alloc.free(contents);
	//	    try testing.expectEqualStrings("2\n3\n4", contents);
	//	}
}

// zig: terminal/Screen.zig: Screen: resize more cols no reflow preserves semantic prompt
func TestResizeMoreColsNoReflowPreservesSemanticPrompt(t *testing.T) {
	s := newScreen(t, 5, 3, 0)

	// Set one of the rows to be a prompt
	s.CursorSetOutput()
	s.write("1ABCD\n")
	s.CursorSetPrompt(osc.PromptInitial)
	s.write("2EFGH")
	s.CursorSetOutput()
	s.write("\n3IJKL")
	s.Resize(Resize{Cols: 10, Rows: 3, NoReflow: true})
	expected := "1ABCD\n2EFGH\n3IJKL"
	{
		contents := s.dump(point.Viewport)
		expectEq(t, contents, expected)
	}
	{
		contents := s.dump(point.Screen)
		expectEq(t, contents, expected)
	}

	// Our one row should still be a semantic prompt, the others should not.
	{
		listCell := must(s.Pages.GetCell(point.Active.At(0, 0)))
		expect(t, listCell.Row.SemanticPrompt() == page.PromptNone)
	}
	{
		listCell := must(s.Pages.GetCell(point.Active.At(0, 1)))
		expect(t, listCell.Row.SemanticPrompt() == page.PromptPrimary)
	}
	{
		listCell := must(s.Pages.GetCell(point.Active.At(0, 2)))
		expect(t, listCell.Row.SemanticPrompt() == page.PromptNone)
	}
}

// zig: terminal/Screen.zig: Screen: resize more cols with reflow that fits full width
func TestResizeMoreColsWithReflowThatFitsFullWidth(t *testing.T) {
	s := newScreen(t, 5, 3, 0)
	str := "1ABCD2EFGH\n3IJKL"
	s.write(str)

	// Verify we soft wrapped
	{
		contents := s.dump(point.Viewport)
		expected := "1ABCD\n2EFGH\n3IJKL"
		expectEq(t, contents, expected)
	}

	// Let's put our cursor on row 2, where the soft wrap is
	s.CursorAbsolute(0, 1)
	s.Cursor.PendingWrap = false
	{
		listCell := must(s.Pages.GetCell(point.Active.At(s.Cursor.X, s.Cursor.Y)))
		expectEq(t, listCell.Cell.Codepoint(), '2')
	}

	// Resize and verify we undid the soft wrap because we have space now
	s.Resize(Resize{Cols: 10, Rows: 3})
	{
		contents := s.dump(point.Viewport)
		expectEq(t, contents, str)
	}

	// Our cursor should've moved
	expectEq(t, s.Cursor.X, 5)
	expectEq(t, s.Cursor.Y, 0)
}

// zig: terminal/Screen.zig: Screen: resize more cols with reflow that ends in newline
func TestResizeMoreColsWithReflowThatEndsInNewline(t *testing.T) {
	s := newScreen(t, 6, 3, 0)
	str := "1ABCD2EFGH\n3IJKL"
	s.write(str)

	// Verify we soft wrapped
	{
		contents := s.dump(point.Viewport)
		expected := "1ABCD2\nEFGH\n3IJKL"
		expectEq(t, contents, expected)
	}

	// Let's put our cursor on the last row
	s.CursorAbsolute(0, 2)
	{
		listCell := must(s.Pages.GetCell(point.Active.At(s.Cursor.X, s.Cursor.Y)))
		expectEq(t, listCell.Cell.Codepoint(), '3')
	}

	// Resize and verify we undid the soft wrap because we have space now
	s.Resize(Resize{Cols: 10, Rows: 3})
	{
		contents := s.dump(point.Viewport)
		expectEq(t, contents, str)
	}

	// Our cursor should still be on the 3
	{
		listCell := must(s.Pages.GetCell(point.Active.At(s.Cursor.X, s.Cursor.Y)))
		expectEq(t, listCell.Cell.Codepoint(), '3')
	}
}

// zig: terminal/Screen.zig: Screen: resize more cols with reflow that forces more wrapping
func TestResizeMoreColsWithReflowThatForcesMoreWrapping(t *testing.T) {
	s := newScreen(t, 5, 3, 0)
	str := "1ABCD2EFGH\n3IJKL"
	s.write(str)

	// Let's put our cursor on row 2, where the soft wrap is
	s.CursorAbsolute(0, 1)
	s.Cursor.PendingWrap = false
	{
		listCell := must(s.Pages.GetCell(point.Active.At(s.Cursor.X, s.Cursor.Y)))
		expectEq(t, listCell.Cell.Codepoint(), '2')
	}

	// Verify we soft wrapped
	{
		contents := s.dump(point.Viewport)
		expected := "1ABCD\n2EFGH\n3IJKL"
		expectEq(t, contents, expected)
	}

	// Resize and verify we undid the soft wrap because we have space now
	s.Resize(Resize{Cols: 7, Rows: 3})
	{
		contents := s.dump(point.Viewport)
		expected := "1ABCD2E\nFGH\n3IJKL"
		expectEq(t, contents, expected)
	}

	// Our cursor should've moved
	expectEq(t, s.Cursor.X, 5)
	expectEq(t, s.Cursor.Y, 0)
}

// zig: terminal/Screen.zig: Screen: resize more cols with reflow that unwraps multiple times
func TestResizeMoreColsWithReflowThatUnwrapsMultipleTimes(t *testing.T) {
	s := newScreen(t, 5, 3, 0)
	str := "1ABCD2EFGH3IJKL"
	s.write(str)

	// Let's put our cursor on row 2, where the soft wrap is
	s.CursorAbsolute(0, 2)
	s.Cursor.PendingWrap = false
	{
		listCell := must(s.Pages.GetCell(point.Active.At(s.Cursor.X, s.Cursor.Y)))
		expectEq(t, listCell.Cell.Codepoint(), '3')
	}

	// Verify we soft wrapped
	{
		contents := s.dump(point.Viewport)
		expected := "1ABCD\n2EFGH\n3IJKL"
		expectEq(t, contents, expected)
	}

	// Resize and verify we undid the soft wrap because we have space now
	s.Resize(Resize{Cols: 15, Rows: 3})
	{
		contents := s.dump(point.Viewport)
		expected := "1ABCD2EFGH3IJKL"
		expectEq(t, contents, expected)
	}

	// Our cursor should've moved
	expectEq(t, s.Cursor.X, 10)
	expectEq(t, s.Cursor.Y, 0)
}

// zig: terminal/Screen.zig: Screen: resize more cols with populated scrollback
func TestResizeMoreColsWithPopulatedScrollback(t *testing.T) {
	s := newScreen(t, 5, 3, 5)
	str := "1ABCD\n2EFGH\n3IJKL\n4ABCD5EFGH"
	s.write(str)
	{
		contents := s.dump(point.Viewport)
		expected := "3IJKL\n4ABCD\n5EFGH"
		expectEq(t, contents, expected)
	}

	// // Set our cursor to be on the "5"
	s.CursorAbsolute(0, 2)
	s.Cursor.PendingWrap = false
	{
		listCell := must(s.Pages.GetCell(point.Active.At(s.Cursor.X, s.Cursor.Y)))
		expectEq(t, listCell.Cell.Codepoint(), '5')
	}

	// Resize
	s.Resize(Resize{Cols: 10, Rows: 3})
	{
		contents := s.dump(point.Viewport)
		expected := "2EFGH\n3IJKL\n4ABCD5EFGH"
		expectEq(t, contents, expected)
	}

	// Cursor should still be on the "5"
	{
		listCell := must(s.Pages.GetCell(point.Active.At(s.Cursor.X, s.Cursor.Y)))
		expectEq(t, listCell.Cell.Codepoint(), '5')
	}
}

// zig: terminal/Screen.zig: Screen: resize more cols bounded scrollback keeps viewport valid
func TestResizeMoreColsBoundedScrollbackKeepsViewportValid(t *testing.T) {
	// Regression test for issue #12298.
	//
	// This needs to live at the Screen layer rather than PageList because the
	// bad state only appears once Screen forwards the active cursor into the
	// resize path. A direct PageList resize repro does not hit the same bug.
	s := newScreen(t, 2, 10, 10_000)

	// Build 30 rows of scrollback on top of our 10-row viewport so we have a
	// 40-row screen with history above the active area.
	for range 30 {
		_ = s.Pages.Grow()
	}
	s.CursorReload()
	expectEq(t, s.Pages.Scrollbar().Total, 40)

	// Fill the entire screen with two-row wrapped runs:
	// - even rows mark the end of a wrapped line
	// - odd rows mark the continuation
	//
	// With 2 columns, each logical line occupies two rows. When we grow to 4
	// columns with reflow enabled, those pairs unwrap back into single rows.
	// That cuts the total row count down and is what stresses the viewport pin.
	it := s.Pages.PageIterator(pagelist.RightDown, point.Screen.At(0, 0), nil)
	for chunk, ok := it.Next(); ok; chunk, ok = it.Next() {
		pg := chunk.Node.Page()
		for y := chunk.Start; y < chunk.End; y++ {
			row, _ := pg.RowAndCell(0, y)
			if y%2 == 0 {
				row.SetWrap(true)
			} else {
				row.SetWrapContinuation(true)
			}
			for x := range s.Pages.Cols() {
				*pg.Cell(row, x) = page.NewCell('A')
			}
		}
	}

	// Pin the viewport to a history row just above the active area.
	//
	// Before resize:
	// - total rows = 40
	// - active area starts at row 30
	// - viewport is pinned at row 28
	//
	// After unwrap during resize:
	// - total rows shrinks to 20
	// - the old row 28 remaps into what is now the active area
	//
	// The bug was that resize/grow would temporarily keep the viewport as a
	// history pin even after reflow had moved it into the active area, leaving
	// fewer than `rows` visible rows beneath the pin and tripping integrity
	// checks.
	s.Pages.ScrollPin(must(s.Pages.Pin(point.Screen.At(0, 28))))
	expect(t, s.Pages.Viewport() == pagelist.ViewportPin)
	expect(t, okOf(s.Pages.BottomRight(point.Viewport)))

	// Growing columns triggers reflow, which unwraps the synthetic wrapped
	// rows above. This used to panic during the resize path.
	s.Resize(Resize{Cols: 4, Rows: s.Pages.Rows(), NoReflow: false})

	// After the fix, the viewport is normalized back to the active area as
	// soon as the pinned row lands there, so viewport queries remain valid.
	expectEq(t, s.Pages.Cols(), 4)
	expect(t, s.Pages.Scrollbar().Total < 40)
	expect(t, s.Pages.Viewport() == pagelist.ViewportActive)
	expect(t, okOf(s.Pages.BottomRight(point.Viewport)))
}

// zig: terminal/Screen.zig: Screen: resize more cols with reflow
func TestResizeMoreColsWithReflow(t *testing.T) {
	s := newScreen(t, 2, 3, 5)
	str := "1ABC\n2DEF\n3ABC\n4DEF"
	s.write(str)

	// Let's put our cursor on row 2, where the soft wrap is
	s.CursorAbsolute(0, 2)
	s.Cursor.PendingWrap = false
	{
		listCell := must(s.Pages.GetCell(point.Active.At(s.Cursor.X, s.Cursor.Y)))
		expectEq(t, listCell.Cell.Codepoint(), 'E')
	}

	// Verify we soft wrapped
	{
		contents := s.dump(point.Viewport)
		expected := "BC\n4D\nEF"
		expectEq(t, contents, expected)
	}

	// Resize and verify we undid the soft wrap because we have space now
	s.Resize(Resize{Cols: 7, Rows: 3})
	{
		contents := s.dump(point.Screen)
		expected := "1ABC\n2DEF\n3ABC\n4DEF"
		expectEq(t, contents, expected)
	}

	// Our cursor should've moved
	expectEq(t, s.Cursor.X, 2)
	expectEq(t, s.Cursor.Y, 2)
}

// zig: terminal/Screen.zig: Screen: resize cursor references when node survives
func TestResizeCursorReferencesWhenNodeSurvives(t *testing.T) {
	s := newScreen(t, 5, 3, 1000)
	noErr(t, s.SetAttribute(sgr.Attribute{Kind: sgr.Bold}))
	noErr(t, s.StartHyperlink("https://example.com/", "resize", true))
	s.write("abc")
	originalNode := s.Cursor.Pin.Node
	originalSerial := originalNode.Serial()
	{
		pg := originalNode.Page()
		expectEq(t, pg.Styles.RefCount(s.Cursor.StyleID), 4)
		expectEq(t, pg.Hyperlinks.RefCount(s.Cursor.HyperlinkID), 4)
	}

	// A row-only resize grows the existing page without replacing the
	// cursor's node. The temporary resize references must be released from
	// this page after the cursor state is restored.
	s.Resize(Resize{Cols: 5, Rows: 4})
	expectEq(t, s.Cursor.Pin.Node, originalNode)
	expectEq(t, s.Cursor.Pin.Node.Serial(), originalSerial)
	{
		pg := s.Cursor.Pin.Node.Page()
		expectEq(t, pg.Styles.RefCount(s.Cursor.StyleID), 4)
		expectEq(t, pg.Hyperlinks.RefCount(s.Cursor.HyperlinkID), 4)
	}
}

// zig: terminal/Screen.zig: Screen: resize cursor references when node is replaced
func TestResizeCursorReferencesWhenNodeIsReplaced(t *testing.T) {
	s := newScreen(t, 5, 3, 1000)
	noErr(t, s.SetAttribute(sgr.Attribute{Kind: sgr.Bold}))
	noErr(t, s.StartHyperlink("https://example.com/", "resize", true))
	s.write("abc")
	originalNode := s.Cursor.Pin.Node
	originalSerial := originalNode.Serial()
	{
		pg := originalNode.Page()
		expectEq(t, pg.Styles.RefCount(s.Cursor.StyleID), 4)
		expectEq(t, pg.Hyperlinks.RefCount(s.Cursor.HyperlinkID), 4)
	}

	// A column resize with reflow replaces the page and remaps the tracked
	// cursor pin. The old page owns the temporary references, so destroying
	// it must account for them without attempting to release them afterward.
	s.Resize(Resize{Cols: 10, Rows: 3})
	expect(t, s.Cursor.Pin.Node != originalNode || s.Cursor.Pin.Node.Serial() != originalSerial)
	{
		pg := s.Cursor.Pin.Node.Page()
		expectEq(t, pg.Styles.RefCount(s.Cursor.StyleID), 4)
		expectEq(t, pg.Hyperlinks.RefCount(s.Cursor.HyperlinkID), 4)
	}
}

// zig: terminal/Screen.zig: Screen: resize more rows and cols with wrapping
func TestResizeMoreRowsAndColsWithWrapping(t *testing.T) {
	s := newScreen(t, 2, 4, 0)
	str := "1A2B\n3C4D"
	s.write(str)
	{
		contents := s.dump(point.Viewport)
		expected := "1A\n2B\n3C\n4D"
		expectEq(t, contents, expected)
	}
	s.Resize(Resize{Cols: 5, Rows: 10})

	// Reflow leaves room after the last printed cell.
	expect(t, !s.Cursor.PendingWrap)
	expectEq(t, s.Cursor.X, 4)
	expectEq(t, s.Cursor.Y, 1)
	{
		contents := s.dump(point.Viewport)
		expectEq(t, contents, str)
	}
	{
		contents := s.dump(point.Screen)
		expectEq(t, contents, str)
	}
}

// zig: terminal/Screen.zig: Screen: resize less rows no scrollback
func TestResizeLessRowsNoScrollback(t *testing.T) {
	s := newScreen(t, 5, 3, 0)
	str := "1ABCD\n2EFGH\n3IJKL"
	s.write(str)
	s.CursorAbsolute(0, 0)
	s.Cursor.PendingWrap = false
	cursor := s.Cursor
	s.Resize(Resize{Cols: 5, Rows: 1})

	// Cursor should not move
	expectEq(t, s.Cursor.X, cursor.X)
	expectEq(t, s.Cursor.Y, cursor.Y)
	{
		contents := s.dump(point.Viewport)
		expected := "3IJKL"
		expectEq(t, contents, expected)
	}
	{
		contents := s.dump(point.Screen)
		expected := "3IJKL"
		expectEq(t, contents, expected)
	}
}

// zig: terminal/Screen.zig: Screen: resize less rows moving cursor
func TestResizeLessRowsMovingCursor(t *testing.T) {
	s := newScreen(t, 5, 3, 0)
	str := "1ABCD\n2EFGH\n3IJKL"
	s.write(str)

	// Put our cursor on the last line
	s.CursorAbsolute(1, 2)
	s.Cursor.PendingWrap = false
	{
		listCell := must(s.Pages.GetCell(point.Active.At(s.Cursor.X, s.Cursor.Y)))
		expectEq(t, listCell.Cell.Codepoint(), 'I')
	}

	// Resize
	s.Resize(Resize{Cols: 5, Rows: 1})
	{
		contents := s.dump(point.Viewport)
		expected := "3IJKL"
		expectEq(t, contents, expected)
	}
	{
		contents := s.dump(point.Screen)
		expected := "3IJKL"
		expectEq(t, contents, expected)
	}

	// Cursor should be on the last line
	expectEq(t, s.Cursor.X, 1)
	expectEq(t, s.Cursor.Y, 0)
}

// zig: terminal/Screen.zig: Screen: resize less rows with empty scrollback
func TestResizeLessRowsWithEmptyScrollback(t *testing.T) {
	s := newScreen(t, 5, 3, 10)
	str := "1ABCD\n2EFGH\n3IJKL"
	s.write(str)
	s.Resize(Resize{Cols: 5, Rows: 1})
	{
		contents := s.dump(point.Screen)
		expectEq(t, contents, str)
	}
	{
		contents := s.dump(point.Viewport)
		expected := "3IJKL"
		expectEq(t, contents, expected)
	}
}

// zig: terminal/Screen.zig: Screen: resize less rows with populated scrollback
func TestResizeLessRowsWithPopulatedScrollback(t *testing.T) {
	s := newScreen(t, 5, 3, 5)
	str := "1ABCD\n2EFGH\n3IJKL\n4ABCD\n5EFGH"
	s.write(str)
	{
		contents := s.dump(point.Viewport)
		expected := "3IJKL\n4ABCD\n5EFGH"
		expectEq(t, contents, expected)
	}

	// Resize
	s.Resize(Resize{Cols: 5, Rows: 1})
	{
		contents := s.dump(point.Screen)
		expectEq(t, contents, str)
	}
	{
		contents := s.dump(point.Viewport)
		expected := "5EFGH"
		expectEq(t, contents, expected)
	}
}

// zig: terminal/Screen.zig: Screen: resize less rows with full scrollback
func TestResizeLessRowsWithFullScrollback(t *testing.T) {
	s := newScreen(t, 5, 3, 3)
	str := "00000\n1ABCD\n2EFGH\n3IJKL\n4ABCD\n5EFGH"
	s.write(str)
	{
		contents := s.dump(point.Viewport)
		expected := "3IJKL\n4ABCD\n5EFGH"
		expectEq(t, contents, expected)
	}
	expectEq(t, s.Cursor.X, 4)
	expectEq(t, s.Cursor.Y, 2)

	// Resize
	s.Resize(Resize{Cols: 5, Rows: 2})

	// Cursor should stay in the same relative place (bottom of the
	// screen, same character).
	expectEq(t, s.Cursor.X, 4)
	expectEq(t, s.Cursor.Y, 1)
	{
		contents := s.dump(point.Screen)
		expected := "00000\n1ABCD\n2EFGH\n3IJKL\n4ABCD\n5EFGH"
		expectEq(t, contents, expected)
	}
	{
		contents := s.dump(point.Viewport)
		expected := "4ABCD\n5EFGH"
		expectEq(t, contents, expected)
	}
}

// zig: terminal/Screen.zig: Screen: resize less cols no reflow
func TestResizeLessColsNoReflow(t *testing.T) {
	s := newScreen(t, 5, 3, 0)
	str := "1AB\n2EF\n3IJ"
	s.write(str)
	s.CursorAbsolute(0, 0)
	cursor := s.Cursor
	s.Resize(Resize{Cols: 3, Rows: 3})

	// Cursor should not move
	expectEq(t, s.Cursor.X, cursor.X)
	expectEq(t, s.Cursor.Y, cursor.Y)
	{
		contents := s.dump(point.Viewport)
		expectEq(t, contents, str)
	}
	{
		contents := s.dump(point.Screen)
		expectEq(t, contents, str)
	}
}

// zig: terminal/Screen.zig: Screen: resize less cols with reflow but row space
func TestResizeLessColsWithReflowButRowSpace(t *testing.T) {
	s := newScreen(t, 5, 3, 1)
	str := "1ABCD"
	s.write(str)

	// Put our cursor on the end
	s.CursorAbsolute(4, 0)
	s.Cursor.PendingWrap = false
	{
		listCell := must(s.Pages.GetCell(point.Active.At(s.Cursor.X, s.Cursor.Y)))
		expectEq(t, listCell.Cell.Codepoint(), 'D')
	}
	s.Resize(Resize{Cols: 3, Rows: 3})
	{
		contents := s.dump(point.Viewport)
		expected := "1AB\nCD"
		expectEq(t, contents, expected)
	}
	{
		contents := s.dump(point.Screen)
		expected := "1AB\nCD"
		expectEq(t, contents, expected)
	}

	// Cursor should be on the last line
	expectEq(t, s.Cursor.X, 1)
	expectEq(t, s.Cursor.Y, 1)
}

// zig: terminal/Screen.zig: Screen: resize less cols with reflow with trimmed rows
func TestResizeLessColsWithReflowWithTrimmedRows(t *testing.T) {
	s := newScreen(t, 5, 3, 0)
	str := "3IJKL\n4ABCD\n5EFGH"
	s.write(str)
	s.Resize(Resize{Cols: 3, Rows: 3})
	{
		contents := s.dump(point.Viewport)
		expected := "CD\n5EF\nGH"
		expectEq(t, contents, expected)
	}
	{
		contents := s.dump(point.Screen)
		expected := "CD\n5EF\nGH"
		expectEq(t, contents, expected)
	}
}

// zig: terminal/Screen.zig: Screen: resize less cols with reflow with trimmed rows and scrollback
func TestResizeLessColsWithReflowWithTrimmedRowsAndScrollback(t *testing.T) {
	s := newScreen(t, 5, 3, 1)
	str := "3IJKL\n4ABCD\n5EFGH"
	s.write(str)
	s.Resize(Resize{Cols: 3, Rows: 3})
	{
		contents := s.dump(point.Viewport)
		expected := "CD\n5EF\nGH"
		expectEq(t, contents, expected)
	}
	{
		contents := s.dump(point.Screen)
		expected := "3IJ\nKL\n4AB\nCD\n5EF\nGH"
		expectEq(t, contents, expected)
	}
}

// zig: terminal/Screen.zig: Screen: resize less cols with reflow previously wrapped
func TestResizeLessColsWithReflowPreviouslyWrapped(t *testing.T) {
	s := newScreen(t, 5, 3, 0)
	str := "3IJKL4ABCD5EFGH"
	s.write(str)

	// Check
	{
		contents := s.dump(point.Screen)
		expected := "3IJKL\n4ABCD\n5EFGH"
		expectEq(t, contents, expected)
	}
	s.Resize(Resize{Cols: 3, Rows: 3})

	//	{
	//	    const contents = try s.testString(alloc, .viewport);
	//	    defer alloc.free(contents);
	//	    const expected = "CD\n5EF\nGH";
	//	    try testing.expectEqualStrings(expected, contents);
	//	}
	{
		contents := s.dump(point.Screen)
		expected := "ABC\nD5E\nFGH"
		expectEq(t, contents, expected)
	}
}

// zig: terminal/Screen.zig: Screen: resize less cols with reflow and scrollback
func TestResizeLessColsWithReflowAndScrollback(t *testing.T) {
	s := newScreen(t, 5, 3, 5)
	str := "1A\n2B\n3C\n4D\n5E"
	s.write(str)

	// Put our cursor on the end
	s.CursorAbsolute(1, s.Pages.Rows()-1)
	{
		listCell := must(s.Pages.GetCell(point.Active.At(s.Cursor.X, s.Cursor.Y)))
		expectEq(t, listCell.Cell.Codepoint(), 'E')
	}
	s.Resize(Resize{Cols: 3, Rows: 3})
	{
		contents := s.dump(point.Viewport)
		expected := "3C\n4D\n5E"
		expectEq(t, contents, expected)
	}

	// Cursor should be on the last line
	expectEq(t, s.Cursor.X, 1)
	expectEq(t, s.Cursor.Y, 2)
}

// zig: terminal/Screen.zig: Screen: resize less cols with reflow previously wrapped and scrollback
func TestResizeLessColsWithReflowPreviouslyWrappedAndScrollback(t *testing.T) {
	s := newScreen(t, 5, 3, 2)
	str := "1ABCD2EFGH3IJKL4ABCD5EFGH"
	s.write(str)

	// Check
	{
		contents := s.dump(point.Viewport)
		expected := "3IJKL\n4ABCD\n5EFGH"
		expectEq(t, contents, expected)
	}

	// Put our cursor on the end
	s.CursorAbsolute(s.Pages.Cols()-1, s.Pages.Rows()-1)
	s.Cursor.PendingWrap = false
	{
		listCell := must(s.Pages.GetCell(point.Active.At(s.Cursor.X, s.Cursor.Y)))
		expectEq(t, listCell.Cell.Codepoint(), 'H')
	}
	s.Resize(Resize{Cols: 3, Rows: 3})
	{
		contents := s.dump(point.Viewport)
		expected := "CD5\nEFG\nH"
		expectEq(t, contents, expected)
	}
	{
		contents := s.dump(point.Screen)
		expected := "1AB\nCD2\nEFG\nH3I\nJKL\n4AB\nCD5\nEFG\nH"
		expectEq(t, contents, expected)
	}

	// Cursor should be on the last line
	expectEq(t, s.Cursor.X, 0)
	expectEq(t, s.Cursor.Y, 2)
	{
		listCell := must(s.Pages.GetCell(point.Active.At(s.Cursor.X, s.Cursor.Y)))
		expectEq(t, listCell.Cell.Codepoint(), 'H')
	}
}

// zig: terminal/Screen.zig: Screen: resize less cols with scrollback keeps cursor row
func TestResizeLessColsWithScrollbackKeepsCursorRow(t *testing.T) {
	s := newScreen(t, 5, 3, 5)
	str := "1A\n2B\n3C\n4D\n5E"
	s.write(str)

	// Lets do a scroll and clear operation
	s.ScrollClear()

	// Move our cursor to the beginning
	s.CursorAbsolute(0, 0)
	s.Resize(Resize{Cols: 3, Rows: 3})
	{
		contents := s.dump(point.Viewport)
		expected := ""
		expectEq(t, contents, expected)
	}

	// Cursor should be on the last line
	expectEq(t, s.Cursor.X, 0)
	expectEq(t, s.Cursor.Y, 0)
}

// zig: terminal/Screen.zig: Screen: resize more rows, less cols with reflow with scrollback
func TestResizeMoreRowsLessColsWithReflowWithScrollback(t *testing.T) {
	s := newScreen(t, 5, 3, 3)
	str := "1ABCD\n2EFGH3IJKL\n4MNOP"
	s.write(str)
	{
		contents := s.dump(point.Screen)
		expected := "1ABCD\n2EFGH\n3IJKL\n4MNOP"
		expectEq(t, contents, expected)
	}
	{
		contents := s.dump(point.Viewport)
		expected := "2EFGH\n3IJKL\n4MNOP"
		expectEq(t, contents, expected)
	}
	s.Resize(Resize{Cols: 2, Rows: 10})
	{
		contents := s.dump(point.Viewport)
		expected := "BC\nD\n2E\nFG\nH3\nIJ\nKL\n4M\nNO\nP"
		expectEq(t, contents, expected)
	}
	{
		contents := s.dump(point.Screen)
		expected := "1A\nBC\nD\n2E\nFG\nH3\nIJ\nKL\n4M\nNO\nP"
		expectEq(t, contents, expected)
	}
}

// zig: terminal/Screen.zig: Screen: resize more rows, less cols pulls scrollback like separate resizes
func TestResizeMoreRowsLessColsPullsScrollbackLikeSeparateResizes(t *testing.T) {
	s := newScreen(t, 5, 2, -1)
	s.write("1A\n2B\n3C\n")
	{
		contents := s.dump(point.Viewport)
		expectEq(t, contents, "3C")
	}
	expectEq(t, s.Cursor.Y, 1)

	// Growing the rows pulls the scrollback down because the cursor is at
	// the bottom, and shrinking the cols in the same resize must not push
	// it back.
	s.Resize(Resize{Cols: 4, Rows: 4})
	{
		contents := s.dump(point.Viewport)
		expectEq(t, contents, "1A\n2B\n3C")
	}
	expectEq(t, s.Cursor.Y, 3)
}

// This seems like it should work fine but for some reason in practice
// in the initial implementation I found this bug! This is a regression
// test for that.
//
// zig: terminal/Screen.zig: Screen: resize more rows then shrink again
func TestResizeMoreRowsThenShrinkAgain(t *testing.T) {
	s := newScreen(t, 5, 3, 10)
	str := "1ABC"
	s.write(str)

	// Grow
	s.Resize(Resize{Cols: 5, Rows: 10})
	{
		contents := s.dump(point.Viewport)
		expectEq(t, contents, str)
	}
	{
		contents := s.dump(point.Screen)
		expectEq(t, contents, str)
	}

	// Shrink
	s.Resize(Resize{Cols: 5, Rows: 3})
	{
		contents := s.dump(point.Screen)
		expectEq(t, contents, str)
	}
	{
		contents := s.dump(point.Viewport)
		expectEq(t, contents, str)
	}

	// Grow again
	s.Resize(Resize{Cols: 5, Rows: 10})
	{
		contents := s.dump(point.Viewport)
		expectEq(t, contents, str)
	}
	{
		contents := s.dump(point.Screen)
		expectEq(t, contents, str)
	}
}

// zig: terminal/Screen.zig: Screen: resize less cols to eliminate wide char
func TestResizeLessColsToEliminateWideChar(t *testing.T) {
	s := newScreen(t, 2, 1, 0)
	str := "😀"
	s.write(str)
	{
		contents := s.dump(point.Screen)
		expectEq(t, contents, str)
	}
	{
		listCell := must(s.Pages.GetCell(point.Screen.At(0, 0)))
		cell := listCell.Cell
		expectEq(t, cell.Wide(), page.WideChar)
		expectEq(t, cell.Codepoint(), '😀')
	}

	// Resize to 1 column can't fit a wide char. So it should be deleted.
	s.Resize(Resize{Cols: 1, Rows: 1})
	{
		contents := s.dump(point.Screen)
		expectEq(t, contents, "")
	}
	{
		listCell := must(s.Pages.GetCell(point.Screen.At(0, 0)))
		cell := listCell.Cell
		expectEq(t, cell.Codepoint(), 0)
		expectEq(t, cell.Wide(), page.Narrow)
	}
}

// zig: terminal/Screen.zig: Screen: resize less cols to wrap wide char
func TestResizeLessColsToWrapWideChar(t *testing.T) {
	s := newScreen(t, 3, 3, 0)
	str := "x😀"
	s.write(str)
	{
		contents := s.dump(point.Screen)
		expectEq(t, contents, str)
	}
	{
		listCell := must(s.Pages.GetCell(point.Screen.At(1, 0)))
		cell := listCell.Cell
		expectEq(t, cell.Wide(), page.WideChar)
		expectEq(t, cell.Codepoint(), '😀')
	}
	{
		listCell := must(s.Pages.GetCell(point.Screen.At(2, 0)))
		cell := listCell.Cell
		expectEq(t, cell.Wide(), page.SpacerTail)
	}
	s.Resize(Resize{Cols: 2, Rows: 3})
	{
		contents := s.dump(point.Screen)
		expectEq(t, contents, "x\n😀")
	}
	{
		listCell := must(s.Pages.GetCell(point.Screen.At(1, 0)))
		cell := listCell.Cell
		expectEq(t, cell.Wide(), page.SpacerHead)
		expect(t, listCell.Row.Wrap())
	}
}

// zig: terminal/Screen.zig: Screen: resize less cols to eliminate wide char with row space
func TestResizeLessColsToEliminateWideCharWithRowSpace(t *testing.T) {
	s := newScreen(t, 2, 2, 0)
	str := "😀"
	s.write(str)
	{
		contents := s.dump(point.Screen)
		expectEq(t, contents, str)
	}
	{
		listCell := must(s.Pages.GetCell(point.Screen.At(0, 0)))
		cell := listCell.Cell
		expectEq(t, cell.Wide(), page.WideChar)
		expectEq(t, cell.Codepoint(), '😀')
	}
	{
		listCell := must(s.Pages.GetCell(point.Screen.At(1, 0)))
		cell := listCell.Cell
		expectEq(t, cell.Wide(), page.SpacerTail)
	}
	s.Resize(Resize{Cols: 1, Rows: 2})
	{
		contents := s.dump(point.Screen)
		expectEq(t, contents, "")
	}
}

// zig: terminal/Screen.zig: Screen: resize less cols reflows cursor after wrapped text
func TestResizeLessColsReflowsCursorAfterWrappedText(t *testing.T) {
	s := newScreen(t, 50, 7, 0)
	for range 30 {
		s.write("a")
	}
	expectEq(t, s.Cursor.Y, 0)
	expectEq(t, s.Cursor.X, 30)
	s.Resize(Resize{Cols: 25, Rows: 7})
	expectEq(t, s.Cursor.Y, 1)
	expectEq(t, s.Cursor.X, 5)
}

// zig: terminal/Screen.zig: Screen: resize less cols reflows cursor after empty cells
func TestResizeLessColsReflowsCursorAfterEmptyCells(t *testing.T) {
	s := newScreen(t, 10, 3, 0)
	s.write("abc")
	s.CursorRight(6)
	expectEq(t, s.Cursor.Y, 0)
	expectEq(t, s.Cursor.X, 9)
	s.Resize(Resize{Cols: 5, Rows: 3})
	expectEq(t, s.Cursor.Y, 1)
	expectEq(t, s.Cursor.X, 4)
}

// zig: terminal/Screen.zig: Screen: resize more cols with wide spacer head
func TestResizeMoreColsWithWideSpacerHead(t *testing.T) {
	s := newScreen(t, 3, 2, 0)
	str := "  😀"
	s.write(str)
	{
		contents := s.dump(point.Screen)
		expectEq(t, contents, "  \n😀")
	}

	// So this is the key point: we end up with a wide spacer head at
	// the end of row 1, then the emoji, then a wide spacer tail on row 2.
	// We should expect that if we resize to more cols, the wide spacer
	// head is replaced with the emoji.
	{
		listCell := must(s.Pages.GetCell(point.Screen.At(2, 0)))
		cell := listCell.Cell
		expectEq(t, cell.Wide(), page.SpacerHead)
	}
	{
		listCell := must(s.Pages.GetCell(point.Screen.At(0, 1)))
		cell := listCell.Cell
		expectEq(t, cell.Wide(), page.WideChar)
	}
	{
		listCell := must(s.Pages.GetCell(point.Screen.At(1, 1)))
		cell := listCell.Cell
		expectEq(t, cell.Wide(), page.SpacerTail)
	}
	s.Resize(Resize{Cols: 4, Rows: 2})
	{
		contents := s.dump(point.Screen)
		expectEq(t, contents, str)
	}
	{
		listCell := must(s.Pages.GetCell(point.Screen.At(2, 0)))
		cell := listCell.Cell
		expectEq(t, cell.Wide(), page.WideChar)
		expectEq(t, cell.Codepoint(), '😀')
	}
	{
		listCell := must(s.Pages.GetCell(point.Screen.At(3, 0)))
		cell := listCell.Cell
		expectEq(t, cell.Wide(), page.SpacerTail)
	}
}

// zig: terminal/Screen.zig: Screen: resize more cols with wide spacer head multiple lines
func TestResizeMoreColsWithWideSpacerHeadMultipleLines(t *testing.T) {
	s := newScreen(t, 3, 3, 0)
	str := "xxxyy😀"
	s.write(str)
	{
		contents := s.dump(point.Screen)
		expectEq(t, contents, "xxx\nyy\n😀")
	}

	// Similar to the "wide spacer head" test, but this time we'er going
	// to increase our columns such that multiple rows are unwrapped.
	{
		listCell := must(s.Pages.GetCell(point.Screen.At(2, 1)))
		cell := listCell.Cell
		expectEq(t, cell.Wide(), page.SpacerHead)
	}
	{
		listCell := must(s.Pages.GetCell(point.Screen.At(0, 2)))
		cell := listCell.Cell
		expectEq(t, cell.Wide(), page.WideChar)
	}
	{
		listCell := must(s.Pages.GetCell(point.Screen.At(1, 2)))
		cell := listCell.Cell
		expectEq(t, cell.Wide(), page.SpacerTail)
	}
	s.Resize(Resize{Cols: 8, Rows: 2})
	{
		contents := s.dump(point.Screen)
		expectEq(t, contents, str)
	}
	{
		listCell := must(s.Pages.GetCell(point.Screen.At(5, 0)))
		cell := listCell.Cell
		expectEq(t, cell.Wide(), page.WideChar)
		expectEq(t, cell.Codepoint(), '😀')
	}
	{
		listCell := must(s.Pages.GetCell(point.Screen.At(6, 0)))
		cell := listCell.Cell
		expectEq(t, cell.Wide(), page.SpacerTail)
	}
}

// zig: terminal/Screen.zig: Screen: resize more cols requiring a wide spacer head
func TestResizeMoreColsRequiringAWideSpacerHead(t *testing.T) {
	s := newScreen(t, 2, 2, 0)
	str := "xx😀"
	s.write(str)
	{
		contents := s.dump(point.Screen)
		expectEq(t, contents, "xx\n😀")
	}
	{
		listCell := must(s.Pages.GetCell(point.Screen.At(0, 1)))
		cell := listCell.Cell
		expectEq(t, cell.Wide(), page.WideChar)
	}
	{
		listCell := must(s.Pages.GetCell(point.Screen.At(1, 1)))
		cell := listCell.Cell
		expectEq(t, cell.Wide(), page.SpacerTail)
	}

	// This resizes to 3 columns, which isn't enough space for our wide
	// char to enter row 1. But we need to mark the wide spacer head on the
	// end of the first row since we're wrapping to the next row.
	s.Resize(Resize{Cols: 3, Rows: 2})
	{
		contents := s.dump(point.Screen)
		expectEq(t, contents, "xx\n😀")
	}
	{
		listCell := must(s.Pages.GetCell(point.Screen.At(2, 0)))
		cell := listCell.Cell
		expectEq(t, cell.Wide(), page.SpacerHead)
	}
	{
		listCell := must(s.Pages.GetCell(point.Screen.At(0, 1)))
		cell := listCell.Cell
		expectEq(t, cell.Wide(), page.WideChar)
		expectEq(t, cell.Codepoint(), '😀')
	}
	{
		listCell := must(s.Pages.GetCell(point.Screen.At(1, 1)))
		cell := listCell.Cell
		expectEq(t, cell.Wide(), page.SpacerTail)
	}
}

// zig: terminal/Screen.zig: Screen: resize more cols with cursor at prompt
func TestResizeMoreColsWithCursorAtPrompt(t *testing.T) {
	s := newScreen(t, 10, 3, 5)

	// zig fmt: off
	s.write("ABCDE\n")
	s.CursorSetPrompt(osc.PromptInitial)
	s.write("> ")
	s.CursorSetInput(true)
	s.write("echo")

	// zig fmt: on
	{
		contents := s.dump(point.Viewport)
		expected := "ABCDE\n> echo"
		expectEq(t, contents, expected)
	}
	s.Resize(Resize{Cols: 20, Rows: 3, PromptRedraw: RedrawPrompt})

	// Cursor should not move
	expectEq(t, s.Cursor.X, 6)
	expectEq(t, s.Cursor.Y, 1)
	{
		contents := s.dump(point.Viewport)
		expected := "ABCDE"
		expectEq(t, contents, expected)
	}
}

// zig: terminal/Screen.zig: Screen: resize more cols with cursor not at prompt
func TestResizeMoreColsWithCursorNotAtPrompt(t *testing.T) {
	s := newScreen(t, 10, 3, 5)

	// zig fmt: off
	s.write("ABCDE\n")
	s.CursorSetPrompt(osc.PromptInitial)
	s.write("> ")
	s.CursorSetInput(true)
	s.write("echo\n")
	s.write("output")

	// zig fmt: on
	{
		contents := s.dump(point.Viewport)
		expected := "ABCDE\n> echo\noutput"
		expectEq(t, contents, expected)
	}
	s.Resize(Resize{Cols: 20, Rows: 3, PromptRedraw: RedrawPrompt})

	// Cursor should not move
	expectEq(t, s.Cursor.X, 6)
	expectEq(t, s.Cursor.Y, 2)
	{
		contents := s.dump(point.Viewport)
		expected := "ABCDE\n> echo\noutput"
		expectEq(t, contents, expected)
	}
}

// zig: terminal/Screen.zig: Screen: resize with prompt_redraw last clears only one line
func TestResizeWithPromptRedrawLastClearsOnlyOneLine(t *testing.T) {
	s := newScreen(t, 10, 4, 5)

	// zig fmt: off
	s.write("ABCDE\n")
	s.CursorSetPrompt(osc.PromptInitial)
	s.write("> ")
	s.CursorSetInput(false)
	s.write("hello\n")
	s.write("world")

	// zig fmt: on
	{
		contents := s.dump(point.Viewport)
		expected := "ABCDE\n> hello\nworld"
		expectEq(t, contents, expected)
	}

	// Cursor is at end of "world" line with semantic_content = .input
	s.Resize(Resize{Cols: 20, Rows: 4, PromptRedraw: RedrawLast})

	// With .last, only the current line where cursor is should be cleared
	{
		contents := s.dump(point.Viewport)
		expected := "ABCDE\n> hello"
		expectEq(t, contents, expected)
	}
}

// zig: terminal/Screen.zig: Screen: resize with prompt_redraw last multiline prompt clears only last line
func TestResizeWithPromptRedrawLastMultilinePromptClearsOnlyLastLine(t *testing.T) {
	s := newScreen(t, 20, 5, 5)

	// Create a 3-line prompt: 1 initial + 2 continuation lines
	// zig fmt: off
	s.CursorSetPrompt(osc.PromptInitial)
	s.write("line1\n")
	s.CursorSetPrompt(osc.PromptContinuation)
	s.write("line2\n")
	s.CursorSetPrompt(osc.PromptContinuation)
	s.write("line3")

	// zig fmt: on
	{
		contents := s.dump(point.Viewport)
		expected := "line1\nline2\nline3"
		expectEq(t, contents, expected)
	}

	// Cursor is at end of line3 (the last continuation line)
	s.Resize(Resize{Cols: 30, Rows: 5, PromptRedraw: RedrawLast})

	// With .last, only line3 (where cursor is) should be cleared
	{
		contents := s.dump(point.Viewport)
		expected := "line1\nline2"
		expectEq(t, contents, expected)
	}
}

// zig: terminal/Screen.zig: Screen: hyperlink cursor state on resize
func TestHyperlinkCursorStateOnResize(t *testing.T) {
	// This test depends on underlying PageList implementation so
	// it may be invalid one day. It's here to document/verify the
	// current behavior.
	s := newScreen(t, 5, 10, 0)

	// Start a hyperlink
	noErr(t, s.StartHyperlink("http://example.com", "", false))
	expect(t, s.Cursor.HyperlinkID != 0)
	{
		pg := s.Cursor.Pin.Node.Page()
		expectEq(t, pg.Hyperlinks.Count(), 1)
	}

	// Resize. Any column growth will trigger a page to be reallocated.
	s.Resize(Resize{Cols: 10, Rows: 10})
	expect(t, s.Cursor.HyperlinkID != 0)
	{
		pg := s.Cursor.Pin.Node.Page()
		expectEq(t, pg.Hyperlinks.Count(), 1)
	}
	s.EndHyperlink()
	expect(t, s.Cursor.HyperlinkID == 0)
	{
		pg := s.Cursor.Pin.Node.Page()
		expectEq(t, pg.Hyperlinks.Count(), 0)
	}
}
