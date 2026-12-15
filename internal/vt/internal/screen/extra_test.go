package screen

import (
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/ChrAlpha/tuidoc/internal/vt/internal/ansi"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/charset"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/color"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/formatter"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/kitty"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/osc"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/page"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/pagelist"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/point"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/sgr"
)

func (s *Screen) bold(t *testing.T) {
	t.Helper()
	noErr(t, s.SetAttribute(sgr.Attribute{Kind: sgr.Bold}))
}

func (s *Screen) link(t *testing.T) {
	t.Helper()
	noErr(t, s.StartHyperlink("https://example.com", "x", true))
}

func (s *Screen) at(x, y int) pagelist.Pin { return must(s.Pages.Pin(point.Active.At(x, y))) }

func panics(t *testing.T, f func()) {
	t.Helper()
	defer func() {
		t.Helper()
		expect(t, recover() != nil)
	}()
	f()
}

// onBoundary returns a screen with five rows of the active area in the first
// page and five in the second one. The cursor is at the bottom.
func onBoundary(t *testing.T) *Screen {
	s := newScreen(t, 10, 10, math.MaxInt)
	first := s.Pages.First()
	first.Page().PauseIntegrityChecks(true)
	s.write(strings.Repeat("\n", int(first.Capacity().Rows)-5))
	first.Page().PauseIntegrityChecks(false)
	s.write("0\n1\n2\n3\n4\n5\n6\n7\n8\n9")
	expect(t, s.at(0, 4).Node == s.Pages.First())
	expect(t, s.at(0, 5).Node == s.Pages.Last())
	return s
}

func TestCursorMoves(t *testing.T) {
	s := newScreen(t, 10, 5, 0)
	s.write("abcdefghij\n0123456789")
	s.Pages.ClearDirty()
	s.CursorAbsolute(4, 1)
	expect(t, !s.at(0, 0).Dirty())
	expect(t, s.at(0, 1).Dirty())
	pos := func(x, y int) {
		t.Helper()
		expectEq(t, s.Cursor.X, x)
		expectEq(t, s.Cursor.Y, y)
		expectEq(t, *s.Cursor.Pin, s.at(x, y))
	}
	pos(4, 1)
	s.CursorLeft(3)
	pos(1, 1)
	s.CursorRight(2)
	pos(3, 1)
	s.CursorHorizontalAbsolute(9)
	pos(9, 1)
	s.CursorLeft(9)
	pos(0, 1)
	s.CursorRight(9)
	pos(9, 1)
	s.CursorHorizontalAbsolute(5)
	expectEq(t, s.CursorCellLeft(5).Codepoint(), '0')
	expectEq(t, s.CursorCellLeft(2).Codepoint(), '3')
	expectEq(t, s.CursorCellRight(0).Codepoint(), '5')
	expectEq(t, s.CursorCellRight(4).Codepoint(), '9')
	expectEq(t, s.CursorCellEndOfPrev().Codepoint(), 'j')
	expect(t, s.CursorRowUp(1) == s.at(0, 0).Row())
	expect(t, s.CursorRowUp(0) == s.at(0, 1).Row())

	s.Pages.ClearDirty()
	s.CursorUp(1)
	pos(5, 0)
	expect(t, s.at(0, 0).Dirty())
	expect(t, s.at(0, 1).Dirty())
	s.Pages.ClearDirty()
	s.CursorAbsolute(5, 0)
	expect(t, !s.at(0, 0).Dirty())
	s.CursorDown(4)
	pos(5, 4)
	s.CursorUp(4)
	pos(5, 0)
	s.CursorAbsolute(0, 4)
	pos(0, 4)
	s.CursorAbsolute(9, 2)
	pos(9, 2)

	for _, f := range []func(){
		func() { s.CursorRight(1) },
		func() { s.CursorLeft(10) },
		func() { s.CursorUp(3) },
		func() { s.CursorDown(3) },
		func() { s.CursorRowUp(3) },
		func() { s.CursorHorizontalAbsolute(10) },
		func() { s.CursorAbsolute(10, 0) },
		func() { s.CursorAbsolute(0, 5) },
		func() { s.CursorCellLeft(10) },
		func() { s.CursorCellRight(1) },
		func() { s.CursorDownScroll() },
		func() { s.CursorScrollRegionUp(0) },
		func() { s.CursorScrollRegionUp(3) },
	} {
		panics(t, f)
	}
	s.CursorAbsolute(0, 0)
	panics(t, func() { s.CursorCellEndOfPrev() })
	s.CursorUp(0)
	s.CursorLeft(0)
	pos(0, 0)
}

func TestAssertIntegrity(t *testing.T) {
	for _, f := range []func(s *Screen){
		func(s *Screen) { s.Cursor.X++ },
		func(s *Screen) { s.Cursor.Y++ },
		func(s *Screen) { s.Cursor.Y = 10 },
		func(s *Screen) { s.Cursor.X = 10; s.Cursor.Pin.X = 10 },
		func(s *Screen) { s.Cursor.StyleID = 5 },
		func(s *Screen) { s.Cursor.HyperlinkID = 5 },
	} {
		s := New(Options{Cols: 10, Rows: 5, MaxScrollbackBytes: new(int)})
		s.CursorAbsolute(9, 4)
		s.AssertIntegrity()
		f(s)
		panics(t, s.AssertIntegrity)
	}
}

// The style and the link move to a page that has no room for them, and neither
// is lost. The source crashes here: while the style is added, the increase of
// the capacity also adds the link, which is then added again without removing
// it from the cursor.
func TestChangePageNoRoom(t *testing.T) {
	s := onBoundary(t)
	first := s.Pages.First()
	fillStyles(first.Page())
	s.bold(t)
	s.link(t)
	id := s.Cursor.HyperlinkID
	last := s.Pages.Last()
	expectEq(t, last.Page().Hyperlinks.RefCount(id), 1)

	s.CursorAbsolute(0, 0)
	expect(t, s.Cursor.Pin.Node == s.Pages.First())
	expect(t, s.Pages.First() != first)
	expect(t, s.Cursor.Style.Flags&page.Bold != 0)
	pg := s.Cursor.Page()
	expectEq(t, pg.Styles.RefCount(s.Cursor.StyleID), 1)
	expectEq(t, pg.Hyperlinks.RefCount(s.Cursor.HyperlinkID), 1)
	expectEq(t, pg.Hyperlinks.Count(), 1)
	expectEq(t, *s.Cursor.Hyperlink, page.Hyperlink{Explicit: true, ID: "x", URI: "https://example.com"})
	expectEq(t, last.Page().Hyperlinks.Count(), 0)
	expectEq(t, last.Page().Styles.Count(), 0)
}

// A link without an ID gets a new one in another page.
func TestChangePageImplicitLink(t *testing.T) {
	s := onBoundary(t)
	noErr(t, s.StartHyperlink("https://example.com", "ignored", false))
	expectEq(t, *s.Cursor.Hyperlink, page.Hyperlink{URI: "https://example.com"})
	s.CursorAbsolute(0, 0)
	expectEq(t, *s.Cursor.Hyperlink, page.Hyperlink{URI: "https://example.com", Implicit: 1})
	expectEq(t, s.Cursor.HyperlinkImplicitID, 2)
	s.CursorAbsolute(1, 1)
	expectEq(t, s.Cursor.HyperlinkImplicitID, 2)
}

