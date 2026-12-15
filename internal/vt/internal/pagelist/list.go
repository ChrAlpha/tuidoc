// Ported from Ghostty src/terminal/PageList.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

// Package pagelist has the rows of a screen and its scrollback, as a list of
// pages. It moves the tracked positions when rows move.
package pagelist

import (
	"errors"
	"math"

	"github.com/ChrAlpha/tuidoc/internal/vt/internal/page"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/point"
)

// maxPageSize is the maximum size of a page in bytes.
const maxPageSize = math.MaxUint32

// stdPageSize returns the size of a page of the standard capacity.
func stdPageSize() int { return page.NewLayout(page.StdCapacity).TotalSize }

// Viewport is where the visible part of the screen is.
type Viewport uint8

const (
	// ViewportActive follows the active area.
	ViewportActive Viewport = iota
	// ViewportTop is the start of the scrollback.
	ViewportTop
	// ViewportPin is somewhere in the scrollback.
	ViewportPin
)

// unknownOffset is an offset that has to be calculated first.
const unknownOffset = -1

// List is the pages of a screen, from the oldest of the scrollback to the last
// of the active area. It is not safe for concurrent use.
type List struct {
	pool  pool
	pages nodeList

	// pageSerial is the next generation, see [Node.Serial].
	pageSerial uint64

	// pageSerialEpoch is the first generation after the last reset. Everything
	// below is invalid. Generations are not in the order of the pages, so one
	// that is higher is not necessarily valid.
	pageSerialEpoch uint64

	// pageSize is the sum of the sizes of the nodes.
	pageSize int

	// recycleNode is a node that createPage reuses. It is only set while
	// columns are reflowed, where each new page has about one that is not
	// needed anymore.
	recycleNode *Node

	// growHints is a ring of what the last full pages needed, see
	// growCapacity.
	growHints    [growHintPages]growHint
	growHintNext int

	limits limits

	// totalRows is the number of rows of all pages.
	totalRows int

	tracked pinSet

	viewport    Viewport
	viewportPin *Pin // always tracked

	// viewportPinRowOffset is the number of rows above the viewport, or
	// unknownOffset. It is only used for ViewportPin.
	viewportPinRowOffset int

	// The size of the active area. Pages can have a different width.
	cols, rows int

	pauseChecks int
}

// Options are the options of a [List].
type Options struct {
	Cols, Rows int

	// MaxSize is the limit of the bytes of pages. It is raised to what the
	// active area needs. nil is unlimited and 0 disables the scrollback.
	MaxSize *int

	// MaxLines is the limit of the rows of the scrollback. Only whole pages
	// are removed, so there can be more rows. nil is unlimited.
	MaxLines *int
}

// initialCapacity returns the capacity of a new page. It has the standard size
// if the columns fit.
func initialCapacity(cols int) page.Capacity {
	c, ok := page.StdCapacity.AdjustCols(uint16(cols))
	if !ok {
		c = page.StdCapacity
		c.Cols = uint16(cols)
	}
	return c
}

// adjustCols returns a capacity with another number of columns and as many
// rows as fit in the same memory, or maxRows rows in more memory if there is
// not even room for one.
func adjustCols(c page.Capacity, cols, maxRows int) page.Capacity {
	if a, ok := c.AdjustCols(uint16(cols)); ok {
		return a
	}
	c.Cols = uint16(cols)
	c.Rows = min(c.Rows, uint16(maxRows))
	return c
}

// New returns an empty list. The active area starts at the top of the first
// page.
func New(o Options) *List {
	assert(o.Cols > 0 && o.Cols <= math.MaxUint16 && o.Rows > 0 && o.Rows <= math.MaxUint16)
	l := &List{
		cols:                 o.Cols,
		rows:                 o.Rows,
		totalRows:            o.Rows,
		limits:               newLimits(o.Cols, o.Rows),
		viewportPinRowOffset: unknownOffset,
	}
	l.limits.bytes.set(o.MaxSize)
	l.limits.lines.set(o.MaxLines)
	l.initPages()
	l.trackViewport(Pin{Node: l.pages.first})
	l.AssertIntegrity()
	return l
}

