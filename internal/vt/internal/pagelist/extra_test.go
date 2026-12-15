package pagelist

import (
	"fmt"
	"math"
	"math/rand/v2"
	"testing"

	"github.com/ChrAlpha/tuidoc/internal/vt/internal/page"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/point"
)

// write writes text to a row of the screen.
func write(l *List, y int, text string) {
	for x, cp := range []rune(text) {
		row, cell := must(l.Pin(point.Screen.At(x, y))).RowAndCell()
		*cell = page.NewCell(uint32(cp))
		row.MarkWritten()
	}
}

// text returns the text of a row of the screen without blanks at the end.
func text(l *List, y int) string {
	var s []rune
	blanks := 0
	for _, c := range must(l.Pin(point.Screen.At(0, y))).Cells() {
		if cp := c.Codepoint(); cp != 0 {
			for range blanks {
				s = append(s, ' ')
			}
			blanks = 0
			s = append(s, rune(cp))
		} else {
			blanks++
		}
	}
	return string(s)
}

func setPrompt(l *List, y int, p page.SemanticPrompt) {
	must(l.Pin(point.Screen.At(0, y))).Row().SetSemanticPrompt(p)
}

func TestResizeBlankToBottom(t *testing.T) {
	s := newList(t, Options{Cols: 4, Rows: 6})
	write(s, 0, "abcd")
	must(s.Pin(point.Screen.At(0, 0))).Row().SetWrap(true)
	write(s, 1, "ef")
	must(s.Pin(point.Screen.At(0, 1))).Row().SetWrapContinuation(true)
	write(s, 2, "$ ls")
	setPrompt(s, 2, page.PromptPrimary)
	write(s, 3, "more")
	setPrompt(s, 3, page.PromptContinuation)
	write(s, 4, "text")

	start := s.TrackPin(must(s.Pin(point.Screen.At(0, 2))))
	last := s.TrackPin(must(s.Pin(point.Screen.At(3, 3))))
	s.Resize(Resize{Cols: 3, Blank: &ResizeBlank{Start: start, ToBottom: true}})

	for y, want := range []string{"abc", "def", "", "", "", ""} {
		expectEq(t, text(s, y), want)
	}
	expectEq(t, must(s.PointFromPin(point.Screen, *start)), point.Screen.At(0, 2))
	expectEq(t, must(s.PointFromPin(point.Screen, *last)), point.Screen.At(2, 3))
	expectEq(t, start.Row().SemanticPrompt(), page.PromptPrimary)
	expectEq(t, last.Row().SemanticPrompt(), page.PromptContinuation)
	expect(t, !start.Row().Wrap() && !start.Row().WrapContinuation())
}

func TestResizeBlankRow(t *testing.T) {
	s := newList(t, Options{Cols: 4, Rows: 4})
	write(s, 0, "abcd")
	write(s, 1, "$ ls")
	write(s, 2, "text")
	start := s.TrackPin(must(s.Pin(point.Screen.At(0, 1))))
	s.Resize(Resize{Cols: 8, Blank: &ResizeBlank{Start: start}})
	for y, want := range []string{"abcd", "", "text", ""} {
		expectEq(t, text(s, y), want)
	}
	expectEq(t, must(s.PointFromPin(point.Screen, *start)), point.Screen.At(0, 1))
}

func TestResizeBlankContinuation(t *testing.T) {
	// The blank row continues a line, which ends before it.
	for _, width := range []int{3, 4, 8} {
		s := newList(t, Options{Cols: 4, Rows: 4})
		write(s, 0, "abcd")
		must(s.Pin(point.Screen.At(0, 0))).Row().SetWrap(true)
		write(s, 1, "efgh")
		must(s.Pin(point.Screen.At(0, 1))).Row().SetWrapContinuation(true)
		write(s, 2, "text")
		start := s.TrackPin(must(s.Pin(point.Screen.At(1, 1))))
		s.Resize(Resize{Cols: width, Blank: &ResizeBlank{Start: start}})

		want := map[int][]string{
			3: {"abc", "d", "", "tex", "t"},
			4: {"abcd", "efgh", "text"}, // no reflow
			8: {"abcd", "", "text"},
		}[width]
		for y, w := range want {
			expectEq(t, text(s, y), w)
		}
	}
}

func TestResizeKeepScrollback(t *testing.T) {
	newHistory := func() *List {
		s := newList(t, Options{Cols: 4, Rows: 3})
		for y := range 6 {
			if y >= s.rows {
				s.Grow()
			}
			write(s, y, fmt.Sprintf("%d", y))
		}
		return s
	}
	activeTop := func(s *List) string { return string(rune(s.TopLeft(point.Active).Cell().Codepoint())) }

	s := newHistory()
	expectEq(t, activeTop(s), "3")
	s.Resize(Resize{Rows: 5})
	expectEq(t, activeTop(s), "1")

	s = newHistory()
	s.Resize(Resize{Rows: 5, KeepScrollback: true})
	expectEq(t, activeTop(s), "3")
	expectEq(t, s.totalRows, 8)

	// Unwrapping would pull a row into the active area.
	for _, keep := range []bool{false, true} {
		s = newHistory()
		p := must(s.Pin(point.Screen.At(0, 4)))
		p.Row().SetWrap(true)
		must(p.Down(1)).Row().SetWrapContinuation(true)
		s.Resize(Resize{Cols: 8, KeepScrollback: keep})
		if keep {
			expectEq(t, activeTop(s), "3")
		} else {
			expectEq(t, activeTop(s), "2")
		}
	}

	// Wrapping pushes the top into the scrollback.
	s = newHistory()
	for y := 3; y < 6; y++ {
		write(s, y, "abcd")
	}
	s.Resize(Resize{Cols: 2, KeepScrollback: true})
	expectEq(t, s.totalRows, 9)
}

func TestReflowPageAtMaximumCapacity(t *testing.T) {
	// The rows of the pages fit in one page at the new width, but that can
	// not have all hyperlinks, so it is split.
	const linksPerRow = 2
	s := newList(t, Options{Cols: 80, Rows: 10})
	first := s.pages.first
	pageRows := first.rowsCap()
	for s.totalRows < 2*pageRows {
		s.Grow()
	}

	uri := func(y, x int) string { return fmt.Sprintf("http://example.com/%d/%d", y, x) }
	for y := range 2 * pageRows {
		for x := range linksPerRow {
			for {
				p := must(s.Pin(point.Screen.At(x, y)))
				pg := p.Node.Page()
				pg.PauseIntegrityChecks(true)
				d, done := Rehash, false
				id, err := pg.InsertHyperlink(page.Hyperlink{Implicit: uint32(x), URI: uri(y, x)})
				if err == nil {
					*p.Cell() = page.NewCell(uint32('a' + y%26))
					err = pg.SetHyperlink(p.Row(), x, id)
					done = err == nil
					if !done {
						pg.Hyperlinks.Release(id)
					}
				}
				pg.PauseIntegrityChecks(false)
				if done {
					break
				}
				d = DimensionForError(err)
				noErr2(s.IncreaseCapacity(p.Node, d))
			}
		}
	}
	expectEq(t, s.countPages(), 2)

	// Pins all over the place.
	pins := map[*Pin]int{}
	for y := 0; y < 2*pageRows; y += 37 {
		pins[s.TrackPin(must(s.Pin(point.Screen.At(1, y))))] = y
	}

	s.Resize(Resize{Cols: 20})
	expect(t, 2*pageRows < int(must(page.StdCapacity.AdjustCols(20)).Rows))
	expect(t, s.countPages() > 1)
	expectEq(t, s.totalRows, 2*pageRows)
	for n := s.pages.first; n != nil; n = n.next {
		noErr(t, n.Page().VerifyIntegrity())
	}
	for y := range 2 * pageRows {
		for x := range linksPerRow {
			p := must(s.Pin(point.Screen.At(x, y)))
			expectEq(t, p.Cell().Codepoint(), 'a'+y%26)
			id := must(p.Node.Page().LookupHyperlink(p.Row(), x))
			expectEq(t, p.Node.Page().Hyperlink(id).URI, uri(y, x))
		}
	}
	for p, y := range pins {
		expectEq(t, must(s.PointFromPin(point.Screen, *p)), point.Screen.At(1, y))
	}
}

