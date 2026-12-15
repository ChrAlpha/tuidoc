// Ported from Ghostty src/terminal/formatter.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package terminal

import (
	"strings"
	"testing"

	"github.com/ChrAlpha/tuidoc/internal/vt/internal/formatter"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/pagelist"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/point"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/screen"
)

// zig: terminal/formatter.zig: PageList plain single line
func TestFormatPageListPlainSingleLine(t *testing.T) {
	term := newFed(t, 80, 24, 10000)
	term.feed("hello, world")
	f := formatter.NewList(term.Pages, formatter.Default(formatter.Plain))
	out := string(f.Append(nil))
	output := out
	expectEq(t, output, "hello, world")
}

// zig: terminal/formatter.zig: PageList plain spanning two pages
func TestFormatPageListPlainSpanningTwoPages(t *testing.T) {
	term := newFed(t, 80, 24, 10000)
	pages := term.Pages
	firstPageRows := pages.First().Capacity().Rows

	// Fill the first page almost completely
	for range firstPageRows - 1 {
		term.feed("\r\n")
	}
	term.feed("page one")

	// Verify we're still on one page
	expect(t, pages.First() == pages.Last())

	// Add one more newline to push content to a second page
	term.feed("\r\n")
	expect(t, pages.First() != pages.Last())

	// Write content on the second page
	term.feed("page two")

	// Format the entire PageList
	f := formatter.NewList(pages, formatter.Default(formatter.Plain))
	out := string(f.Append(nil))
	fullOutput := out
	output := strings.TrimLeft(fullOutput, "\n")
	expectEq(t, output, "page one\npage two")
}

// zig: terminal/formatter.zig: PageList soft-wrapped line spanning two pages without unwrap
func TestFormatPageListSoftWrappedLineSpanningTwoPagesWithoutUnwrap(t *testing.T) {
	term := newFed(t, 10, 3, 10000)
	pages := term.Pages
	firstPageRows := pages.First().Capacity().Rows

	// Fill the first page with soft-wrapped content
	for range firstPageRows - 1 {
		term.feed("\r\n")
	}
	term.feed("hello world test")

	// Verify we're on two pages due to wrapping
	expect(t, pages.First() != pages.Last())

	// Format without unwrap - should show line breaks
	f := formatter.NewList(pages, formatter.Default(formatter.Plain))
	out := string(f.Append(nil))
	fullOutput := out
	output := strings.TrimLeft(fullOutput, "\n")
	expectEq(t, output, "hello worl\nd test")
}

// zig: terminal/formatter.zig: PageList soft-wrapped line spanning two pages with unwrap
func TestFormatPageListSoftWrappedLineSpanningTwoPagesWithUnwrap(t *testing.T) {
	term := newFed(t, 10, 3, 10000)
	pages := term.Pages
	firstPageRows := pages.First().Capacity().Rows

	// Fill the first page with soft-wrapped content
	for range firstPageRows - 1 {
		term.feed("\r\n")
	}
	term.feed("hello world test")

	// Verify we're on two pages due to wrapping
	expect(t, pages.First() != pages.Last())

	// Format with unwrap - should join the wrapped lines
	f := formatter.NewList(pages, formatter.Options{Format: formatter.Plain, Unwrap: true, Trim: true})
	out := string(f.Append(nil))
	fullOutput := out
	output := strings.TrimLeft(fullOutput, "\r\n")
	expectEq(t, output, "hello world test")
}

