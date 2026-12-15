// Ported from Ghostty src/terminal/{page,size}.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package page

import (
	"math"
	"math/bits"
)

// The layout says how many bytes a page takes in the source, where it is one
// block of memory. Pages of this package are several slices and take about as
// much. The sizes are kept because the capacities and the limit of the
// scrollback are based on them.

const (
	// osPageSize is the size of the pages of the operating system that blocks
	// are rounded up to. The source uses the size of the target, which is 4
	// KiB except on macOS on arm64. We use the same everywhere, so that the
	// limits are the same.
	osPageSize = 4096

	rowSize  = 8
	cellSize = 8

	// cellsAlign is the size of a cache line.
	cellsAlign = 128
)

// The grapheme allocator has chunks of 4 codepoints. Most skin-tone emoji and
// combined letters fit in one.
const (
	graphemeChunkLen     = 4
	graphemeChunk        = graphemeChunkLen * 4
	graphemeBytesDefault = bitmapBits * graphemeChunk

	// GraphemeMaxLen is the number of codepoints that are stored in addition
	// to the first one of a cell. More are ignored.
	GraphemeMaxLen = 64
)

// The string allocator has chunks of 32 bytes, a compromise between short IDs
// and longer URIs.
const (
	stringChunk        = 32
	stringBytesDefault = bitmapBits * stringChunk
)

const (
	hyperlinkCountDefault = 4
	hyperlinkBytesDefault = hyperlinkCountDefault * hyperlinkItemSize

	// HyperlinkCellMultiplier is the number of linked cells per hyperlink
	// that the default capacity assumes.
	HyperlinkCellMultiplier = 16
	hyperlinkCellsDefault   = hyperlinkCountDefault * HyperlinkCellMultiplier
)

// The keys of the source are offsets of cells, and the values slices of
// offset and length.
var graphemeMapTypes = mapTypes{keySize: 4, keyAlign: 4, valSize: 16, valAlign: 8, maxLoad: fullLoad}

// StdCapacity is the capacity of a page without special requirements. The
// source uses 512 bytes of graphemes in tests, which set this accordingly.
// Otherwise it must not be changed.
var StdCapacity = func() Capacity {
	c := NewCapacity(215, 215)
	c.Styles = 128
	c.GraphemeBytes = 8192
	return c
}()

// Size is the size of a page.
type Size struct{ Cols, Rows uint16 }

// Capacity is the capacity of a page.
type Capacity struct {
	Cols, Rows uint16

	// Styles is the number of styles. Fewer fit, because of the load factor
	// of the set.
	Styles uint16

	// HyperlinkBytes is the size of the set of unique hyperlinks.
	HyperlinkBytes uint16

	// HyperlinkCells is the number of cells with a hyperlink.
	HyperlinkCells uint16

	GraphemeBytes uint32
	StringBytes   uint32
}

// NewCapacity returns a capacity with the defaults for everything but the
// grid.
func NewCapacity(cols, rows uint16) Capacity {
	return Capacity{
		Cols:           cols,
		Rows:           rows,
		Styles:         16,
		HyperlinkBytes: hyperlinkBytesDefault,
		HyperlinkCells: hyperlinkCellsDefault,
		GraphemeBytes:  graphemeBytesDefault,
		StringBytes:    stringBytesDefault,
	}
}

// MaxCols returns the highest number of columns for at least one row without
// taking more memory. ok is false if there is not even room for one column.
func (c Capacity) MaxCols() (cols uint16, ok bool) {
	available := c.availableBytesForGrid()
	rowRegion := alignForward(rowSize, cellsAlign)
	if available <= rowRegion {
		return 0, false
	}
	return uint16(min(math.MaxUint16, (available-rowRegion)/cellSize)), true
}

// AdjustCols returns the capacity with another number of columns, and the
// number of rows that fits in the same memory. ok is false if not even one row
// fits.
func (c Capacity) AdjustCols(cols uint16) (_ Capacity, ok bool) {
	a := c
	a.Cols = cols
	return a.FitRows(NewLayout(c).TotalSize)
}