func TestReflowHyperlinkSetGrows(t *testing.T) {
	// Two wrapped rows, each with more hyperlinks than the capacity of the new
	// page has.
	s := newList(t, Options{Cols: 8, Rows: 2})
	fill := func(y int) {
		for x := range s.cols {
			for {
				p := must(s.Pin(point.Screen.At(x, y)))
				pg := p.Node.Page()
				id, err := pg.InsertHyperlink(page.Hyperlink{
					Explicit: true, ID: fmt.Sprint(y, x), URI: fmt.Sprintf("http://%d/%d", y, x),
				})
				if err == nil {
					*p.Cell() = page.NewCell('a')
					noErr(t, pg.SetHyperlink(p.Row(), x, id))
					break
				}
				noErr2(s.IncreaseCapacity(p.Node, DimensionForError(err)))
			}
		}
	}
	fill(0)
	fill(1)
	must(s.Pin(point.Screen.At(0, 0))).Row().SetWrap(true)
	must(s.Pin(point.Screen.At(0, 1))).Row().SetWrapContinuation(true)
	s.Resize(Resize{Cols: 16})
	for x := range 16 {
		p := must(s.Pin(point.Screen.At(x, 0)))
		link := p.Node.Page().Hyperlink(must(p.Node.Page().LookupHyperlink(p.Row(), x)))
		expectEq(t, link, page.Hyperlink{
			Explicit: true, ID: fmt.Sprint(x/8, x%8), URI: fmt.Sprintf("http://%d/%d", x/8, x%8),
		})
	}
}

// expectAccounting checks the size of the pages.
func expectAccounting(t *testing.T, s *List) {
	t.Helper()
	size := 0
	for n := s.pages.first; n != nil; n = n.next {
		size += n.size()
	}
	expectEq(t, s.pageSize, size)
}

func TestAccounting(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24, MaxSize: new(4 * stdSize)})
	for _, cols := range []int{120, 60, 200, 7} {
		growColdPages(s, 2)
		expectAccounting(t, s)
		s.Resize(Resize{Cols: cols, NoReflow: true})
		expectAccounting(t, s)
		growColdPages(s, 2)
		s.Resize(Resize{Cols: cols / 2})
		expectAccounting(t, s)
		s.Resize(Resize{Rows: 10})
		expectAccounting(t, s)
		if n := s.Compact(s.pages.first); n != nil {
			expectAccounting(t, s)
		}
		s.SetMaxLines(new(0))
		expectAccounting(t, s)
		s.SetMaxLines(nil)
	}
	s.EraseHistory(nil)
	expectAccounting(t, s)
	s.Reset()
	expectAccounting(t, s)
	expectEq(t, s.pageSize, stdSize)
}

func TestGrowHintWhenPagesAreReused(t *testing.T) {
	// The last page is light, but the one before needed more. The first page
	// is reused for each new one.
	s := newList(t, Options{Cols: 80, Rows: 24, MaxSize: new(8 * stdSize)})
	for s.countPages() < 8 {
		s.Grow()
	}
	n := s.pages.last
	for range 2 {
		n = noErr2(s.IncreaseCapacity(n, Styles))
	}
	styles := n.Capacity().Styles
	useStyles(n.Page(), n.Page().Styles.Cap()/2)
	for i, want := range []uint16{styles, styles, page.StdCapacity.Styles} {
		fillLastPage(s)
		first := s.pages.first
		expect(t, s.Grow() == first)
		if got := s.pages.last.Capacity().Styles; got != want {
			t.Fatalf("page %d: got %d, want %d", i, got, want)
		}
	}
}

// TestRandomOperations checks that tracked pins stay on their cells and that
// logical lines keep their text.
func TestRandomOperations(t *testing.T) {
	for seed := range uint64(60) {
		r := rand.New(rand.NewPCG(seed, 1))
		s := newList(t, Options{Cols: 2 + r.IntN(30), Rows: 2 + r.IntN(20)})

		// Every cell with text is different.
		next := uint32(0x100)
		pins := map[*Pin]uint32{}
		writeRow := func() {
			s.Grow()
			p := must(s.BottomRight(point.Active))
			pg := p.Node.Page()
			for x := range r.IntN(p.Node.Cols() + 1) {
				row, cell := pg.RowAndCell(x, p.Y)
				*cell = page.NewCell(next)
				row.MarkWritten()
				if r.IntN(4) == 0 {
					id, err := pg.Styles.Add(page.Style{Fg: page.PaletteColor(uint8(r.IntN(20)))})
					if err == nil {
						cell.SetStyleID(id)
						row.SetStyled(true)
					}
				}
				if r.IntN(50) == 0 {
					_ = pg.AppendGrapheme(row, x, 0x301) // there may be no room
				}
				if r.IntN(20) == 0 {
					pins[s.TrackPin(Pin{Node: p.Node, Y: p.Y, X: x})] = next
				}
				next++
			}
		}
		codepoints := func() []uint32 {
			var cps []uint32
			for n := s.pages.first; n != nil; n = n.next {
				pg := n.Page()
				for y := range pg.Rows() {
					for _, c := range pg.Cells(pg.Row(y)) {
						if c.Codepoint() != 0 {
							cps = append(cps, c.Codepoint())
						}
					}
				}
			}
			return cps
		}

		for range 40 {
			before := codepoints()
			lost := false
			switch r.IntN(8) {
			case 0, 1:
				for range r.IntN(30) {
					writeRow()
				}
				continue
			case 2:
				s.Resize(Resize{Cols: 1 + r.IntN(60), Rows: 1 + r.IntN(30)})
			case 3:
				n := s.pages.first
				for range r.IntN(s.countPages()) {
					n = n.next
				}
				switch r.IntN(3) {
				case 0:
					noErr2(s.IncreaseCapacity(n, Dimension(r.IntN(int(Rehash)+1))))
				case 1:
					s.Compact(n)
				case 2:
					p := Pin{Node: n, Y: r.IntN(n.Rows())}
					if err := s.Split(p); err != nil {
						expectErr(t, err, ErrOutOfSpace)
						expectEq(t, n.Rows(), 1)
					}
				}
			case 4:
				y := r.IntN(s.rows)
				p := must(s.Pin(point.Active.At(0, y)))
				for pin := range pins {
					if pin.Node == p.Node && pin.Y == p.Y {
						s.UntrackPin(pin)
						delete(pins, pin)
					}
				}
				lost = true
				s.viewportPinRowOffset = unknownOffset // see TestEraseRowBelowViewport
				if r.IntN(2) == 0 {
					s.EraseRow(point.Active.At(0, y))
				} else {
					s.EraseRowBounded(point.Active.At(0, y), r.IntN(s.rows-y))
				}
			case 5:
				if s.totalRows > s.rows {
					s.ScrollRow(r.IntN(s.totalRows))
					s.ScrollDeltaRow(r.IntN(40) - 20)
				}
				s.Scrollbar()
			case 6:
				if s.totalRows > s.rows+20 {
					s.EraseHistory(new(point.History.At(0, r.IntN(5))))
					lost = true
				}
			case 7:
				c := cloneList(t, s, CloneOptions{Top: point.Screen.At(0, 0)})
				expectEq(t, c.totalRows, s.totalRows)
			}
			s.AssertIntegrity()
			expectAccounting(t, s)
			if !lost {
				expectSlice(t, codepoints(), before)
			}
			for pin, cp := range pins {
				if pin.Garbage {
					s.UntrackPin(pin)
					delete(pins, pin)
					continue
				}
				if got := pin.Cell().Codepoint(); got != cp {
					t.Fatalf("seed %d: pin is at %#x, want %#x", seed, got, cp)
				}
			}
		}
	}
}