// zig: terminal/formatter.zig: PageList selection ending on spacer head
func TestFormatPageListSelectionEndingOnSpacerHead(t *testing.T) {
	for _, acrossPages := range []bool{false, true} {
		term := newFed(t, 3, 3, 10000)
		firstNode := term.Pages.First()
		y := 0
		if acrossPages {
			y = int(firstNode.Capacity().Rows) - 1
		}
		for range y {
			term.feed("\r\n")
		}
		term.feed("1A⚡Z")

		start := pagelist.Pin{Node: firstNode, X: 0, Y: y}
		end := pagelist.Pin{Node: firstNode, X: 2, Y: y}
		glyph := must(end.Down(1))
		glyph.X = 0
		expectEq(t, glyph.Node != firstNode, acrossPages)

		f := formatter.NewList(term.Pages, formatter.Options{Format: formatter.Plain, Unwrap: true, Trim: true})
		f.BottomRight = end
		for _, onlyGlyph := range []bool{true, false} {
			f.TopLeft = start
			want := "1A⚡"
			if onlyGlyph {
				f.TopLeft = end
				want = "⚡"
			}
			expectEq(t, string(f.Append(nil)), want)
		}

		// Neither wrapped output nor rectangle selections extend the end.
		for _, c := range []struct{ unwrap, rectangle bool }{{false, false}, {true, true}} {
			f.Options.Unwrap = c.unwrap
			f.Rectangle = c.rectangle
			expectEq(t, string(f.Append(nil)), "1A")
		}
	}
}

// zig: terminal/formatter.zig: PageList VT spanning two pages
func TestFormatPageListVTSpanningTwoPages(t *testing.T) {
	term := newFed(t, 80, 24, 10000)
	pages := term.Pages
	firstPageRows := pages.First().Capacity().Rows

	// Fill the first page almost completely
	for range firstPageRows - 1 {
		term.feed("\r\n")
	}
	term.feed("\x1b[1mpage one")

	// Verify we're still on one page
	expect(t, pages.First() == pages.Last())

	// Add one more newline to push content to a second page
	term.feed("\r\n")
	expect(t, pages.First() != pages.Last())

	// New content is still styled
	term.feed("page two")

	// Format the entire PageList with VT
	f := formatter.NewList(pages, formatter.Default(formatter.VT))
	out := string(f.Append(nil))
	fullOutput := out
	output := strings.TrimLeft(fullOutput, "\r\n")
	expectEq(t, output, "\x1b[0m\x1b[1mpage one\x1b[0m\r\n\x1b[0m\x1b[1mpage two\x1b[0m")
}

// zig: terminal/formatter.zig: PageList plain with x offset on single page
func TestFormatPageListPlainWithXOffsetOnSinglePage(t *testing.T) {
	term := newFed(t, 80, 24, 10000)
	term.feed("hello world\r\ntest case\r\nfoo bar")
	pages := term.Pages
	node := pages.First()
	f := formatter.NewList(pages, formatter.Default(formatter.Plain))
	f.TopLeft = pagelist.Pin{Node: node, Y: 0, X: 6}
	f.BottomRight = pagelist.Pin{Node: node, Y: 2, X: 2}
	out := string(f.Append(nil))
	output := out
	expectEq(t, output, "world\ntest case\nfoo")
}

// zig: terminal/formatter.zig: PageList plain with x offset spanning two pages
func TestFormatPageListPlainWithXOffsetSpanningTwoPages(t *testing.T) {
	term := newFed(t, 80, 24, 10000)
	pages := term.Pages
	firstPageRows := pages.First().Capacity().Rows

	// Fill first page almost completely
	for range firstPageRows - 1 {
		term.feed("\r\n")
	}
	term.feed("hello world")

	// Verify we're still on one page
	expect(t, pages.First() == pages.Last())

	// Push to second page
	term.feed("\r\n")
	expect(t, pages.First() != pages.Last())
	term.feed("foo bar test")
	firstNode := pages.First()
	lastNode := pages.Last()
	f := formatter.NewList(pages, formatter.Default(formatter.Plain))
	f.TopLeft = pagelist.Pin{Node: firstNode, Y: firstNode.Rows() - 1, X: 6}
	f.BottomRight = pagelist.Pin{Node: lastNode, Y: 1, X: 2}
	out := string(f.Append(nil))
	fullOutput := out
	output := strings.TrimLeft(fullOutput, "\n")
	expectEq(t, output, "world\nfoo")
}

