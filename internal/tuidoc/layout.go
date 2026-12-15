package tuidoc

import (
	"strings"
	"unicode/utf8"

	"github.com/ChrAlpha/tuidoc/internal/termlog"
)

// paneRect describes the horizontal slice [left, right) of a screen that
// holds the primary conversation pane (right == 0 means full width).
type paneRect struct {
	left, right int
	scrollbar   bool // when true, only clip column `right` on rows whose edge cell is a scrollbar glyph
}

func (r paneRect) cropped() bool { return r.left > 0 || r.right > 0 }

// isSplitPane reports whether r removes a real sidebar pane rather than a
// narrow 1-2 column edge scrollbar.
func (r paneRect) isSplitPane(cols int) bool {
	return !r.scrollbar && (r.left > 0 || (r.right > 0 && cols-r.right > 2))
}

// detectMainPane inspects a full-screen frame for a persistent vertical
// split (a sidebar separated by a vertical border, background seam, or clean
// whitespace gutter) or a 1-column right-edge scrollbar, returning the
// horizontal bounds of the primary conversation pane.
func detectMainPane(ls []line, cols int) paneRect {
	if len(ls) < 12 || cols < 40 {
		return paneRect{}
	}
	if cols >= 60 {
		minX := cols * 15 / 100
		maxX := cols * 85 / 100
		bestCol, bestScore := -1, 0

		// Pass 1: explicit vertical box/bar divider spanning >= 60% of rows.
		for x := minX; x <= maxX; x++ {
			hits := 0
			for i := range ls {
				if isVertDivider(ls[i].runeAt(x)) {
					hits++
				}
			}
			if hits*10 >= len(ls)*6 && hits > bestScore {
				bestCol, bestScore = x, hits
			}
		}
		if bestCol >= 0 {
			leftW := bestCol
			rightW := cols - bestCol - 1
			if leftW >= rightW {
				return paneRect{left: 0, right: bestCol}
			}
			return paneRect{left: bestCol + 1, right: cols}
		}

		// Pass 2: sharp full-height background transition separating a narrow
		// sidebar (<= 38% width) from a wide conversation pane (>= 55% width).
		for x := minX; x <= maxX; x++ {
			narrow := min(x, cols-x)
			if narrow*100 > cols*38 {
				continue
			}
			seam := 0
			for i := range ls {
				sl, okL := ls[i].spanAt(x - 1)
				sr, okR := ls[i].spanAt(x)
				bgL, bgR := "", ""
				if okL {
					bgL = sl.Bg
				}
				if okR {
					bgR = sr.Bg
				}
				if bgL != bgR && (bgL != "" || bgR != "") {
					seam++
				}
			}
			if seam*10 >= len(ls)*7 && seam > bestScore {
				bestCol, bestScore = x, seam
			}
		}
		if bestCol >= 0 {
			if bestCol >= cols-bestCol {
				return paneRect{left: 0, right: bestCol}
			}
			return paneRect{left: bestCol, right: cols}
		}

		// Pass 3: vertical whitespace-gutter right sidebar (wide main pane on
		// the left, clean 2-cell blank channel across >= 90% of content rows,
		// and a consistently left-aligned sidebar column on the right).
		contentEnd := len(ls)
		for contentEnd > 12 && (ls[contentEnd-1].blank || isStatusBarLike(&ls[contentEnd-1])) {
			contentEnd--
		}
		if contentEnd >= 12 {
			bestX, bestAlign := -1, 0
			for x := cols * 50 / 100; x <= cols*82/100; x++ {
				gapOK, leftHit, rightHit, both, rightAligned := 0, 0, 0, 0, 0
				for i := 0; i < contentEnd; i++ {
					l := &ls[i]
					r0, r1 := l.runeAt(x-1), l.runeAt(x)
					if (r0 == 0 || r0 == ' ') && (r1 == 0 || r1 == ' ') {
						gapOK++
					}
					hasL := strings.TrimSpace(spansText(l.spans(0, x-1))) != ""
					rightText := l.from(x + 1)
					rightTrim := strings.TrimLeft(rightText, " ")
					hasR := rightTrim != ""
					if hasL {
						leftHit++
					}
					if hasR {
						rightHit++
						lead := width(rightText) - width(rightTrim)
						if lead <= 2 {
							rightAligned++
						}
					}
					if hasL && hasR {
						both++
					}
				}
				if gapOK*10 >= contentEnd*9 && leftHit >= 5 && rightHit >= 8 && both >= 4 && rightAligned >= 6 {
					if rightAligned > bestAlign || (rightAligned == bestAlign && x > bestX) {
						bestX, bestAlign = x, rightAligned
					}
				}
			}
			if bestX >= 0 {
				return paneRect{left: 0, right: bestX}
			}
		}
	}

	// Pass 4: 1-column right-edge scrollbar (│/┃/█/▐/▕/▒/░/║ at cols-1
	// preceded by space, without matching left-margin box borders).
	barHits, pairedLeft := 0, 0
	for i := range ls {
		rLast := ls[i].runeAt(cols - 1)
		if !isScrollbarRune(rLast) {
			continue
		}
		rPrev := ls[i].runeAt(cols - 2)
		if rPrev != 0 && rPrev != ' ' {
			continue
		}
		barHits++
		if isVertDivider(ls[i].runeAt(0)) {
			pairedLeft++
		}
	}
	if barHits*10 >= len(ls)*4 && pairedLeft*2 < barHits {
		return paneRect{left: 0, right: cols - 1, scrollbar: true}
	}
	return paneRect{}
}

