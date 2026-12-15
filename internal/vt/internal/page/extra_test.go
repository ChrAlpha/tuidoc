package page

import (
	"fmt"
	"math"
	"math/rand/v2"
	"testing"

	"github.com/ChrAlpha/tuidoc/internal/vt/internal/color"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/sgr"
)

// The tests in this file are not from Ghostty. They cover behavior of the
// source that its own tests of these files do not.

func panics(t *testing.T, f func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Error("did not panic")
		}
	}()
	f()
}

// The fields of cells and rows have fixed bits.
func TestCellBits(t *testing.T) {
	var c Cell
	set := func(f func(), want uint64) {
		t.Helper()
		c = 0
		f()
		eq(t, uint64(c), want)
	}
	set(func() { c.SetContentTag(ContentBgRGB) }, 3)
	set(func() { c = NewCell(0x1FFFFF) }, 0x1FFFFF<<2)
	set(func() { c = NewBgPaletteCell(0xAB) }, 2|0xAB<<2)
	set(func() { c = NewBgRGBCell(1, 2, 3) }, 3|1<<2|2<<10|3<<18)
	set(func() { c.SetStyleID(0xFFFF) }, 0xFFFF<<26)
	set(func() { c.SetWide(SpacerHead) }, 3<<42)
	set(func() { c.SetProtected(true) }, 1<<44)
	set(func() { c.SetHyperlink(true) }, 1<<45)
	set(func() { c.SetSemanticContent(SemanticPromptContent) }, 2<<46)

	// Each setter only changes its own bits.
	c = ^Cell(0)
	c.SetContentTag(0)
	c.SetStyleID(0)
	c.SetWide(0)
	c.SetProtected(false)
	c.SetHyperlink(false)
	c.SetSemanticContent(0)
	eq(t, uint64(c), 0xFFFF<<48|(1<<24-1)<<2)
	c.SetCodepoint('A')
	eq(t, uint64(c), 0xFFFF<<48|'A'<<2)

	r, g, b := NewBgRGBCell(1, 2, 3).BgRGB()
	slicesEq(t, []uint8{r, g, b}, 1, 2, 3)
	eq(t, NewBgPaletteCell(9).BgPalette(), 9)
	eq(t, NewBgPaletteCell(9).Codepoint(), 0)
	wide := NewCell('A')
	wide.SetWide(WideChar)
	eq(t, wide.GridWidth(), 2)
	eq(t, NewCell('A').GridWidth(), 1)

	// A background color is not empty but blank, a spacer is neither.
	eq(t, NewBgPaletteCell(0).IsEmpty(), false)
	eq(t, NewBgPaletteCell(0).IsBlank(), true)
	var spacer Cell
	spacer.SetWide(SpacerTail)
	eq(t, spacer.IsEmpty(), false)
	eq(t, spacer.IsBlank(), false)
	eq(t, IsEmptyAll([]Cell{spacer}), false)
	eq(t, IsEmptyAll([]Cell{0, 0, 0, 0, 0, 0, 0, spacer}), false)
	eq(t, HasTextAny([]Cell{NewBgPaletteCell(1), 0, 0, 0, 0, 0, 0, 0}), false)
}

func TestRowBits(t *testing.T) {
	var r Row
	for _, c := range []struct {
		set  func(bool)
		want uint64
	}{
		{r.SetWrap, 1 << 32},
		{r.SetWrapContinuation, 1 << 33},
		{r.SetGrapheme, 1 << 34},
		{r.SetStyled, 1 << 35},
		{r.SetHyperlink, 1 << 36},
		{r.SetKittyVirtualPlaceholder, 1 << 39},
		{r.SetDirty, 1 << 40},
		{r.SetBlank, 1 << 41},
	} {
		r = 7
		c.set(true)
		eq(t, uint64(r), c.want|7)
		c.set(false)
		eq(t, r, 7)
	}
	r = 7
	r.SetSemanticPrompt(PromptContinuation)
	eq(t, uint64(r), 2<<37|7)
	r.MarkCleared()
	eq(t, uint64(r), 2<<37|1<<40|1<<41|7)
	r.MarkWritten()
	eq(t, uint64(r), 2<<37|1<<40|7)
	r.SetWrap(true)
	r.Reset()
	eq(t, uint64(r), 1<<40|7)
	r.SetStyled(true)
	panics(t, func() { r.Reset() })
}

// The sizes of the source on Linux, worked out from the types.
func TestLayoutSizes(t *testing.T) {
	// 128 buckets of 2 bytes and 104 items of 32 bytes.
	eq(t, styleSetTypes.layout(128), setLayout{cap: 104, tableCap: 128, totalSize: 256 + 104*32})
	// The items of 48 bytes are aligned to 8.
	eq(t, hyperlinkSetTypes.layout(4), setLayout{cap: 3, tableCap: 4, totalSize: 8 + 3*48})
	eq(t, hyperlinkSetTypes.layout(2), setLayout{cap: 1, tableCap: 2, totalSize: 8 + 48})
	eq(t, styleSetTypes.layout(3), setLayout{cap: 3, tableCap: 4, totalSize: 16 + 3*32})
	panics(t, func() { styleSetTypes.layout(1<<16 + 1) })

	eq(t, layoutBitmap(8192, 16), bitmapLayout{totalSize: 64 + 8192, bitmapCount: 8, chunksStart: 64})
	// A header of 4 bytes, 512 slots, keys of 4 bytes, and values of 16 bytes
	// aligned to 8.
	eq(t, graphemeMapTypes.layoutForSize(512).totalSize, 4+512+2048+4+8192)
	eq(t, hyperlinkMapTypes.layoutForSize(64).totalSize, 4+128+512+256)
	eq(t, graphemeMapTypes.layoutForSize(1<<31+1).capacity, 1<<31)

	// 17 bytes need 2 chunks, and so a map with 2 entries.
	c := NewCapacity(1, 1)
	c.GraphemeBytes = 17
	eq(t, newMetaLayout(c).graphemeMap.capacity, 2)
	c.GraphemeBytes = 48
	eq(t, newMetaLayout(c).graphemeMap.capacity, 4)

	// The page of the source that is not a test: rows of 1720 bytes, aligned
	// to 1792, 369800 bytes of cells, and the metadata.
	std := StdCapacity
	std.GraphemeBytes = 8192
	l := NewLayout(std)
	eq(t, l.RowsSize, 1720)
	eq(t, l.CellsStart, 1792)
	eq(t, l.CellsSize, 369800)
	meta := 3584 + 8256 // styles and graphemes
	meta += 4 + 512 + 2048 + 4 + 8192
	meta += 8 + 2048 // strings
	meta += 8 + 3*48 // hyperlink set
	meta += 900      // hyperlink map
	eq(t, l.meta.totalSize, meta)
	eq(t, l.TotalSize, alignForward(alignForward(1792+369800, 16)+meta, 4096))
	eq(t, New(std).TotalSize(), l.TotalSize)
}