func (l *List) trackViewport(p Pin) {
	l.viewportPin = &p
	l.tracked.add(l.viewportPin)
}

// initPages makes the pages for the active area.
func (l *List) initPages() {
	l.pages = nodeList{}
	l.pageSize = 0
	c := initialCapacity(l.cols)
	for rem := l.rows; rem > 0; {
		n := l.createPageExt(c, false)
		n.page.Size.Rows = uint16(min(rem, int(c.Rows)))
		rem -= n.Rows()
		l.pages.append(n)
	}
}

// Cols returns the number of columns of the active area.
func (l *List) Cols() int { return l.cols }

// Rows returns the number of rows of the active area.
func (l *List) Rows() int { return l.rows }

// TotalRows returns the number of rows with the scrollback.
func (l *List) TotalRows() int { return l.totalRows }

// First returns the first page.
func (l *List) First() *Node { return l.pages.first }

// Last returns the last page.
func (l *List) Last() *Node { return l.pages.last }

// Viewport returns where the viewport is.
func (l *List) Viewport() Viewport { return l.viewport }

// PageSerialEpoch returns the lowest generation that can be valid.
func (l *List) PageSerialEpoch() uint64 { return l.pageSerialEpoch }

// Errors of the integrity of a list.
var (
	errMaxLinesExceeded            = errors.New("pagelist: max lines exceeded")
	errPageSerialInvalid           = errors.New("pagelist: page serial predates epoch")
	errTotalRowsMismatch           = errors.New("pagelist: total rows mismatch")
	errTrackedPinInvalid           = errors.New("pagelist: tracked pin is invalid")
	errViewportPinOffsetMismatch   = errors.New("pagelist: viewport pin offset mismatch")
	errViewportPinInsufficientRows = errors.New("pagelist: too few rows below the viewport pin")
)

// AssertIntegrity panics if [page.SlowChecks] is set and the list is
// inconsistent.
func (l *List) AssertIntegrity() {
	if page.SlowChecks && l.pauseChecks == 0 {
		if err := l.verifyIntegrity(); err != nil {
			panic(err)
		}
	}
}

// PauseIntegrityChecks pauses the checks for operations that leave the list
// inconsistent until they end. Calls can be nested.
func (l *List) PauseIntegrityChecks(v bool) {
	if v {
		l.pauseChecks++
	} else {
		l.pauseChecks--
	}
}

func (l *List) verifyIntegrity() error {
	assert(!l.viewportPin.Garbage)

	total := 0
	for n := l.pages.first; n != nil; n = n.next {
		total += n.Rows()
		if n.serial < l.pageSerialEpoch {
			return errPageSerialInvalid
		}
	}
	if total != l.totalRows {
		return errTotalRowsMismatch
	}

	// There can be too many lines only if the oldest page has active rows.
	if history := l.totalRows - l.rows; history > 0 && history > l.limits.lines.max() &&
		l.pages.first != l.TopLeft(point.Active).Node {
		return errMaxLinesExceeded
	}

	for _, p := range l.tracked.pins {
		if !l.PinIsValid(*p) {
			return errTrackedPinInvalid
		}
	}

	if l.viewport == ViewportPin {
		actual, ok := l.calcViewportPinOffset()
		if !ok || l.viewportPinRowOffset != unknownOffset && l.viewportPinRowOffset != actual {
			return errViewportPinOffsetMismatch
		}
		if l.totalRows-actual < l.rows {
			return errViewportPinInsufficientRows
		}
	}
	return nil
}