// The source changes the cached offset of the viewport also if the row is at
// or below the viewport, see docs/port.md of vtcore.
func TestEraseRowBelowViewport(t *testing.T) {
	s := New(Options{Cols: 10, Rows: 5})
	s.growRows(20)
	s.ScrollRow(10)
	expectEq(t, s.Scrollbar().Offset, 10)
	s.PauseIntegrityChecks(true)
	s.EraseRow(point.Screen.At(0, 22))
	expectEq(t, s.viewportPin.Y, 10)
	expectEq(t, s.Scrollbar().Offset, 9)
}

func expectPanic(t *testing.T, f func()) {
	t.Helper()
	defer func() {
		t.Helper()
		if recover() == nil {
			t.Fatal("no panic")
		}
	}()
	f()
}

func TestVerifyIntegrityErrors(t *testing.T) {
	newPinned := func() *List {
		s := New(Options{Cols: 80, Rows: 24})
		s.growRows(30)
		s.ScrollRow(10)
		s.Scrollbar()
		return s
	}
	for _, tt := range []struct {
		change func(s *List)
		want   error
	}{
		{func(s *List) {}, nil},
		{func(s *List) { s.pageSerialEpoch = s.pageSerial }, errPageSerialInvalid},
		{func(s *List) { s.totalRows++ }, errTotalRowsMismatch},
		{func(s *List) { growColdPages(s, 1); s.limits.lines = limit{} }, errMaxLinesExceeded},
		{func(s *List) { s.tracked.add(&Pin{Node: s.pages.first, Y: 54}) }, errTrackedPinInvalid},
		{func(s *List) { s.tracked.add(&Pin{Node: s.pages.first, X: 80}) }, errTrackedPinInvalid},
		{func(s *List) { s.tracked.add(&Pin{Node: &Node{}}) }, errTrackedPinInvalid},
		{func(s *List) { s.viewportPinRowOffset++ }, errViewportPinOffsetMismatch},
		{func(s *List) { s.viewportPinRowOffset = unknownOffset }, nil},
		{func(s *List) { s.viewportPin.Y = 31; s.viewportPinRowOffset = 31 }, errViewportPinInsufficientRows},
	} {
		s := newPinned()
		tt.change(s)
		expectErr(t, s.verifyIntegrity(), tt.want)
		if tt.want != nil {
			expectPanic(t, s.AssertIntegrity)
			s.PauseIntegrityChecks(true)
			s.AssertIntegrity()
		}
	}
	s := newPinned()
	s.viewportPin.Garbage = true
	expectPanic(t, s.AssertIntegrity)
}

func TestPinMovement(t *testing.T) {
	s := newList(t, Options{Cols: 10, Rows: 5})
	p := must(s.Pin(point.Active.At(4, 2)))
	expectEq(t, p.Right(5).X, 9)
	expectPanic(t, func() { p.Right(6) })
	expectPanic(t, func() { p.Right(math.MaxInt) })
	expectEq(t, p.Left(4).X, 0)
	expectPanic(t, func() { p.Left(5) })
	expectEq(t, p.LeftClamp(3).X, 1)
	expectEq(t, p.LeftClamp(5).X, 0)
	expectEq(t, p.RightClamp(3).X, 7)
	expectEq(t, p.RightClamp(9).X, 9)
	expectEq(t, len(p.CellsLeft()), 5)
	expectEq(t, len(p.CellsRight()), 6)

	for _, pt := range []point.Point{
		point.Active.At(-1, 0), point.Active.At(0, -1), point.Active.At(10, 0), point.Active.At(0, 5),
	} {
		expect(t, !okOf(s.Pin(pt)))
	}
	expect(t, !okOf(s.GetCell(point.Active.At(10, 0))))
	expectPanic(t, func() { s.EraseRow(point.Active.At(0, 5)) })
}

func TestPinContent(t *testing.T) {
	s := newList(t, Options{Cols: 10, Rows: 5})
	p := must(s.Pin(point.Active.At(1, 1)))
	pg := p.Node.Page()
	row, cell := p.RowAndCell()
	*cell = page.NewCell('a')
	expectEq(t, p.Style(*cell), page.Style{})
	expectEq(t, len(p.Grapheme()), 0)
	noErr(t, pg.AppendGrapheme(row, 1, 0x301))
	expectSlice(t, p.Grapheme(), []uint32{0x301})
	cell.SetStyleID(noErr2(pg.Styles.Add(page.Style{Flags: page.Bold})))
	row.SetStyled(true)
	expectEq(t, p.Style(*cell), page.Style{Flags: page.Bold})
	expectEq(t, must(s.GetCell(point.Active.At(1, 1))).Style(), page.Style{Flags: page.Bold})

	expect(t, !p.Dirty())
	p.MarkDirty()
	expect(t, p.Dirty())
	s.ClearDirty()
	expect(t, !p.Dirty())
	pg.Dirty = true
	expect(t, p.Dirty())
	s.ClearDirty()
	expect(t, !p.Dirty())
}

func TestPinBetween(t *testing.T) {
	// Three pages of 2 rows and 3 columns. Compare with the order of cells.
	c := page.NewCapacity(3, 2)
	s := pagesOf(t, 3, 2, c, c, c)
	var pins []Pin
	it := s.CellIterator(RightDown, point.Screen.At(0, 0), nil)
	for p, ok := it.Next(); ok; p, ok = it.Next() {
		pins = append(pins, p)
	}
	expectEq(t, len(pins), 18)
	for i, top := range pins {
		for j, bottom := range pins {
			expectEq(t, top.Before(bottom), i < j)
			if i > j {
				expectPanic(t, func() { top.Between(top, bottom) })
				continue
			}
			for k, p := range pins {
				want := i <= k && k <= j

				// Two cases are wrong in the source, see docs/port.md of vtcore.
				if p.Node == top.Node && p.Node == bottom.Node && top.Y < p.Y && p.Y == bottom.Y {
					want = true // ignores the column
				}
				if p.Node == top.Node && p.Node != bottom.Node && p.Y == top.Y {
					want = false // ignores the first row
				}
				if got := p.Between(top, bottom); got != want {
					t.Fatalf("%d between %d and %d: %v", k, i, j, got)
				}
			}
		}
	}
}