// There is no room for a column if only the rows fit.
func TestMaxColsNone(t *testing.T) {
	// The metadata fills the page up to exactly the region of one row.
	exact := false
	for n := range uint32(1024) {
		c := Capacity{Cols: 0, Rows: 1, StringBytes: n * 2048}
		cols, fits := c.MaxCols()
		available := c.availableBytesForGrid()
		exact = exact || available == 128
		eq(t, fits, available > 128)
		if fits {
			eq(t, int(cols), (available-128)/8)
		}
	}
	ok(t, exact)
}

func TestFitRowsNotOne(t *testing.T) {
	// 3 rows of 8 cells: 24 bytes of rows, padded to 128, and 192 of cells.
	c := Capacity{Cols: 8, Rows: 1}
	_, fits := c.FitRows(128 + 64 - 1)
	eq(t, fits, false)
	f, fits := c.FitRows(4096)
	eq(t, fits, true)
	eq(t, NewLayout(f).TotalSize, 4096)
}

// The source reads past the bitmap if the last word is free and more is
// needed, see docs/port.md.
func TestFindFreeChunksPastEnd(t *testing.T) {
	for _, c := range []struct {
		bitmaps []uint64
		n       int
	}{
		{[]uint64{0}, 65},
		{[]uint64{0}, 128},
		{[]uint64{0, 0}, 129},
		{[]uint64{0xFF, 0}, 121},
		{[]uint64{0, 1 << 62}, 65 + 64},
	} {
		_, found := findFreeChunks(c.bitmaps, c.n)
		eq(t, found, false)
	}

	p := newPage(10, 10)
	uri := make([]byte, stringBytesDefault+1)
	_, err := p.InsertHyperlink(Hyperlink{URI: string(uri)})
	isErr(t, err, ErrStringAllocOutOfMemory)
}

func TestFindFreeChunksLargeRetries(t *testing.T) {
	// The first word that is free is followed by one that is not.
	findEq(t, []uint64{0, 1, 0, 0, 0}, 130, 65, 0, ^uint64(0), ^uint64(0), 0x7, 0)
	// The last word does not have enough.
	findEq(t, []uint64{0, 1 << 3, 0, 0}, 70, 68, 0, ^uint64(0)&^7, 0x3FF, 0)
	findEq(t, []uint64{0, 2, 0, 0, 0}, 190, 66, 0, ^uint64(0)&^1, ^uint64(0), ^uint64(0), 0)
}

// Allocations compared with a simple model.
func TestBitmapModel(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for range 30 {
		words := 1 + r.IntN(6)
		a := testBitmap[byte](words*64, 1, 1)
		used := make([]bool, words*64)
		var spans []span
		for range 400 {
			if r.IntN(3) == 0 && len(spans) > 0 {
				i := r.IntN(len(spans))
				s := spans[i]
				a.free(s)
				for j := s.off; j < s.off+s.n; j++ {
					used[j] = false
				}
				spans = append(spans[:i], spans[i+1:]...)
			} else {
				n := 1 + r.IntN([]int{4, 64, 200}[r.IntN(3)])
				// The first free span. Small ones do not cross words.
				want := -1
				for i := 0; i+n <= len(used) && want < 0; i++ {
					if n <= 64 && i/64 != (i+n-1)/64 {
						continue
					}
					want = i
					for _, u := range used[i : i+n] {
						if u {
							want = -1
							break
						}
					}
				}
				s, found := a.alloc(n)
				eq(t, found, want >= 0)
				if !found {
					continue
				}
				eq(t, int(s.off), want)
				for j := range n {
					used[want+j] = true
				}
				spans = append(spans, s)
			}
			count := 0
			for i, u := range used {
				eq(t, a.bitmap[i/64]>>(i%64)&1 == 1, u)
				if u {
					count++
				}
			}
			eq(t, a.used(), count)
		}
	}
}

// Values that collide and end up at the home slot of another entry.
func TestMapModelCollisions(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	for _, hash := range []func(uint32) uint64{
		func(k uint32) uint64 { return uint64(k) },
		func(k uint32) uint64 { return uint64(k / 3) },
		func(k uint32) uint64 { return uint64(k%3 + 14) },
		func(k uint32) uint64 { return 0 },
	} {
		m := testMap(16)
		m.hashFunc = hash
		model := map[uint32]uint32{}
		for range 5000 {
			k := r.Uint32N(24)
			if r.IntN(2) == 0 {
				v := r.Uint32()
				_, exists := model[k]
				if put := m.put(k, v); put {
					model[k] = v
				} else {
					ok(t, !exists && len(model) == 16)
				}
			} else {
				_, exists := model[k]
				eq(t, m.remove(k), exists)
				delete(model, k)
			}
			eq(t, int(m.count()), len(model))
			for k := range uint32(24) {
				v, exists := model[k]
				if exists {
					mapEq(t, m, k, v)
				} else {
					mapMissing(t, m, k)
				}
			}
			canonical(t, m)
		}
	}
}

func TestMapPutNewPanics(t *testing.T) {
	m := testMap(2)
	ok(t, m.putNew(1, 1))
	panics(t, func() { m.putNew(1, 2) })
	ok(t, m.putNew(2, 2))
	ok(t, !m.putNew(3, 3))
	panics(t, func() { m.putNewAssumeCapacity(3, 3) })
	panics(t, func() { m.putNew(1, 2) })

	// A full map finds existing keys.
	v, found := m.getOrPut(1)
	ok(t, found)
	eq(t, *v, 1)
	v, found = m.getOrPut(3)
	ok(t, !found && v == nil)
}

// modelContext hashes badly and counts deletions.
type modelContext struct {
	bits    uint32
	deletes map[uint32]int
}

func (c modelContext) hash(v uint32) uint64 { return uint64(v & c.bits) }
func (modelContext) eql(a, b uint32) bool   { return a == b }
func (c modelContext) deleted(v uint32)     { c.deletes[v]++ }