// calcViewportPinOffset counts the rows above the viewport pin. It starts at
// the end, because users mostly scroll near the active area.
func (l *List) calcViewportPinOffset() (_ int, ok bool) {
	below := 0
	for n := l.pages.last; n != nil; n = n.prev {
		below += n.Rows()
		if n == l.viewportPin.Node {
			return l.totalRows - (below - l.viewportPin.Y), true
		}
	}
	return 0, false
}

// Reset removes everything. Tracked pins move to the top left and become
// garbage.
func (l *List) Reset() {
	defer l.AssertIntegrity()

	// All old generations become invalid, even if nodes are reused.
	l.pageSerialEpoch = l.pageSerial

	for n := l.pages.first; n != nil; {
		next := n.next
		l.pool.destroy(n, retain)
		n = next
	}
	l.initPages()
	l.pool.free = nil

	l.totalRows = l.rows
	l.growHints = [growHintPages]growHint{}
	l.growHintNext = 0

	for _, p := range l.tracked.pins {
		*p = Pin{Node: l.pages.first, Garbage: true}
	}
	l.viewportPin.Garbage = false
	l.viewport = ViewportActive
}

// CloneOptions are the options of [List.Clone].
type CloneOptions struct {
	// Top and Bottom are the rows to clone, inclusive. The columns are
	// ignored. If Bottom is nil, it is the end of that part of the screen.
	Top    point.Point
	Bottom *point.Point

	// TrackedPins gets the pins of the clone for the pins of the list that are
	// in the rows. If it is nil, the clone does not have them.
	TrackedPins map[*Pin]*Pin
}

// Clone returns a copy of some rows. The viewport is the active area. If there
// are less rows than the active area has, blank rows are added.
func (l *List) Clone(o CloneOptions) *List {
	c := &List{
		cols:                 l.cols,
		rows:                 l.rows,
		limits:               l.limits,
		viewportPinRowOffset: unknownOffset,
	}
	c.trackViewport(Pin{})

	it := l.PageIterator(RightDown, o.Top, o.Bottom)
	for chunk, ok := it.Next(); ok; chunk, ok = it.Next() {
		n := c.createPageExt(chunk.Node.Capacity(), false)
		c.pages.append(n)
		dst, src := n.page, chunk.Node.page
		dst.Size = page.Size{Cols: src.Size.Cols, Rows: uint16(chunk.End - chunk.Start)}
		if err := dst.CloneFrom(src, chunk.Start, chunk.End); err != nil {
			panic("pagelist: clone: " + err.Error())
		}
		dst.Dirty = src.Dirty
		dst.AssertIntegrity()
		c.totalRows += n.Rows()

		if o.TrackedPins == nil {
			continue
		}
		for _, p := range l.tracked.pins {
			if p.Node != chunk.Node || p.Y < chunk.Start || p.Y >= chunk.End {
				continue
			}
			clone := *p
			clone.Node = n
			clone.Y -= chunk.Start
			o.TrackedPins[p] = &clone
			c.tracked.add(&clone)
		}
	}
	c.viewportPin.Node = c.pages.first

	for c.totalRows < c.rows {
		c.Grow()
		last := c.pages.last
		row := last.page.Row(last.Rows() - 1)
		last.page.ClearCells(row, 0, last.Cols(), 0)
	}

	// There can be more history than the limit of lines.
	c.enforce(limitLines, reclaim)
	c.AssertIntegrity()
	return c
}

// Scrollbar is the state of a scrollbar, in rows.
type Scrollbar struct {
	Total  int // the size of the scrollable area
	Offset int // the number of rows above the viewport
	Len    int // the size of the viewport
}

// Scrollbar returns the state of the scrollbar. Offsets are cached.
func (l *List) Scrollbar() Scrollbar {
	// There is always some space because of the way pages are allocated. Hide
	// it if there is no scrollback.
	if l.limits.bytes.explicit == 0 {
		return Scrollbar{Total: l.rows, Len: l.rows}
	}
	return Scrollbar{Total: l.totalRows, Offset: l.viewportRowOffset(), Len: l.rows}
}