func TestCursorCopy(t *testing.T) {
	a := newScreen(t, 10, 5, 0)
	a.bold(t)
	a.link(t)
	a.write("0123456789")
	a.CursorSetInput(true)
	a.Cursor.Shape = CursorBar
	a.Cursor.Protected = true
	expect(t, a.Cursor.PendingWrap)
	a.Pages.ClearDirty()

	b := newScreen(t, 10, 5, 0)
	noErr(t, b.StartHyperlink("https://example.com/b", "y", true))
	noErr(t, b.SetAttribute(sgr.Attribute{Kind: sgr.Italic}))
	b.CursorAbsolute(3, 3)
	b.Pages.ClearDirty()
	noErr(t, b.CursorCopy(a.Cursor, true))
	c := b.Cursor
	expectEq(t, *c.Pin, b.at(9, 0))
	expectEq(t, c.X, 9)
	expectEq(t, c.Y, 0)
	expect(t, c.Protected && c.PendingWrap && c.SemanticContentClearEOL)
	expectEq(t, c.Shape, CursorBar)
	expectEq(t, c.SemanticContent, page.SemanticInput)
	expectEq(t, c.Style, a.Cursor.Style)
	expectEq(t, *c.Hyperlink, *a.Cursor.Hyperlink)
	expect(t, b.SemanticPrompt.Seen)
	pg := c.Page()
	expectEq(t, pg.Styles.Count(), 1)
	expectEq(t, pg.Hyperlinks.Count(), 1)
	expectEq(t, pg.Hyperlink(c.HyperlinkID), *a.Cursor.Hyperlink)

	// The old and the new row of this screen are dirty. The source marks the
	// row of the other screen instead of the old one.
	expect(t, b.at(0, 3).Dirty())
	expect(t, b.at(0, 0).Dirty())
	expect(t, !a.at(0, 0).Dirty())

	// Without the link, and without a prompt.
	b = newScreen(t, 10, 5, 0)
	b.link(t)
	noErr(t, b.CursorCopy(a.Cursor, false))
	expect(t, b.Cursor.Hyperlink == nil)
	expectEq(t, b.Cursor.HyperlinkID, 0)
	expectEq(t, b.Cursor.Page().Hyperlinks.Count(), 0)
	a.CursorSetOutput()
	b = newScreen(t, 10, 5, 0)
	noErr(t, b.CursorCopy(a.Cursor, false))
	expect(t, !b.SemanticPrompt.Seen)

	// The cursor itself.
	noErr(t, a.CursorCopy(a.Cursor, true))
	expectEq(t, a.Cursor.Hyperlink.URI, "https://example.com")
	expectEq(t, a.Cursor.Page().Hyperlinks.RefCount(a.Cursor.HyperlinkID), 11)

	small := newScreen(t, 9, 5, 0)
	panics(t, func() { _ = small.CursorCopy(a.Cursor, true) })
	a.CursorAbsolute(0, 4)
	small = newScreen(t, 9, 4, 0)
	panics(t, func() { _ = small.CursorCopy(a.Cursor, true) })
}

// fullRow returns a screen with one row where no style can be added.
func fullRow(t *testing.T) *Screen {
	s := newScreen(t, 10, 1, 0)
	for {
		if _, err := s.IncreaseCapacity(s.Cursor.Pin.Node, pagelist.Styles); err != nil {
			expectErr(t, err, pagelist.ErrOutOfSpace)
			break
		}
	}
	fillStyles(s.Cursor.Page())
	return s
}

func TestCursorCopyNoRoom(t *testing.T) {
	a := newScreen(t, 10, 1, 0)
	a.bold(t)
	a.CursorRight(3)
	s := fullRow(t)
	var id page.StyleID
	for id = range s.Cursor.Page().Styles.All {
	}
	s.Cursor.Page().Styles.Use(id)
	s.Cursor.StyleID = id
	s.Cursor.Style = *s.Cursor.Page().Styles.Get(id)
	s.CursorRight(1)
	a.Cursor.Shape = CursorBar
	expectErr(t, s.CursorCopy(a.Cursor, true), pagelist.ErrOutOfSpace)
	expectEq(t, s.Cursor.X, 1)
	expectEq(t, s.Cursor.Shape, CursorBlock)
	expectEq(t, s.Cursor.Page().Styles.RefCount(id), 1)
	expectEq(t, s.Cursor.StyleID, 0)
	expectEq(t, s.Cursor.Style, page.Style{})
	s.AssertIntegrity()
}

// If there is no room for a style, the old one is restored. There is never room
// for it if the failure is a full page, so this is only possible for the
// default style. Otherwise the default style is used.
func TestSetAttributesNoRoom(t *testing.T) {
	s := fullRow(t)
	expectErr(t, s.SetAttribute(sgr.Attribute{Kind: sgr.Bold}), pagelist.ErrOutOfSpace)
	expectEq(t, s.Cursor.Style, page.Style{})
	expectEq(t, s.Cursor.StyleID, 0)

	s = newScreen(t, 10, 1, 0)
	for s.Cursor.Pin.Node.Capacity().Styles < math.MaxUint16 {
		_, err := s.IncreaseCapacity(s.Cursor.Pin.Node, pagelist.Styles)
		noErr(t, err)
	}
	s.bold(t)
	pg := s.Cursor.Page()
	fillStyles(pg)
	n := pg.Styles.Count()
	expectErr(t, s.SetAttributes(sgr.Parser{Params: []uint16{3, 38, 2, 1, 2, 3}}), pagelist.ErrOutOfSpace)
	expectEq(t, s.Cursor.Style, page.Style{})
	expectEq(t, s.Cursor.StyleID, 0)
	expectEq(t, pg.Styles.Count(), n-1)

	// No change does not need room.
	noErr(t, s.SetAttribute(sgr.Attribute{Kind: sgr.ResetBold}))
}

// The page is replaced by one without room. The style and the link are dropped.
func TestPageReplacedNoRoom(t *testing.T) {
	s := fullRow(t)
	s.Cursor.Style = page.Style{Flags: page.Faint}
	s.Cursor.StyleID = 1
	s.pageReplaced()
	expectEq(t, s.Cursor.Style, page.Style{})
	expectEq(t, s.Cursor.StyleID, 0)

	s = newScreen(t, 10, 2, 0)
	s.link(t)
	fillLinks(s)
	s.Cursor.Page().Hyperlinks.Release(s.Cursor.HyperlinkID)
	s.Cursor.Hyperlink = &page.Hyperlink{URI: strings.Repeat("u", 1<<20)}
	s.pageReplaced()
	expect(t, s.Cursor.Hyperlink == nil)
	expectEq(t, s.Cursor.HyperlinkID, 0)
}

func TestCursorResetWrap(t *testing.T) {
	s := newScreen(t, 3, 3, 0)
	s.write("ab漢")
	expect(t, s.at(0, 0).Row().Wrap())
	expectEq(t, s.at(2, 0).Cell().Wide(), page.SpacerHead)
	s.CursorAbsolute(0, 0)
	s.Cursor.PendingWrap = true
	s.CursorResetWrap()
	expect(t, !s.Cursor.PendingWrap)
	expect(t, !s.at(0, 0).Row().Wrap())
	expect(t, !s.at(0, 1).Row().WrapContinuation())
	expectEq(t, s.at(2, 0).Cell().Wide(), page.Narrow)
	expectEq(t, s.dump(point.Screen), "ab\n漢")

	// Nothing but the pending wrap, if the row does not wrap.
	s = newScreen(t, 3, 2, 0)
	s.write("ab\nefg")
	s.at(0, 1).Row().SetWrapContinuation(true)
	s.CursorAbsolute(0, 0)
	s.Cursor.PendingWrap = true
	s.CursorResetWrap()
	expect(t, !s.Cursor.PendingWrap)
	expect(t, s.at(0, 1).Row().WrapContinuation())

	// A wrapped row with text at the end, and the last row of the screen.
	s = newScreen(t, 3, 2, 0)
	s.write("abcd")
	s.CursorAbsolute(0, 0)
	s.CursorResetWrap()
	expectEq(t, s.dump(point.Screen), "abc\nd")
	s.at(0, 1).Row().SetWrap(true)
	s.CursorAbsolute(0, 1)
	s.CursorResetWrap()
	expect(t, !s.at(0, 1).Row().Wrap())
}

func TestIncreaseCapacityErrors(t *testing.T) {
	s := fullRow(t)
	n := s.Cursor.Pin.Node
	_, err := s.IncreaseCapacity(n, pagelist.Styles)
	expectErr(t, err, pagelist.ErrOutOfSpace)
	expect(t, s.Cursor.Pin.Node == n)

	// A copy that needs more room than there can be.
	src := page.New(page.NewCapacity(10, 1))
	src.Size = page.Size{Cols: 10, Rows: 1}
	id, err := src.Styles.Add(page.Style{Flags: page.Blink})
	noErr(t, err)
	row, cell := src.RowAndCell(0, 0)
	*cell = page.NewCell('x')
	cell.SetStyleID(id)
	row.SetStyled(true)
	panics(t, func() { s.ClonePartialRowGrowCapacity(n, 0, src, row, 0, 10) })
	panics(t, func() { s.ClonePartialRowGrowCapacity(n, 0, n.Page(), row, 0, 10) })

	s = newScreen(t, 10, 1, 0)
	fillStyles(s.Cursor.Page())
	s.Cursor.Page().PauseIntegrityChecks(true)
	s.link(t)
	n = s.ClonePartialRowGrowCapacity(s.Cursor.Pin.Node, 0, src, row, 0, 10)
	expect(t, n == s.Cursor.Pin.Node)
	expectEq(t, s.at(0, 0).Cell().Codepoint(), 'x')
	expectEq(t, s.at(0, 0).Style(*s.at(0, 0).Cell()).Flags, page.Blink)
	expectEq(t, s.Cursor.Page().Hyperlinks.RefCount(s.Cursor.HyperlinkID), 1)
}