func TestChunkOverlaps(t *testing.T) {
	s := newList(t, Options{Cols: 10, Rows: 5})
	n := s.pages.first
	c := Chunk{n, 2, 4}
	for _, tt := range []struct {
		o    Chunk
		want bool
	}{
		{Chunk{n, 0, 2}, false},
		{Chunk{n, 0, 3}, true},
		{Chunk{n, 3, 5}, true},
		{Chunk{n, 4, 5}, false},
		{Chunk{n, 2, 4}, true},
		{Chunk{&Node{}, 2, 4}, false},
	} {
		expectEq(t, c.Overlaps(tt.o), tt.want)
		expectEq(t, tt.o.Overlaps(c), tt.want)
	}
}

func TestIteratorsWithoutHistory(t *testing.T) {
	s := newList(t, Options{Cols: 10, Rows: 5})
	pages := s.PageIterator(RightDown, point.History.At(0, 0), nil)
	expect(t, !okOf(pages.Next()))
	rows := s.RowIterator(LeftUp, point.History.At(0, 0), nil)
	expect(t, !okOf(rows.Next()))
	cells := s.CellIterator(RightDown, point.History.At(0, 0), nil)
	expect(t, !okOf(cells.Next()))
	prompts := s.PromptIterator(RightDown, point.History.At(0, 0), nil)
	expect(t, !okOf(prompts.Next()))
	expect(t, !okOf(s.BottomRight(point.History)))

	// An iterator must not go backwards.
	p := must(s.Pin(point.Active.At(0, 3)))
	q := must(s.Pin(point.Active.At(0, 1)))
	expectPanic(t, func() { p.PageIterator(RightDown, q) })
	expectPanic(t, func() { q.PageIterator(LeftUp, p) })
}

func TestPromptIteratorLimits(t *testing.T) {
	const (
		n = page.PromptNone
		p = page.PromptPrimary
		c = page.PromptContinuation
	)
	for _, tt := range []struct {
		marks       []page.SemanticPrompt
		d           Direction
		from, limit int // limit -1 is none
		want        []int
	}{
		{[]page.SemanticPrompt{n, p, c, n, p}, RightDown, 0, -1, []int{1, 4}},
		{[]page.SemanticPrompt{n, n, p}, RightDown, 0, 1, nil},
		{[]page.SemanticPrompt{n, p, c, c, n}, RightDown, 0, 2, []int{1}},
		{[]page.SemanticPrompt{p, c, c}, RightDown, 0, -1, []int{0}},
		{[]page.SemanticPrompt{p, c, c}, RightDown, 1, -1, []int{1}},
		{[]page.SemanticPrompt{p, n, n}, LeftUp, 2, 1, nil},
		{[]page.SemanticPrompt{n, p, c, n, p}, LeftUp, 4, -1, []int{4, 1}},
		{[]page.SemanticPrompt{n, c, c, n}, LeftUp, 3, -1, []int{1}},
		{[]page.SemanticPrompt{p, c, c, n}, LeftUp, 2, -1, []int{0}},
		{[]page.SemanticPrompt{p, n}, LeftUp, 1, 0, []int{0}},
		{[]page.SemanticPrompt{n, c, n}, LeftUp, 2, 1, []int{1}},
		// The source returns the row it starts from, not the first one, if the
		// start of the prompt is gone.
		{[]page.SemanticPrompt{c, c, c}, LeftUp, 2, -1, []int{2}},
		{[]page.SemanticPrompt{n, c, c, c}, LeftUp, 3, 1, []int{3}},
	} {
		s := newList(t, Options{Cols: 4, Rows: len(tt.marks)})
		for y, m := range tt.marks {
			setPrompt(s, y, m)
		}
		var limit Pin
		if tt.limit >= 0 {
			limit = must(s.Pin(point.Screen.At(0, tt.limit)))
		}
		it := must(s.Pin(point.Screen.At(0, tt.from))).PromptIterator(tt.d, limit)
		var got []int
		for p, ok := it.Next(); ok; p, ok = it.Next() {
			got = append(got, p.Y)
		}
		expectSlice(t, got, tt.want)
	}
}

func TestScrollDeltaRowWithOffset(t *testing.T) {
	s := newList(t, Options{Cols: 10, Rows: 5})
	s.growRows(95)
	for _, known := range []bool{true, false} {
		s.ScrollRow(50)
		if !known {
			s.viewportPinRowOffset = unknownOffset
		}
		s.ScrollDeltaRow(0)
		expectEq(t, s.Scrollbar().Offset, 50)
		s.ScrollDeltaRow(-20)
		expectEq(t, s.Scrollbar().Offset, 30)
		s.ScrollDeltaRow(5)
		expectEq(t, s.Scrollbar().Offset, 35)
		s.ScrollDeltaRow(59)
		expectEq(t, s.viewport, ViewportPin)
		s.ScrollDeltaRow(1)
		expectEq(t, s.viewport, ViewportActive)
		s.ScrollDeltaRow(1)
		expectEq(t, s.viewport, ViewportActive)
		s.ScrollDeltaRow(-94)
		expectEq(t, s.Scrollbar().Offset, 1)
		s.ScrollDeltaRow(-1)
		expectEq(t, s.Scrollbar().Offset, 0)
		expectEq(t, s.viewport, ViewportPin)
		s.ScrollDeltaRow(-1)
		expectEq(t, s.viewport, ViewportTop)
		s.ScrollDeltaRow(-1)
		expectEq(t, s.viewport, ViewportTop)
		s.ScrollDeltaRow(math.MaxInt)
		expectEq(t, s.viewport, ViewportActive)
		s.ScrollRow(-3)
		expectEq(t, s.viewport, ViewportTop)
	}
}

func TestScrollDeltaPromptSkipsContinuation(t *testing.T) {
	s := newList(t, Options{Cols: 10, Rows: 2})
	s.growRows(18)
	for y, m := range map[int]page.SemanticPrompt{
		3: page.PromptPrimary, 4: page.PromptContinuation, 9: page.PromptPrimary,
	} {
		setPrompt(s, y, m)
	}
	s.ScrollTop()
	for _, want := range []int{3, 9, 9} {
		s.ScrollDeltaPrompt(1)
		expectEq(t, s.Scrollbar().Offset, want)
	}
	s.ScrollRow(4)
	s.ScrollDeltaPrompt(1)
	expectEq(t, s.Scrollbar().Offset, 9)
	s.ScrollDeltaPrompt(-1)
	expectEq(t, s.Scrollbar().Offset, 3)
	s.ScrollDeltaPrompt(-5)
	expectEq(t, s.Scrollbar().Offset, 3)
}

func TestScrollClearFull(t *testing.T) {
	s := newList(t, Options{Cols: 10, Rows: 3})
	s.ScrollClear()
	expectEq(t, s.totalRows, 3)

	write(s, 1, "a")
	s.ScrollClear()
	expectEq(t, s.totalRows, 5)
	expectEq(t, text(s, 1), "a")
	s.ScrollClear()
	expectEq(t, s.totalRows, 5)
}

func TestDimensionForError(t *testing.T) {
	for err, want := range map[error]Dimension{
		page.ErrStyleSetNeedsRehash:      Rehash,
		page.ErrHyperlinkSetNeedsRehash:  Rehash,
		page.ErrStyleSetOutOfMemory:      Styles,
		page.ErrStringAllocOutOfMemory:   StringBytes,
		page.ErrHyperlinkSetOutOfMemory:  HyperlinkBytes,
		page.ErrHyperlinkMapOutOfMemory:  HyperlinkCells,
		page.ErrGraphemeMapOutOfMemory:   GraphemeBytes,
		page.ErrGraphemeAllocOutOfMemory: GraphemeBytes,
	} {
		expectEq(t, DimensionForError(err), want)
	}
	expectPanic(t, func() { DimensionForError(ErrOutOfSpace) })
}

