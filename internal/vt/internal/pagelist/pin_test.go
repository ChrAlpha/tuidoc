// Ported from Ghostty src/terminal/PageList.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package pagelist

import (
	"math"
	"testing"

	"github.com/ChrAlpha/tuidoc/internal/vt/internal/point"
)

// zig: terminal/PageList.zig: PageList Pin row movement clamps across mixed-width pages
func TestPinRowMovementClampsAcrossMixedWidthPages(t *testing.T) {
	s := mixedWidthList(t)

	first := s.pages.first
	second := first.next
	third := second.next

	expect(t, (Pin{Node: third, X: 2}).Eql(must((Pin{Node: second, X: 3}).Down(1))))
	expect(t, (Pin{Node: first, X: 1}).Eql(must((Pin{Node: second, X: 3}).Up(1))))

	{
		end, missing := Pin{Node: second, X: 3}.DownOverflow(10)
		expect(t, missing > 0)
		expect(t, end.Eql(Pin{Node: third, X: 2}))
	}
	{
		end, missing := Pin{Node: second, X: 3}.UpOverflow(10)
		expect(t, missing > 0)
		expect(t, end.Eql(Pin{Node: first, X: 1}))
	}
}

// zig: terminal/PageList.zig: PageList Pin wrapping crosses mixed-width pages
func TestPinWrappingCrossesMixedWidthPages(t *testing.T) {
	s := mixedWidthList(t)

	first := s.pages.first
	second := first.next
	third := second.next

	expect(t, (Pin{Node: third, X: 2}).Eql(must((Pin{Node: first, X: 1}).RightWrap(7))))
	expect(t, (Pin{Node: second, X: 0}).Eql(must((Pin{Node: third, X: 2}).LeftWrap(6))))
	expect(t, !okOf((Pin{Node: first}).LeftWrap(1)))
	expect(t, !okOf((Pin{Node: third, X: 2}).RightWrap(1)))
}

// zig: terminal/PageList.zig: PageList Pin rejects columns beyond mixed-width page bounds
func TestPinRejectsColumnsBeyondMixedWidthPageBounds(t *testing.T) {
	s := mixedWidthList(t)

	expect(t, okOf(s.Pin(point.Screen.At(1, 0))))
	expect(t, !okOf(s.Pin(point.Screen.At(2, 0))))
	expect(t, okOf(s.Pin(point.Screen.At(3, 1))))
	expect(t, !okOf(s.Pin(point.Screen.At(3, 2))))
}

// zig: terminal/PageList.zig: PageList Pin rightWrap exact row multiple
func TestPinRightWrapExactRowMultiple(t *testing.T) {
	s := newList(t, Options{Cols: 10, Rows: 3})

	start := must(s.Pin(point.Active.At(5, 0)))
	wrapped := must(start.RightWrap(14))
	wrapped.rac()

	expectEq(t, must(s.PointFromPin(point.Active, wrapped)), point.Active.At(9, 1))
}

// zig: terminal/PageList.zig: PageList Pin leftWrap exact row multiple
func TestPinLeftWrapExactRowMultiple(t *testing.T) {
	s := newList(t, Options{Cols: 10, Rows: 3})

	start := must(s.Pin(point.Active.At(5, 2)))
	wrapped := must(start.LeftWrap(15))
	wrapped.rac()

	expectEq(t, must(s.PointFromPin(point.Active, wrapped)), point.Active.At(0, 1))
}

// zig: terminal/PageList.zig: PageList Pin rightWrap maximum distance
func TestPinRightWrapMaximumDistance(t *testing.T) {
	s := newList(t, Options{Cols: 1, Rows: 3})

	start := must(s.Pin(point.Active.At(0, 0)))
	expect(t, !okOf(start.RightWrap(math.MaxInt)))
}

// zig: terminal/PageList.zig: PageList Pin leftWrap maximum distance
func TestPinLeftWrapMaximumDistance(t *testing.T) {
	s := newList(t, Options{Cols: 1, Rows: 3})

	start := must(s.Pin(point.Active.At(0, 2)))
	expect(t, !okOf(start.LeftWrap(math.MaxInt)))
}