// integrity is the check that the source has disabled, because it is slow.
func integrity(t *testing.T, s *Set[uint32, uint16, modelContext], ctx modelContext) {
	t.Helper()
	var stats [32]uint16
	longest := uint16(0)
	for b, id := range s.table {
		if id == 0 {
			continue
		}
		item := s.items[id]
		eq(t, int(item.bucket), b)
		eq(t, (ctx.hash(item.value)+uint64(item.psl))&s.mask(), uint64(b))
		stats[item.psl]++
		longest = max(longest, item.psl)
	}
	eq(t, s.pslStats, stats)
	eq(t, s.maxPSL, longest)
	living := 0
	for id := uint16(1); id < s.nextID; id++ {
		if s.items[id].ref > 0 {
			living++
			eq(t, s.table[s.items[id].bucket], id)
		}
	}
	eq(t, s.living, living)
}

func TestSetModel(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 6))
	for _, bits := range []uint32{^uint32(0), 7, 3, 1, 0} {
		for _, capacity := range []int{3, 8, 16, 64} {
			s := newSet[uint32, uint16, modelContext](styleSetTypes.layout(capacity))
			ctx := modelContext{bits, map[uint32]int{}}
			type entry struct {
				id   uint16
				refs int
			}
			model := map[uint32]*entry{}
			adds := map[uint32]int{}
			dead := map[uint32]int{}
			values := uint32(capacity * 2)
			for range 3000 {
				v := r.Uint32N(values)
				e := model[v]
				switch r.IntN(4) {
				case 0, 1:
					var id uint16
					var err error
					if r.IntN(3) == 0 {
						want := uint16(r.IntN(s.layout.cap-1) + 1)
						taken := s.items[want].ref > 0 || want >= s.nextID
						id, err = s.addWithID(v, want, ctx)
						if err == nil && e == nil && !taken && id > want {
							t.Fatalf("got ID %d instead of %d", id, want)
						}
					} else {
						id, err = s.add(v, ctx)
					}
					if err != nil {
						isErr(t, err, ErrOutOfMemory)
						ok(t, e == nil)
						break
					}
					adds[v]++
					if e != nil {
						eq(t, id, e.id)
						e.refs++
						break
					}
					for _, o := range model {
						ok(t, o.id != id)
					}
					model[v] = &entry{id, 1}
				case 2:
					if e != nil {
						s.UseMultiple(e.id, 2)
						e.refs += 2
					}
				case 3:
					if e == nil {
						break
					}
					n := 1 + r.IntN(e.refs)
					s.ReleaseMultiple(e.id, uint16(n))
					if e.refs -= n; e.refs == 0 {
						delete(model, v)
						dead[v]++
					}
				}
				eq(t, s.Count(), len(model))
				integrity(t, &s, ctx)
				for v := range values {
					e := model[v]
					if e == nil {
						eq(t, s.lookup(v, ctx), 0)
						continue
					}
					eq(t, s.lookup(v, ctx), e.id)
					eq(t, int(s.RefCount(e.id)), e.refs)
					eq(t, *s.Get(e.id), v)
				}
			}

			// Every value that was passed is in the table or was deleted once.
			inTable := map[uint32]int{}
			for _, id := range s.table {
				if id != 0 {
					inTable[s.items[id].value]++
				}
			}
			for v := range values {
				eq(t, ctx.deletes[v]+inTable[v], adds[v])
			}
		}
	}
}

// A set claims to be full when a probe sequence gets too long.
func TestSetLongProbe(t *testing.T) {
	s := newSet[uint32, uint16, modelContext](styleSetTypes.layout(128))
	ctx := modelContext{0, map[uint32]int{}}
	for v := range uint32(32) {
		_, err := s.add(v, ctx)
		noErr(t, err)
	}
	_, err := s.add(32, ctx)
	isErr(t, err, ErrOutOfMemory)
	id, err := s.add(31, ctx)
	noErr(t, err)
	s.Release(5)
	_, err = s.addWithID(40, 5, ctx)
	isErr(t, err, ErrOutOfMemory)
	s.ReleaseMultiple(id, 2)
	_, err = s.add(33, ctx)
	noErr(t, err)
}

// With equal lengths, items with more references come first.
func TestSetOrder(t *testing.T) {
	s := newSet[uint32, uint16, modelContext](styleSetTypes.layout(8))
	ctx := modelContext{7, map[uint32]int{}}
	add := func(v uint32) uint16 {
		id, err := s.add(v, ctx)
		noErr(t, err)
		return id
	}
	a := add(0)
	b := add(1)
	s.UseMultiple(b, 4)
	c := add(9)
	slicesEq(t, s.table[:4], a, b, c, 0)

	// 8 takes the bucket of b, which is then at the same length as c and has
	// more references.
	d := add(8)
	slicesEq(t, s.table[:4], a, d, b, c)
}

// References do not wrap.
func TestSetRefOverflow(t *testing.T) {
	s := newStyleSet(16)
	id := must[StyleID](t)(s.Add(Style{Flags: Bold}))
	s.UseMultiple(id, math.MaxUint16-1)
	panics(t, func() { s.Use(id) })
	panics(t, func() { s.Add(Style{Flags: Bold}) })
	panics(t, func() { s.AddWithID(Style{Flags: Bold}, id) })
	s.ReleaseMultiple(id, math.MaxUint16)
	eq(t, s.Count(), 0)
	panics(t, func() { s.Release(id) })
	panics(t, func() { s.Use(id) })
	panics(t, func() { s.Get(id) })
	panics(t, func() { s.ReleaseMultiple(id, 0) })
}