// viewportRowOffset returns the number of rows above the viewport.
func (l *List) viewportRowOffset() int {
	switch l.viewport {
	case ViewportTop:
		return 0
	case ViewportActive:
		return l.totalRows - l.rows
	}
	if l.viewportPinRowOffset == unknownOffset {
		v, ok := l.calcViewportPinOffset()
		assert(ok)
		l.viewportPinRowOffset = v
	}
	l.AssertIntegrity()
	return l.viewportPinRowOffset
}

// fixupViewport updates the viewport after rows were removed. It becomes the
// active area if it is in it, or the top if it was removed.
func (l *List) fixupViewport(removed int) {
	// The viewport pin always has a new position.
	l.viewportPin.Garbage = false

	switch l.viewport {
	case ViewportPin:
		if l.pinIsActive(*l.viewportPin) {
			l.viewport = ViewportActive
		} else {
			l.shiftViewportOffset(removed)
		}
	case ViewportTop:
		if l.pinIsActive(Pin{Node: l.pages.first}) {
			l.viewport = ViewportActive
		}
	}
}

// shiftViewportOffset updates the cached offset if rows at the top were
// removed.
func (l *List) shiftViewportOffset(removed int) {
	if l.viewport != ViewportPin || l.viewportPinRowOffset == unknownOffset {
		return
	}
	if l.viewportPinRowOffset < removed {
		l.viewport = ViewportTop
	} else {
		l.viewportPinRowOffset -= removed
	}
}

// Pin returns the pin of a point. ok is false if the point is outside of that
// part of the screen.
func (l *List) Pin(pt point.Point) (_ Pin, ok bool) {
	if pt.X < 0 || pt.X >= l.cols || pt.Y < 0 {
		return Pin{}, false
	}
	p, ok := l.TopLeft(pt.Tag).Down(pt.Y)

	// A page can be narrower if the reflow is not complete.
	if !ok || pt.X >= p.Node.Cols() {
		return Pin{}, false
	}
	p.X = pt.X
	return p, true
}

// TrackPin returns a copy of a pin that is updated when the list changes. If
// what it points to is removed, it points to something else, see
// [Pin.Garbage].
func (l *List) TrackPin(p Pin) *Pin {
	if page.SlowChecks {
		assert(l.PinIsValid(p))
	}
	l.tracked.add(&p)
	return &p
}

// UntrackPin ends the tracking of a pin. It does nothing if the pin is not
// tracked.
func (l *List) UntrackPin(p *Pin) {
	assert(p != l.viewportPin)
	l.tracked.remove(p)
}

// TrackedPins returns the tracked pins, with the one of the viewport. The
// slice is only valid until the list changes.
func (l *List) TrackedPins() []*Pin { return l.tracked.pins }

// PinIsValid reports whether a pin is inside of a page of the list. This
// traverses the pages.
func (l *List) PinIsValid(p Pin) bool {
	for n := l.pages.first; n != nil; n = n.next {
		if n == p.Node {
			return p.Y >= 0 && p.Y < n.Rows() && p.X >= 0 && p.X < n.Cols()
		}
	}
	return false
}

// NodeIsValid reports whether a node is still the same page as when it had the
// given generation. The node may be destroyed or reused.
func (l *List) NodeIsValid(node *Node, serial uint64) bool {
	if serial < l.pageSerialEpoch {
		return false
	}
	for n := l.pages.first; n != nil; n = n.next {
		if n == node {
			return n.serial == serial
		}
	}
	return false
}

// InvalidateNodeLayout gives a page a new generation. It must be called before
// rows of a page that stays in the list change their position or are removed,
// so that coordinates from before are not used anymore. Methods of List do
// this.
func (l *List) InvalidateNodeLayout(n *Node) {
	n.serial = l.pageSerial
	l.pageSerial++
}