// zig: terminal/formatter.zig: PageList plain with start_x only
func TestFormatPageListPlainWithStartXOnly(t *testing.T) {
	term := newFed(t, 80, 24, 10000)
	term.feed("hello world")
	pages := term.Pages
	node := pages.First()
	f := formatter.NewList(pages, formatter.Default(formatter.Plain))
	f.TopLeft = pagelist.Pin{Node: node, Y: 0, X: 6}
	out := string(f.Append(nil))
	output := out
	expectEq(t, output, "world")
}

// zig: terminal/formatter.zig: PageList plain with end_x only
func TestFormatPageListPlainWithEndXOnly(t *testing.T) {
	term := newFed(t, 80, 24, 10000)
	term.feed("hello world\r\ntest")
	pages := term.Pages
	node := pages.First()
	f := formatter.NewList(pages, formatter.Default(formatter.Plain))
	f.BottomRight = pagelist.Pin{Node: node, Y: 1, X: 2}
	out := string(f.Append(nil))
	output := out
	expectEq(t, output, "hello world\ntes")
}

// zig: terminal/formatter.zig: PageList VT without trim keeps trailing blank rows
func TestFormatPageListVTWithoutTrimKeepsTrailingBlankRows(t *testing.T) {
	term := newFed(t, 10, 6, 10000)
	term.feed("one\r\ntwo")
	pages := term.Pages
	f := formatter.NewList(pages, formatter.Default(formatter.VT))
	f.Options.Trim = false
	out := string(f.Append(nil))
	output := out

	// Six rows, two with text, so five newlines.
	expectEq(t, output, "one\r\ntwo\r\n\r\n\r\n\r\n")

	// Trimmed output and other formats still drop them.
	trimming := formatter.NewList(pages, formatter.Default(formatter.VT))
	expectEq(t, string(trimming.Append(nil)), "one\r\ntwo")
	plainFormatter := formatter.NewList(pages, formatter.Options{Format: formatter.Plain})
	expectEq(t, string(plainFormatter.Append(nil)), "one\ntwo")
}

// zig: terminal/formatter.zig: PageList VT without trim keeps a blank screen
func TestFormatPageListVTWithoutTrimKeepsABlankScreen(t *testing.T) {
	term := newFed(t, 10, 4, 10000)
	f := formatter.NewList(term.Pages, formatter.Default(formatter.VT))
	f.Options.Trim = false
	out := string(f.Append(nil))
	expectEq(t, out, "\r\n\r\n\r\n")
}

// zig: terminal/formatter.zig: PageList VT without trim keeps trailing blank rows across pages
func TestFormatPageListVTWithoutTrimKeepsTrailingBlankRowsAcrossPages(t *testing.T) {
	term := newFed(t, 10, 3, 10000)

	// Text on the last row of the first page, then two blank rows on
	// the next one.
	pages := term.Pages
	firstPageRows := pages.First().Capacity().Rows
	for range firstPageRows - 1 {
		term.feed("\r\n")
	}
	term.feed("x\r\n\r\n")
	expect(t, pages.First() != pages.Last())
	f := formatter.NewList(pages, formatter.Default(formatter.VT))
	f.Options.Trim = false
	out := string(f.Append(nil))
	output := out
	expect(t, strings.HasSuffix(output, "x\r\n\r\n"))
}

// zig: terminal/formatter.zig: PageList plain rectangle basic
func TestFormatPageListPlainRectangleBasic(t *testing.T) {
	term := newFed(t, 30, 5, 10000)
	term.feed("Lorem ipsum dolor\r\n")
	term.feed("sit amet, consectetur\r\n")
	term.feed("adipiscing elit, sed do\r\n")
	term.feed("eiusmod tempor incididunt\r\n")
	term.feed("ut labore et dolore")
	pages := term.Pages
	f := formatter.NewList(pages, formatter.Default(formatter.Plain))
	f.TopLeft = must(pages.Pin(point.Screen.At(2, 1)))
	f.BottomRight = must(pages.Pin(point.Screen.At(6, 3)))
	f.Rectangle = true
	out := string(f.Append(nil))
	output := out
	expected := "t ame\n" +
		"ipisc\n" +
		"usmod"
	expectEq(t, output, expected)
}