func TestStyleAttributes(t *testing.T) {
	s := Style{}
	apply := func(a sgr.Attribute, want Style) {
		t.Helper()
		s = s.WithAttribute(a)
		eq(t, s, want)
	}
	kind := func(k sgr.Kind) sgr.Attribute { return sgr.Attribute{Kind: k} }
	for _, c := range []struct {
		set, reset sgr.Kind
		flag       StyleFlags
	}{
		{sgr.Bold, sgr.ResetBold, Bold},
		{sgr.Faint, sgr.ResetBold, Faint},
		{sgr.Italic, sgr.ResetItalic, Italic},
		{sgr.Overline, sgr.ResetOverline, Overline},
		{sgr.Blink, sgr.ResetBlink, Blink},
		{sgr.Inverse, sgr.ResetInverse, Inverse},
		{sgr.Invisible, sgr.ResetInvisible, Invisible},
		{sgr.Strikethrough, sgr.ResetStrikethrough, Strikethrough},
	} {
		apply(kind(c.set), Style{Flags: c.flag})
		apply(kind(c.reset), Style{})
	}
	for u := sgr.UnderlineDashed; ; u-- {
		apply(sgr.Attribute{Kind: sgr.Underline, Underline: u}, Style{Flags: UnderlineFlags(u)})
		eq(t, s.Flags.Underline(), u)
		if u == sgr.UnderlineNone {
			break
		}
	}
	red := color.RGB{R: 255}
	for _, c := range []struct {
		rgb, idx, reset sgr.Kind
		style           func(Color) Style
	}{
		{sgr.DirectColorFg, sgr.Fg256, sgr.ResetFg, func(c Color) Style { return Style{Fg: c} }},
		{sgr.DirectColorFg, sgr.BrightFg8, sgr.ResetFg, func(c Color) Style { return Style{Fg: c} }},
		{sgr.DirectColorFg, sgr.Fg8, sgr.ResetFg, func(c Color) Style { return Style{Fg: c} }},
		{sgr.DirectColorBg, sgr.Bg256, sgr.ResetBg, func(c Color) Style { return Style{Bg: c} }},
		{sgr.DirectColorBg, sgr.BrightBg8, sgr.ResetBg, func(c Color) Style { return Style{Bg: c} }},
		{sgr.DirectColorBg, sgr.Bg8, sgr.ResetBg, func(c Color) Style { return Style{Bg: c} }},
		{sgr.UnderlineColor, sgr.UnderlineColor256, sgr.ResetUnderlineColor, func(c Color) Style { return Style{Underline: c} }},
	} {
		apply(sgr.Attribute{Kind: c.rgb, RGB: red}, c.style(RGBColor(red)))
		apply(sgr.Attribute{Kind: c.idx, Index: 9}, c.style(PaletteColor(9)))
		apply(kind(sgr.Unknown), c.style(PaletteColor(9)))
		apply(kind(c.reset), Style{})
	}
	s.Flags = Bold
	apply(kind(sgr.Unset), Style{})
	ok(t, s.IsDefault())
}

func TestStyleColors(t *testing.T) {
	p := color.Default
	white, red, blue := color.RGB{R: 255, G: 255, B: 255}, color.RGB{R: 255}, color.RGB{B: 255}
	fg := func(s Style, bold BoldKind) color.RGB {
		return s.FgColor(FgOptions{Default: white, Palette: p, Bold: bold, BoldRGB: blue})
	}
	for _, c := range []struct {
		style Color
		// Without bold, and bold with each kind.
		plain, def, col, bright color.RGB
	}{
		{0, white, white, blue, white},
		{PaletteColor(1), p[1], p[1], p[9], p[9]},
		{PaletteColor(7), p[7], p[7], p[15], p[15]},
		{PaletteColor(8), p[8], p[8], p[8], p[8]},
		{RGBColor(red), red, red, red, red},
		{RGBColor(white), white, white, blue, white},
	} {
		s := Style{Fg: c.style}
		eq(t, fg(s, BoldColor), c.plain)
		eq(t, fg(s, BoldBright), c.plain)
		s.Flags = Bold
		eq(t, fg(s, BoldDefault), c.def)
		eq(t, fg(s, BoldColor), c.col)
		eq(t, fg(s, BoldBright), c.bright)
	}

	bg := func(s Style, c Cell, want color.RGB, wantOK bool) {
		t.Helper()
		got, found := s.BgColor(c, p)
		eq(t, got, want)
		eq(t, found, wantOK)
	}
	bg(Style{}, 0, color.RGB{}, false)
	bg(Style{Bg: PaletteColor(2)}, 0, p[2], true)
	bg(Style{Bg: RGBColor(red)}, NewCell('A'), red, true)
	bg(Style{Bg: RGBColor(red)}, NewBgPaletteCell(3), p[3], true)
	bg(Style{}, NewBgRGBCell(0, 0, 255), blue, true)

	u, found := Style{Underline: PaletteColor(4)}.UnderlineColor(p)
	ok(t, found)
	eq(t, u, p[4])
	_, found = Style{}.UnderlineColor(p)
	ok(t, !found)

	c, found := Style{Bg: PaletteColor(5)}.BgCell()
	ok(t, found)
	eq(t, c, NewBgPaletteCell(5))
	c, found = Style{Bg: RGBColor(blue)}.BgCell()
	ok(t, found)
	eq(t, c, NewBgRGBCell(0, 0, 255))
	_, found = Style{}.BgCell()
	ok(t, !found)
}

// Hyperlinks are the same if the ID and the URI are, and strings are freed.
func TestHyperlinkIdentity(t *testing.T) {
	p := New(linkCapacity(10, 10))
	links := []Hyperlink{
		implicit(1, "a"),
		implicit(2, "a"),
		implicit(1, "b"),
		{Explicit: true, ID: "1", URI: "a"},
		{Explicit: true, ID: "2", URI: "a"},
		{Explicit: true, ID: "1", URI: "ab"},
	}
	var ids []HyperlinkID
	for _, l := range links {
		ids = append(ids, insert(t, p, l))
	}
	used := p.strings.used()
	for i, l := range links {
		eq(t, insert(t, p, l), ids[i])
		eq(t, p.Hyperlink(ids[i]), l)
		eq(t, p.Hyperlinks.RefCount(ids[i]), 2)
		for j := range i {
			ok(t, ids[i] != ids[j])
		}
	}
	eq(t, p.strings.used(), used)

	// In another page, whose strings are at other places.
	q := New(linkCapacity(10, 10))
	insert(t, q, Hyperlink{Explicit: true, ID: "other", URI: "other"})
	for i := range links {
		x := i
		put(p, x, 0, 'A')
		noErr(t, p.SetHyperlink(p.Row(0), x, ids[i]))
	}
	for range 2 {
		noErr(t, q.CloneRowFrom(p, q.Row(0), p.Row(0)))
		eq(t, q.Hyperlinks.Count(), len(links)+1)
		for x, l := range links {
			id, found := q.LookupHyperlink(q.Row(0), x)
			ok(t, found)
			eq(t, q.Hyperlink(id), l)
			eq(t, q.Hyperlinks.RefCount(id), 1)
		}
	}
	_, found := q.LookupHyperlink(q.Row(1), 0)
	ok(t, !found)
}

