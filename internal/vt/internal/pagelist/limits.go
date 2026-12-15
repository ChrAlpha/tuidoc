// Ported from Ghostty src/terminal/PageList.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package pagelist

import (
	"math"

	"github.com/ChrAlpha/tuidoc/internal/vt/internal/point"
)

// limits are the limits of the scrollback.
type limits struct{ bytes, lines limit }

type limit struct {
	// explicit is the configured limit, or the highest value.
	explicit int
	// min is the lowest value that is used, whatever the explicit limit is.
	min int
}

type limitKey uint8

const (
	limitBytes limitKey = iota
	limitLines
)

// newLimits returns no limits for a size of the active area.
func newLimits(cols, rows int) limits {
	l := limits{bytes: limit{explicit: math.MaxInt}, lines: limit{explicit: math.MaxInt}}
	l.resize(cols, rows)
	return l
}

func (l *limit) set(v *int) {
	l.explicit = math.MaxInt
	if v != nil {
		l.explicit = *v
	}
}

func (l limit) max() int { return max(l.explicit, l.min) }

// resize updates the lowest values.
func (l *limits) resize(cols, rows int) {
	l.bytes.min = minMaxSize(cols, rows)
	l.lines.min = minMaxLines(cols)
}

// minMaxSize is the lowest limit of bytes. It has room for the active area and
// one more page, because the active area can be spread over a partial page.
// There may be less room if other dimensions make rows large.
func minMaxSize(cols, rows int) int {
	capRows := int(initialCapacity(cols).Rows)
	return stdPageSize() * ((rows+capRows-1)/capRows + 1)
}

// minMaxLines is the lowest limit of lines, the rows of a page, because only
// whole pages are removed.
func minMaxLines(cols int) int { return int(initialCapacity(cols).Rows) }

func (l *List) limitExceeded(k limitKey) bool {
	if k == limitBytes {
		return l.pageSize > l.limits.bytes.max()
	}
	return l.totalRows-l.rows > l.limits.lines.max()
}

// enforce removes whole pages of history until a limit is satisfied, or the
// oldest page is in the active area.
func (l *List) enforce(k limitKey, mode destroyMode) {
	// A clone that is not complete can have less rows than the active area.
	if !l.limitExceeded(k) || l.totalRows <= l.rows {
		return
	}

	removed := 0
	for l.limitExceeded(k) {
		first := l.pages.first
		if first == l.TopLeft(point.Active).Node {
			break
		}

		// The content of the pins is gone.
		for _, p := range l.tracked.pins {
			if p.Node == first {
				p.Garbage = true
			}
		}
		rows := first.Rows()
		l.erasePage(first, mode)
		l.totalRows -= rows
		removed += rows
	}
	if removed > 0 {
		l.fixupViewport(removed)
	}
}

// SetMaxBytes changes the limit of bytes, see [Options]. Pages above it are
// removed, but not if they are in the active area.
func (l *List) SetMaxBytes(v *int) {
	defer l.AssertIntegrity()
	l.limits.bytes.set(v)
	l.enforce(limitBytes, reclaim)
	if l.limits.bytes.explicit == 0 {
		l.viewport = ViewportActive
	}
}

// SetMaxLines changes the limit of lines, see [Options]. Pages above it are
// removed, but not if they are in the active area.
func (l *List) SetMaxLines(v *int) {
	defer l.AssertIntegrity()
	l.limits.lines.set(v)
	l.enforce(limitLines, reclaim)
}

// Limits returns the configured limits of the scrollback. They are the highest
// int if there is no limit.
func (l *List) Limits() (bytes, lines int) {
	return l.limits.bytes.explicit, l.limits.lines.explicit
}