// zig: terminal/formatter.zig: PageList plain rectangle with EOL
func TestFormatPageListPlainRectangleWithEOL(t *testing.T) {
	term := newFed(t, 30, 5, 10000)
	term.feed("Lorem ipsum dolor\r\n")
	term.feed("sit amet, consectetur\r\n")
	term.feed("adipiscing elit, sed do\r\n")
	term.feed("eiusmod tempor incididunt\r\n")
	term.feed("ut labore et dolore")
	pages := term.Pages
	f := formatter.NewList(pages, formatter.Default(formatter.Plain))
	f.TopLeft = must(pages.Pin(point.Screen.At(12, 0)))
	f.BottomRight = must(pages.Pin(point.Screen.At(26, 4)))
	f.Rectangle = true
	out := string(f.Append(nil))
	output := out
	expected := "dolor\n" +
		"nsectetur\n" +
		"lit, sed do\n" +
		"or incididunt\n" +
		" dolore"
	expectEq(t, output, expected)
}

// zig: terminal/formatter.zig: PageList plain rectangle more complex with breaks
func TestFormatPageListPlainRectangleMoreComplexWithBreaks(t *testing.T) {
	term := newFed(t, 30, 8, 10000)
	term.feed("Lorem ipsum dolor\r\n")
	term.feed("sit amet, consectetur\r\n")
	term.feed("adipiscing elit, sed do\r\n")
	term.feed("eiusmod tempor incididunt\r\n")
	term.feed("ut labore et dolore\r\n")
	term.feed("\r\n")
	term.feed("magna aliqua. Ut enim\r\n")
	term.feed("ad minim veniam, quis")
	pages := term.Pages
	f := formatter.NewList(pages, formatter.Default(formatter.Plain))
	f.TopLeft = must(pages.Pin(point.Screen.At(11, 2)))
	f.BottomRight = must(pages.Pin(point.Screen.At(26, 7)))
	f.Rectangle = true
	out := string(f.Append(nil))
	output := out
	expected := "elit, sed do\n" +
		"por incididunt\n" +
		"t dolore\n" +
		"\n" +
		"a. Ut enim\n" +
		"niam, quis"
	expectEq(t, output, expected)
}

// zig: terminal/formatter.zig: Screen plain single line
func TestFormatScreenPlainSingleLine(t *testing.T) {
	term := newFed(t, 80, 24, 10000)
	term.feed("hello, world")
	f := screen.NewFormatter(term.Screen, formatter.Default(formatter.Plain))
	out := string(f.Append(nil))
	output := out
	expectEq(t, output, "hello, world")
}

// zig: terminal/formatter.zig: Screen plain multiline
func TestFormatScreenPlainMultiline(t *testing.T) {
	term := newFed(t, 80, 24, 10000)
	term.feed("hello\r\nworld")
	f := screen.NewFormatter(term.Screen, formatter.Default(formatter.Plain))
	out := string(f.Append(nil))
	output := out
	expectEq(t, output, "hello\nworld")
}

// zig: terminal/formatter.zig: Screen plain with selection
func TestFormatScreenPlainWithSelection(t *testing.T) {
	term := newFed(t, 80, 24, 10000)
	term.feed("line1\r\nline2\r\nline3")
	f := screen.NewFormatter(term.Screen, formatter.Default(formatter.Plain))
	f.Selection = ptr(screen.NewSelection(must(term.Pages.Pin(point.Active.At(0, 1))), must(term.Pages.Pin(point.Active.At(4, 1))), false))
	out := string(f.Append(nil))
	output := out
	expectEq(t, output, "line2")
}

// zig: terminal/formatter.zig: Screen vt with cursor position
func TestFormatScreenVtWithCursorPosition(t *testing.T) {
	term := newFed(t, 80, 24, 10000)

	// Position cursor at a specific location
	term.feed("hello\r\nworld")
	f := screen.NewFormatter(term.Screen, formatter.Default(formatter.VT))
	f.Extra.Cursor = true
	out := string(f.Append(nil))
	output := out

	// Create a second terminal and apply the output
	t2 := newFed(t, 80, 24, 10000)
	t2.feed(output)

	// Verify cursor positions match
	expectEq(t, t2.Cursor.X, term.Cursor.X)
	expectEq(t, t2.Cursor.Y, term.Cursor.Y)
}