// Errors leave no memory behind.
func TestErrorsFree(t *testing.T) {
	c := linkCapacity(10, 10)
	c.StringBytes = 64 * 32
	p := New(c)

	// No room for the ID.
	long := string(make([]byte, 40*32))
	_, err := p.InsertHyperlink(Hyperlink{Explicit: true, ID: long, URI: long})
	isErr(t, err, ErrStringAllocOutOfMemory)
	eq(t, p.strings.used(), 0)

	// No room in the set.
	c.HyperlinkBytes = 2 * hyperlinkItemSize
	p = New(c)
	_, err = p.InsertHyperlink(Hyperlink{Explicit: true, ID: "a", URI: "b"})
	isErr(t, err, ErrHyperlinkSetOutOfMemory)
	eq(t, p.strings.used(), 0)

	// The same for copies of another page.
	src := New(linkCapacity(10, 10))
	put(src, 0, 0, 'A')
	addLink(t, src, 0, 0, Hyperlink{Explicit: true, ID: "a", URI: "b"})
	isErr(t, p.CloneFrom(src, 0, 1), ErrHyperlinkSetOutOfMemory)
	noErr(t, p.VerifyIntegrity())
	_, cell := p.RowAndCell(0, 0)
	eq(t, *cell, NewCell('A'))

	c = linkCapacity(10, 10)
	c.HyperlinkCells = 0
	p = New(c)
	isErr(t, p.CloneFrom(src, 0, 1), ErrHyperlinkMapOutOfMemory)
	eq(t, p.Hyperlinks.Count(), 0)
	eq(t, p.strings.used(), 0)
	row, _ := p.RowAndCell(0, 0)
	isErr(t, p.SetHyperlink(row, 0, 1), ErrHyperlinkMapOutOfMemory)

	// The URI fits but the ID does not.
	src = New(linkCapacity(10, 10))
	put(src, 0, 0, 'A')
	addLink(t, src, 0, 0, Hyperlink{Explicit: true, ID: long[:30*32], URI: "b"})
	c = linkCapacity(10, 10)
	p = New(c)
	addLink(t, p, 1, 0, implicit(1, long))
	used := p.strings.used()
	isErr(t, p.ClonePartialRowFrom(src, p.Row(1), src.Row(0), 0, 1), ErrStringAllocOutOfMemory)
	eq(t, p.strings.used(), used)

	// Styles.
	src = newPage(10, 10)
	put(src, 0, 0, 'A')
	setStyle(t, src, 0, 0, Style{Flags: Bold})
	c = NewCapacity(10, 10)
	c.Styles = 0
	p = New(c)
	isErr(t, p.CloneFrom(src, 0, 1), ErrStyleSetOutOfMemory)
	noErr(t, p.VerifyIntegrity())

	// The map is full but the allocator is not. The rounding of the map and
	// the bitmap differ: 17 bytes are a map of 2 and 64 chunks.
	c = NewCapacity(10, 10)
	c.GraphemeBytes = 17
	p = New(c)
	eq(t, p.GraphemeCapacity(), 2)
	for x := range 3 {
		put(p, x, 0, 'A')
	}
	appendGrapheme(t, p, 0, 0, 1)
	appendGrapheme(t, p, 1, 0, 1)
	used = p.graphemes.used()
	isErr(t, p.AppendGrapheme(p.Row(0), 2, 1), ErrOutOfMemory)
	eq(t, p.graphemes.used(), used)
	isErr(t, p.SetGraphemes(p.Row(0), 2, []uint32{1}), ErrGraphemeMapOutOfMemory)
	eq(t, p.graphemes.used(), used)
	ok(t, !hasGrapheme(p, 2, 0))
}

func TestGraphemeAllocFull(t *testing.T) {
	c := NewCapacity(80, 1)
	c.GraphemeBytes = 64 * graphemeChunk
	p := New(c)
	row := p.Row(0)
	for x := range 32 {
		put(p, x, 0, 'A')
		noErr(t, p.SetGraphemes(row, x, sequence(1, 8)))
	}
	put(p, 40, 0, 'A')
	isErr(t, p.SetGraphemes(row, 40, sequence(1, 1)), ErrGraphemeAllocOutOfMemory)
	isErr(t, p.AppendGrapheme(row, 40, 1), ErrOutOfMemory)
	isErr(t, p.AppendGrapheme(row, 0, 1), ErrOutOfMemory)
	slicesEq(t, p.LookupGrapheme(row, 0), sequence(1, 8)...)
	noErr(t, p.VerifyIntegrity())
	p.ClearGrapheme(row, 31)
	appendGrapheme(t, p, 40, 0, 1)
}

// A grapheme frees its old chunks when it grows, and stops at the limit.
func TestAppendGraphemeFrees(t *testing.T) {
	p := newPage(10, 10)
	put(p, 0, 0, 'A')
	appendGrapheme(t, p, 0, 0, sequence(1, 64)...)
	eq(t, p.graphemes.used(), 64)
	eq(t, p.graphemeMap.get(0).n, 64)
	appendGrapheme(t, p, 0, 0, 99)
	eq(t, p.graphemes.used(), 64)
	slicesEq(t, p.LookupGrapheme(p.Row(0), 0), sequence(1, 64)...)
	p.ClearCells(p.Row(0), 0, 1, 0)
	eq(t, p.graphemes.used(), 0)
}

// Growing columns removes a spacer head, which would not be at the end.
func TestCloneSpacerHead(t *testing.T) {
	src, dst := newPage(5, 1), newPage(8, 1)
	row, cell := src.RowAndCell(4, 0)
	row.SetWrap(true)
	cell.SetWide(SpacerHead)
	noErr(t, dst.CloneFrom(src, 0, 1))
	_, cell = dst.RowAndCell(4, 0)
	eq(t, cell.Wide(), Narrow)

	same := newPage(5, 1)
	noErr(t, same.CloneFrom(src, 0, 1))
	_, cell = same.RowAndCell(4, 0)
	eq(t, cell.Wide(), SpacerHead)
}

// A full row copies all metadata and a partial one keeps some.
func TestCloneRowMetadata(t *testing.T) {
	src, dst := newPage(10, 2), newPage(10, 2)
	s := src.Row(0)
	s.SetWrap(true)
	s.SetWrapContinuation(true)
	s.SetDirty(true)
	noErr(t, dst.ClonePartialRowFrom(src, dst.Row(0), s, 0, 9))
	d := dst.Row(0)
	eq(t, d.Wrap(), false)
	eq(t, d.WrapContinuation(), false)
	eq(t, d.Dirty(), true)
	eq(t, d.cells(), 0)

	// The dirty flag of the destination is kept.
	dst.Row(1).SetDirty(true)
	dst.Row(1).SetWrap(true)
	noErr(t, dst.ClonePartialRowFrom(src, dst.Row(1), src.Row(1), 0, 9))
	eq(t, dst.Row(1).Dirty(), true)
	eq(t, dst.Row(1).Wrap(), true)
	eq(t, dst.Row(1).cells(), 10)

	noErr(t, dst.CloneRowFrom(src, dst.Row(1), s))
	d = dst.Row(1)
	eq(t, *d, *s&^rowCellsMask|10)
}

