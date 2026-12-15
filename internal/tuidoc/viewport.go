package tuidoc

import (
	"slices"
	"strings"

	"github.com/ChrAlpha/tuidoc/internal/termlog"
)

// Viewport turns a sequence of full-screen (alternate-screen) frames into a
// linear stream of virtually sealed rows plus the current live screen, using
// pure frame-to-frame layout geometry:
//
//  1. Split-pane cropping removes any persistent vertical sidebar.
//  2. Canvas background normalization distinguishes elevated cards/composers
//     from globally painted full-screen canvases.
//  3. Pinned top header rows and pinned bottom chrome rows (composer/status)
//     are excluded from the scrollable middle region.
//  4. Upward shifts k > 0 in the middle region between consecutive frames
//     seal the k rows that left the top of the middle region.
//
// Inline agents that already sealed rows on the primary screen never engage
// Viewport: their brief alt-screen views stay transient overlays.
type Viewport struct {
	rect      paneRect
	splitPane bool
	sealed    []termlog.Row
	prevPane  []termlog.Row
	prevKeys  []string
	top       int // pinned top rows
	bot       int // first pinned bottom row (exclusive end of scrollable pane)
	nextID    termlog.RowID
	frames    int
	rawScreen []termlog.Row // latest raw uncropped alt-screen frame
	screen    []termlog.Row // latest cropped full screen
}

// classifyAltScreen inspects an alternate-screen frame with the single shared
// geometry rule used by both static parsing (ParseUniversal) and incremental
// tracking (Viewport/Tracker): detect split pane / right scrollbar, normalize
// global canvas background, check for an active bottom composer, and decide
// whether the current frame is a transient modal/dialog overlay.
func classifyAltScreen(screen []termlog.Row, fallbackRect paneRect, hasPrimarySealed bool) (rect paneRect, splitPane bool, canvasBg string, cls []line, isOverlay bool) {
	sls := make([]line, len(screen))
	cols := 0
	for i, r := range screen {
		sls[i] = newLine(r, true)
		cols = max(cols, sls[i].extent)
	}
	rect = detectMainPane(sls, cols)
	if !rect.cropped() && fallbackRect.cropped() {
		// Only reuse a previously latched split-pane crop when the raw frame
		// does not itself look like a full-screen dialog overlay.
		rawCopy := append([]line(nil), sls...)
		rawBg := detectCanvasBg(rawCopy)
		for i := range rawCopy {
			rawCopy[i].applyCanvasBg(rawBg)
		}
		if !looksLikeDialogBlock(rawCopy) {
			rect = fallbackRect
		}
	}
	splitPane = rect.isSplitPane(cols)
	cls = sls
	if rect.cropped() {
		cls = cropLines(sls, rect)
	}
	canvasBg = detectCanvasBg(cls)
	for i := range cls {
		cls[i].applyCanvasBg(canvasBg)
	}
	_, hasComp := findBottomComposer(cls)
	switch {
	case !hasComp && looksLikeDialogBlock(cls):
		isOverlay = true
	case hasPrimarySealed:
		isOverlay = !splitPane && !hasComp
	default:
		isOverlay = !splitPane && !hasComp && !looksLikeConversation(cls)
	}
	return rect, splitPane, canvasBg, cls, isOverlay
}

// Push feeds one alternate-screen frame (raw screen rows from VT/termlog)
// into the virtual viewport stitcher.
func (v *Viewport) Push(screen []termlog.Row) {
	if len(screen) == 0 {
		return
	}
	v.frames++
	v.rawScreen = screen
	rect, splitPane, canvasBg, cls, isOverlay := classifyAltScreen(screen, v.rect, false)
	if rect.cropped() {
		v.rect = rect
		v.splitPane = splitPane
	}
	cropped := cropRows(screen, rect)
	v.screen = cropped
	if v.nextID == 0 {
		for _, r := range cropped {
			if r.ID >= v.nextID {
				v.nextID = r.ID + 1
			}
		}
		if v.nextID == 0 {
			v.nextID = 1
		}
	}

	if isOverlay {
		v.prevPane = nil
		v.prevKeys = nil
		return
	}

	top, bot := v.findScrollBounds(cls, canvasBg)
	if bot <= top {
		v.prevPane = nil
		v.prevKeys = nil
		return
	}
	pane := cropped[top:bot]
	keys := rowKeys(pane)

	if len(v.prevPane) > 0 && top == v.top && bot == v.bot {
		if k := detectUpwardShift(v.prevKeys, keys); k > 0 {
			v.appendSealed(v.prevPane[:k])
		} else if pin := detectPinnedTop(v.prevKeys, keys); pin > 0 && top+pin < bot {
			if k := detectUpwardShift(v.prevKeys[pin:], keys[pin:]); k > 0 {
				v.appendSealed(v.prevPane[pin : pin+k])
				top += pin
				pane = cropped[top:bot]
				keys = rowKeys(pane)
			}
		}
	}
	v.top, v.bot = top, bot
	v.prevPane = append([]termlog.Row(nil), pane...)
	v.prevKeys = keys
}