func TestIncreaseCapacityLimits(t *testing.T) {
	// The last step does not overflow the field.
	for _, d := range []Dimension{Styles, HyperlinkBytes, HyperlinkCells} {
		s := newList(t, Options{Cols: 2, Rows: 2})
		n, steps := s.pages.first, 0
		for {
			old := d.get(n.Capacity())
			next, err := s.IncreaseCapacity(n, d)
			if err != nil {
				expectErr(t, err, ErrOutOfSpace)
				break
			}
			expectEq(t, d.get(next.Capacity()), min(2*old, math.MaxUint16))
			n = next
			steps++
		}
		expectEq(t, d.get(n.Capacity()), math.MaxUint16)
		expect(t, steps > 3)
	}

	// A page can not be larger than the maximum. This does not need the memory
	// of such a page.
	s := newList(t, Options{Cols: 2, Rows: 2})
	expect(t, page.NewLayout(capWith(page.NewCapacity(2, 2), func(c *page.Capacity) {
		c.StringBytes = math.MaxUint32
	})).TotalSize > maxPageSize)
	n := s.pages.first
	for StringBytes.get(n.Capacity()) < 1<<20 {
		n = noErr2(s.IncreaseCapacity(n, StringBytes))
	}
}

func TestResizeToMaxCols(t *testing.T) {
	// Not even one row fits in a standard page.
	for _, noReflow := range []bool{true, false} {
		s := newList(t, Options{Cols: 5, Rows: 3})
		write(s, 0, "abc")
		write(s, 2, "def")
		s.Resize(Resize{Cols: math.MaxUint16, NoReflow: noReflow})
		expectEq(t, s.cols, math.MaxUint16)
		expect(t, s.pages.first.Page().TotalSize() > stdSize)
		expectEq(t, text(s, 0), "abc")
		expectEq(t, text(s, 2), "def")
	}
}

func TestUntrackPin(t *testing.T) {
	s := newList(t, Options{Cols: 5, Rows: 3})
	var pins []*Pin
	for x := range 5 {
		pins = append(pins, s.TrackPin(must(s.Pin(point.Active.At(x, 0)))))
	}
	expectEq(t, len(s.TrackedPins()), 6)
	expectPanic(t, func() { s.UntrackPin(s.viewportPin) })
	s.UntrackPin(&Pin{})
	s.UntrackPin(pins[1])
	s.UntrackPin(pins[1])
	// The last one takes its place.
	expectSlice(t, s.TrackedPins(), []*Pin{s.viewportPin, pins[0], pins[4], pins[2], pins[3]})
	for _, i := range []int{3, 0, 4, 2} {
		s.UntrackPin(pins[i])
	}
	expectSlice(t, s.TrackedPins(), []*Pin{s.viewportPin})
	expectPanic(t, func() { s.TrackPin(Pin{Node: s.pages.first, X: 5}) })
}

func TestDestroyedNode(t *testing.T) {
	s := newList(t, Options{Cols: 5, Rows: 3})
	n := s.pages.first
	serial := n.Serial()
	expect(t, n == s.First() && n == s.Last())
	fresh := noErr2(s.IncreaseCapacity(n, Styles))
	expect(t, !s.NodeIsValid(n, serial))
	expect(t, s.NodeIsValid(fresh, fresh.Serial()))
	expectPanic(t, func() { n.Page().Row(0) })
	expectPanic(t, func() { n.Rows() })
	expect(t, n.Next() == nil && n.Prev() == nil)
}

func TestNodeList(t *testing.T) {
	a, b, c, d := &Node{}, &Node{}, &Node{}, &Node{}
	var l nodeList
	l.append(b)
	l.insertBefore(b, a)
	l.append(d)
	l.insertBefore(d, c)
	check := func(want ...*Node) {
		t.Helper()
		var got, back []*Node
		for n := l.first; n != nil; n = n.next {
			got = append(got, n)
		}
		for n := l.last; n != nil; n = n.prev {
			back = append([]*Node{n}, back...)
		}
		expectSlice(t, got, want)
		expectSlice(t, back, want)
	}
	check(a, b, c, d)
	l.remove(b)
	check(a, c, d)
	l.remove(d)
	check(a, c)
	l.remove(a)
	l.remove(c)
	check()
}

// fillLinks writes a cell with its own hyperlink to each cell of a row.
func fillLinks(t *testing.T, s *List, y, first int) {
	t.Helper()
	for x := range s.cols {
		for {
			p := must(s.Pin(point.Screen.At(x, y)))
			pg := p.Node.Page()
			pg.PauseIntegrityChecks(true)
			id, err := pg.InsertHyperlink(page.Hyperlink{Implicit: uint32(first + x), URI: "x"})
			if err == nil {
				*p.Cell() = page.NewCell('a')
				if err = pg.SetHyperlink(p.Row(), x, id); err != nil {
					pg.Hyperlinks.Release(id)
				}
			}
			pg.PauseIntegrityChecks(false)
			if err == nil {
				break
			}
			noErr2(s.IncreaseCapacity(p.Node, DimensionForError(err)))
		}
	}
}

func TestReflowRowAboveMaximumCapacity(t *testing.T) {
	// Both rows together have more hyperlinks than any page can have, and a
	// row can not be split.
	s := newList(t, Options{Cols: 1000, Rows: 2})
	noErr(t, s.Split(must(s.Pin(point.Screen.At(0, 1)))))
	fillLinks(t, s, 0, 0)
	fillLinks(t, s, 1, 1000)
	must(s.Pin(point.Screen.At(0, 0))).Row().SetWrap(true)
	must(s.Pin(point.Screen.At(0, 1))).Row().SetWrapContinuation(true)
	s.Resize(Resize{Cols: 2000})

	linked := 0
	for _, c := range must(s.Pin(point.Screen.At(0, 0))).Cells() {
		expectEq(t, c.Codepoint(), 'a')
		if c.Hyperlink() {
			linked++
		}
	}
	expect(t, linked >= 1000 && linked < 2000)
	noErr(t, s.pages.first.Page().VerifyIntegrity())
}

func TestReflowGrowsHyperlinkSetAfterStrings(t *testing.T) {
	// The second page has links that the new page, which has the capacity for
	// the first one, has no room for.
	for _, links := range []int{1, 2, 3} {
		s := newList(t, Options{Cols: 8, Rows: 3})
		noErr(t, s.Split(must(s.Pin(point.Screen.At(0, 1)))))
		write(s, 0, "abcdefgh")
		fillLinks(t, s, 1, links)
		must(s.Pin(point.Screen.At(0, 0))).Row().SetWrap(true)
		must(s.Pin(point.Screen.At(0, 1))).Row().SetWrapContinuation(true)
		s.Resize(Resize{Cols: 16})
		for x := range 8 {
			p := must(s.Pin(point.Screen.At(8+x, 0)))
			link := p.Node.Page().Hyperlink(must(p.Node.Page().LookupHyperlink(p.Row(), 8+x)))
			expectEq(t, link, page.Hyperlink{Implicit: uint32(links + x), URI: "x"})
		}
		expectEq(t, s.pages.first.Page().Hyperlinks.Count(), 8)
	}
}