// The flag is set for a placeholder in a row with managed memory, even if the
// source does not have it.
func TestClonePlaceholderFound(t *testing.T) {
	src, dst := newPage(10, 1), newPage(10, 1)
	put(src, 0, 0, KittyPlaceholder)
	put(src, 1, 0, 'A')
	setStyle(t, src, 1, 0, Style{Flags: Bold})
	noErr(t, dst.CloneFrom(src, 0, 1))
	ok(t, dst.Row(0).KittyVirtualPlaceholder())

	// Moving does the same.
	src.Row(0).SetKittyVirtualPlaceholder(true)
	m := newPage(10, 2)
	put(m, 0, 0, KittyPlaceholder)
	put(m, 1, 0, 'A')
	m.Row(0).SetKittyVirtualPlaceholder(true)
	m.MoveCells(m.Row(0), 1, m.Row(1), 1, 1)
	ok(t, !m.Row(1).KittyVirtualPlaceholder())
}

func TestClearCellsFlags(t *testing.T) {
	p := newPage(4, 2)
	row := p.Row(0)

	// The zero blank.
	p.ClearCells(row, 0, 4, 0)
	ok(t, row.Blank())
	p.ClearCells(row, 1, 2, NewBgPaletteCell(1))
	ok(t, !row.Blank())
	eq(t, *p.Cell(row, 1), NewBgPaletteCell(1))
	p.ClearCells(row, 1, 2, 0)
	ok(t, !row.Blank())
	p.ClearCells(row, 0, 4, 0)
	p.ClearCells(row, 0, 4, NewBgPaletteCell(1))
	ok(t, !row.Blank())
	p.ClearCells(row, 2, 2, 0)

	// A blank row is cleared with a color.
	p.ClearCells(row, 0, 4, 0)
	p.ClearCells(row, 0, 4, NewBgPaletteCell(2))
	for x := range 4 {
		eq(t, *p.Cell(row, x), NewBgPaletteCell(2))
	}

	// Clearing some cells updates the flags if they were the last.
	p.ClearCells(row, 0, 4, 0)
	for x := range 2 {
		put(p, x, 0, 'A')
		row.SetBlank(false)
		appendGrapheme(t, p, x, 0, 1)
		addLink(t, p, x, 0, implicit(1, "a"))
		setStyle(t, p, x, 0, Style{Flags: Bold})
	}
	p.ClearCells(row, 0, 1, 0)
	ok(t, row.Grapheme() && row.Hyperlink() && row.Styled())
	p.ClearCells(row, 1, 2, 0)
	ok(t, !row.Grapheme() && !row.Hyperlink())

	// The styled flag is only cleared by a clear that releases no style.
	ok(t, row.Styled())
	p.ClearCells(row, 1, 2, 0)
	ok(t, !row.Styled())
	setStyle(t, p, 3, 0, Style{Flags: Bold})
	p.ClearCells(row, 0, 1, 0)
	ok(t, row.Styled())

	panics(t, func() { p.ClearCells(row, 0, 5, 0) })
	panics(t, func() { p.ClearCells(row, 2, 1, 0) })
}

func TestMoveCellsFlags(t *testing.T) {
	p := New(linkCapacity(4, 2))
	src, dst := p.Row(0), p.Row(1)
	for x := range 4 {
		put(p, x, 0, 'A'+uint32(x))
		appendGrapheme(t, p, x, 0, uint32(x))
		addLink(t, p, x, 0, implicit(uint32(x), "a"))
		setStyle(t, p, x, 0, Style{Flags: Bold})
	}
	p.MoveCells(src, 0, dst, 1, 2)
	ok(t, src.Grapheme() && src.Hyperlink() && src.Styled())
	ok(t, dst.Grapheme() && dst.Hyperlink() && dst.Styled())
	for x := range 2 {
		eq(t, p.Cell(src, x).IsZero(), true)
		eq(t, p.Cell(dst, x+1).Codepoint(), 'A'+uint32(x))
		slicesEq(t, p.LookupGrapheme(dst, x+1), uint32(x))
		id, found := p.LookupHyperlink(dst, x+1)
		ok(t, found)
		eq(t, p.Hyperlink(id).Implicit, uint32(x))
	}
	p.MoveCells(dst, 0, src, 0, 4)
	ok(t, !dst.Grapheme() && !dst.Hyperlink() && !dst.Styled())
}

func TestSetHyperlinkReleases(t *testing.T) {
	p := New(linkCapacity(10, 1))
	row, cell := put(p, 0, 0, 'A')
	a := addLink(t, p, 0, 0, implicit(1, "a"))
	b := insert(t, p, implicit(2, "b"))
	noErr(t, p.SetHyperlink(row, 0, b))
	eq(t, p.Hyperlinks.RefCount(a), 0)
	eq(t, p.Hyperlinks.RefCount(b), 1)

	// The same one again, with the flag of the cell unset.
	SlowChecks = false
	cell.SetHyperlink(false)
	p.Hyperlinks.Use(b)
	noErr(t, p.SetHyperlink(row, 0, b))
	SlowChecks = true
	ok(t, cell.Hyperlink())
	eq(t, p.Hyperlinks.RefCount(b), 1)

	for x := 2; x < 6; x++ {
		p.Cell(row, x).SetHyperlink(true)
	}
	free := p.HyperlinkCellsFree()
	p.PauseIntegrityChecks(true)
	p.SetHyperlinkRun(row, 2, 6, b)
	p.PauseIntegrityChecks(false)
	noErr(t, p.VerifyIntegrity())
	eq(t, p.HyperlinkCellsFree(), free-4)
	eq(t, p.Hyperlinks.RefCount(b), 5)
	p.ClearHyperlink(row, 9) // has none
	eq(t, p.Hyperlinks.Count(), 1)
}

// Reinit is the same as a new page.
func TestReinit(t *testing.T) {
	p := randomPage(t, rand.New(rand.NewPCG(7, 8)), 300)
	p.Dirty = true
	p.Size.Rows = 2
	p.Reinit()
	n := New(p.Capacity())
	eq(t, p.Size, n.Size)
	eq(t, p.Dirty, false)
	eq(t, p.Usage(), n.Usage())
	slicesEq(t, p.rows, n.rows...)
	slicesEq(t, p.cells, n.cells...)
	noErr(t, p.VerifyIntegrity())
	eq(t, p.GraphemeCount(), 0)
	put(p, 0, 0, 'A')
	appendGrapheme(t, p, 0, 0, 1)
	eq(t, addLink(t, p, 0, 0, implicit(1, "a")), 1)
	setStyle(t, p, 0, 0, Style{Flags: Bold})
}

func TestIsDirty(t *testing.T) {
	p := newPage(2, 2)
	ok(t, !p.IsDirty())
	p.Row(1).SetDirty(true)
	ok(t, p.IsDirty())
	p.Size.Rows = 1
	ok(t, !p.IsDirty())
	p.Dirty = true
	ok(t, p.IsDirty())
}