func isScrollbarRune(r rune) bool {
	switch r {
	case '│', '┃', '║', '█', '▐', '▕', '▒', '░':
		return true
	}
	return false
}

func isVertDivider(r rune) bool {
	switch r {
	case '│', '┃', '║', '▏', '▕':
		return true
	}
	return false
}

// cropLines slices every line in ls to rect.
func cropLines(ls []line, rect paneRect) []line {
	if !rect.cropped() {
		return ls
	}
	out := make([]line, len(ls))
	for i := range ls {
		if rect.scrollbar && !isScrollbarRune(ls[i].runeAt(rect.right)) {
			out[i] = ls[i]
			continue
		}
		c1 := rect.right
		if c1 <= 0 {
			c1 = -1
		}
		r := ls[i].sliceRow(rect.left, c1)
		out[i] = newLine(r, ls[i].screen)
	}
	return out
}

// cropRows slices raw termlog rows to rect.
func cropRows(rows []termlog.Row, rect paneRect) []termlog.Row {
	if !rect.cropped() {
		return rows
	}
	out := make([]termlog.Row, len(rows))
	c1 := rect.right
	if c1 <= 0 {
		c1 = -1
	}
	for i, r := range rows {
		l := newLine(r, true)
		if rect.scrollbar && !isScrollbarRune(l.runeAt(rect.right)) {
			out[i] = r
			continue
		}
		out[i] = l.sliceRow(rect.left, c1)
	}
	return out
}

// --- Universal rule & box geometry primitives ---

func isRuleRune(r rune) bool {
	switch r {
	case '─', '━', '═', '┄', '┈', '╌', '╍', '⎯', '—', '―':
		return true
	}
	return false
}

// isHorizRule reports whether l is a full/wide horizontal divider rule
// (e.g. "────────────", "━━━━━━━━", "════════") at indent <= 2.
func isHorizRule(l *line) bool {
	if l.blank || l.indent > 2 {
		return false
	}
	t := strings.TrimSpace(l.text)
	if width(t) < 12 {
		return false
	}
	for _, r := range t {
		if !isRuleRune(r) {
			return false
		}
	}
	return true
}

// isBottomCapRule reports whether l is a block-drawn lower border edge such
// as OpenCode's "╹▀▀▀▀▀▀▀▀▀▀▀▀..." or "▀▀▀▀▀▀▀▀...", left-aligned or centered.
func isBottomCapRule(l *line) bool {
	if l.blank {
		return false
	}
	t := strings.TrimSpace(l.text)
	if width(t) < 12 {
		return false
	}
	blocks := 0
	for i, r := range t {
		if i == 0 && (r == '╹' || r == '┗' || r == '╰' || r == '└') {
			continue
		}
		if r == '▀' || r == '▄' || isRuleRune(r) {
			blocks++
			continue
		}
		return false
	}
	return blocks >= 10
}

// isMeterRule reports whether l is a horizontal progress/context-usage meter
// (e.g. "╌╌╌╌╌╌╌╌╌╌ 0% 2k/1.0M" or "▶─0.9%───┃───1M─").
func isMeterRule(l *line) bool {
	if l.blank {
		return false
	}
	t := strings.TrimSpace(l.text)
	ruleCount := 0
	for _, r := range t {
		if isRuleRune(r) {
			ruleCount++
		}
	}
	if ruleCount < 6 {
		return false
	}
	if strings.Contains(t, "%") {
		return true
	}
	return false
}

// labeledRule splits a horizontal rule with an embedded title/label such as
// "─── shell | developer ───" or "─ Worked for 1m 05s ───" into its label.
// Returns ("", false) when the line is not a labeled rule.
func labeledRule(l *line) (string, bool) {
	if l.blank || l.indent > 2 {
		return "", false
	}
	t := strings.TrimSpace(l.text)
	first, _ := utf8.DecodeRuneInString(t)
	if !isRuleRune(first) {
		return "", false
	}
	ruleCount, total := 0, 0
	for _, r := range t {
		total++
		if isRuleRune(r) {
			ruleCount++
		}
	}
	if ruleCount < 4 || ruleCount == total {
		return "", false
	}
	last, _ := utf8.DecodeLastRuneInString(t)
	if !isRuleRune(last) && ruleCount < 6 {
		return "", false
	}
	label := strings.TrimSpace(strings.TrimFunc(t, func(r rune) bool { return isRuleRune(r) || r == ' ' }))
	if label == "" {
		return "", false
	}
	return label, true
}