func TestScrollViewport(t *testing.T) {
	s := newScreen(t, 5, 2, math.MaxInt)
	s.write("a\nb\nc\nd\ne\nf")
	view := func() string { return s.dump(point.Viewport) }
	s.ScrollTop()
	expectEq(t, view(), "a\nb")
	expect(t, !s.ViewportIsBottom())
	s.ScrollRow(1)
	expectEq(t, view(), "b\nc")
	s.ScrollDeltaRow(2)
	expectEq(t, view(), "d\ne")
	s.ScrollPin(must(s.Pages.Pin(point.Screen.At(0, 2))))
	expectEq(t, view(), "c\nd")
	must(s.Pages.Pin(point.Screen.At(0, 1))).Row().SetSemanticPrompt(page.PromptPrimary)
	s.ScrollDeltaPrompt(-1)
	expectEq(t, view(), "b\nc")
	s.ScrollActive()
	expectEq(t, view(), "e\nf")
	expect(t, s.ViewportIsBottom())
}

func TestClearRows(t *testing.T) {
	s := newScreen(t, 5, 4, 0)
	s.write("ab\n")
	s.Cursor.Protected = true
	s.write("c")
	s.Cursor.Protected = false
	s.write("d")
	row := s.at(0, 1).Row()
	row.SetWrap(true)
	row.SetSemanticPrompt(page.PromptPrimary)
	blank := s.at(0, 2).Row()
	blank.SetBlank(true)
	blank.SetWrap(true)
	s.Pages.ClearDirty()

	// A protected clear keeps protected cells and metadata, and does not touch
	// blank rows.
	s.ClearRows(point.Active.At(0, 0), nil, true)
	expectEq(t, s.dump(point.Screen), "\nc")
	expect(t, row.Wrap())
	expectEq(t, row.SemanticPrompt(), page.PromptPrimary)
	expect(t, s.at(0, 0).Dirty())
	expect(t, s.at(0, 1).Dirty())
	expect(t, blank.Wrap())
	expect(t, !s.at(0, 2).Dirty())

	// Other clears reset the metadata of blank rows, which do not get dirty.
	s.Pages.ClearDirty()
	s.ClearRows(point.Active.At(0, 1), ptr(point.Active.At(0, 2)), false)
	expectEq(t, s.dump(point.Screen), "")
	expect(t, !row.Wrap())
	expectEq(t, row.SemanticPrompt(), page.PromptNone)
	expect(t, row.Blank())
	expect(t, row.Dirty())
	expect(t, !blank.Wrap())
	expect(t, blank.Blank())
	expect(t, !blank.Dirty())
	expect(t, !s.at(0, 0).Dirty())

	// Blank rows are not blank with a background.
	noErr(t, s.SetAttribute(sgr.Attribute{Kind: sgr.DirectColorBg, RGB: color.RGB{R: 1}}))
	s.Pages.ClearDirty()
	s.ClearRows(point.Active.At(0, 2), ptr(point.Active.At(0, 2)), true)
	expectEq(t, *s.at(4, 2).Cell(), page.NewBgRGBCell(1, 0, 0))
	expect(t, !blank.Blank())
	expect(t, blank.Dirty())
	s.ClearRows(point.Active.At(0, 1), nil, false)
	expectEq(t, *s.at(0, 3).Cell(), page.NewBgRGBCell(1, 0, 0))
	expect(t, !row.Blank())
	expect(t, row.Dirty())
}

func TestClearUnprotectedCells(t *testing.T) {
	for _, protected := range []string{"", "0", "01", "15", "03456789", "0123456789", "2389", "9"} {
		for _, span := range [][2]int{{0, 10}, {2, 8}, {3, 4}, {5, 5}} {
			s := newScreen(t, 10, 1, 0)
			s.write("0123456789")
			want := []byte("0123456789")
			pg, row := s.Cursor.Page(), s.Cursor.Row()
			for i := range 10 {
				p := strings.IndexByte(protected, want[i]) >= 0
				pg.Cell(row, i).SetProtected(p)
				if i >= span[0] && i < span[1] && !p {
					want[i] = ' '
				}
			}
			s.ClearUnprotectedCells(pg, row, span[0], span[1])
			expectEq(t, s.dump(point.Screen), strings.TrimRight(string(want), " "))
		}
	}
}

func TestSplitCellBoundary(t *testing.T) {
	text := func(s *Screen) string { return strings.ReplaceAll(s.dump(point.Screen), " ", ".") }
	for _, c := range []struct {
		text string
		y, x int
		want string
	}{
		// In the middle of a row: only a character that is split.
		{"a漢b", 0, 0, "a漢b"},
		{"a漢b", 0, 1, "a漢b"},
		{"a漢b", 0, 2, "a..b"},
		{"a漢b", 0, 3, "a漢b"},
		{"漢ab", 0, 1, "..ab"},
		{"漢ab", 0, 0, "漢ab"},
		{"abc漢", 0, 5, "abc漢"},
		{"abc漢", 0, 4, "abc"},

		// A spacer head at the end of the previous row.
		{"abcd漢e", 1, 0, "abcd\n漢e"},
		{"abcd漢e", 1, 1, "abcd\n..e"},
		{"abcd漢e", 1, 2, "abcd\n漢e"},
		// And at the end of the row itself.
		{"abcd漢e", 0, 5, "abcd\n漢e"},
		{"abcdefg", 1, 0, "abcde\nfg"},
		{"abcdefg", 0, 5, "abcde\nfg"},
	} {
		s := newScreen(t, 5, 3, 0)
		s.write(c.text)
		head := s.at(4, 0).Cell().Wide() == page.SpacerHead
		s.CursorAbsolute(0, c.y)
		s.Pages.ClearDirty()
		if c.y == 0 && c.x == 5 {
			s.SplitCellBoundary(c.x)
		} else {
			s.Cursor.Page().PauseIntegrityChecks(true)
			s.SplitCellBoundary(c.x)
			s.Cursor.Page().PauseIntegrityChecks(false)
		}
		expectEq(t, text(s), c.want)
		if head {
			cleared := c.x <= 1 || c.x == 5
			expectEq(t, s.at(4, 0).Cell().Wide() == page.SpacerHead, !cleared)
			// The previous row is marked, the one of the cursor is not.
			expectEq(t, s.at(0, 0).Dirty(), cleared && c.y == 1)
		}
		expect(t, !s.at(0, 1).Dirty())
		// Whether rows wrap does not change.
		expectEq(t, s.at(0, 0).Row().Wrap(), len(c.text) > 6 && c.text != "a漢b")
	}

	s := newScreen(t, 5, 3, 0)
	panics(t, func() { s.SplitCellBoundary(6) })

	// A row that continues nothing, at the top of the screen.
	s.write("漢")
	s.at(0, 0).Row().SetWrapContinuation(true)
	s.SplitCellBoundary(0)
	expectEq(t, s.dump(point.Screen), "漢")

	// Not a wide character.
	s = newScreen(t, 5, 3, 0)
	s.write("abcd漢")
	s.CursorAbsolute(0, 1)
	s.Cursor.Page().PauseIntegrityChecks(true)
	*s.at(0, 1).Cell() = page.NewCell('x')
	s.SplitCellBoundary(0)
	expectEq(t, s.at(4, 0).Cell().Wide(), page.SpacerHead)
	s.at(0, 1).Cell().SetWide(page.SpacerHead)
	panics(t, func() { s.SplitCellBoundary(1) })
	*s.at(0, 1).Cell() = page.NewCell('x')
	*s.at(1, 1).Cell() = page.NewCell('y')
	s.Cursor.Page().PauseIntegrityChecks(false)
}