func TestVerifyIntegrityErrors(t *testing.T) {
	SlowChecks = false
	defer func() { SlowChecks = true }()
	full := func() *Page {
		p := newPage(4, 2)
		put(p, 0, 0, 'A')
		appendGrapheme(t, p, 0, 0, 1)
		addLink(t, p, 0, 0, implicit(1, "a"))
		setStyle(t, p, 0, 0, Style{Flags: Bold})
		noErr(t, p.VerifyIntegrity())
		return p
	}
	for _, c := range []struct {
		change func(p *Page, row *Row, cell *Cell)
		want   error
	}{
		{func(_ *Page, r *Row, _ *Cell) { r.SetBlank(true) }, ErrBlankRowHasContent},
		{func(p *Page, _ *Row, _ *Cell) { p.Cell(p.Row(0), 1).SetContentTag(ContentGrapheme) }, ErrMissingGraphemeData},
		{func(_ *Page, _ *Row, c *Cell) { c.SetContentTag(ContentCodepoint) }, ErrUnmarkedGraphemeCell},
		{func(_ *Page, r *Row, _ *Cell) { r.SetGrapheme(false) }, ErrUnmarkedGraphemeRow},
		{func(_ *Page, r *Row, _ *Cell) { r.SetStyled(false) }, ErrUnmarkedStyleRow},
		{func(p *Page, _ *Row, _ *Cell) { p.Cell(p.Row(0), 1).SetHyperlink(true) }, ErrMissingHyperlinkData},
		{func(_ *Page, _ *Row, c *Cell) { c.SetHyperlink(false) }, ErrUnmarkedHyperlinkCell},
		{func(_ *Page, r *Row, _ *Cell) { r.SetHyperlink(false) }, ErrUnmarkedHyperlinkRow},
		{func(p *Page, _ *Row, _ *Cell) { p.Cell(p.Row(1), 0).SetWide(SpacerTail) }, ErrInvalidSpacerTailLocation},
		{func(p *Page, _ *Row, _ *Cell) { p.Cell(p.Row(1), 1).SetWide(SpacerTail) }, ErrInvalidSpacerTailLocation},
		{func(p *Page, _ *Row, _ *Cell) { p.Cell(p.Row(1), 1).SetWide(SpacerHead) }, ErrInvalidSpacerHeadLocation},
		{func(p *Page, _ *Row, _ *Cell) { p.Cell(p.Row(1), 3).SetWide(SpacerHead) }, ErrUnwrappedSpacerHead},
		{func(p *Page, _ *Row, _ *Cell) {
			p.Cell(p.Row(0), 1).SetHyperlink(true)
			p.hyperlinkMap.put(1, 1)
		}, ErrMismatchedHyperlinkRef},
	} {
		p := full()
		row, cell := p.RowAndCell(0, 0)
		c.change(p, row, cell)
		isErr(t, p.VerifyIntegrity(), c.want)
		p.PauseIntegrityChecks(true)
		noErr(t, p.VerifyIntegrity())
		p.PauseIntegrityChecks(false)
	}

	p := full()
	p.Cell(p.Row(1), 0).SetWide(WideChar)
	p.Cell(p.Row(1), 1).SetWide(SpacerTail)
	p.Cell(p.Row(1), 3).SetWide(SpacerHead)
	p.Row(1).SetWrap(true)
	noErr(t, p.VerifyIntegrity())
}

// modelCell is what a cell should contain.
type modelCell struct {
	cell  Cell // without the IDs and flags of managed memory
	style Style
	link  Hyperlink
	cps   string
}

type model struct {
	*testing.T
	p     *Page
	cells [][]modelCell
}

func newModel(t *testing.T, cols, rows uint16) *model {
	c := NewCapacity(cols, rows)
	c.Styles = 64
	c.HyperlinkBytes = 64 * hyperlinkItemSize
	c.HyperlinkCells = 256
	c.StringBytes = 64 * 64
	c.GraphemeBytes = 256 * 16
	m := &model{T: t, p: New(c)}
	for range rows {
		m.cells = append(m.cells, make([]modelCell, cols))
	}
	return m
}

// check compares the page with the model, including exact reference counts and
// memory.
func (m *model) check() {
	t, p := m.T, m.p
	t.Helper()
	noErr(t, p.VerifyIntegrity())
	styles := map[StyleID]int{}
	links := map[HyperlinkID]int{}
	graphemes, chunks := 0, 0
	for y, cells := range m.cells {
		row := p.Row(y)
		for x, want := range cells {
			cell := *p.Cell(row, x)
			var got modelCell
			if id := cell.StyleID(); id != 0 {
				styles[id]++
				got.style = *p.Styles.Get(id)
			}
			if cell.Hyperlink() {
				id, _ := p.LookupHyperlink(row, x)
				links[id]++
				got.link = p.Hyperlink(id)
			}
			if cell.HasGrapheme() {
				cps := p.LookupGrapheme(row, x)
				for _, cp := range cps {
					got.cps += string(rune(cp))
				}
				graphemes++
				chunks += (len(cps) + 3) / 4
				cell.SetContentTag(ContentCodepoint)
			}
			cell.SetStyleID(0)
			cell.SetHyperlink(false)
			got.cell = cell
			if got != want {
				t.Fatalf("cell %d,%d: got %+v, want %+v", x, y, got, want)
			}
		}
	}
	eq(t, p.GraphemeCount(), graphemes)
	eq(t, p.graphemes.usedChunks(), chunks)
	eq(t, p.Styles.Count(), len(styles))
	for id, n := range styles {
		eq(t, int(p.Styles.RefCount(id)), n)
	}
	total := 0
	eq(t, p.Hyperlinks.Count(), len(links))
	for id, n := range links {
		eq(t, int(p.Hyperlinks.RefCount(id)), n)
		total += n
	}
	eq(t, p.HyperlinkCount(), total)

	// The strings of all items in the table, dead or alive.
	strings := 0
	for _, id := range p.Hyperlinks.table {
		if id == 0 {
			continue
		}
		e := p.Hyperlinks.items[id].value
		strings += divCeil(int(e.uri.n), stringChunk)
		if e.explicit {
			strings += divCeil(int(e.id.n), stringChunk)
		}
	}
	eq(t, p.strings.usedChunks(), strings)
}