// FitRows returns the capacity with as many rows as fit in totalSize bytes.
// ok is false if not even one row fits.
func (c Capacity) FitRows(totalSize int) (_ Capacity, ok bool) {
	metaSize := newMetaLayout(c).totalSize
	if metaSize >= totalSize {
		return Capacity{}, false
	}
	bytesPerRow := rowSize + cellSize*int(c.Cols)
	rows := min((totalSize-metaSize)/bytesPerRow, math.MaxUint16)

	// The padding before the cells depends on the number of rows, so trim rows
	// until it fits.
	for ; rows > 0; rows-- {
		c.Rows = uint16(rows)
		if NewLayout(c).TotalSize <= totalSize {
			return c, true
		}
	}
	return Capacity{}, false
}

func (c Capacity) availableBytesForGrid() int {
	return alignBackward(NewLayout(c).TotalSize-newMetaLayout(c).totalSize, metaAlign)
}

// Layout is the layout of a page in the source.
type Layout struct {
	TotalSize int
	RowsSize  int

	CellsStart, CellsSize int

	meta     metaLayout
	Capacity Capacity
}

// NewLayout returns the layout for a capacity: the rows, the cells, and
// everything else.
func NewLayout(c Capacity) Layout {
	meta := newMetaLayout(c)
	rowsEnd := int(c.Rows) * rowSize
	cellsStart := alignForward(rowsEnd, cellsAlign)
	cellsSize := int(c.Cols) * int(c.Rows) * cellSize
	metaStart := alignForward(cellsStart+cellsSize, metaAlign)
	return Layout{
		TotalSize:  alignForward(metaStart+meta.totalSize, osPageSize),
		RowsSize:   rowsEnd,
		CellsStart: cellsStart,
		CellsSize:  cellsSize,
		meta:       meta,
		Capacity:   c,
	}
}

// metaLayout is the layout of everything that is not the grid.
type metaLayout struct {
	totalSize     int
	styles        setLayout
	graphemeAlloc bitmapLayout
	graphemeMap   mapLayout
	stringAlloc   bitmapLayout
	hyperlinkSet  setLayout
	hyperlinkMap  mapLayout
}

// metaAlign is the largest alignment of any member.
const metaAlign = 16

func newMetaLayout(c Capacity) metaLayout {
	var m metaLayout

	m.styles = styleSetTypes.layout(int(c.Styles))
	end := m.styles.totalSize

	m.graphemeAlloc = layoutBitmap(int(c.GraphemeBytes), graphemeChunk)
	end = alignForward(end, 8) + m.graphemeAlloc.totalSize

	graphemes := uint32(0)
	if c.GraphemeBytes > 0 {
		chunks := divCeil(int(c.GraphemeBytes), graphemeChunk)
		graphemes = uint32(1) << bits.Len(uint(chunks-1))
	}
	m.graphemeMap = graphemeMapTypes.layoutForSize(graphemes)
	end = alignForward(end, graphemeMapTypes.baseAlign()) + m.graphemeMap.totalSize

	m.stringAlloc = layoutBitmap(int(c.StringBytes), stringChunk)
	end = alignForward(end, 8) + m.stringAlloc.totalSize

	// The set and the map are sized independently: a page can have a few
	// hyperlinks on many cells or many hyperlinks on a few.
	m.hyperlinkSet = hyperlinkSetTypes.layout(int(c.HyperlinkBytes) / hyperlinkItemSize)
	end = alignForward(end, hyperlinkSetTypes.itemAlign) + m.hyperlinkSet.totalSize

	m.hyperlinkMap = hyperlinkMapTypes.layoutForSize(uint32(c.HyperlinkCells))
	end = alignForward(end, hyperlinkMapTypes.baseAlign()) + m.hyperlinkMap.totalSize

	m.totalSize = end
	return m
}

// HyperlinkBytesForCount returns the smallest Capacity.HyperlinkBytes for a
// number of unique hyperlinks. It can be higher than the field allows.
func HyperlinkBytesForCount(n int) int { return setCapacityForCount(n) * hyperlinkItemSize }