func TestBlankCell(t *testing.T) {
	s := newScreen(t, 5, 3, 0)
	expect(t, s.BlankCell().IsZero())
	s.bold(t)
	expect(t, s.BlankCell().IsZero())
	noErr(t, s.SetAttribute(sgr.Attribute{Kind: sgr.Bg256, Index: 5}))
	expectEq(t, s.BlankCell(), page.NewBgPaletteCell(5))

	// Only the style that is in use counts.
	s.Cursor.StyleID = 0
	expect(t, s.BlankCell().IsZero())
}

// The style is split off with the row of the cursor, which can be in either
// part, and the link moves along.
func TestSplitForCapacity(t *testing.T) {
	for _, top := range []bool{true, false} {
		s := newScreen(t, 100, 10, 0)
		for y := range 10 {
			s.CursorAbsolute(0, y)
			// Make one part need more capacity.
			if y < 5 == top {
				for x := range 100 {
					s.CursorHorizontalAbsolute(x)
					noErr(t, s.SetAttribute(sgr.Attribute{Kind: sgr.DirectColorBg, RGB: color.RGB{R: uint8(y), G: uint8(x)}}))
					s.print('x')
				}
			}
		}
		noErr(t, s.SetAttribute(sgr.Attribute{Kind: sgr.Unset}))
		s.CursorAbsolute(3, 4)
		if !top {
			s.CursorAbsolute(3, 5)
		}
		s.link(t)
		old := s.Cursor.Pin.Node
		s.Pages.ClearDirty()
		noErr(t, s.splitForCapacity(*s.Cursor.Pin))
		expectEq(t, countPages(s.Pages), 2)
		expectEq(t, s.Cursor.Pin.Node != old, top)
		if top {
			expectEq(t, s.Cursor.Pin.Y, 0)
			expect(t, s.Cursor.Row().Dirty())
		} else {
			expectEq(t, s.Pages.First().Rows(), 6)
		}
		expectEq(t, s.Cursor.Page().Hyperlinks.RefCount(s.Cursor.HyperlinkID), 1)
		s.AssertIntegrity()
		s.Cursor.Pin.Node.Page().AssertIntegrity()
	}

	// The last row can not be kept with the ones above it.
	s := newScreen(t, 10, 2, 0)
	s.CursorAbsolute(0, 1)
	noErr(t, s.splitForCapacity(*s.Cursor.Pin))
	s = newScreen(t, 10, 1, 0)
	expectErr(t, s.splitForCapacity(*s.Cursor.Pin), pagelist.ErrOutOfSpace)
}

func TestGraphemesNoRoom(t *testing.T) {
	for _, add := range []func(s *Screen) error{
		func(s *Screen) error {
			return s.SetGraphemes(s.lastColumn(), slices.Repeat([]uint32{0x302}, 60))
		},
		func(s *Screen) (err error) {
			for range 60 {
				if e := s.AppendGrapheme(s.lastColumn(), 0x302); e != nil {
					err = e
				}
			}
			return err
		},
	} {
		s := newScreen(t, 200, 2, 0)
		n := s.Cursor.Pin.Node
		for s.Cursor.Pin.Node == n && !s.Cursor.PendingWrap {
			s.write("c")
			noErr(t, add(s))
		}
		expect(t, s.Cursor.Pin.Node != n)
		for x := range s.Cursor.X {
			expectSlice(t, s.at(x, 0).Grapheme(), slices.Repeat([]uint32{0x302}, 60))
		}
		s.Cursor.Page().AssertIntegrity()
	}
}

// lastColumn returns the column before the cursor, or the one of the cursor
// if a wrap is pending.
func (s *Screen) lastColumn() int {
	if s.Cursor.PendingWrap {
		return s.Cursor.X
	}
	return s.Cursor.X - 1
}

func TestHyperlinks(t *testing.T) {
	s := newScreen(t, 10, 2, 0)
	s.EndHyperlink()
	panics(t, func() { _ = s.CursorSetHyperlink() })
	noErr(t, s.StartHyperlink("u", "", false))
	noErr(t, s.StartHyperlink("u", "", false))
	expectEq(t, s.Cursor.Hyperlink.Implicit, 1)
	expectEq(t, s.Cursor.HyperlinkImplicitID, 2)
	noErr(t, s.StartHyperlink("u", "i", true))
	expectEq(t, s.Cursor.HyperlinkImplicitID, 2)
	expectEq(t, s.Cursor.Page().Hyperlinks.Count(), 1)

	// There is no room and the capacity is at its maximum. An explicit ID does
	// not touch the counter.
	s = newScreen(t, 10, 2, 0)
	fillLinks(s)
	expectErr(t, s.StartHyperlink("u", "i", true), pagelist.ErrOutOfSpace)
	expectEq(t, s.Cursor.HyperlinkImplicitID, 0)
	expect(t, s.Cursor.Hyperlink == nil)
	expectErr(t, s.StartHyperlink("u", "i", false), pagelist.ErrOutOfSpace)
	expectEq(t, s.Cursor.HyperlinkImplicitID, 0)

	// Strings and the set need more room.
	s = newScreen(t, 10, 2, 0)
	noErr(t, s.StartHyperlink(strings.Repeat("u", 1<<14), strings.Repeat("i", 1<<13), true))
	s.write("x")
	expectEq(t, len(s.Cursor.Page().Hyperlink(s.Cursor.HyperlinkID).URI), 1<<14)
}

func TestSemanticContent(t *testing.T) {
	s := newScreen(t, 10, 2, 0)
	s.Cursor.SemanticContentClearEOL = true
	s.CursorSetOutput()
	expect(t, !s.SemanticPrompt.Seen)
	expect(t, !s.Cursor.SemanticContentClearEOL)
	for kind, want := range map[osc.PromptKind]page.SemanticPrompt{
		osc.PromptInitial:      page.PromptPrimary,
		osc.PromptRight:        page.PromptPrimary,
		osc.PromptContinuation: page.PromptContinuation,
		osc.PromptSecondary:    page.PromptContinuation,
	} {
		s = newScreen(t, 10, 2, 0)
		s.Cursor.SemanticContentClearEOL = true
		s.CursorSetPrompt(kind)
		expectEq(t, s.Cursor.Row().SemanticPrompt(), want)
		expectEq(t, s.Cursor.SemanticContent, page.SemanticPromptContent)
		expect(t, s.SemanticPrompt.Seen)
		expect(t, !s.Cursor.SemanticContentClearEOL)
	}
	s = newScreen(t, 10, 2, 0)
	s.CursorSetInput(true)
	expect(t, s.SemanticPrompt.Seen)
	expect(t, s.Cursor.SemanticContentClearEOL)
	expectEq(t, s.Cursor.SemanticContent, page.SemanticInput)
	s.CursorSetInput(false)
	expect(t, !s.Cursor.SemanticContentClearEOL)
	expectEq(t, s.Cursor.Row().SemanticPrompt(), page.PromptNone)
}

// Regions that scroll move pins and the viewport.
func TestScrollRegionPins(t *testing.T) {
	s := newScreen(t, 5, 6, math.MaxInt)
	s.write("a\nb\nc\nd\ne\nf\ng\nh\n1\n2\n3\n4\n5\n6")
	var pins []*pagelist.Pin
	for y := range 6 {
		pins = append(pins, s.Pages.TrackPin(s.at(2, y)))
	}
	s.CursorAbsolute(3, 4)
	serial := s.Cursor.Pin.Node.Serial()
	s.ScrollPin(s.at(0, 0))
	s.ScrollRow(s.Pages.TotalRows() - 8)
	s.Pages.Scrollbar() // so that the offset is known
	s.Pages.ClearDirty()
	s.CursorScrollRegionUp(3)
	expectEq(t, s.dump(point.Active), "1\n3\n4\n5\n\n6")
	for y, want := range []int{0, 0, 1, 2, 3, 5} {
		expectEq(t, *pins[y], s.at(2, want))
	}
	expectEq(t, s.Cursor.X, 3)
	expectEq(t, s.Cursor.Y, 4)
	expect(t, s.Cursor.Pin.Node.Serial() != serial)
	expect(t, s.Cursor.Page().Dirty)
	expect(t, !s.Cursor.Row().Blank())
	s.Pages.AssertIntegrity()
}