func (m *model) write(r *rand.Rand, x, y int) {
	t, p := m.T, m.p
	row := p.Row(y)
	p.ClearCells(row, x, x+1, 0)
	cell := p.Cell(row, x)
	*cell = NewCell('a' + r.Uint32N(26))
	row.MarkWritten()
	w := modelCell{cell: *cell}
	if r.IntN(2) == 0 {
		w.style = Style{Fg: PaletteColor(uint8(r.IntN(6)))}
		id := must[StyleID](t)(p.Styles.Add(w.style))
		cell.SetStyleID(id)
		row.SetStyled(true)
	}
	if r.IntN(3) == 0 {
		w.link = Hyperlink{URI: "https://example.com/" + string(make([]byte, r.IntN(3)*20))}
		if r.IntN(2) == 0 {
			w.link.Explicit = true
			w.link.ID = string(rune('a' + r.IntN(3)))
		} else {
			w.link.Implicit = r.Uint32N(3)
		}
		id, err := p.InsertHyperlink(w.link)
		if err == nil {
			err = p.SetHyperlink(row, x, id)
		}
		noErr(t, err)
	}
	if r.IntN(3) == 0 {
		for range 1 + r.IntN(9) {
			cp := 0x300 + r.Uint32N(16)
			w.cps += string(rune(cp))
			noErr(t, p.AppendGrapheme(row, x, cp))
		}
	}
	m.cells[y][x] = w
}

// step changes the page and the model.
func (m *model) step(r *rand.Rand, other *model) {
	t, p := m.T, m.p
	cols, rows := int(p.Size.Cols), int(p.Size.Rows)
	x, y := r.IntN(cols), r.IntN(rows)
	n := 1 + r.IntN(cols-x)
	if r.IntN(4) == 0 {
		x, n = 0, cols
	}
	y2 := r.IntN(rows)
	switch r.IntN(9) {
	case 0, 1, 2, 3:
		m.write(r, x, y)
	case 4:
		blank := []Cell{0, 0, NewBgPaletteCell(3)}[r.IntN(3)]
		p.ClearCells(p.Row(y), x, x+n, blank)
		for i := range n {
			m.cells[y][x+i] = modelCell{cell: blank}
		}
	case 5:
		if y == y2 {
			return
		}
		to := r.IntN(cols - n + 1)
		p.MoveCells(p.Row(y), x, p.Row(y2), to, n)
		copy(m.cells[y2][to:to+n], m.cells[y][x:x+n])
		clear(m.cells[y][x : x+n])
	case 6:
		x2 := r.IntN(cols)
		p.SwapCells(p.Row(y), x, x2)
		m.cells[y][x], m.cells[y][x2] = m.cells[y][x2], m.cells[y][x]
	case 7:
		src := other
		if r.IntN(3) == 0 {
			src = m
			if y == y2 {
				return
			}
		}
		noErr(t, p.ClonePartialRowFrom(src.p, p.Row(y), src.p.Row(y2), x, x+n))
		copy(m.cells[y][x:x+n], src.cells[y2][x:x+n])
	case 8:
		p.ResetRow(p.Row(y))
		clear(m.cells[y])
	}
}

func randomPage(t *testing.T, r *rand.Rand, steps int) *Page {
	a, b := newModel(t, 7, 5), newModel(t, 7, 5)
	for range steps {
		a.step(r, b)
		b.step(r, a)
	}
	a.check()
	return a.p
}

// Random operations on two pages compared with a model.
func TestPageModel(t *testing.T) {
	for seed := range uint64(40) {
		r := rand.New(rand.NewPCG(seed, 1))
		a, b := newModel(t, 7, 5), newModel(t, 7, 5)
		for range 120 {
			a.step(r, b)
			a.check()
			b.step(r, a)
			b.check()
		}

		// A clone is independent.
		c := &model{T: t, p: a.p.Clone(), cells: a.cells}
		c.check()
		a.p.Reinit()
		for range 20 {
			b.write(r, r.IntN(7), r.IntN(5))
		}
		c.check()
		b.check()
		for y := range 5 {
			c.p.ResetRow(c.p.Row(y))
		}
		eq(t, c.p.Styles.Count(), 0)
		eq(t, c.p.Hyperlinks.Count(), 0)
		eq(t, c.p.graphemes.used(), 0)

		// The exact capacity is enough.
		q := New(b.p.ExactRowCapacity(0, 5))
		noErr(t, q.CloneFrom(b.p, 0, 5))
		(&model{T: t, p: q, cells: b.cells}).check()
	}
}

// All dead items at the end are trimmed, so their IDs are used again in order.
func TestSetTrim(t *testing.T) {
	s := newTestSet[uint16](t, 16, false)
	for id := range uint16(5) {
		eq(t, s.mustAdd(uint32(id)), id+1)
	}
	s.Release(3)
	s.Release(4)
	s.Release(5)
	eq(t, s.mustAdd(10), 3)
	eq(t, s.mustAdd(11), 4)
}

func TestCloneFromRange(t *testing.T) {
	p, c := numbered(1), newPage(10, 10)
	noErr(t, c.CloneFrom(p, 4, 7))
	for y := range 10 {
		want := uint32(0)
		if y < 3 {
			want = uint32(y + 5)
		}
		eq(t, content(c, 1, y), want)
	}
	panics(t, func() { _ = c.CloneFrom(p, 8, 11) })
	panics(t, func() { _ = newPage(10, 2).CloneFrom(p, 0, 3) })
}

func TestRecycle(t *testing.T) {
	used := New(StdCapacity)
	for y := range int(used.Size.Rows) {
		row, cell := used.RowAndCell(y%int(used.Size.Cols), y)
		*cell = NewCell('A')
		row.SetDirty(true)
		if y == 3 {
			noErr(t, used.AppendGrapheme(row, 3, 0x301))
		}
	}
	id := must[StyleID](t)(used.Styles.Add(Style{Flags: Bold}))
	used.Styles.Release(id)
	must[HyperlinkID](t)(used.InsertHyperlink(Hyperlink{URI: "x"}))
	used.Dirty = true

	for _, c := range []Capacity{
		StdCapacity,
		{Cols: 1, Rows: 1},
		func() Capacity { c := StdCapacity; c.Styles *= 2; c.StringBytes *= 4; return c }(),
	} {
		p := used.Clone()
		p.Recycle(c)
		want := New(c)
		// Memory that is missing prints like memory that is empty.
		ok(t, fmt.Sprint(*p) == fmt.Sprint(*want))
		eq(t, p.Size, want.Size)
		eq(t, p.Capacity(), want.Capacity())
		eq(t, p.TotalSize(), want.TotalSize())
		eq(t, p.Dirty, false)
		eq(t, p.Usage(), want.Usage())
	}
}

// The test vector of std.hash.int in Zig 0.17.0.
func TestStyleHashVector(t *testing.T) {
	// The low half of the style is 1, and the high half 0.
	eq(t, Style{Fg: 1}.hash(), 0x71894DE00D9981F)
}