func TestReflowGrowsOtherDimensions(t *testing.T) {
	s := newList(t, Options{Cols: 200, Rows: 3})
	noErr(t, s.Split(must(s.Pin(point.Screen.At(0, 1)))))
	write(s, 0, "a")
	for x := range 200 {
		for {
			p := must(s.Pin(point.Screen.At(x, 1)))
			pg := p.Node.Page()
			row, cell := p.RowAndCell()
			*cell = page.NewCell(uint32('A' + x))
			id, err := pg.Styles.Add(page.Style{Fg: page.PaletteColor(uint8(x))})
			if err == nil {
				cell.SetStyleID(id)
				row.SetStyled(true)
				if err = pg.SetGraphemes(row, x, []uint32{0x300, uint32(x + 1), 0x302, 0x303, 0x304}); err != nil {
					pg.Styles.Release(id)
					cell.SetStyleID(0)
				}
			} else {
				err = page.ErrStyleSetOutOfMemory
			}
			if err == nil {
				break
			}
			noErr2(s.IncreaseCapacity(p.Node, DimensionForError(err)))
		}
	}
	s.Resize(Resize{Cols: 100})
	for x := range 200 {
		p := must(s.Pin(point.Screen.At(x%100, 1+x/100)))
		expectEq(t, p.Cell().Codepoint(), 'A'+x)
		expectEq(t, p.Style(*p.Cell()), page.Style{Fg: page.PaletteColor(uint8(x))})
		expectSlice(t, p.Grapheme(), []uint32{0x300, uint32(x + 1), 0x302, 0x303, 0x304})
	}
}

func TestReflowBackground(t *testing.T) {
	for _, pinned := range []bool{false, true} {
		s := newList(t, Options{Cols: 6, Rows: 3})
		cells := must(s.Pin(point.Screen.At(0, 0))).Cells()
		cells[0] = page.NewCell('a')
		cells[1] = page.NewBgPaletteCell(3)
		cells[2] = page.NewBgPaletteCell(4)
		cells[3] = page.NewBgRGBCell(1, 2, 3)
		cells[4] = page.NewCell('b')
		if pinned {
			s.TrackPin(must(s.Pin(point.Screen.At(0, 0))))
		}
		s.Resize(Resize{Cols: 3})
		expectSlice(t, must(s.Pin(point.Screen.At(0, 0))).Cells(),
			[]page.Cell{page.NewCell('a'), page.NewBgPaletteCell(3), page.NewBgPaletteCell(4)})
		expectSlice(t, must(s.Pin(point.Screen.At(0, 1))).Cells(),
			[]page.Cell{page.NewBgRGBCell(1, 2, 3), page.NewCell('b'), 0})
	}
}

func TestReflowWideToOneColumn(t *testing.T) {
	for _, pinned := range []bool{false, true} {
		s := newList(t, Options{Cols: 5, Rows: 4})
		cells := must(s.Pin(point.Screen.At(0, 0))).Cells()
		cells[0] = page.NewCell('a')
		cells[1] = cellOf{cp: 0x4E00, wide: page.WideChar}.cell()
		cells[2] = cellOf{wide: page.SpacerTail}.cell()
		cells[3] = page.NewCell('b')
		var tail *Pin
		if pinned {
			tail = s.TrackPin(must(s.Pin(point.Screen.At(2, 0))))
		}
		s.Resize(Resize{Cols: 1})
		for y, want := range []page.Cell{page.NewCell('a'), 0, page.NewCell('b')} {
			expectEq(t, *must(s.Pin(point.Screen.At(0, y))).Cell(), want)
		}
		if pinned {
			expectEq(t, must(s.PointFromPin(point.Screen, *tail)), point.Screen.At(0, 1))
		}
	}
}

func TestRunLength(t *testing.T) {
	a := page.NewCell('a')
	wide := cellOf{cp: 0x4E00, wide: page.WideChar}.cell()
	tail := cellOf{wide: page.SpacerTail}.cell()
	head := cellOf{wide: page.SpacerHead}.cell()
	styled := cellOf{cp: 'a', style: 1}.cell()
	placeholder := page.NewCell(page.KittyPlaceholder)
	link, grapheme := a, a
	link.SetHyperlink(true)
	grapheme.SetContentTag(page.ContentGrapheme)
	bg := page.NewBgPaletteCell(1)
	rgb := page.NewBgRGBCell(1, 2, 3)
	styledBg := bg
	styledBg.SetStyleID(1)
	placeholderBg := page.NewBgRGBCell(0xEE, 0xEE, 0x10)
	wideLink := wide
	wideLink.SetHyperlink(true)
	for _, tt := range []struct {
		cells []page.Cell
		want  int
	}{
		{nil, 0},
		{[]page.Cell{a}, 1},
		{[]page.Cell{a, 0, a}, 3},
		{[]page.Cell{a, styled}, 1},
		{[]page.Cell{styled, styled, a}, 2},
		{[]page.Cell{a, link}, 1},
		{[]page.Cell{link}, 0},
		{[]page.Cell{a, grapheme}, 1},
		{[]page.Cell{grapheme}, 0},
		{[]page.Cell{a, placeholder, a}, 1},
		{[]page.Cell{placeholder}, 0},
		{[]page.Cell{wide, tail, a, wide, tail}, 5},
		{[]page.Cell{wide}, 0},
		{[]page.Cell{a, wide}, 1},
		{[]page.Cell{wide, a}, 0},
		{[]page.Cell{wideLink, tail}, 0},
		{[]page.Cell{tail}, 0},
		{[]page.Cell{head}, 0},
		{[]page.Cell{a, head}, 1},
		{[]page.Cell{bg, bg, a}, 2},
		{[]page.Cell{bg, rgb}, 1},
		{[]page.Cell{rgb, placeholderBg}, 2},
		{[]page.Cell{styledBg}, 0},
	} {
		expectEq(t, runLength(tt.cells), tt.want)
	}
}

func TestPoolKeepsMemory(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24, MaxLines: new(0)})
	for s.countPages() < 2 {
		s.Grow()
	}
	first := s.pages.first.page
	for s.pages.first.page == first {
		s.Grow()
	}
	// The page that the limit of lines removed is kept for the next one.
	expectSlice(t, s.pool.free, []*page.Page{first})
	for s.pages.last.page != first {
		s.Grow()
	}
	expectEq(t, len(s.pool.free), 0)

	var nodes []*Node
	for range poolLimit + 2 {
		nodes = append(nodes, s.createPage(initialCapacity(80)))
	}
	for _, n := range nodes {
		s.destroyNode(n, retain)
	}
	expectEq(t, len(s.pool.free), poolLimit)
	heap := s.createPageExt(initialCapacity(80), true)
	expectEq(t, len(s.pool.free), poolLimit)
	s.destroyNode(heap, retain)
	s.destroyNode(s.createPage(initialCapacity(80)), reclaim)
	expectEq(t, len(s.pool.free), poolLimit-1)
	s.Reset()
	expectEq(t, len(s.pool.free), 0)
}