// The pin at the top of a page stays, at the start of the row.
func TestScrollRegionTopOfPage(t *testing.T) {
	s := newScreen(t, 5, 3, 0)
	s.write("a\nb\nc")
	p := s.Pages.TrackPin(s.at(2, 0))
	s.CursorScrollRegionUp(2)
	expectEq(t, *p, s.at(0, 0))
	expectEq(t, s.dump(point.Active), "b\nc")

	// The metadata of the first row does not stay.
	s = newScreen(t, 5, 3, 0)
	s.write("a\nb\nc")
	s.at(0, 1).Row().SetWrap(true)
	s.at(0, 1).Row().SetSemanticPrompt(page.PromptPrimary)
	s.CursorScrollRegionUp(1)
	expect(t, !s.at(0, 2).Row().Wrap())
	expectEq(t, s.at(0, 2).Row().SemanticPrompt(), page.PromptNone)
	expect(t, s.at(0, 2).Row().Dirty())
	expectEq(t, s.dump(point.Active), "a\nc")
}

// The viewport is in the history and in the region.
func TestScrollRegionViewport(t *testing.T) {
	s := newScreen(t, 5, 3, math.MaxInt)
	s.write("a\nb\nc\nd\ne\nf")
	for _, view := range []int{0, 2, 3, 4} {
		s := newScreen(t, 5, 3, math.MaxInt)
		s.write("a\nb\nc\nd\ne\nf")
		s.ScrollPin(must(s.Pages.Pin(point.Screen.At(0, min(view, 2)))))
		bar := s.Pages.Scrollbar()
		s.CursorScrollRegionUp(2)
		expectEq(t, s.Pages.Scrollbar(), bar)
		s.Pages.AssertIntegrity()
	}

	// A region that reaches into the history does not exist for programs, but
	// the list must be right.
	l := s.Pages
	s.ScrollPin(must(l.Pin(point.Screen.At(0, 2))))
	expectEq(t, l.Scrollbar().Offset, 2)
	l.RotateRowsUp(l.First(), 1, 3, nil)
	expectEq(t, l.Scrollbar().Offset, 1)
	l.AssertIntegrity()
	s.ScrollPin(must(l.Pin(point.Screen.At(0, 2))))
	l.RotateRowsUp(l.First(), 1, 3, nil) // the offset is not known
	expectEq(t, l.Scrollbar().Offset, 1)
	s.ScrollPin(must(l.Pin(point.Screen.At(0, 1))))
	l.Scrollbar()
	l.RotateRowsUp(l.First(), 2, 3, nil)
	expectEq(t, l.Scrollbar().Offset, 1)
	l.RotateRowsUp(l.First(), 0, 0, nil)
	expectEq(t, l.Scrollbar().Offset, 1)
	l.RotateRowsUp(l.First(), 1, 1, nil)
	expectEq(t, l.Scrollbar().Offset, 0)
	l.RotateRowsUp(l.First(), 0, 2, nil)
	expectEq(t, l.Scrollbar().Offset, 0)
	l.AssertIntegrity()
}

func TestScrollAbovePins(t *testing.T) {
	// In one page.
	s := newScreen(t, 5, 4, math.MaxInt)
	s.write("a\nb\nc\nd")
	s.CursorAbsolute(2, 1)
	serial := s.Cursor.Pin.Node.Serial()
	s.Pages.ClearDirty()
	s.CursorScrollAbove()
	expectEq(t, s.dump(point.Screen), "a\nb\n\nc\nd")
	expectEq(t, s.Cursor.X, 2)
	expectEq(t, s.Cursor.Y, 1)
	expect(t, s.Cursor.Page().Dirty)
	expect(t, s.Cursor.Pin.Node.Serial() != serial)

	// Over two pages, with the metadata of the row that moves.
	s = onBoundary(t)
	s.CursorAbsolute(2, 2)
	s.at(0, 4).Row().SetWrap(true)
	s.bold(t)
	last := s.Pages.Last()
	firstSerial, serial := s.Pages.First().Serial(), last.Serial()
	s.Pages.ClearDirty()
	s.CursorScrollAbove()
	expectEq(t, s.dump(point.Active), "1\n2\n\n3\n4\n5\n6\n7\n8\n9")
	expectEq(t, s.Cursor.X, 2)
	expectEq(t, s.Cursor.Y, 2)
	expect(t, s.Cursor.Page().Dirty)
	expect(t, last.Page().Dirty)
	expect(t, last.Serial() != serial)
	expect(t, s.Pages.First().Serial() != firstSerial)
	expect(t, s.at(0, 4).Row().Wrap())
	expect(t, !s.Cursor.Row().Wrap())
	expect(t, s.Cursor.Row().Dirty())
	expectEq(t, s.Cursor.Page().Styles.RefCount(s.Cursor.StyleID), 1)

	// Into a new page, whose generation does not change again.
	s = newScreen(t, 10, 4, math.MaxInt)
	first := s.Pages.First()
	first.Page().PauseIntegrityChecks(true)
	s.write(strings.Repeat("\n", int(first.Capacity().Rows)-4))
	first.Page().PauseIntegrityChecks(false)
	s.write("a\nb\nc\nd")
	expectEq(t, first.Rows(), int(first.Capacity().Rows))
	s.CursorAbsolute(0, 1)
	s.CursorScrollAbove()
	expectEq(t, s.dump(point.Active), "b\n\nc\nd")
	expect(t, s.Pages.Last() != first)
	expect(t, s.Pages.Last().Page().Dirty)
}

// With one row, adding one can prune the page of the cursor, if it is large.
func TestScrollPrunesCursorPage(t *testing.T) {
	for _, f := range []func(*Screen){(*Screen).CursorDownScroll, (*Screen).ScrollClear} {
		s := largePage(t)
		first := s.Pages.First()
		s.write("xyz")
		s.bold(t)
		s.link(t)
		x := s.Cursor.X
		if f(s); s.Cursor.X != x {
			// ScrollClear moves the cursor to the left.
			expectEq(t, s.Cursor.X, 0)
		}
		expect(t, s.Cursor.Pin.Node != first)
		expect(t, !s.Cursor.Pin.Garbage)
		expectEq(t, s.Pages.TotalRows(), 1)
		pg := s.Cursor.Page()
		expectEq(t, pg.Styles.RefCount(s.Cursor.StyleID), 1)
		expectEq(t, *pg.Styles.Get(s.Cursor.StyleID), s.Cursor.Style)
		expectEq(t, pg.Hyperlinks.RefCount(s.Cursor.HyperlinkID), 1)
		expectEq(t, s.Cursor.Hyperlink.ID, "x")
		s.AssertIntegrity()
	}
	s := largePage(t)
	s.CursorRight(5)
	s.CursorDownScroll()
	expectEq(t, *s.Cursor.Pin, s.at(5, 0))
}

// largePage returns a screen with one full page that is larger than the limit.
func largePage(t *testing.T) *Screen {
	s := newScreen(t, 10, 1, 1)
	for range 10 {
		_, err := s.IncreaseCapacity(s.Pages.First(), pagelist.StringBytes)
		noErr(t, err)
	}
	first := s.Pages.First()
	first.Page().PauseIntegrityChecks(true)
	for first.Rows() < int(first.Capacity().Rows) {
		s.CursorDownScroll()
	}
	first.Page().PauseIntegrityChecks(false)
	return s
}

func TestScrollAboveAtBottom(t *testing.T) {
	s := newScreen(t, 5, 3, 0)
	s.write("a\nb\nc")
	s.CursorScrollAbove()
	expectEq(t, s.Pages.TotalRows(), 3)
	expectEq(t, s.dump(point.Screen), "b\nc")
	expectEq(t, s.Cursor.Y, 2)

	// The old row of the cursor is dirty, although only the page with the new
	// one is.
	s = onBoundary(t)
	s.CursorAbsolute(0, 4)
	row := s.at(0, 4)
	s.Pages.ClearDirty()
	s.CursorScrollAbove()
	expect(t, s.Cursor.Pin.Node == s.Pages.Last())
	expect(t, row.Row().Dirty())
}

// The cursor is in a page above the active area, not at the left.
func TestScrollClearStyled(t *testing.T) {
	s := onBoundary(t)
	s.CursorAbsolute(3, 2)
	s.bold(t)
	s.ScrollClear()
	expectEq(t, *s.Cursor.Pin, s.at(0, 0))
	expectEq(t, s.Cursor.Page().Styles.RefCount(s.Cursor.StyleID), 1)
}