func (l *List) pinIsActive(p Pin) bool {
	active := l.TopLeft(point.Active)
	if p.Node == active.Node {
		return p.Y >= active.Y
	}
	for n := active.Node.next; n != nil; n = n.next {
		if n == p.Node {
			return true
		}
	}
	return false
}

func (l *List) pinIsTop(p Pin) bool { return p.Y == 0 && p.Node == l.pages.first }

// PointFromPin returns the point of a pin. ok is false if the pin is not in
// that part of the screen. This traverses the pages.
func (l *List) PointFromPin(tag point.Tag, p Pin) (_ point.Point, ok bool) {
	tl := l.TopLeft(tag)
	if p.Node == tl.Node {
		if tl.Y > p.Y {
			return point.Point{}, false
		}
		return tag.At(p.X, p.Y-tl.Y), true
	}

	y := tl.Node.Rows() - tl.Y
	n := tl.Node.next
	for ; n != nil && n != p.Node && y <= math.MaxUint32; n = n.next {
		y += n.Rows()
	}
	if n == nil || y+p.Y > math.MaxUint32 {
		return point.Point{}, false
	}
	return tag.At(p.X, y+p.Y), true
}

// Cell is a cell with its position.
type Cell struct {
	Node *Node
	Row  *page.Row
	Cell *page.Cell
	Y, X int
}

// GetCell returns the cell at a point. This is slow. See [Pin.RowAndCell].
func (l *List) GetCell(pt point.Point) (_ Cell, ok bool) {
	p, ok := l.Pin(pt)
	if !ok {
		return Cell{}, false
	}
	row, cell := p.RowAndCell()
	return Cell{p.Node, row, cell, p.Y, p.X}, true
}

// Dirty reports whether the cell is dirty.
func (c Cell) Dirty() bool { return c.Node.Page().Dirty || c.Row.Dirty() }

// Style returns the style.
func (c Cell) Style() page.Style { return styleOf(c.Node.Page(), *c.Cell) }

// ScreenPoint returns the position in the screen. This traverses the pages.
func (c Cell) ScreenPoint() point.Point {
	y := c.Y
	for n := c.Node.prev; n != nil; n = n.prev {
		y += n.Rows()
	}
	return point.Screen.At(c.X, y)
}

// TopLeft returns the start of a part of the screen.
func (l *List) TopLeft(tag point.Tag) Pin {
	switch {
	case tag == point.Screen || tag == point.History || tag == point.Viewport && l.viewport == ViewportTop:
		return Pin{Node: l.pages.first}
	case tag == point.Viewport && l.viewport == ViewportPin:
		return *l.viewportPin
	}

	// The active area is found from the end, so that scrolling does not have
	// to update it.
	rem := l.rows
	for n := l.pages.last; n != nil; n = n.prev {
		if rem <= n.Rows() {
			return Pin{Node: n, Y: n.Rows() - rem}
		}
		rem -= n.Rows()
	}
	panic("pagelist: too few rows for the active area")
}

// BottomRight returns the end of a part of the screen. ok is false if there is
// no history.
func (l *List) BottomRight(tag point.Tag) (p Pin, ok bool) {
	switch tag {
	case point.Viewport:
		p, ok = l.TopLeft(point.Viewport).Down(l.rows - 1)
		assert(ok)
	case point.History:
		if p, ok = l.TopLeft(point.Active).Up(1); !ok {
			return Pin{}, false
		}
	default:
		p = Pin{Node: l.pages.last, Y: l.pages.last.Rows() - 1}
	}
	p.X = p.Node.Cols() - 1
	return p, true
}

// ClearDirty clears the dirty flags of all pages and rows.
func (l *List) ClearDirty() {
	for n := l.pages.first; n != nil; n = n.next {
		pg := n.Page()
		pg.Dirty = false
		rows := pg.Rows()
		for y := range rows {
			rows[y].SetDirty(false)
		}
	}
}