// State returns the accumulated virtually-sealed rows and the live scrollable
// pane plus bottom chrome (pinned top header chrome excluded), ready for
// ParseUniversal(..., false).
func (v *Viewport) State() (sealed, screen []termlog.Row) {
	if len(v.screen) == 0 {
		return v.sealed, nil
	}
	top := min(v.top, len(v.screen))
	return v.sealed, v.screen[top:]
}

// Active reports whether the current alternate-screen frame should be parsed
// through the persistent viewport history rather than as a transient modal
// overlay. Re-evaluated on every frame so transitions into and out of overlays
// match static parsing identically.
func (v *Viewport) Active(hasPrimarySealed bool) bool {
	if len(v.rawScreen) == 0 {
		return false
	}
	_, _, _, _, isOverlay := classifyAltScreen(v.rawScreen, v.rect, hasPrimarySealed)
	return !isOverlay
}

// findScrollBounds determines [top, bot) of the scrollable conversation pane.
func (v *Viewport) findScrollBounds(ls []line, canvasBg string) (top, bot int) {
	n := len(ls)
	bot = n
	if c, ok := findBottomComposer(ls); ok && c.start > 0 {
		bot = c.start
	} else {
		for bot > 1 && isStatusBarLike(&ls[bot-1]) {
			bot--
		}
	}
	top = 0
	if n >= 6 {
		sp0, _ := ls[0].firstNonSpaceSpan()
		sp1, _ := ls[1].firstNonSpaceSpan()
		topBg := ls[0].bg
		if topBg == "" && sp0.Bg != canvasBg {
			topBg = sp0.Bg
		}
		row1Bg := ls[1].bg
		if row1Bg == "" && sp1.Bg != canvasBg {
			row1Bg = sp1.Bg
		}
		if topBg != "" && !ls[0].blank && row1Bg != topBg {
			top = 1
		} else if isHorizRule(&ls[1]) && !ls[0].blank {
			top = 2
		}
	}
	return top, bot
}

// detectPinnedTop finds 1..3 invariant leading rows when the region below
// them shifts upward.
func detectPinnedTop(prev, cur []string) int {
	n := min(len(prev), len(cur))
	for pin := 1; pin <= 3 && pin+4 <= n; pin++ {
		if prev[pin-1] == "" || prev[pin-1] != cur[pin-1] {
			break
		}
		if detectUpwardShift(prev[pin:], cur[pin:]) > 0 {
			return pin
		}
	}
	return 0
}

// detectUpwardShift returns the smallest k > 0 maximizing non-blank row
// overlap prev[y+k] == cur[y] when overlap is high-confidence, else 0.
func detectUpwardShift(prev, cur []string) int {
	n := min(len(prev), len(cur))
	if n < 4 {
		return 0
	}
	same0 := 0
	nonBlank := 0
	for y := 0; y < n; y++ {
		if cur[y] != "" {
			nonBlank++
			if prev[y] == cur[y] {
				same0++
			}
		}
	}
	if nonBlank == 0 {
		return 0
	}
	bestK, bestMatch := 0, same0
	for k := 1; k < n-2; k++ {
		matches, overlapNonBlank := 0, 0
		for y := 0; y+k < n; y++ {
			if cur[y] == "" {
				continue
			}
			overlapNonBlank++
			if prev[y+k] == cur[y] {
				matches++
			}
		}
		if overlapNonBlank >= 3 && matches >= 3 && matches*2 >= overlapNonBlank && matches > bestMatch {
			bestK, bestMatch = k, matches
		}
	}
	return bestK
}

func (v *Viewport) appendSealed(rows []termlog.Row) {
	tail := len(v.sealed)
	if tail > 0 && len(rows) > 0 {
		firstKey := rowKey(rows[0])
		if firstKey != "" {
			searchFrom := max(0, tail-len(rows)-8)
			for i := searchFrom; i < tail; i++ {
				if rowKey(v.sealed[i]) != firstKey {
					continue
				}
				overlap := tail - i
				if overlap <= len(rows) && slices.Equal(rowKeys(v.sealed[i:]), rowKeys(rows[:overlap])) {
					rows = rows[overlap:]
					break
				}
			}
		}
	}
	for _, r := range rows {
		if r.ID == 0 {
			r.ID = v.nextID
			v.nextID++
		} else if r.ID >= v.nextID {
			v.nextID = r.ID + 1
		}
		v.sealed = append(v.sealed, r)
	}
}

func rowKey(r termlog.Row) string {
	return strings.TrimSpace(spansText(r.Spans))
}

func rowKeys(rows []termlog.Row) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = rowKey(r)
	}
	return out
}