// smallPages returns a list with pages of the given numbers of rows, where each
// row begins with its own codepoint, and an active area of 2 rows.
func smallPages(t *testing.T, rows ...int) *List {
	var caps []page.Capacity
	for _, n := range rows {
		caps = append(caps, page.NewCapacity(3, uint16(n)))
	}
	s := pagesOf(t, 3, 2, caps...)
	y := 0
	for n := s.pages.first; n != nil; n = n.next {
		pg := n.Page()
		for i := range n.Rows() {
			*pg.Cell(pg.Row(i), 0) = page.NewCell(uint32('A' + y))
			y++
		}
	}
	return s
}

func TestEraseRowsOfSmallPages(t *testing.T) {
	// Compare with a slice, for every row and limit.
	sizes := []int{3, 1, 4, 2}
	const total = 10
	for y := range total {
		for limit := 0; limit <= total-y; limit++ { // the last is EraseRow
			for view := range total - 2 {
				s := smallPages(t, sizes...)
				var want []string
				var pins []*Pin
				for i := range total {
					want = append(want, string(rune('A'+i)))
					pins = append(pins, s.TrackPin(must(s.Pin(point.Screen.At(1, i)))))
				}
				s.ScrollPin(must(s.Pin(point.Screen.At(0, view))))
				s.Scrollbar()

				last := y + limit
				if limit == total-y {
					last = total - 1
					s.viewportPinRowOffset = unknownOffset // see TestEraseRowBelowViewport
					s.EraseRow(point.Screen.At(0, y))
				} else {
					s.EraseRowBounded(point.Screen.At(0, y), limit)
				}
				last = min(last, total-1)
				copy(want[y:last], want[y+1:last+1])
				want[last] = ""

				for i, w := range want {
					expectEq(t, text(s, i), w)
				}
				for i, p := range pins {
					if i > y && i <= last {
						expectEq(t, must(s.PointFromPin(point.Screen, *p)), point.Screen.At(1, i-1))
					} else if i != y {
						expectEq(t, must(s.PointFromPin(point.Screen, *p)), point.Screen.At(1, i))
					}
				}
			}
		}
	}
}

func TestMoveRowPins(t *testing.T) {
	s := smallPages(t, 5, 5)
	from, to := s.pages.first, s.pages.last
	var pins []*Pin
	for y := range 5 {
		pins = append(pins, s.TrackPin(Pin{Node: from, Y: y, X: 1}))
	}
	other := s.TrackPin(Pin{Node: to, Y: 2})
	s.moveRowPins(from, 1, 4, to, 2)
	for y, p := range pins {
		if y >= 1 && y < 4 {
			expectEq(t, *p, Pin{Node: to, Y: y + 1, X: 1})
		} else {
			expectEq(t, *p, Pin{Node: from, Y: y, X: 1})
		}
	}
	expectEq(t, *other, Pin{Node: to, Y: 2})
}

func TestReflowStylesOfPages(t *testing.T) {
	// The pages use the same IDs for other styles, and rows have several.
	for _, cols := range []int{3, 5, 12} {
		s := newList(t, Options{Cols: 6, Rows: 4})
		noErr(t, s.Split(must(s.Pin(point.Screen.At(0, 2)))))
		style := func(n int) page.Style { return page.Style{Bg: page.PaletteColor(uint8(n))} }
		n := 0
		for y := range 4 {
			for x := range 6 {
				p := must(s.Pin(point.Screen.At(x, y)))
				row, cell := p.RowAndCell()
				*cell = page.NewCell(uint32('A' + n))
				cell.SetStyleID(noErr2(p.Node.Page().Styles.Add(style(n / 2))))
				row.SetStyled(true)
				row.SetWrap(y < 3)
				row.SetWrapContinuation(y > 0)
				n++
			}
		}
		s.Resize(Resize{Cols: cols})
		it := s.CellIterator(RightDown, point.Screen.At(0, 0), nil)
		n = 0
		for p, ok := it.Next(); ok; p, ok = it.Next() {
			if c := *p.Cell(); c.HasText() {
				expectEq(t, c.Codepoint(), 'A'+n)
				expectEq(t, p.Style(c), style(n/2))
				n++
			}
		}
		expectEq(t, n, 24)
	}
}

func TestReflowPinInFirstBlank(t *testing.T) {
	s := newList(t, Options{Cols: 6, Rows: 4})
	write(s, 0, "abc")
	p := s.TrackPin(must(s.Pin(point.Screen.At(3, 0))))
	write(s, 1, "x")
	s.Resize(Resize{Cols: 3})
	expectEq(t, must(s.PointFromPin(point.Screen, *p)), point.Screen.At(2, 0))
	expectEq(t, text(s, 1), "x")
}

func TestGrowCapacityAboveMaximum(t *testing.T) {
	s := newList(t, Options{Cols: 80, Rows: 24})
	h := growHint{need: initialCapacity(80), set: true}
	h.need.StringBytes = math.MaxUint32
	h.used[StringBytes] = true
	s.pushGrowHint(h)
	g := s.growCapacity(s.pages.last)
	expectEq(t, g.cap, initialCapacity(80))
	expectEq(t, g.need, initialCapacity(80))

	h.need.StringBytes = 1 << 24
	s.pushGrowHint(h)
	s.growHints[0] = growHint{}
	expectEq(t, s.growCapacity(s.pages.last).cap, h.need)
}

func TestPauseIntegrityChecks(t *testing.T) {
	s := New(Options{Cols: 80, Rows: 24})
	s.totalRows++
	s.PauseIntegrityChecks(true)
	s.PauseIntegrityChecks(true)
	s.AssertIntegrity()
	s.PauseIntegrityChecks(false)
	s.AssertIntegrity()
	s.PauseIntegrityChecks(false)
	expectPanic(t, s.AssertIntegrity)
}

func TestEraseRowMarksPagesDirty(t *testing.T) {
	s := smallPages(t, 3, 3, 3)
	s.EraseRow(point.Screen.At(0, 4))
	expect(t, !s.pages.first.Page().Dirty)
	expect(t, s.pages.first.next.Page().Dirty)
	expect(t, s.pages.last.Page().Dirty)
}

func TestResizeColsKeepsContentInActiveArea(t *testing.T) {
	// A row above the cursor wraps, which must not push its start into the
	// scrollback to keep the number of rows below the cursor.
	s := newList(t, Options{Cols: 4, Rows: 6})
	write(s, 0, "abcd")
	s.Resize(Resize{Cols: 2, Cursor: &ResizeCursor{X: 0, Y: 1}})
	expectEq(t, s.totalRows, 6)

	// Without wrapping the rows below the cursor are kept.
	s = newList(t, Options{Cols: 4, Rows: 6})
	s.growRows(10)
	write(s, 3, "abcd")
	write(s, 10, "x")
	s.Resize(Resize{Cols: 2, Cursor: &ResizeCursor{X: 0, Y: 0}})
	p := s.TopLeft(point.Active)
	expectEq(t, p.Cell().Codepoint(), 'x')
}

func TestResizeColsViewportEntersActiveArea(t *testing.T) {
	s := newList(t, Options{Cols: 2, Rows: 10})
	s.growRows(30)
	for y := range 40 {
		write(s, y, "AA")
		must(s.Pin(point.Screen.At(0, y))).Row().SetWrap(y%2 == 0)
		must(s.Pin(point.Screen.At(0, y))).Row().SetWrapContinuation(y%2 == 1)
	}
	s.ScrollRow(28)
	s.Resize(Resize{Cols: 4, Cursor: &ResizeCursor{X: 0, Y: 3}})
	s.AssertIntegrity()
	expect(t, s.totalRows > 20)
}