// The map of links and the strings are full at the same time.
func TestSetHyperlinkNoRoom(t *testing.T) {
	s := newScreen(t, 80, 24, 0)
	noErr(t, s.StartHyperlink(strings.Repeat("a", int(page.StdCapacity.StringBytes)-8), "", false))
	s.write(strings.Repeat("x", 80*24))
	for y := range 24 {
		for x := range 80 {
			_, ok := s.at(x, y).Node.Page().LookupHyperlink(s.at(x, y).Row(), x)
			expect(t, ok)
		}
	}
}

func TestDownScroll(t *testing.T) {
	// The background fills the new row, and the row is not blank then.
	for _, bytes := range []int{0, math.MaxInt} {
		for _, rows := range []int{1, 3} {
			s := newScreen(t, 5, rows, bytes)
			s.CursorAbsolute(2, rows-1)
			s.write("x")
			s.Cursor.Row().SetWrap(true)
			s.Pages.ClearDirty()
			s.CursorDownScroll()
			expect(t, !s.Cursor.Row().Wrap())
			expect(t, s.Cursor.Pin.Dirty())
			expectEq(t, s.Cursor.X, 3)
			expect(t, s.Cursor.Row().Blank() || bytes == 0)
			want := ""
			if rows > 1 {
				want = "\n  x"
			}
			expectEq(t, s.dump(point.Active), want)
			noErr(t, s.SetAttribute(sgr.Attribute{Kind: sgr.Bg256, Index: 3}))
			s.CursorDownScroll()
			for x := range 5 {
				expectEq(t, *s.at(x, rows-1).Cell(), page.NewBgPaletteCell(3))
			}
			expect(t, !s.Cursor.Row().Blank())
		}
	}
}

func TestResizeCursor(t *testing.T) {
	// A pending wrap in what is not the last column anymore.
	s := newScreen(t, 5, 3, 0)
	s.write("abcde")
	s.SavedCursor = &SavedCursor{X: 4, Y: 0, PendingWrap: true}
	s.Resize(Resize{Cols: 8, Rows: 3})
	expect(t, !s.Cursor.PendingWrap)
	expectEq(t, s.Cursor.X, 5)
	expect(t, !s.SavedCursor.PendingWrap)
	expectEq(t, s.SavedCursor.X, 5)
	expectEq(t, len(s.Pages.TrackedPins()), 2)

	// It still is the last one.
	s = newScreen(t, 5, 3, 0)
	s.write("abcde")
	s.SavedCursor = &SavedCursor{X: 4, Y: 0, PendingWrap: true}
	s.Resize(Resize{Cols: 5, Rows: 4})
	expect(t, s.Cursor.PendingWrap)
	expect(t, s.SavedCursor.PendingWrap)
	expectEq(t, s.SavedCursor.X, 4)

	// The saved cursor is not in the active area anymore, or never was.
	s = newScreen(t, 5, 3, math.MaxInt)
	s.write("a\nb\nc")
	s.SavedCursor = &SavedCursor{X: 2, Y: 0, PendingWrap: true}
	s.Resize(Resize{Cols: 5, Rows: 2})
	expectEq(t, *s.SavedCursor, SavedCursor{})
	s.SavedCursor = &SavedCursor{X: 9, Y: 9, PendingWrap: true}
	s.Resize(Resize{Cols: 5, Rows: 3})
	expectEq(t, *s.SavedCursor, SavedCursor{X: 9, Y: 9, PendingWrap: true})

	// The style and the link stay, with one reference each.
	for _, o := range []Resize{{Cols: 5, Rows: 3}, {Cols: 5, Rows: 5}, {Cols: 7, Rows: 3}, {Cols: 3, Rows: 2}, {Cols: 7, Rows: 3, NoReflow: true}} {
		for _, explicit := range []bool{false, true} {
			s = newScreen(t, 5, 3, 0)
			s.bold(t)
			noErr(t, s.StartHyperlink("u", "i", explicit))
			s.Resize(o)
			pg := s.Cursor.Page()
			expect(t, s.Cursor.Style.Flags == page.Bold)
			expectEq(t, pg.Styles.RefCount(s.Cursor.StyleID), 1)
			expectEq(t, pg.Styles.Count(), 1)
			expectEq(t, pg.Hyperlinks.RefCount(s.Cursor.HyperlinkID), 1)
			expectEq(t, pg.Hyperlinks.Count(), 1)
			expectEq(t, s.Cursor.Hyperlink.Explicit, explicit)
		}
	}

	// Rows are pulled from the scrollback or not.
	for _, keep := range []bool{false, true} {
		s = newScreen(t, 5, 2, math.MaxInt)
		s.write("a\nb\nc")
		s.Resize(Resize{Cols: 5, Rows: 3, KeepScrollback: keep})
		expectEq(t, s.dump(point.Active) == "b\nc", keep)
	}
	// Without scrollback nothing is kept.
	s = newScreen(t, 5, 3, 0)
	s.write("a\nb\nc")
	s.Resize(Resize{Cols: 5, Rows: 2})
	expectEq(t, s.Pages.TotalRows(), 2)
}

func TestResizePrompt(t *testing.T) {
	prompt := func(r PromptRedraw, output bool, cols, rows int) string {
		s := newScreen(t, 10, 6, 0)
		s.write("out\n")
		s.CursorSetPrompt(osc.PromptInitial)
		s.write("p1\n")
		s.CursorSetInput(false)
		s.write("in\nmore")
		s.CursorUp(1)
		if output {
			s.CursorSetOutput()
		}
		s.bold(t)
		noErr(t, s.SetAttribute(sgr.Attribute{Kind: sgr.Bg256, Index: 3}))
		s.Resize(Resize{Cols: cols, Rows: rows, PromptRedraw: r})
		expectEq(t, len(s.Pages.TrackedPins()), 2)
		for y := range rows {
			expect(t, s.at(0, y).Cell().ContentTag() == page.ContentCodepoint)
		}
		return s.dump(point.Screen)
	}
	for _, cols := range []int{10, 12} {
		expectEq(t, prompt(RedrawNothing, false, cols, 7), "out\np1\nin\nmore")
		expectEq(t, prompt(RedrawLast, false, cols, 7), "out\np1\n\nmore")
		expectEq(t, prompt(RedrawPrompt, false, cols, 7), "out")
		expectEq(t, prompt(RedrawPrompt, true, cols, 7), "out\np1\nin\nmore")
	}

	// A prompt without a row that is marked.
	s := newScreen(t, 10, 3, 0)
	s.write("a\nb")
	s.CursorSetInput(false)
	s.Resize(Resize{Cols: 10, Rows: 4, PromptRedraw: RedrawPrompt})
	expectEq(t, s.dump(point.Screen), "a\nb")
}

func TestSet(t *testing.T) {
	set := NewSet(DefaultOptions())
	expect(t, set.Active() == set.Get(Primary))
	expect(t, set.Get(Alternate) == nil)
	panics(t, func() { set.Switch(Alternate) })
	panics(t, func() { set.Remove(Primary) })
	alt := set.GetInit(Alternate, DefaultOptions())
	expect(t, alt != set.Get(Primary))
	expect(t, set.GetInit(Alternate, DefaultOptions()) == alt)
	expect(t, set.Active() == set.Get(Primary))
	set.Switch(Alternate)
	expect(t, set.Active() == alt)
	set.Switch(Primary)
	expectEq(t, set.ActiveKey(), Primary)
	set.Remove(Alternate)
	expect(t, set.Get(Alternate) == nil)
	expectEq(t, set.Generation(Alternate), 1)
}