// spinnerLabeledRule checks whether l is a horizontal rule containing a
// live spinner label such as Pi's "── ⠋ Working ─────────".
func spinnerLabeledRule(l *line) (string, bool) {
	lbl, ok := labeledRule(l)
	if !ok {
		return "", false
	}
	r, sz := utf8.DecodeRuneInString(lbl)
	if r >= 0x2800 && r <= 0x28ff {
		return strings.TrimSpace(lbl[sz:]), true
	}
	if strings.ContainsRune(spinnerGlyphs, r) && strings.HasPrefix(lbl[sz:], " ") {
		rest := strings.TrimSpace(lbl[sz:])
		low := strings.ToLower(rest)
		if strings.Contains(rest, "…") || strings.Contains(low, "working") || strings.Contains(low, "thinking") || strings.Contains(low, "running") {
			return rest, true
		}
	}
	return "", false
}

// isBoxDivider reports whether l is an interior horizontal section divider
// inside a bordered box (e.g. "├─── Output ─────────┤").
func isBoxDivider(l *line) (string, bool) {
	if l.blank {
		return "", false
	}
	t := strings.TrimSpace(l.text)
	if width(t) < 6 {
		return "", false
	}
	first, s0 := utf8.DecodeRuneInString(t)
	last, s1 := utf8.DecodeLastRuneInString(t)
	if !((first == '├' && last == '┤') || (first == '╠' && last == '╣')) {
		return "", false
	}
	if strings.ContainsAny(t, "┼╬") {
		return "", false // box table divider
	}
	inner := t[s0 : len(t)-s1]
	label := strings.TrimSpace(strings.TrimFunc(inner, func(r rune) bool { return isRuleRune(r) || r == ' ' }))
	return label, true
}

// isBoxTop reports whether l opens a bordered rectangle (not a table with ┬).
func isBoxTop(l *line) bool {
	if l.blank {
		return false
	}
	t := strings.TrimSpace(l.text)
	if width(t) < 6 {
		return false
	}
	first, _ := utf8.DecodeRuneInString(t)
	last, _ := utf8.DecodeLastRuneInString(t)
	okCorners := (first == '╭' && last == '╮') || (first == '┌' && last == '┐') || (first == '╔' && last == '╗') || (first == '┏' && last == '┓')
	if !okCorners {
		return false
	}
	if strings.ContainsAny(t, "┬╦┳") {
		return false // box table, not a generic card/box
	}
	ruleCount := 0
	for _, r := range t {
		if isRuleRune(r) {
			ruleCount++
		}
	}
	return ruleCount >= 3
}

// boxTopTitle extracts an optional title embedded in a box top border like
// "╭─ Read src/main.go ─────────╮".
func boxTopTitle(l *line) string {
	t := strings.TrimSpace(l.text)
	if len(t) == 0 {
		return ""
	}
	_, s0 := utf8.DecodeRuneInString(t)
	_, s1 := utf8.DecodeLastRuneInString(t)
	if s0+s1 >= len(t) {
		return ""
	}
	inner := t[s0 : len(t)-s1]
	return strings.TrimSpace(strings.TrimFunc(inner, func(r rune) bool { return isRuleRune(r) || r == ' ' }))
}

// isBoxBottom reports whether l closes a bordered rectangle.
func isBoxBottom(l *line) bool {
	if l.blank {
		return false
	}
	t := strings.TrimSpace(l.text)
	if width(t) < 6 {
		return false
	}
	first, _ := utf8.DecodeRuneInString(t)
	last, _ := utf8.DecodeLastRuneInString(t)
	return (first == '╰' && last == '╯') || (first == '└' && last == '┘') || (first == '╚' && last == '╝') || (first == '┗' && last == '┛')
}

// isBoxSide reports whether l is an interior row of a box starting at indent col.
func isBoxSide(l *line, col int) bool {
	if l.blank {
		return false
	}
	r := l.runeAt(col)
	return r == '│' || r == '┃' || r == '║'
}

// stripBoxRow strips left and optional right box borders from l, returning a
// fresh line whose text starts at column 0.
func stripBoxRow(l *line, boxCol int) line {
	c0 := boxCol + 1
	// Skip a single padding space inside the left border if present.
	if l.runeAt(c0) == ' ' {
		c0++
	}
	c1 := -1
	if r, size := utf8.DecodeLastRuneInString(l.text); r == '│' || r == '┃' || r == '║' {
		before := l.text[:len(l.text)-size]
		c1 = width(before)
	}
	spans := trimSpans(l.spans(c0, c1))
	row := l.row
	row.Spans = spans
	return newLine(row, l.screen)
}