func TestResizeBlankKeepsPromptWithoutPin(t *testing.T) {
	s := newList(t, Options{Cols: 4, Rows: 4})
	write(s, 0, "a")
	write(s, 1, "$ x")
	setPrompt(s, 1, page.PromptPrimary)
	write(s, 2, "> y")
	setPrompt(s, 2, page.PromptContinuation)
	write(s, 3, "out")
	start := s.TrackPin(must(s.Pin(point.Screen.At(0, 1))))
	s.growRows(1)
	s.Resize(Resize{Cols: 8, Blank: &ResizeBlank{Start: start, ToBottom: true}})
	for y, want := range []page.SemanticPrompt{page.PromptNone, page.PromptPrimary, page.PromptContinuation, page.PromptNone} {
		expectEq(t, must(s.Pin(point.Screen.At(0, y))).Row().SemanticPrompt(), want)
	}
	// The blank rows without a prompt are not written.
	expectEq(t, s.totalRows, 4)
}

func TestNextCapacity(t *testing.T) {
	for _, tt := range []struct{ used, want int }{
		{33, 32}, // less than a third
		{34, 400},
		{0, 32},
	} {
		expectEq(t, dimensionUsage{
			prev: 400, standard: 32, usage: page.Amount{Used: tt.used, Capacity: 102}, request: 7, max: 1000,
		}.nextCapacity(), tt.want)
	}
	expectEq(t, dimensionUsage{prev: 2000, usage: page.Amount{Used: 1, Capacity: 1}, max: 1000}.nextCapacity(), 1000)
}

func TestIteratorsOfOneRow(t *testing.T) {
	s := newList(t, Options{Cols: 4, Rows: 4})
	p := must(s.Pin(point.Active.At(0, 2)))
	for _, d := range []Direction{RightDown, LeftUp} {
		it := p.RowIterator(d, p)
		expect(t, must(it.Next()).Eql(p))
		expect(t, !okOf(it.Next()))
	}
}

func TestScrollDeltaZeroAtTop(t *testing.T) {
	// Without history the top is the active area, but it stays the top.
	s := newList(t, Options{Cols: 4, Rows: 4})
	s.ScrollTop()
	s.ScrollDeltaRow(0)
	expectEq(t, s.viewport, ViewportTop)
	s.ScrollDeltaRow(1)
	expectEq(t, s.viewport, ViewportActive)
}

func TestReflowSameStyleIDOfPages(t *testing.T) {
	for _, pinned := range []bool{false, true} {
		s := newList(t, Options{Cols: 4, Rows: 2})
		noErr(t, s.Split(must(s.Pin(point.Screen.At(0, 1)))))
		for y := range 2 {
			p := must(s.Pin(point.Screen.At(0, y)))
			row, cell := p.RowAndCell()
			*cell = page.NewCell('a')
			id := noErr2(p.Node.Page().Styles.Add(page.Style{Bg: page.PaletteColor(uint8(y))}))
			expectEq(t, id, 1)
			cell.SetStyleID(id)
			row.SetStyled(true)
			if pinned {
				s.TrackPin(p)
			}
		}
		s.Resize(Resize{Cols: 6})
		expectEq(t, s.countPages(), 1)
		for y := range 2 {
			p := must(s.Pin(point.Screen.At(0, y)))
			expectEq(t, p.Style(*p.Cell()), page.Style{Bg: page.PaletteColor(uint8(y))})
		}
	}
}

// A reflow can unwrap a line into less rows than the active area has, with the
// viewport pinned to a row of it. Rows are added until there are enough, and
// the viewport follows the active area; the integrity checks of the rows that
// are added do not see the viewport before it does.
func TestReflowUnwrapsBelowAScreenWithAViewportPin(t *testing.T) {
	s := newList(t, Options{Cols: 2, Rows: 4})
	s.growRows(2)
	pg := s.pages.last.Page()
	for y := range s.totalRows {
		rac := rowAndCell(pg, 0, y)
		rac.row.SetWrap(y < s.totalRows-1)
		rac.row.SetWrapContinuation(y > 0)
		for x := range s.cols {
			*rowAndCell(pg, x, y).cell = page.NewCell('A')
		}
	}
	s.ScrollPin(must(s.Pin(point.Screen.At(0, 1))))
	expectEq(t, s.viewport, ViewportPin)

	s.Resize(Resize{Cols: 12})
	expectEq(t, s.viewport, ViewportActive)
	expectEq(t, s.totalRows, 4)
	_, cell := must(s.Pin(point.Screen.At(11, 0))).RowAndCell()
	expectEq(t, cell.Codepoint(), 'A')
}

// A cell with only a background color has nothing else when the terminal
// makes it, but the page allows it a style, a hyperlink or a width. Reflow
// keeps them, cell by cell in a row with pins (row 0 has the viewport's) and in
// runs in one without.
func TestReflowKeepsWhatABackgroundCellHas(t *testing.T) {
	for _, y := range []int{0, 1} {
		for _, kind := range []string{"style", "hyperlink", "wide"} {
			t.Run(fmt.Sprintf("%d/%s", y, kind), func(t *testing.T) {
				reflowBackgroundCell(t, y, kind)
			})
		}
	}
}

func reflowBackgroundCell(t *testing.T, y int, kind string) {
	s := newList(t, Options{Cols: 4, Rows: 2})
	write(s, y, "ab")
	p := must(s.Pin(point.Screen.At(2, y)))
	pg := p.Node.Page()
	row, cell := p.RowAndCell()
	*cell = page.NewBgRGBCell(1, 2, 3)
	switch kind {
	case "style":
		id := noErr2(pg.Styles.Add(page.Style{Flags: page.Bold}))
		cell.SetStyleID(id)
		row.SetStyled(true)
	case "hyperlink":
		id := noErr2(pg.InsertHyperlink(page.Hyperlink{Implicit: 1, URI: "u"}))
		noErr(t, pg.SetHyperlink(row, 2, id))
	case "wide":
		cell.SetWide(page.WideChar)
		_, tail := must(s.Pin(point.Screen.At(3, y))).RowAndCell()
		*tail = page.NewBgRGBCell(1, 2, 3)
		tail.SetWide(page.SpacerTail)
	}
	pg.AssertIntegrity()

	// At 3 columns a wide cell at x 2 goes to the next row.
	at := point.Screen.At(2, y)
	if kind == "wide" {
		s.Resize(Resize{Cols: 3})
		at = point.Screen.At(0, y+1)
		expectEq(t, must(s.GetCell(point.Screen.At(2, y))).Cell.Wide(), page.SpacerHead)
		expectEq(t, must(s.GetCell(point.Screen.At(1, y+1))).Cell.Wide(), page.SpacerTail)
	} else {
		s.Resize(Resize{Cols: 6})
	}
	s.AssertIntegrity()
	p = must(s.Pin(at))
	c := *p.Cell()
	expectEq(t, c.ContentTag(), page.ContentBgRGB)
	r, g, b := c.BgRGB()
	expectEq(t, [3]uint8{r, g, b}, [3]uint8{1, 2, 3})
	switch kind {
	case "style":
		expectEq(t, p.Style(c), page.Style{Flags: page.Bold})
	case "hyperlink":
		id := must(p.Node.Page().LookupHyperlink(p.Row(), p.X))
		expectEq(t, p.Node.Page().Hyperlink(id).URI, "u")
	case "wide":
		expectEq(t, c.Wide(), page.WideChar)
	}
}