func TestFormatterState(t *testing.T) {
	s := newScreen(t, 10, 3, 0)
	format := func(e Extra) string {
		f := NewFormatter(s, formatter.Default(formatter.VT))
		f.NoContent = true
		f.Extra = e
		return string(f.Append(nil))
	}
	expectEq(t, format(Extra{}), "")
	expectEq(t, format(ExtraAll), "\x1b[1;1H\x1b[0m")
	expectEq(t, format(ExtraStyles), "\x1b[0m")
	s.bold(t)
	s.link(t)
	expectEq(t, format(ExtraStyles), "\x1b[0m\x1b[1m\x1b]8;id=x;https://example.com\x1b\\")
	s.Cursor.Protected = true
	s.KittyKeyboard.Push(kitty.ReportAll | kitty.Disambiguate)
	s.CursorAbsolute(4, 2)
	s.Charset = CharsetState{
		Charsets: [4]charset.Charset{charset.ASCII, charset.British, charset.DECSpecial, charset.UTF8},
		GL:       charset.G1, GR: charset.G3,
	}
	for _, c := range []struct {
		e    Extra
		want string
	}{
		{Extra{Cursor: true}, "\x1b[3;5H"},
		{Extra{Style: true}, "\x1b[0m\x1b[1m"},
		{Extra{Hyperlink: true}, "\x1b]8;id=x;https://example.com\x1b\\"},
		{Extra{Protection: true}, "\x1b[1\"q"},
		{Extra{KittyKeyboard: true}, "\x1b[=9;1u"},
		{Extra{Charsets: true}, "\x1b(B\x1b)A\x1b*0\x0e\x1b|"},
	} {
		expectEq(t, format(c.e), c.want)
	}
	expectEq(t, format(ExtraAll), "\x1b[3;5H\x1b[0m\x1b[1m\x1b]8;id=x;https://example.com\x1b\\"+
		"\x1b[1\"q\x1b[=9;1u\x1b(B\x1b)A\x1b*0\x0e\x1b|")
	noErr(t, s.StartHyperlink("u", "", false))
	expectEq(t, format(Extra{Hyperlink: true}), "\x1b]8;;u\x1b\\")
	s.Charset = CharsetState{Charsets: [4]charset.Charset{3: charset.DECSpecial}, GL: charset.G2, GR: charset.G1}
	expectEq(t, format(Extra{Charsets: true}), "\x1b+0\x1bn\x1b~")
	s.Charset = CharsetState{GL: charset.G3, GR: charset.G2}
	expectEq(t, format(Extra{Charsets: true}), "\x1bo")
	s.Charset.GR = charset.G0
	panics(t, func() { format(Extra{Charsets: true}) })

	// Plain text has no state.
	plain := NewFormatter(s, formatter.Default(formatter.Plain))
	plain.NoContent = true
	plain.Extra = ExtraAll
	expectEq(t, string(plain.Append(nil)), "")

	// The state is appended, also without contents.
	f := NewFormatter(s, formatter.Default(formatter.VT))
	f.NoContent = true
	f.Extra.Cursor = true
	expectEq(t, string(f.Append([]byte("before"))), "before\x1b[3;5H")
}

func TestFormatterPendingWrap(t *testing.T) {
	format := func(s *Screen, f func(*Formatter)) string {
		v := NewFormatter(s, formatter.Default(formatter.VT))
		v.NoContent = true
		v.Extra.Cursor = true
		if f != nil {
			f(&v)
		}
		return string(v.Append(nil))
	}
	s := newTerm(t, 5, 3, 0)
	s.feed("abcde")
	expectEq(t, format(s, nil), "\x1b[1;5He")
	s.Cursor.PendingWrap = false
	expectEq(t, format(s, nil), "\x1b[1;5H")
	s.Cursor.PendingWrap = true

	// The right margin is elsewhere.
	expectEq(t, format(s, func(f *Formatter) { f.WrapColumn = 3 }), "\x1b[1;5H")
	s.CursorAbsolute(3, 1)
	s.Cursor.PendingWrap = true
	expectEq(t, format(s, func(f *Formatter) { f.WrapColumn = 3 }), "\x1b[2;4H \x1b7\x1b[X\x1b8")
	expectEq(t, format(s, func(f *Formatter) { f.CursorOrigin = point.Coordinate{X: 2, Y: 1} }), "\x1b[1;2H")
	expectEq(t, format(s, func(f *Formatter) { f.CursorOrigin = point.Coordinate{X: 4, Y: 2} }), "\x1b[1;1H")

	s = newTerm(t, 5, 3, 0)
	s.feed("\r\nabc漢")
	expectEq(t, format(s, nil), "\x1b[2;4H漢")
	s = newTerm(t, 5, 3, 0)
	s.feed("\x1b[1mabcde")
	expectEq(t, format(s, nil), "\x1b[1;5H\x1b[0m\x1b[1me\x1b[0m")
}

// vt formats the last page with control sequences.
func (s *Screen) vt(f func(*formatter.PageFormatter)) string {
	p := formatter.NewPage(s.Pages.Last().Page(), formatter.Default(formatter.VT))
	if f != nil {
		f(&p)
	}
	out, _ := runPage(p)
	return out
}

func TestFormatPageRange(t *testing.T) {
	s := newTerm(t, 3, 2, 0)
	s.feed("abc\r\ndef")
	for _, c := range []struct {
		x0, y0, x1, y1 int
		want           string
	}{
		{0, 0, 2, 1, "abc\ndef"},
		{0, 0, 9, 9, "abc\ndef"},
		{2, 1, 2, 1, "f"},
		{3, 0, 2, 1, ""},
		{0, 2, 2, 1, ""},
		{0, 2, 2, 9, ""},
		{0, 1, 2, 0, ""},
		{2, 0, 1, 0, ""},
		{2, 0, 1, 1, "c\nde"},
	} {
		p := formatter.NewPage(s.Pages.Last().Page(), formatter.Default(formatter.Plain))
		p.StartX, p.StartY, p.EndX, p.EndY = c.x0, c.y0, c.x1, c.y1
		p.Trailing = formatter.TrailingState{Rows: 0, Cells: 2}
		out, state := runPage(p)
		expectEq(t, out, c.want)
		if out == "" {
			// The state is only used at the top left.
			expectEq(t, state, formatter.TrailingState{})
		}
	}
	// Nothing at all is written if the range is empty, not even the colors.
	for _, y := range []int{2, 3} {
		o := formatter.Default(formatter.VT)
		o.Foreground = &color.RGB{R: 1}
		p := formatter.NewPage(s.Pages.Last().Page(), o)
		p.StartY = y
		p.EndY = 5
		out, _ := runPage(p)
		expectEq(t, out, "")
	}
	p := formatter.NewPage(s.Pages.Last().Page(), formatter.Default(formatter.Plain))
	p.EndX, p.EndY = 2, -1
	p.Trailing = formatter.TrailingState{Rows: 3, Cells: 2}
	_, state := runPage(p)
	expectEq(t, state, p.Trailing)
}

func TestFormatPageStyles(t *testing.T) {
	// The style continues over wrapped rows but not over other line ends.
	s := newTerm(t, 3, 3, 0)
	s.feed("\x1b[1mabcd\r\ne")
	unwrap := func(p *formatter.PageFormatter) { p.Options.Unwrap = true }
	expectEq(t, s.vt(unwrap), "\x1b[0m\x1b[1mabcd\x1b[0m\r\n\x1b[0m\x1b[1me\x1b[0m")

	// Blanks at the start of a row, and only blanks before the text.
	s = newTerm(t, 5, 3, 0)
	s.feed("\x1b[3Ca")
	expectEq(t, s.vt(nil), "\x1b[3Ca")
	s.feed("\x1b[41m\r\n\x1b[2Cb")
	expectEq(t, s.vt(nil), "\x1b[3Ca\r\n\x1b[2C\x1b[0m\x1b[48;5;1mb\x1b[0m")

	// Runs of cells with different backgrounds.
	s = newTerm(t, 8, 1, 0)
	s.feed("\x1b[41m\x1b[2X\x1b[2C\x1b[42m\x1b[X\x1b[C\x1b[48;2;1;1;1m\x1b[2X\x1b[2C\x1b[48;2;1;2;1m\x1b[X\x1b[Cab")
	expectEq(t, s.vt(nil), "\x1b[0m\x1b[48;5;1m\x1b[2X\x1b[2C\x1b[0m\x1b[48;5;2m\x1b[1X\x1b[1C"+
		"\x1b[0m\x1b[48;2;1;1;1m\x1b[2X\x1b[2C\x1b[0m\x1b[48;2;1;2;1m\x1b[1X\x1b[1Cab\x1b[0m")
	for _, c := range [][2]string{{"\x1b[48;2;1;1;1m", "\x1b[48;2;2;1;1m"}, {"\x1b[48;2;1;1;1m", "\x1b[48;2;1;1;2m"}, {"\x1b[48;5;1m", "\x1b[48;2;1;0;0m"}} {
		s = newTerm(t, 2, 1, 0)
		s.feed(c[0] + "\x1b[X\x1b[C" + c[1] + "\x1b[X")
		expectEq(t, strings.Count(s.vt(nil), "\x1b[1X"), 2)
	}

	// A cell with a style and without text is a space, which is not replaced.
	s = newTerm(t, 3, 1, 0)
	s.feed("\x1b[1mabc")
	s.at(1, 0).Cell().SetCodepoint(0)
	expectEq(t, s.vt(nil), "\x1b[0m\x1b[1ma c\x1b[0m")
	expectEq(t, s.vt(func(p *formatter.PageFormatter) {
		p.Options.CodepointMap = []formatter.CodepointMap{{First: 0, Last: ' ', Codepoint: 'x'}}
	}), "\x1b[0m\x1b[1ma c\x1b[0m")
}

