// Ported from Ghostty src/terminal/Screen.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package screen

import (
	"testing"

	"github.com/ChrAlpha/tuidoc/internal/vt/internal/osc"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/point"
)

// zig: terminal/Screen.zig: Screen: clone
func TestClone(t *testing.T) {
	s := newScreen(t, 10, 3, 10)
	s.write("1ABCD\n2EFGH")
	{
		contents := s.dump(point.Active)
		expectEq(t, contents, "1ABCD\n2EFGH")
	}
	expectEq(t, s.Cursor.X, 5)
	expectEq(t, s.Cursor.Y, 1)

	// Clone
	s2 := s.Clone(point.Active.At(0, 0), nil)
	{
		contents := s2.dump(point.Active)
		expectEq(t, contents, "1ABCD\n2EFGH")
	}
	expectEq(t, s2.Cursor.X, 5)
	expectEq(t, s2.Cursor.Y, 1)

	// Write to s1, should not be in s2
	s.write("\n34567")
	{
		contents := s.dump(point.Active)
		expectEq(t, contents, "1ABCD\n2EFGH\n34567")
	}
	{
		contents := s2.dump(point.Active)
		expectEq(t, contents, "1ABCD\n2EFGH")
	}
	expectEq(t, s2.Cursor.X, 5)
	expectEq(t, s2.Cursor.Y, 1)
}

// zig: terminal/Screen.zig: Screen: clone copies semantic prompt state
func TestCloneCopiesSemanticPromptState(t *testing.T) {
	s := newScreen(t, 10, 3, 0)
	s.CursorSetPrompt(osc.PromptInitial)
	s.SemanticPrompt.Click = SemanticClick{Kind: ClickKeys, Keys: osc.ClickLine}
	s2 := s.Clone(point.Active.At(0, 0), nil)
	expect(t, s2.SemanticPrompt.Seen)
	expectEq(t, s2.SemanticPrompt.Click, s.SemanticPrompt.Click)
}

// zig: terminal/Screen.zig: Screen: clone partial
func TestClonePartial(t *testing.T) {
	s := newScreen(t, 10, 3, 10)
	s.write("1ABCD\n2EFGH")
	{
		contents := s.dump(point.Active)
		expectEq(t, contents, "1ABCD\n2EFGH")
	}
	expectEq(t, s.Cursor.X, 5)
	expectEq(t, s.Cursor.Y, 1)

	// Clone
	s2 := s.Clone(point.Active.At(0, 1), nil)
	{
		contents := s2.dump(point.Active)
		expectEq(t, contents, "2EFGH")
	}

	// Cursor is shifted since we cloned partial
	expectEq(t, s2.Cursor.X, 5)
	expectEq(t, s2.Cursor.Y, 0)
}

// zig: terminal/Screen.zig: Screen: clone partial cursor out of bounds
func TestClonePartialCursorOutOfBounds(t *testing.T) {
	s := newScreen(t, 10, 3, 10)
	s.write("1ABCD\n2EFGH")
	{
		contents := s.dump(point.Active)
		expectEq(t, contents, "1ABCD\n2EFGH")
	}
	expectEq(t, s.Cursor.X, 5)
	expectEq(t, s.Cursor.Y, 1)

	// Clone
	s2 := s.Clone(point.Active.At(0, 0), ptr(point.Active.At(0, 0)))
	{
		contents := s2.dump(point.Active)
		expectEq(t, contents, "1ABCD")
	}

	// Cursor is shifted since we cloned partial
	expectEq(t, s2.Cursor.X, 0)
	expectEq(t, s2.Cursor.Y, 0)
}

// zig: terminal/Screen.zig: Screen: clone basic
func TestCloneBasic(t *testing.T) {
	s := newScreen(t, 10, 3, 0)
	s.write("1ABCD\n2EFGH\n3IJKL")
	{
		s2 := s.Clone(point.Active.At(0, 1), ptr(point.Active.At(0, 1)))

		// Test our contents rotated
		contents := s2.dump(point.Active)
		expectEq(t, contents, "2EFGH")
	}
	{
		s2 := s.Clone(point.Active.At(0, 1), ptr(point.Active.At(0, 2)))

		// Test our contents rotated
		contents := s2.dump(point.Active)
		expectEq(t, contents, "2EFGH\n3IJKL")
	}
}

// zig: terminal/Screen.zig: Screen: clone empty viewport
func TestCloneEmptyViewport(t *testing.T) {
	s := newScreen(t, 10, 3, 0)
	{
		s2 := s.Clone(point.Viewport.At(0, 0), ptr(point.Viewport.At(0, 0)))

		// Test our contents rotated
		contents := s2.dump(point.Viewport)
		expectEq(t, contents, "")
	}
}

// zig: terminal/Screen.zig: Screen: clone one line viewport
func TestCloneOneLineViewport(t *testing.T) {
	s := newScreen(t, 10, 3, 0)
	s.write("1ABC")
	{
		s2 := s.Clone(point.Viewport.At(0, 0), ptr(point.Viewport.At(0, 0)))

		// Test our contents
		contents := s2.dump(point.Viewport)
		expectEq(t, contents, "1ABC")
	}
}

// zig: terminal/Screen.zig: Screen: clone empty active
func TestCloneEmptyActive(t *testing.T) {
	s := newScreen(t, 10, 3, 0)
	{
		s2 := s.Clone(point.Active.At(0, 0), ptr(point.Active.At(0, 0)))

		// Test our contents rotated
		contents := s2.dump(point.Active)
		expectEq(t, contents, "")
	}
}

// zig: terminal/Screen.zig: Screen: clone one line active with extra space
func TestCloneOneLineActiveWithExtraSpace(t *testing.T) {
	s := newScreen(t, 10, 3, 0)
	s.write("1ABC")
	{
		s2 := s.Clone(point.Active.At(0, 0), nil)

		// Test our contents rotated
		contents := s2.dump(point.Active)
		expectEq(t, contents, "1ABC")
	}
}