// zig: terminal/formatter.zig: Screen vt with style
func TestFormatScreenVtWithStyle(t *testing.T) {
	term := newFed(t, 80, 24, 10000)

	// Set some style attributes
	term.feed("\x1b[1;31mhello")
	f := screen.NewFormatter(term.Screen, formatter.Default(formatter.VT))
	f.Extra.Style = true
	out := string(f.Append(nil))
	output := out

	// Create a second terminal and apply the output
	t2 := newFed(t, 80, 24, 10000)
	t2.feed(output)

	// Verify styles match
	expectEq(t, t2.Cursor.Style, term.Cursor.Style)
}

// zig: terminal/formatter.zig: Screen vt with hyperlink
func TestFormatScreenVtWithHyperlink(t *testing.T) {
	term := newFed(t, 80, 24, 10000)

	// Set a hyperlink
	term.feed("\x1b]8;;http://example.com\x1b\\hello")
	f := screen.NewFormatter(term.Screen, formatter.Default(formatter.VT))
	f.Extra.Hyperlink = true
	out := string(f.Append(nil))
	output := out

	// Create a second terminal and apply the output
	t2 := newFed(t, 80, 24, 10000)
	t2.feed(output)

	// Verify hyperlinks match
	hasLink1 := term.Cursor.Hyperlink != nil
	hasLink2 := t2.Cursor.Hyperlink != nil
	expectEq(t, hasLink2, hasLink1)
	if hasLink1 {
		link1 := term.Cursor.Hyperlink
		link2 := t2.Cursor.Hyperlink
		expectEq(t, link2.URI, link1.URI)
	}
}

// zig: terminal/formatter.zig: Screen vt with protection
func TestFormatScreenVtWithProtection(t *testing.T) {
	term := newFed(t, 80, 24, 10000)

	// Enable protection mode
	term.feed("\x1b[1\"qhello")
	f := screen.NewFormatter(term.Screen, formatter.Default(formatter.VT))
	f.Extra.Protection = true
	out := string(f.Append(nil))
	output := out

	// Create a second terminal and apply the output
	t2 := newFed(t, 80, 24, 10000)
	t2.feed(output)

	// Verify protection state matches
	expectEq(t, t2.Cursor.Protected, term.Cursor.Protected)
}

// zig: terminal/formatter.zig: Screen vt with kitty keyboard
func TestFormatScreenVtWithKittyKeyboard(t *testing.T) {
	term := newFed(t, 80, 24, 10000)

	// Set kitty keyboard flags (disambiguate + report_events = 3)
	term.feed("\x1b[=3;1uhello")
	f := screen.NewFormatter(term.Screen, formatter.Default(formatter.VT))
	f.Extra.KittyKeyboard = true
	out := string(f.Append(nil))
	output := out

	// Create a second terminal and apply the output
	t2 := newFed(t, 80, 24, 10000)
	t2.feed(output)

	// Verify kitty keyboard state matches
	flags1 := term.KittyKeyboard.Current()
	flags2 := t2.KittyKeyboard.Current()
	expectEq(t, flags2, flags1)
}

// zig: terminal/formatter.zig: Screen vt with charsets
func TestFormatScreenVtWithCharsets(t *testing.T) {
	term := newFed(t, 80, 24, 10000)

	// Set G0 to DEC special and shift to G1
	term.feed("\x1b(0\x0ehello")
	f := screen.NewFormatter(term.Screen, formatter.Default(formatter.VT))
	f.Extra.Charsets = true
	out := string(f.Append(nil))
	output := out

	// Create a second terminal and apply the output
	t2 := newFed(t, 80, 24, 10000)
	t2.feed(output)

	// Verify charset state matches
	expectEq(t, t2.Charset.GL, term.Charset.GL)
	expectEq(t, t2.Charset.GR, term.Charset.GR)
	expectEq(t, t2.Charset.Charsets[0], term.Charset.Charsets[0])
}