// Random operations with small pages keep the cursor and all pages consistent.
func TestRandomOperations(t *testing.T) {
	for seed := range uint64(40) {
		r := rand.New(rand.NewPCG(seed, 1))
		bytes := []int{0, 1, -1}[seed%3]
		s := newScreen(t, 2+r.IntN(10), 1+r.IntN(6), bytes)
		other := newScreen(t, 12, 7, 0)
		other.bold(t)
		other.link(t)
		for step := range 150 {
			c := &s.Cursor
			cols, rows := s.Pages.Cols(), s.Pages.Rows()
			switch r.IntN(20) {
			case 0, 1, 2, 3:
				if c.PendingWrap {
					s.wrap()
				}
				cp := []uint32{'a', ' ', '漢'}[r.IntN(3)]
				if c.X+1 == cols {
					cp = 'z'
				}
				for x := c.X; x <= min(c.X+2, cols); x++ {
					s.SplitCellBoundary(x)
				}
				s.print(cp)
			case 4:
				noErr(t, s.SetAttribute(sgr.Attribute{Kind: sgr.DirectColorBg, RGB: color.RGB{R: uint8(r.IntN(200))}}))
			case 5:
				noErr(t, s.SetAttribute(sgr.Attribute{Kind: sgr.Unset}))
			case 6:
				noErr(t, s.StartHyperlink(strings.Repeat("u", 1+r.IntN(300)), "", false))
			case 7:
				s.EndHyperlink()
			case 8:
				s.CursorAbsolute(r.IntN(cols), r.IntN(rows))
				c.PendingWrap = false
			case 9:
				s.CursorAbsolute(c.X, rows-1)
				for range r.IntN(300) {
					s.CursorDownScroll()
				}
			case 10:
				s.CursorScrollAbove()
			case 11:
				if c.Y > 0 {
					s.CursorScrollRegionUp(1 + r.IntN(c.Y))
				}
			case 12:
				s.Resize(Resize{Cols: 2 + r.IntN(10), Rows: 1 + r.IntN(6), NoReflow: r.IntN(2) == 0, KeepScrollback: r.IntN(2) == 0})
			case 13:
				s.ScrollClear()
				c.PendingWrap = false
			case 14:
				s.ClearRows(point.Active.At(0, r.IntN(rows)), nil, r.IntN(2) == 0)
			case 15:
				if n := s.Pages.Last(); n.Capacity().StringBytes < 1<<14 {
					_, err := s.IncreaseCapacity(n, pagelist.StringBytes)
					noErr(t, err)
				}
			case 16:
				// Compacting does not keep the style and the link of the cursor.
				if c.StyleID == 0 && c.HyperlinkID == 0 {
					s.Pages.Compact(c.Pin.Node)
				}
			case 17:
				if c.X < other.Pages.Cols() && c.Y < other.Pages.Rows() && cols >= 2 {
					other.CursorAbsolute(r.IntN(cols), r.IntN(rows))
					noErr(t, s.CursorCopy(other.Cursor, r.IntN(2) == 0))
				}
			case 18:
				s.Clone(point.Active.At(0, 0), nil)
			case 19:
				if r.IntN(4) == 0 {
					s.Reset()
				} else {
					s.EraseHistory(nil)
				}
			}
			if t.Failed() {
				t.Fatal(seed, step)
			}
			s.AssertIntegrity()
			s.Pages.AssertIntegrity()
		}
	}
}

// The selection limits what is formatted.
func TestFormatterSelection(t *testing.T) {
	s := newScreen(t, 5, 3, 0)
	s.write("abcde\nfghij")
	f := NewFormatter(s, formatter.Options{})
	expectEq(t, string(f.Append(nil)), "abcde\nfghij")
	sel := NewSelection(s.at(3, 1), s.at(1, 0), false)
	f.Selection = &sel
	expectEq(t, string(f.Append(nil)), "bcde\nfghi")
	sel.Rectangle = true
	expectEq(t, string(f.Append(nil)), "bcd\nghi")
	expectEq(t, s.DumpString(s.at(0, 0), s.at(4, 1), true), "abcde\nfghij")
}

func TestCloneState(t *testing.T) {
	s := newScreen(t, 5, 3, math.MaxInt)
	s.write("a\nb\nc\nd")
	s.CursorSetPrompt(osc.PromptInitial)
	s.Dirty.HyperlinkHover = true
	s.Charset.GL = charset.G3
	s.bold(t)
	c := s.Clone(point.Screen.At(0, 0), nil)
	expect(t, c.SemanticPrompt.Seen)
	expectEq(t, c.Dirty, s.Dirty)
	expectEq(t, c.Charset, DefaultCharsetState)
	expectEq(t, c.Cursor.X, 1)
	expectEq(t, c.Cursor.Y, 2)
	expectEq(t, c.Cursor.StyleID, 0)
	expectEq(t, c.Cursor.Shape, CursorBlock)
	expect(t, !c.NoScrollback())
	expectEq(t, c.dump(point.Screen), "a\nb\nc\nd")

	// The cursor is not in the region, or it is but not in the active area.
	c = s.Clone(point.Screen.At(0, 0), ptr(point.Screen.At(0, 1)))
	expectEq(t, *c.Cursor.Pin, c.at(0, 0))

	// The source puts the cursor at the top left of the screen, which is not in
	// the active area if the region has more rows.
	s.Pages.Grow()
	s.Pages.Grow()
	s.CursorReload()
	s.Clone(point.Screen.At(0, 0), ptr(point.Screen.At(0, 3)))
	s.CursorAbsolute(0, 2)
	panics(t, func() { s.Clone(point.Screen.At(0, 0), ptr(point.Screen.At(0, 3))) })
}

func TestNew(t *testing.T) {
	s := newScreenOpts(t, DefaultOptions())
	expectEq(t, s.Pages.Cols(), 80)
	expectEq(t, s.Pages.Rows(), 24)
	expect(t, s.NoScrollback())
	expectEq(t, s.Cursor.Shape, CursorBlock)
	expectEq(t, s.Charset, DefaultCharsetState)
	expect(t, s.ViewportIsBottom())

	s = newScreenOpts(t, Options{Cols: 5, Rows: 5, MaxScrollbackBytes: ptr(1)})
	expect(t, !s.NoScrollback())
	expect(t, !newScreen(t, 5, 5, -1).NoScrollback())
}

func TestReset(t *testing.T) {
	s := newScreen(t, 10, 3, math.MaxInt)
	s.write("a\nb\nc\nd\ne")
	s.bold(t)
	s.link(t)
	s.CursorSetPrompt(osc.PromptInitial)
	s.Cursor.Shape = CursorBar
	s.Cursor.Protected = true
	s.SavedCursor = &SavedCursor{X: 1}
	s.Charset.GL = charset.G3
	s.KittyKeyboard.Push(kitty.ReportAll)
	s.ProtectedMode = ansi.ProtectedDEC
	s.SemanticPrompt.Click = SemanticClick{Kind: ClickEvents, Events: osc.ClickRelative}
	s.Reset()
	expectEq(t, s.Cursor, Cursor{Shape: CursorBlock, Pin: s.Cursor.Pin})
	expect(t, s.SavedCursor == nil)
	expectEq(t, s.Charset, DefaultCharsetState)
	expectEq(t, s.KittyKeyboard, kitty.FlagStack{})
	expectEq(t, s.ProtectedMode, ansi.ProtectedOff)
	expectEq(t, s.SemanticPrompt, SemanticPrompt{})
	expectEq(t, s.dump(point.Screen), "")
	expectEq(t, s.Pages.TotalRows(), 3)
	expectEq(t, len(s.Pages.TrackedPins()), 2)
}
