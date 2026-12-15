package tuidoc

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/ChrAlpha/tuidoc/internal/termlog"
)

// Parse de-renders a session's rows into a document using the universal
// vendor-agnostic rule engine. The agent argument only populates Doc.Agent
// metadata and does not influence parsing.
func Parse(agent string, sealed, screen []termlog.Row, alt bool) Doc {
	d, _ := ParseWithProfile(sealed, screen, alt)
	d.Agent = agent
	return d
}

// ParseUniversal de-renders any coding agent's terminal rows into a document
// with zero agent-specific configuration.
func ParseUniversal(sealed, screen []termlog.Row, alt bool) Doc {
	d, _ := ParseWithProfile(sealed, screen, alt)
	return d
}

// ParseWithProfile parses sealed and screen rows using the universal rule
// engine and also returns the visual Profile inferred from the session.
func ParseWithProfile(sealed, screen []termlog.Row, alt bool) (Doc, Profile) {
	ls := make([]line, len(sealed))
	cols := 0
	for i, r := range sealed {
		ls[i] = newLine(r, false)
		cols = max(cols, ls[i].extent)
	}
	p := newParser(ls, cols, screen, alt)
	regions, live := p.parse(0)
	return p.doc(regions, live), p.prof
}

// parser holds the state of one universal parse pass.
type parser struct {
	ls         []line
	nSealed    int
	alt        bool
	altOverlay bool          // true when alt screen is a transient modal/dialog overlay
	screen     []termlog.Row // raw alt screen rows when altOverlay is set
	cols       int
	prof       Profile
	prose      prose
}

func newParser(sealed []line, cols int, screen []termlog.Row, alt bool) *parser {
	// Make a fresh slice header so canvas normalization never mutates caller-owned
	// sealed rows across parses.
	ls := make([]line, len(sealed), len(sealed)+len(screen))
	copy(ls, sealed)
	p := &parser{ls: ls, nSealed: len(sealed), alt: alt, cols: cols}
	splitPane := false
	if alt {
		// Inspect the raw alt-screen with the shared classifier used by both
		// static parsing and incremental Viewport/Tracker tracking.
		_, isSplit, canvasBg, sls, isOverlay := classifyAltScreen(screen, paneRect{}, len(sealed) > 0)
		splitPane = isSplit
		if isOverlay {
			p.altOverlay = true
			p.screen = screen
			sealedCanvas := detectCanvasBg(p.ls)
			for i := range p.ls {
				p.ls[i].applyCanvasBg(sealedCanvas)
			}
			p.prof = calibrate(p.ls, p.nSealed, false, sealedCanvas)
			p.prose = prose{bodyFg: p.prof.BodyFg, codeFg: p.prof.CodeFg, canvasBg: sealedCanvas, cols: p.cols}
			return p
		}
		if canvasBg != "" {
			for i := range p.ls {
				p.ls[i].applyCanvasBg(canvasBg)
			}
		}
		for i := range sls {
			p.cols = max(p.cols, sls[i].extent)
			p.ls = append(p.ls, sls[i])
		}
		p.prof = calibrate(p.ls, p.nSealed, splitPane, canvasBg)
		p.prose = prose{bodyFg: p.prof.BodyFg, codeFg: p.prof.CodeFg, canvasBg: canvasBg, cols: p.cols}
		return p
	}
	for _, r := range screen {
		l := newLine(r, true)
		p.cols = max(p.cols, l.extent)
		p.ls = append(p.ls, l)
	}
	canvasBg := detectCanvasBg(p.ls)
	for i := range p.ls {
		p.ls[i].applyCanvasBg(canvasBg)
	}
	p.prof = calibrate(p.ls, p.nSealed, splitPane, canvasBg)
	p.prose = prose{bodyFg: p.prof.BodyFg, codeFg: p.prof.CodeFg, canvasBg: canvasBg, cols: p.cols}
	return p
}

type region struct {
	start, end int
	turn       *Turn
	header     Header
}

func (p *parser) parse(from int) ([]region, *Live) {
	chrome, live, composer := p.chrome(from)
	var regions []region
	start, skip := from, -1
	if from < len(p.ls) && p.ls[from].blank && p.userStart(from, chrome, from, 0) {
		skip = from + 1
	}
	prevEpoch := 0
	if from > 0 {
		for k := from - 1; k >= 0; k-- {
			if !p.ls[k].blank && p.ls[k].row.Epoch > 0 {
				prevEpoch = p.ls[k].row.Epoch
				break
			}
		}
		if prevEpoch == 0 && from-1 < len(p.ls) {
			prevEpoch = p.ls[from-1].row.Epoch
		}
	} else if from < len(p.ls) {
		prevEpoch = p.ls[from].row.Epoch
	}
	startPrevEpoch := prevEpoch
	if from < len(p.ls) && !p.ls[from].blank && p.ls[from].row.Epoch > prevEpoch {
		prevEpoch = p.ls[from].row.Epoch
	}
	for i := from + 1; i < len(p.ls); i++ {
		if i == skip {
			if !p.ls[i].blank && p.ls[i].row.Epoch > prevEpoch {
				prevEpoch = p.ls[i].row.Epoch
			}
			continue
		}
		if chrome[i-from] {
			continue
		}
		if p.userStart(i, chrome, from, prevEpoch) {
			regions = append(regions, p.region(start, i, chrome[start-from:i-from], startPrevEpoch))
			start = i
			startPrevEpoch = prevEpoch
			if p.ls[i].blank {
				skip = i + 1
			}
		}
		if !p.ls[i].blank && p.ls[i].row.Epoch > prevEpoch {
			prevEpoch = p.ls[i].row.Epoch
		}
	}
	regions = append(regions, p.region(start, len(p.ls), chrome[start-from:], startPrevEpoch))
	if live == nil {
		return regions, nil
	}
	// A screen without a composer shows a dialog in place of it only when the
	// trailing unrecognized raw screen rows have dialog evidence.
	if !composer && len(regions) > 0 && len(live.Dialog) == 0 {
		if t := regions[len(regions)-1].turn; t != nil {
			for len(t.Items) > 0 {
				it := t.Items[len(t.Items)-1]
				if it.Kind != KindRaw || !p.shown(it.Rows) {
					break
				}
				live.Dialog = append(append([]termlog.Row(nil), it.Rows...), live.Dialog...)
				t.Items = t.Items[:len(t.Items)-1]
			}
			if len(t.Items) == 0 && t.User == nil && t.Footer == nil {
				regions[len(regions)-1].turn = nil
			}
		}
	}
	return regions, live
}

func (p *parser) shown(rows []termlog.Row) bool {
	ids := make(map[termlog.RowID]bool, len(p.ls)-p.nSealed)
	for i := p.nSealed; i < len(p.ls); i++ {
		ids[p.ls[i].row.ID] = true
	}
	for _, r := range rows {
		if !ids[r.ID] {
			return false
		}
	}
	return len(rows) > 0
}

// chrome marks non-conversation UI chrome (live and sealed composers, status
// bars, spinners, meter rules, and positive live dialogs) from ls[from] onward.
func (p *parser) chrome(from int) ([]bool, *Live, bool) {
	n := len(p.ls)
	marks := make([]bool, n-from)
	var live *Live
	switch {
	case p.altOverlay:
		live = &Live{Alt: true, Dialog: trimRows(p.screen)}
	case n > p.nSealed:
		live = &Live{Alt: p.alt}
	}

	// 1. Live bottom composer on screen (all 4 geometric patterns).
	composer := false
	liveCompStart := n
	if !p.altOverlay && n > p.nSealed {
		screenStart := max(from, p.nSealed)
		if comp, ok := findBottomComposer(p.ls[screenStart:n]); ok {
			composer = true
			absStart := screenStart + comp.start
			absInStart := screenStart + comp.inputStart
			absInEnd := screenStart + comp.inputEnd
			liveCompStart = absStart
			for j := absStart; j < n; j++ {
				marks[j-from] = true
			}
			if comp.status != "" && live != nil {
				live.Status = comp.status
			}
			live.Draft = extractDraft(p.ls[absInStart:absInEnd], comp)
		}
	}

	// 2. Scan rows before live composer for spinners, meter rules, sealed
	// composer boxes, and live rule-topped dialogs with positive dialog cues.
	for i := from; i < liveCompStart; i++ {
		l := &p.ls[i]
		if st, ok := spinnerLabeledRule(l); ok {
			marks[i-from] = true
			if l.screen && live != nil && live.Status == "" {
				live.Status = st
			}
			continue
		}
		if text, ok := matchSpinner(l); ok {
			marks[i-from] = true
			if l.screen && live != nil && live.Status == "" {
				live.Status = text
			}
			for i+1 < liveCompStart && p.ls[i+1].indent >= 2 && (p.ls[i+1].startsWith(2, "⎿") || p.ls[i+1].startsWith(2, "└")) {
				i++
				marks[i-from] = true
			}
			continue
		}
		if isMeterRule(l) {
			marks[i-from] = true
			continue
		}
		if !isHorizRule(l) {
			continue
		}
		// Sealed composer box: horizontal rule + prompt/input + optional closing rule + status lines.
		if end := p.sealedComposerEnd(i, liveCompStart); end >= 0 {
			for j := i; j <= end; j++ {
				marks[j-from] = true
			}
			j := end + 1
			for j < liveCompStart && !p.ls[j].blank && !p.structural(j) {
				marks[j-from] = true
				j++
			}
			i = j - 1
			continue
		}
		// On the live screen with no composer below, only promote the rows below
		// a horizontal rule to Live.Dialog when they hold positive dialog evidence
		// (choices, confirmation, login, or help overlay) — never a tool or turn.
		if l.screen && !composer && live != nil && looksLikeDialogBlock(p.ls[i+1:n]) {
			for j := i; j < n; j++ {
				marks[j-from] = true
			}
			for j := i + 1; j < n; j++ {
				live.Dialog = append(live.Dialog, p.ls[j].row)
			}
			live.Dialog = trimRows(live.Dialog)
			return marks, live, false
		}
	}

	// 3. On a live screen with no composer and no rule-topped dialog, check if
	// the live screen holds a bordered interactive dialog box (e.g. inline
	// trust/auth modal) or is itself a full-screen picker/dialog.
	if !p.altOverlay && !composer && live != nil && len(live.Dialog) == 0 && n > p.nSealed {
		screenStart := max(from, p.nSealed)
		// First check for a standalone bordered modal box near the bottom of the live screen.
		foundBox := false
		for top := screenStart; top < n; top++ {
			if !isBoxTop(&p.ls[top]) {
				continue
			}
			for bot := top + 1; bot < n && bot-top <= 24; bot++ {
				if isBoxBottom(&p.ls[bot]) {
					inner := stripBoxSlice(p.ls[top+1:bot], p.ls[top].indent)
					if looksLikeDialogBlock(inner) {
						for j := top; j <= bot; j++ {
							marks[j-from] = true
							live.Dialog = append(live.Dialog, p.ls[j].row)
						}
						live.Dialog = trimRows(live.Dialog)
						foundBox = true
					}
					break
				}
			}
			if foundBox {
				break
			}
		}
		if !foundBox && looksLikeDialogBlock(p.ls[screenStart:n]) {
			dlgStart := screenStart
			for dlgStart < n && p.ls[dlgStart].blank {
				dlgStart++
			}
			if bn, _ := matchBanner(p.ls, dlgStart); bn > 0 {
				dlgStart += bn
			}
			for j := dlgStart; j < n; j++ {
				marks[j-from] = true
				live.Dialog = append(live.Dialog, p.ls[j].row)
			}
			live.Dialog = trimRows(live.Dialog)
		}
		// Peel any trailing bottom status bar row(s) on a live screen without a
		// composer (e.g. OpenCode v1 --mini's shaded status bar "BUILD ... ctrl+p cmd").
		if len(live.Dialog) == 0 {
			j := n - 1
			for j >= screenStart && p.ls[j].blank {
				j--
			}
			if j >= screenStart && isStatusBarLike(&p.ls[j]) && (p.ls[j].bg != "" || isKeybindHint(p.ls[j].text)) {
				marks[j-from] = true
			}
		}
	}
	return marks, live, composer
}

func (p *parser) sealedComposerEnd(i, limit int) int {
	const most = 30
	if i+1 >= limit {
		return -1
	}
	next := &p.ls[i+1]
	if next.screen {
		return -1
	}
	isPrompt := false
	if next.indent <= 2 && next.bg == "" {
		if _, after, ok := matchPromptGlyph(strings.TrimSpace(next.text)); ok && !isDialogOption(next.from(next.indent+after)) {
			rest := strings.TrimSpace(next.from(next.indent + after))
			// In a bare-prompt session (no shaded UserBg), a non-empty,
			// non-muted prompt line after a rule is an echoed user message,
			// never a sealed composer box to discard.
			if p.prof.UserBg == "" && rest != "" && !allMutedText(next, next.indent+after) {
				return -1
			}
			isPrompt = true
		}
	}
	if !isPrompt {
		for j := i + 2; j < limit && j-i <= 10; j++ {
			if isHorizRule(&p.ls[j]) {
				if j+1 < limit && isStatusBarLike(&p.ls[j+1]) && hasComposerInputEvidence(p.ls[i+1:j]) {
					return j
				}
				break
			}
		}
		return -1
	}
	for j := i + 2; j < limit && j-i <= most; j++ {
		if p.isPromptOnBg(j) || isBoxTop(&p.ls[j]) || isFooterLine(&p.ls[j]) {
			break
		}
		if isHorizRule(&p.ls[j]) {
			return j
		}
	}
	return i + 1
}

func extractDraft(ls []line, comp composerSpan) string {
	if comp.boxed && len(ls) > 0 {
		ls = stripBoxSlice(ls, ls[0].indent)
	}
	var out []string
	allMuted := true
	for i := range ls {
		l := &ls[i]
		// Skip internal composer metadata bar (e.g. OpenCode's "┃  Build auto · Probe Model bench").
		tTrim := strings.TrimSpace(l.text)
		innerTrim := tTrim
		if strings.HasPrefix(innerTrim, "┃") || strings.HasPrefix(innerTrim, "▌") {
			_, sz := utf8.DecodeRuneInString(innerTrim)
			innerTrim = strings.TrimSpace(innerTrim[sz:])
		}
		if i == len(ls)-1 && len(ls) >= 2 && isComposerMetaRow(innerTrim) {
			continue
		}
		startCol := 0
		if i == 0 && comp.glyph == ":::" && isBadgePromptLine(l) {
			startCol = badgePromptEndCol(l)
		} else if i == 0 || strings.HasPrefix(tTrim, "┃") || strings.HasPrefix(tTrim, "▌") || (comp.glyph == ":::" && strings.HasPrefix(tTrim, ":::")) {
			col := l.indent
			if strings.HasPrefix(tTrim, "┃") || strings.HasPrefix(tTrim, "▌") {
				col++
				for col < l.width && isSpace(l.runeAt(col)) {
					col++
				}
				tTrim = strings.TrimSpace(l.from(col))
			}
			if _, after, ok := matchPromptGlyph(tTrim); ok {
				startCol = col + after
			} else if comp.glyph == "*" && strings.HasPrefix(tTrim, "* ") {
				startCol = col + 2
			} else if col > 0 {
				startCol = col
			}
		} else if comp.glyph != "" {
			if l.indent >= width(comp.glyph)+1 {
				startCol = width(comp.glyph) + 1
			}
		}
		rawText := l.from(startCol)
		// A right-aligned shortcut hint far past the empty input cursor (e.g.
		// omp's "╰─        ⇧⇥ to change thinking effort") is chrome, not draft.
		if len(ls) == 1 && strings.HasPrefix(rawText, "        ") {
			continue
		}
		for _, s := range l.spans(startCol, -1) {
			if strings.TrimSpace(s.T) != "" && !isMuted(s) && s.A&attrInverse == 0 {
				allMuted = false
			}
		}
		out = append(out, strings.TrimRightFunc(rawText, unicode.IsSpace))
	}
	if allMuted {
		return ""
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}

func isComposerMetaRow(s string) bool {
	if s == "" || !strings.Contains(s, " · ") {
		return false
	}
	low := strings.ToLower(s)
	return strings.Contains(low, "auto") || strings.Contains(low, "build") ||
		strings.Contains(low, "plan") || strings.Contains(low, "model")
}

func (p *parser) structural(i int) bool {
	l := &p.ls[i]
	if n, _ := matchBanner(p.ls, i); n > 0 {
		return true
	}
	if _, ok := matchFooter(l); ok {
		return true
	}
	if _, _, ok := matchNotice(l); ok {
		return true
	}
	return p.isPromptOnBg(i) || isEntryBullet(l) || isCollapsedSummary(l) || isBoxTop(l)
}

func (p *parser) isPromptOnBg(i int) bool {
	if i < 0 || i >= len(p.ls) {
		return false
	}
	l := &p.ls[i]
	if l.blank || l.indent > 2 {
		return false
	}
	bg := l.bg
	if bg == "" && l.first().Bg != p.prof.CanvasBg {
		bg = l.first().Bg
	}
	if bg == "" {
		return false
	}
	_, after, ok := matchPromptGlyph(strings.TrimSpace(l.text))
	return ok && !isDialogOption(l.from(l.indent+after))
}

// userStart reports whether ls[i] begins an echoed user message under any of
// the six universal user-message idioms, strictly bounded within
// [from, from+len(chrome)):
//
//	U1: prompt glyph on elevated background band (optional blank padding row above)
//	U2: uniform elevated shaded band matching calibrated UserBg (no prompt glyph required)
//	U3: left accent bar matching calibrated UserBar/UserBarFg (indent <= 2)
//	U4: explicit role label (You:, User:, Human:)
//	U5: bare prompt glyph at margin (when no shaded UserBg is used)
//	U6: PTY-input Epoch boundary fallback when no visual user style exists (e.g. Pi)
func (p *parser) userStart(i int, chrome []bool, from, prevEpoch int) bool {
	limit := min(len(p.ls), from+len(chrome))
	if i < from || i >= limit || chrome[i-from] {
		return false
	}
	l := &p.ls[i]

	// U1: Prompt glyph on an elevated background, or a blank padding row of
	// that same background immediately above it.
	if p.isPromptOnBg(i) {
		return true
	}
	if l.blank && l.bg != "" && i+1 < limit && !chrome[i+1-from] && p.isPromptOnBg(i+1) {
		nextBg := p.ls[i+1].bg
		if nextBg == "" && p.ls[i+1].first().Bg != p.prof.CanvasBg {
			nextBg = p.ls[i+1].first().Bg
		}
		if nextBg == l.bg {
			return true
		}
	}

	// U2: Uniform elevated shaded user band matching calibrated UserBg.
	if p.prof.UserBg != "" && l.bg == p.prof.UserBg {
		if i > from && !chrome[i-1-from] && p.ls[i-1].bg == p.prof.UserBg {
			return false
		}
		j := i
		for j < limit && !chrome[j-from] && p.ls[j].bg == p.prof.UserBg {
			j++
		}
		band := p.ls[i:j]
		if bandHasText(band) && !looksLikeToolCard(band) && !looksLikeBoxTable(band) &&
			!looksLikeSyntaxCode(band, p.prof.BodyFg) && !looksLikeBannerContent(band) && !isBoxTop(&band[0]) {
			return true
		}
		return false
	}

	// U3: Left accent bar user bubble matching calibrated UserBar (indent <= 2, excluding closed boxes).
	if p.prof.UserBar != "" && l.indent <= 2 && !isClosedBoxRow(p.ls, i) {
		t := strings.TrimSpace(l.text)
		sp, _ := l.firstNonSpaceSpan()
		if strings.HasPrefix(t, p.prof.UserBar) && sp.Fg == p.prof.UserBarFg && (p.prof.UserBar != "│" || !isAllItalicRow(l)) {
			if i > from && !chrome[i-1-from] && p.ls[i-1].indent == l.indent && !isClosedBoxRow(p.ls, i-1) {
				pt := strings.TrimSpace(p.ls[i-1].text)
				psp, _ := p.ls[i-1].firstNonSpaceSpan()
				if strings.HasPrefix(pt, p.prof.UserBar) && psp.Fg == p.prof.UserBarFg {
					return false
				}
			}
			j := i
			for j < limit && !chrome[j-from] && p.ls[j].indent == l.indent && !isClosedBoxRow(p.ls, j) && strings.HasPrefix(strings.TrimSpace(p.ls[j].text), p.prof.UserBar) {
				j++
			}
			if !looksLikeToolCard(p.ls[i:j]) && !looksLikeThinking(p.ls[i:j]) {
				return true
			}
			return false
		}
	}

	// U4: Explicit role header ("You:", "User:", "Human:").
	if !l.blank && l.indent <= 2 {
		t := strings.TrimSpace(l.text)
		if strings.HasPrefix(t, "You:") || strings.HasPrefix(t, "User:") || strings.HasPrefix(t, "Human:") ||
			((t == "You" || t == "User" || t == "Human") && (l.first().A&attrBold != 0 || l.bg != "")) {
			return true
		}
		if lbl, ok := labeledRule(l); ok && roleUserRE.MatchString(lbl) {
			return true
		}
	}

	// U5: Bare prompt glyph at margin when the session uses no shaded UserBg.
	if p.prof.UserBg == "" && !l.blank && l.indent == 0 && l.bg == "" {
		if i > from && !p.ls[i-1].blank && !chrome[i-1-from] && !isHorizRule(&p.ls[i-1]) {
			return false
		}
		if g, after, ok := matchPromptGlyph(l.text); ok {
			rest := strings.TrimSpace(l.from(after))
			if rest == "" || isDialogOption(rest) {
				return false
			}
			if len(g) > 1 && strings.HasSuffix(g, ">") {
				afterRule := i > from && isHorizRule(&p.ls[i-1])
				if p.prof.PromptGlyph != g && !afterRule {
					return false
				}
			}
			if g == ">" {
				if p.prof.PromptGlyph != ">" && p.prof.PromptGlyph != "" {
					return false
				}
				// Allow colored ">" user prompts when their foreground matches the
				// live composer's calibrated PromptFg (e.g. Aider's green "> ") or
				// immediately follows a horizontal divider rule, while rejecting
				// colored Markdown blockquotes (e.g. Goose's p9 "> quoted").
				if sp, ok := l.spanAt(after); ok && sp.A&attrItalic != 0 {
					return false
				}
				if sp, ok := l.spanAt(after); ok && sp.Fg != p.prof.BodyFg && !isGray(sp.Fg) {
					matchesPrompt := p.prof.PromptFg != "" && sp.Fg == p.prof.PromptFg
					afterRule := i > from && isHorizRule(&p.ls[i-1])
					if !matchesPrompt && !afterRule {
						return false
					}
				}
			}
			return true
		}
	}

	// U6: PTY-input Epoch boundary fallback for TUIs whose echoed user text
	// is visually indistinguishable from plain prose (e.g. Pi 1.8.0 default).
	if !p.prof.HasVisualUser && !l.blank && l.row.Epoch >= 2 && prevEpoch >= 1 && l.row.Epoch > prevEpoch {
		if l.indent <= 2 && l.bg == "" && !isHorizRule(l) && !isBoxTop(l) && !isEntryBullet(l) &&
			!isStandaloneTool(l) && !isCollapsedSummary(l) && !isFooterLine(l) && !isNoticeLine(l) && !isSpinnerLine(l) {
			sp, _ := l.firstNonSpaceSpan()
			// Plain unstyled paragraph (not a bold/colored heading or muted status).
			if sp.A&(attrBold|attrItalic|attrUnderline|attrFaint) == 0 && (sp.Fg == p.prof.BodyFg || isGray(sp.Fg)) {
				return true
			}
		}
	}

	return false
}

var collapsedRE = regexp.MustCompile(`\[(?:Pasted [^\]]*|Image #\d+)\]`)

func (p *parser) region(start, end int, chrome []bool, prevEpoch int) region {
	reg := region{start: start, end: end}
	t := &Turn{Items: []Item{}}
	i := start

	if p.userStart(i, chrome, start, prevEpoch) {
		var u *User
		var idRow *line
		u, idRow, i = p.consumeUser(i, end, start, chrome)
		if u != nil {
			t.User = u
			t.ID = "t" + itemID(idRow)[1:]
			for k := start; k < i; k++ {
				t.Live = t.Live || p.ls[k].screen
			}
		}
	}

	var entry []*line
	var entryIndent int
	var proseRun []*line
	var pending []*line
	var raw []*line
	var footer *line

	flush := func() {
		if entry != nil {
			if it := p.buildBulletItem(entry); it.Kind != "" {
				it.ID = itemID(entry[0])
				t.Items = append(t.Items, it)
			}
		}
		if proseRun != nil {
			ms := make([]mrow, len(proseRun))
			for k, l := range proseRun {
				ms[k] = mrow{l, 0}
			}
			if blocks := p.prose.blocks(ms); len(blocks) > 0 {
				t.Items = append(t.Items, Item{Kind: KindText, ID: itemID(proseRun[0]), Blocks: blocks})
			}
		}
		if raw != nil {
			rows := make([]termlog.Row, len(raw))
			for k, l := range raw {
				rows[k] = l.row
			}
			t.Items = append(t.Items, Item{Kind: KindRaw, ID: itemID(raw[0]), Rows: rows})
		}
		entry, proseRun, raw, pending = nil, nil, nil, nil
	}

	for ; i < end; i++ {
		l := &p.ls[i]
		if chrome[i-start] {
			flush()
			continue
		}
		if l.screen && !l.blank {
			t.Live = true
		}
		if l.blank {
			if entry != nil || proseRun != nil || raw != nil {
				pending = append(pending, l)
			}
			continue
		}

		// Banner before Turn 1 (or startup banner).
		if t.User == nil {
			if n, h := matchBanner(p.ls, i); n > 0 && i+n <= end {
				flush()
				reg.header = mergeHeader(reg.header, h)
				i += n - 1
				continue
			}
		}

		// Bare horizontal rule or half-block card cap between sections.
		if (isHorizRule(l) || isBottomCapRule(l)) && (entry == nil || isBottomCapRule(l)) {
			flush()
			continue
		}

		// Turn footer ("Worked for 8s • 14:48", "▸ Worked for <1s", "⏱ 0.72s", "▣ Build · Model · 2.2s").
		if f, ok := matchFooter(l); ok {
			flush()
			if t.Footer != nil {
				t.Items = append(t.Items, Item{Kind: KindNotice, ID: itemID(footer), Level: LevelInfo, Text: t.Footer.Text})
			}
			t.Footer, footer = &f, l
			continue
		}

		// System notice / interruption / startup WARNING diagnostic (with wrapped lines),
		// standalone non-tool status rows (e.g. "✓ extensions ready", "⏳ ..."), or
		// muted thought-only collapsed summaries ("+ 1 thought").
		if level, text, ok := matchNotice(l); ok {
			// Guard against stealing a custom-named tool with indented output lines.
			hasChildBody := i+1 < end && !chrome[i+1-start] && !p.ls[i+1].blank && p.ls[i+1].indent >= l.indent+2
			if !(hasChildBody && isStatusGlyphNotice(l)) {
				flush()
				j := i + 1
				if strings.HasPrefix(strings.TrimSpace(l.text), "WARNING:") || strings.HasPrefix(strings.TrimSpace(l.text), "ERROR:") {
					var parts []string
					parts = append(parts, text)
					for j < end && !chrome[j-start] && !p.ls[j].blank && !p.structural(j) && !isHorizRule(&p.ls[j]) {
						parts = append(parts, strings.TrimSpace(p.ls[j].text))
						j++
					}
					text = strings.Join(parts, " ")
					i = j - 1
				}
				t.Items = append(t.Items, Item{Kind: KindNotice, ID: itemID(l), Level: level, Text: text})
				continue
			}
		}

		// Explicit assistant role divider ("Assistant:", "── Assistant ──").
		if l.indent <= 2 && roleAssistRE.MatchString(strings.TrimSpace(l.text)) {
			flush()
			continue
		}
		if lbl, ok := labeledRule(l); ok && roleAssistRE.MatchString(lbl) {
			flush()
			continue
		}

		// Collapsed muted tool summary ("Listed 1 directory", "+ 2 thoughts, 1 read").
		if isCollapsedSummary(l) {
			flush()
			it := parseCollapsedSummary(l)
			it.ID = itemID(l)
			t.Items = append(t.Items, it)
			continue
		}

		// Standalone announcement/update notice block (e.g. rule-framed "Update Available / New version ...").
		if entry == nil && proseRun == nil && isExplicitNoticeLead(l.text) && !strings.HasPrefix(strings.TrimSpace(l.text), "WARNING:") && !strings.HasPrefix(strings.TrimSpace(l.text), "ERROR:") {
			flush()
			j := i + 1
			for j < end && !chrome[j-start] && !p.ls[j].blank && !isHorizRule(&p.ls[j]) && !p.structural(j) {
				j++
			}
			t.Items = append(t.Items, Item{Kind: KindNotice, ID: itemID(l), Level: LevelInfo, Text: joinNonBlankLines(p.ls[i:j])})
			i = j - 1
			continue
		}

		// Container 1: Non-table bordered box (╭──╮ ... ╰──╯).
		if isBoxTop(l) && entry == nil {
			if closeIdx := findBoxClose(p.ls, i, end, chrome, start); closeIdx > i {
				flush()
				if it, ok := p.parseBoxedContainer(i, closeIdx); ok {
					t.Items = append(t.Items, it)
				}
				i = closeIdx
				continue
			}
		}

		// Container 2: Labeled horizontal divider tool ONLY when the label has
		// positive tool evidence (never a meter or arbitrary divider).
		if lbl, ok := labeledRule(l); ok && entry == nil {
			var nextLine *line
			if i+1 < end {
				nextLine = &p.ls[i+1]
			}
			if isDividerToolLabel(lbl, nextLine) {
				flush()
				bodyEnd := i + 1
				var body []*line
				for bodyEnd < end && !chrome[bodyEnd-start] {
					bl := &p.ls[bodyEnd]
					if p.userStart(bodyEnd, chrome, start, prevEpoch) {
						break
					}
					if _, nextDiv := labeledRule(bl); nextDiv {
						break
					}
					if isHorizRule(bl) || isMeterRule(bl) || isBoxTop(bl) || isEntryBullet(bl) || isCollapsedSummary(bl) {
						break
					}
					if _, ok := matchFooter(bl); ok {
						break
					}
					if _, _, ok := matchNotice(bl); ok {
						break
					}
					if hashHeading(bl.text) > 0 {
						break
					}
					if bl.blank && bodyEnd+1 < end && p.ls[bodyEnd+1].blank {
						break
					}
					body = append(body, bl)
					bodyEnd++
				}
				it := parseDividerTool(lbl, body)
				it.ID = itemID(l)
				t.Items = append(t.Items, it)
				i = bodyEnd - 1
				continue
			}
			// Unrecognized decorative divider: drop cleanly without swallowing text.
			flush()
			continue
		}

		// Container 3: Uniform elevated tinted background card (not UserBg, not inside an open bullet entry).
		if l.bg != "" && l.bg != p.prof.UserBg && entry == nil {
			j := i
			for j < end && !chrome[j-start] && p.ls[j].bg == l.bg {
				j++
			}
			card := p.ls[i:j]
			if looksLikeToolCard(card) {
				flush()
				if it, ok := p.buildShadedToolCard(card, l.bg); ok {
					t.Items = append(t.Items, it)
				}
				i = j - 1
				continue
			}
			if looksLikeThinking(card) {
				flush()
				t.Items = append(t.Items, Item{Kind: KindNotice, ID: itemID(&card[0]), Level: LevelInfo, Text: joinNonBlankLines(card)})
				i = j - 1
				continue
			}
		}

		// Container 3b: Elevated card whose bg equals UserBg ONLY when it is
		// clearly a tool card (e.g. OpenCode v1 uses #141414 for BOTH user
		// bubbles and "$ cmd" tool cards!).
		if l.bg != "" && l.bg == p.prof.UserBg && entry == nil {
			j := i
			for j < end && !chrome[j-start] && p.ls[j].bg == l.bg {
				j++
			}
			card := p.ls[i:j]
			if looksLikeToolCard(card) {
				flush()
				if it, ok := p.buildShadedToolCard(card, l.bg); ok {
					t.Items = append(t.Items, it)
				}
				i = j - 1
				continue
			}
		}

		// Container 4: Bullet-headed entry (●, •, ◆, ✦ at col 0; ▸, ✓, ✗, ⚙, →, ←, ✱ at indent <= 2).
		if isEntryBullet(l) && (entry == nil || l.indent <= entryIndent) {
			flush()
			entry = []*line{l}
			entryIndent = l.indent
			continue
		}
		if entry != nil && l.indent >= entryIndent+2 {
			entry = append(append(entry, pending...), l)
			pending = nil
			continue
		}
		if entry != nil {
			flush()
		}

		// Container 5: Left-accent-bar block (┃ or ▌ at indent <= 2).
		if l.indent <= 2 {
			tTrim := strings.TrimSpace(l.text)
			if strings.HasPrefix(tTrim, "┃ ") || strings.HasPrefix(tTrim, "▌ ") || tTrim == "┃" || tTrim == "▌" {
				bar, _ := utf8.DecodeRuneInString(tTrim)
				j := i
				for j < end && !chrome[j-start] && p.ls[j].indent == l.indent && strings.HasPrefix(strings.TrimSpace(p.ls[j].text), string(bar)) {
					j++
				}
				stripped := make([]line, j-i)
				ptrs := make([]*line, j-i)
				for k := i; k < j; k++ {
					stripped[k-i] = stripLeftBar(&p.ls[k])
					ptrs[k-i] = &stripped[k-i]
				}
				if looksLikeToolCard(stripped) {
					flush()
					var nonBlank []*line
					for _, pl := range ptrs {
						if len(nonBlank) == 0 && pl.blank {
							continue
						}
						nonBlank = append(nonBlank, pl)
					}
					for len(nonBlank) > 0 && nonBlank[len(nonBlank)-1].blank {
						nonBlank = nonBlank[:len(nonBlank)-1]
					}
					if len(nonBlank) > 0 {
						it := parseToolBlock(nonBlank, 0, p.cols, "")
						it.ID = itemID(&p.ls[i])
						t.Items = append(t.Items, it)
					}
					i = j - 1
					continue
				}
				if looksLikeThinking(stripped) {
					flush()
					t.Items = append(t.Items, Item{Kind: KindNotice, ID: itemID(&p.ls[i]), Level: LevelInfo, Text: joinNonBlankLines(stripped)})
					i = j - 1
					continue
				}
			}
		}

		// Fallback: col-0/relative-margin prose & standalone tools (for non-bullet
		// agents) or raw rows (for bullet agents).
		if !p.prof.BulletMode {
			if isStandaloneTool(l) {
				flush()
				j := i + 1
				isDollar := strings.HasPrefix(strings.TrimSpace(l.text), "$ ")
				blanks := 0
				for j < end && !chrome[j-start] {
					bl := &p.ls[j]
					if bl.blank {
						blanks++
						if blanks > 1 {
							break
						}
						j++
						continue
					}
					if p.userStart(j, chrome, start, prevEpoch) || isHorizRule(bl) || isBoxTop(bl) || isEntryBullet(bl) || isStandaloneTool(bl) {
						break
					}
					if _, ok := matchFooter(bl); ok {
						break
					}
					// Indented output, tree output, OR (for Pi-style "$ cmd") muted/dim output at the same margin.
					if bl.indent >= l.indent+2 || isTreeGlyphPrefix(strings.TrimSpace(bl.text)) ||
						(isDollar && allMutedText(bl, bl.indent) && !isRule(strings.TrimSpace(bl.text)) && !strings.HasPrefix(strings.TrimSpace(bl.text), "```")) {
						blanks = 0
						j++
						continue
					}
					break
				}
				for j > i+1 && p.ls[j-1].blank {
					j--
				}
				ptrs := make([]*line, j-i)
				for k := i; k < j; k++ {
					ptrs[k-i] = &p.ls[k]
				}
				it := parseToolBlock(ptrs, l.indent, p.cols, l.bg)
				it.ID = itemID(l)
				t.Items = append(t.Items, it)
				i = j - 1
				continue
			}
			proseRun = append(append(proseRun, pending...), l)
			pending = nil
			continue
		}

		raw = append(append(raw, pending...), l)
		pending = nil
	}
	flush()

	// Extract model from status bar chrome only when banner did not already provide one.
	if reg.header.Model == "" {
		for k := start; k < end; k++ {
			if chrome[k-start] {
				if m := extractStatusModel(&p.ls[k]); m != "" {
					reg.header.Model = m
				}
			}
		}
	}

	if t.User == nil && len(t.Items) == 0 && t.Footer == nil {
		return reg
	}
	if t.ID == "" {
		switch {
		case len(t.Items) > 0:
			t.ID = "t" + t.Items[0].ID[1:]
		default:
			t.ID = "t" + strconv.FormatUint(uint64(p.ls[start].row.ID), 10)
		}
	}
	reg.turn = t
	return reg
}

func isStandaloneTool(l *line) bool {
	if l.blank || l.indent > 2 {
		return false
	}
	t := strings.TrimSpace(l.text)
	if strings.HasPrefix(t, "$ ") {
		return true
	}
	if m := toolCallRE.FindStringSubmatch(t); m != nil {
		if _, ok := canonicalToolName(m[1]); ok {
			sp, _ := l.firstNonSpaceSpan()
			return sp.A&attrBold != 0 || sp.Fg != ""
		}
	}
	return false
}

func (p *parser) buildBulletItem(rows []*line) Item {
	first := rows[0]
	t := first.from(first.indent)
	bulletRune, bsz := utf8.DecodeRuneInString(t)
	col := first.indent + runeWidth(bulletRune)
	if rest := t[bsz:]; len(rest) > 0 {
		if r2, _ := utf8.DecodeRuneInString(rest); isSpace(r2) {
			col++
		}
	}
	if isBulletTool(rows) {
		return parseToolBlock(rows, col, p.cols, "")
	}
	ms := make([]mrow, len(rows))
	for i, l := range rows {
		ms[i] = mrow{l, col}
	}
	blocks := p.prose.blocks(ms)
	if len(blocks) == 0 {
		return Item{}
	}
	return Item{Kind: KindText, Blocks: blocks}
}

func findBoxClose(ls []line, top, end int, chrome []bool, start int) int {
	limit := min(end, start+len(chrome))
	for j := top + 1; j < limit && !chrome[j-start]; j++ {
		if isBoxBottom(&ls[j]) {
			return j
		}
		if isBoxTop(&ls[j]) {
			return -1
		}
	}
	return -1
}

func (p *parser) parseBoxedContainer(top, closeIdx int) (Item, bool) {
	boxCol := p.ls[top].indent
	title := boxTopTitle(&p.ls[top])
	rawInner := p.ls[top+1 : closeIdx]

	// Bordered tool panel with internal "├─── Output ───" divider (e.g. omp).
	divIdx := -1
	for k := range rawInner {
		if _, ok := isBoxDivider(&rawInner[k]); ok {
			divIdx = k
			break
		}
	}
	if divIdx >= 0 {
		cmdLines := stripBoxSlice(rawInner[:divIdx], boxCol)
		outLines := stripBoxSlice(rawInner[divIdx+1:], boxCol)
		var cmdParts []string
		for i := range cmdLines {
			if t := strings.TrimSpace(cmdLines[i].text); t != "" {
				cmdParts = append(cmdParts, t)
			}
		}
		it := Item{
			Kind:   KindTool,
			Tool:   "Bash",
			Verb:   "Ran",
			Target: strings.Join(cmdParts, "\n"),
			Status: StatusOK,
		}
		if title != "" {
			if c, ok := canonicalToolName(title); ok {
				it.Tool, it.Verb = c, title
			}
		}
		for i := range outLines {
			spans := trimSpans(outLines[i].spans(0, -1))
			txt := strings.TrimSpace(spansText(spans))
			if i == len(outLines)-1 {
				if m := moreFoldRE.FindStringSubmatch(txt); m != nil {
					n, _ := strconv.Atoi(m[1])
					it.More = &More{Lines: n, Hint: strings.TrimSpace(m[2])}
					continue
				}
			}
			it.Output = append(it.Output, spans)
		}
		it.Output = trimOutput(it.Output)
		if isRed(p.ls[top].first().Fg) || (len(it.Output) > 0 && strings.HasPrefix(strings.TrimSpace(spansText(it.Output[0])), "Error")) {
			it.Status = StatusError
		}
		it.ID = itemID(&p.ls[top])
		return it, true
	}

	inner := stripBoxSlice(rawInner, boxCol)
	if title != "" {
		titleLine := newLine(termlog.Row{ID: p.ls[top].row.ID, Spans: []termlog.Span{{T: title, A: attrBold}}}, p.ls[top].screen)
		inner = append([]line{titleLine}, inner...)
	}
	if looksLikeToolCard(inner) || strings.Contains(strings.ToLower(p.ls[closeIdx].text), "wall:") {
		ptrs := make([]*line, 0, len(inner))
		for k := range inner {
			if len(ptrs) == 0 && inner[k].blank {
				continue
			}
			ptrs = append(ptrs, &inner[k])
		}
		for len(ptrs) > 0 && ptrs[len(ptrs)-1].blank {
			ptrs = ptrs[:len(ptrs)-1]
		}
		if len(ptrs) > 0 {
			// Running shell box (e.g. omp running command without Output divider yet).
			if looksLikeShellCommandLine(ptrs[0], strings.TrimSpace(ptrs[0].text)) {
				var cmdParts []string
				for _, pl := range ptrs {
					if t := strings.TrimSpace(pl.text); t != "" {
						cmdParts = append(cmdParts, t)
					}
				}
				st := StatusOK
				if anyOnScreen(ptrs) {
					st = StatusRunning
				}
				return Item{Kind: KindTool, ID: itemID(&p.ls[top]), Tool: "Bash", Verb: "Ran", Target: strings.Join(cmdParts, "\n"), Status: st}, true
			}
			it := parseToolBlock(ptrs, 0, p.cols, "")
			it.ID = itemID(&p.ls[top])
			return it, true
		}
	}
	if looksLikeNoticeBlock(inner) {
		return Item{Kind: KindNotice, ID: itemID(&p.ls[top]), Level: LevelInfo, Text: joinNonBlankLines(inner)}, true
	}
	if looksLikeThinking(inner) {
		return Item{Kind: KindNotice, ID: itemID(&p.ls[top]), Level: LevelInfo, Text: joinNonBlankLines(inner)}, true
	}
	ms := make([]mrow, len(inner))
	for k := range inner {
		ms[k] = mrow{&inner[k], 0}
	}
	if blocks := p.prose.blocks(ms); len(blocks) > 0 {
		return Item{Kind: KindText, ID: itemID(&p.ls[top]), Blocks: blocks}, true
	}
	return Item{}, false
}

func (p *parser) buildShadedToolCard(card []line, bg string) (Item, bool) {
	rows := card
	// Strip uniform inset left accent bar (e.g. OpenCode "  ┃  $ cat ...") BEFORE
	// discarding blank padding rows so a blank bar row ("  ┃  ") doesn't become head.
	if len(card) > 0 && card[0].indent <= 2 {
		t0 := strings.TrimSpace(card[0].text)
		if strings.HasPrefix(t0, "┃") || strings.HasPrefix(t0, "▌") {
			stripped := make([]line, len(card))
			for k := range card {
				tk := strings.TrimSpace(card[k].text)
				if strings.HasPrefix(tk, "┃") || strings.HasPrefix(tk, "▌") {
					stripped[k] = stripLeftBar(&card[k])
				} else {
					stripped[k] = card[k]
				}
			}
			rows = stripped
		}
	}
	ptrs := make([]*line, 0, len(rows))
	for k := range rows {
		if len(ptrs) == 0 && rows[k].blank {
			continue
		}
		ptrs = append(ptrs, &rows[k])
	}
	for len(ptrs) > 0 && ptrs[len(ptrs)-1].blank {
		ptrs = ptrs[:len(ptrs)-1]
	}
	if len(ptrs) == 0 {
		return Item{}, false
	}
	it := parseToolBlock(ptrs, ptrs[0].indent, p.cols, bg)
	it.ID = itemID(&card[0])
	return it, true
}

func stripLeftBar(l *line) line {
	c0 := l.indent + 1
	for c0 < l.width && isSpace(l.runeAt(c0)) {
		c0++
	}
	r := l.row
	r.Spans = trimSpans(l.spans(c0, -1))
	nl := newLine(r, l.screen)
	nl.bg = l.bg
	return nl
}

func joinNonBlankLines(ls []line) string {
	var parts []string
	for i := range ls {
		if t := strings.TrimSpace(ls[i].text); t != "" {
			parts = append(parts, t)
		}
	}
	return strings.Join(parts, "\n")
}

func (p *parser) consumeUser(i, end, start int, chrome []bool) (*User, *line, int) {
	limit := min(end, start+len(chrome))
	l := &p.ls[i]

	// U1 / U2: Background-shaded user band.
	bg := l.bg
	if bg == "" && p.isPromptOnBg(i) && l.first().Bg != p.prof.CanvasBg {
		bg = l.first().Bg
	}
	if bg != "" && (p.isPromptOnBg(i) || l.blank || bg == p.prof.UserBg) {
		firstContent := i
		if l.blank && i+1 < limit {
			firstContent = i + 1
		}
		j := i
		for j < limit && !chrome[j-start] && (p.ls[j].bg == bg || (p.ls[j].first().Bg == bg && bg != p.prof.CanvasBg)) {
			j++
		}
		band := p.ls[firstContent:j]
		// Strip optional inset left bar (OpenCode "  ┃  prompt...") inside shaded user band.
		if len(band) > 0 && band[0].indent <= 2 {
			t0 := strings.TrimSpace(band[0].text)
			if strings.HasPrefix(t0, "┃") || strings.HasPrefix(t0, "▌") {
				stripped := make([]line, len(band))
				for k := range band {
					if strings.HasPrefix(strings.TrimSpace(band[k].text), "┃") || strings.HasPrefix(strings.TrimSpace(band[k].text), "▌") {
						stripped[k] = stripLeftBar(&band[k])
					} else {
						stripped[k] = band[k]
					}
				}
				return p.buildUser(stripped, false), &p.ls[firstContent], j
			}
		}
		return p.buildUser(band, false), &p.ls[firstContent], j
	}

	// U3: Left accent bar user bubble (indent <= 2).
	if p.prof.UserBar != "" && l.indent <= 2 && strings.HasPrefix(strings.TrimSpace(l.text), p.prof.UserBar) {
		j := i
		for j < limit && !chrome[j-start] && p.ls[j].indent == l.indent && strings.HasPrefix(strings.TrimSpace(p.ls[j].text), p.prof.UserBar) {
			j++
		}
		stripped := make([]line, j-i)
		for k := i; k < j; k++ {
			stripped[k-i] = stripLeftBar(&p.ls[k])
		}
		return p.buildUser(stripped, false), &p.ls[i], j
	}

	// U4: Explicit role label ("You:", "User:", "Human:" or "── You ──").
	if lbl, ok := labeledRule(l); ok && roleUserRE.MatchString(lbl) {
		j := i + 1
		for j < limit && !chrome[j-start] && p.ls[j].blank {
			j++
		}
		k := j
		for k < limit && !chrome[k-start] && !p.ls[k].blank && !p.structural(k) {
			k++
		}
		if k > j {
			return p.buildUser(p.ls[j:k], false), &p.ls[j], k
		}
		return nil, l, i + 1
	}
	if t := strings.TrimSpace(l.text); strings.HasPrefix(t, "You:") || strings.HasPrefix(t, "User:") || strings.HasPrefix(t, "Human:") ||
		t == "You" || t == "User" || t == "Human" {
		_, rest, hasColon := strings.Cut(t, ":")
		rest = strings.TrimSpace(rest)
		if hasColon && rest != "" {
			j := i + 1
			var lines []string
			lines = append(lines, rest)
			for j < limit && !chrome[j-start] && !p.ls[j].blank && p.ls[j].indent >= 2 {
				lines = append(lines, strings.TrimSpace(p.ls[j].text))
				j++
			}
			u := &User{Text: strings.Join(lines, "\n")}
			u.Collapsed = collapsedRE.FindString(u.Text)
			return u, l, j
		}
		j := i + 1
		for j < limit && !chrome[j-start] && p.ls[j].blank {
			j++
		}
		k := j
		for k < limit && !chrome[k-start] && !p.ls[k].blank && !p.structural(k) {
			k++
		}
		if k > j {
			return p.buildUser(p.ls[j:k], false), &p.ls[j], k
		}
		return nil, l, i + 1
	}

	// U5: Bare prompt glyph line + indented/wrapped continuations.
	if _, _, ok := matchPromptGlyph(strings.TrimSpace(l.text)); ok && l.indent == 0 {
		j := i + 1
		for j < limit && !chrome[j-start] && !p.ls[j].blank && p.ls[j].indent >= 2 && !p.structural(j) {
			j++
		}
		return p.buildUser(p.ls[i:j], true), &p.ls[i], j
	}

	// U6: Epoch-boundary plain paragraph user echo (e.g. Pi).
	j := i + 1
	for j < limit && !chrome[j-start] && !p.ls[j].blank && p.ls[j].row.Epoch == l.row.Epoch && !p.structural(j) {
		j++
	}
	return p.buildUser(p.ls[i:j], false), &p.ls[i], j
}

func (p *parser) buildUser(ls []line, barePrompt bool) *User {
	for len(ls) > 0 && ls[0].blank {
		ls = ls[1:]
	}
	for len(ls) > 0 && ls[len(ls)-1].blank {
		ls = ls[:len(ls)-1]
	}
	if len(ls) == 0 {
		return &User{}
	}
	margin := ls[0].indent
	firstText := strings.TrimSpace(ls[0].text)
	if _, after, ok := matchPromptGlyph(firstText); ok {
		margin = ls[0].indent + after
	} else if !barePrompt && (strings.HasPrefix(firstText, "You:") || strings.HasPrefix(firstText, "User:")) {
		if idx := strings.IndexByte(firstText, ':'); idx >= 0 {
			margin = ls[0].indent + idx + 1
			for margin < ls[0].width && isSpace(ls[0].runeAt(margin)) {
				margin++
			}
		}
	}
	var b strings.Builder
	for i := range ls {
		col := margin
		if i > 0 && ls[i].indent < col {
			col = ls[i].indent
		}
		text := strings.TrimRightFunc(ls[i].from(col), unicode.IsSpace)
		if i > 0 {
			if wrapped(&ls[i-1], text, p.cols) {
				b.WriteByte(' ')
			} else {
				b.WriteByte('\n')
			}
		}
		b.WriteString(text)
	}
	u := &User{Text: b.String()}
	u.Collapsed = collapsedRE.FindString(u.Text)
	return u
}

func wrapped(prev *line, next string, cols int) bool {
	if cols <= 4 {
		return false
	}
	word, _, _ := strings.Cut(strings.TrimLeft(next, " "), " ")
	return word != "" && prev.width+1+width(word) > cols-2
}

// --- Universal Banner, Spinner, Footer, Notice & Status Model ---

var (
	versionRE   = regexp.MustCompile(`\(?v(\d+\.\d+[\w.-]*)\)?`)
	durationRE  = regexp.MustCompile(`(?:for|in)\s+((?:<?\d+(?:\.\d+)?(?:ms|[hms])\s*)+)`)
	bareDurRE   = regexp.MustCompile(`\b(<?\d+(?:\.\d+)?(?:ms|[hms]))\b`)
	footerRE    = regexp.MustCompile(`^\p{L}+\s+(?:for|in)\s+<?\d`)
	timerFootRE = regexp.MustCompile(`^⏱\s*(<?\d+(?:\.\d+)?(?:ms|[hms]))`)
	clockFootRE = regexp.MustCompile(`\bin\s+(<?\d+(?:\.\d+)?(?:ms|[hms]))\s*[•·]\s*\d{1,2}:\d{2}\b`)
	tokenFootRE = regexp.MustCompile(`^Tokens:\s+\d+`)
)

const spinnerGlyphs = "⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏◐◓◑◒⣾⣽⣻⢿⡿⣟⣯⣷·✢✳✶✻✽*•◦◌○◎"

// matchBanner detects a session welcome banner (block-art logo, bordered
// welcome box, or ASCII/product+version header cluster) without vendor names.
func matchBanner(ls []line, i int) (int, Header) {
	if i >= len(ls) || ls[i].blank {
		return 0, Header{}
	}
	// B1: Unicode block-art logo (e.g. Claude Code, Pi, omp).
	if isLogoLine(&ls[i]) {
		n := 1
		for i+n < len(ls) && n < 8 && isLogoLine(&ls[i+n]) {
			n++
		}
		var h Header
		lineIdx := 0
		for k := 0; k < n; k++ {
			txt := stripBlockArt(ls[i+k].text)
			if txt == "" {
				continue
			}
			if versionRE.MatchString(txt) && h.Version == "" {
				parseProductVersion(txt, &h)
			} else if lineIdx == 0 && !isKeybindHint(txt) {
				parseProductVersion(txt, &h)
			} else {
				parseBannerMetaLine(txt, &h)
			}
			lineIdx++
		}
		if h.Product != "" || h.Version != "" || h.Cwd != "" || (n >= 2 && lineIdx == 0) {
			n += consumeBannerTail(ls, i+n, &h)
			return n, h
		}
	}

	// B2: Bordered welcome box (╭──╮ ... ╰──╯).
	if isBoxTop(&ls[i]) {
		for j := i + 1; j < len(ls) && j-i <= 14; j++ {
			if isBoxBottom(&ls[j]) {
				inner := stripBoxSlice(ls[i+1:j], ls[i].indent)
				if looksLikeBannerContent(inner) && !looksLikeToolCard(inner) {
					h := parseBannerLines(inner)
					n := j - i + 1
					n += consumeBannerTail(ls, i+n, &h)
					return n, h
				}
				break
			}
		}
	}

	// B3: Unboxed header cluster starting with ">_ ...", "<Product> (vX.Y.Z)",
	// or an ASCII-art session banner ("__( O)> ● new session · ...").
	t := strings.TrimSpace(ls[i].text)
	low := strings.ToLower(t)
	isSessionBanner := strings.Contains(low, "new session") && strings.Contains(t, "·")
	if ls[i].indent <= 6 && (strings.HasPrefix(t, ">_ ") || isSessionBanner ||
		(versionRE.MatchString(t) && len(t) < 80 && !isEntryBullet(&ls[i]) && !strings.Contains(t, "http"))) {
		n := 1
		for i+n < len(ls) && !ls[i+n].blank && n < 8 {
			if isHorizRule(&ls[i+n]) || isMeterRule(&ls[i+n]) || isEntryBullet(&ls[i+n]) || ls[i+n].bg != "" {
				break
			}
			n++
		}
		h := parseBannerLines(ls[i : i+n])
		if h.Product != "" || h.Version != "" || h.Cwd != "" || isSessionBanner {
			n += consumeBannerTail(ls, i+n, &h)
			return n, h
		}
	}

	return 0, Header{}
}

// stripBlockArt removes leading Unicode block-art / double-box logo glyphs
// and optional side-by-side box borders while preserving trailing metadata text
// (product name, version, model, cwd).
func stripBlockArt(text string) string {
	isArt := func(r rune) bool {
		return (r >= 0x2580 && r <= 0x259f) || (r >= 0x2550 && r <= 0x256c)
	}
	t := strings.TrimLeftFunc(text, func(r rune) bool { return r == ' ' || isArt(r) })
	t = strings.TrimSpace(t)
	if t == "" {
		return ""
	}
	// If the remaining text still contains logo glyphs, keep only the rightmost
	// segment after the last logo rune.
	if idx := strings.LastIndexFunc(t, isArt); idx >= 0 {
		_, sz := utf8.DecodeRuneInString(t[idx:])
		t = strings.TrimSpace(t[idx+sz:])
	}
	if t == "" {
		return ""
	}
	// Strip optional side-by-side single-line metadata box borders (┌──┐, │ ... │, └──┘).
	first, s0 := utf8.DecodeRuneInString(t)
	last, s1 := utf8.DecodeLastRuneInString(t)
	if (first == '┌' && last == '┐') || (first == '╭' && last == '╮') ||
		(first == '└' && last == '┘') || (first == '╰' && last == '╯') {
		return ""
	}
	if first == '│' && last == '│' && s0+s1 < len(t) {
		t = strings.TrimSpace(t[s0 : len(t)-s1])
	}
	t = strings.TrimPrefix(t, ">_ ")
	return strings.TrimSpace(t)
}

func parseBannerLines(ls []line) Header {
	var h Header
	first := true
	for i := range ls {
		t := strings.TrimSpace(ls[i].text)
		if t == "" {
			continue
		}
		if first {
			t = strings.TrimPrefix(t, ">_ ")
			if strings.Contains(strings.ToLower(t), "new session") && strings.Contains(t, "·") {
				// ASCII-art session banner: "... new session · provider model"
				if _, after, ok := strings.Cut(t, "·"); ok {
					h.Model = strings.TrimSpace(after)
				}
				h.Notes = append(h.Notes, t)
			} else {
				parseProductVersion(t, &h)
			}
			first = false
			continue
		}
		parseBannerMetaLine(t, &h)
	}
	return h
}

func parseProductVersion(t string, h *Header) {
	if loc := versionRE.FindStringSubmatchIndex(t); loc != nil {
		h.Version = t[loc[2]:loc[3]]
		h.Product = strings.TrimSpace(t[:loc[0]])
		if after := strings.TrimSpace(t[loc[1]:]); after != "" {
			h.Notes = append(h.Notes, after)
		}
	} else {
		h.Product = strings.TrimSpace(t)
	}
}

func isFilePath(p string) bool {
	if strings.HasPrefix(p, "~/") {
		return len(p) > 2 && p[2] != ' '
	}
	if strings.HasPrefix(p, "/") {
		return len(p) > 1 && p[1] != ' '
	}
	return false
}

func parseBannerMetaLine(t string, h *Header) {
	low := strings.ToLower(t)
	switch {
	case strings.HasPrefix(low, "model:"):
		h.Model = strings.TrimSpace(t[len("model:"):])
	case strings.HasPrefix(low, "directory:"):
		h.Cwd = strings.TrimSpace(t[len("directory:"):])
	case isFilePath(t):
		h.Cwd = t
	case strings.Contains(t, " · "):
		parts := strings.Split(t, " · ")
		// Check if any segment is a path (rejecting "/ commands" shortcut hints).
		for _, part := range parts {
			p := strings.TrimSpace(part)
			if isFilePath(p) {
				h.Cwd = p
			}
		}
		if !isKeybindHint(t) && h.Model == "" && !strings.HasPrefix(strings.TrimSpace(parts[0]), "/") {
			// Guard against session-ID + path lines like "\____) 20261212_1 · /tmp/...".
			if !strings.ContainsAny(parts[0], `\()/`) {
				h.Model = strings.TrimSpace(parts[0])
				for _, part := range parts[1:] {
					if s := strings.TrimSpace(part); s != "" && s != h.Cwd {
						h.Notes = append(h.Notes, s)
					}
				}
				return
			}
		}
		for _, part := range parts {
			if s := strings.TrimSpace(part); s != "" && s != h.Cwd {
				h.Notes = append(h.Notes, s)
			}
		}
	default:
		if strings.HasSuffix(low, " is ready") && h.Product == "" {
			words := strings.Fields(t)
			if len(words) >= 3 {
				h.Product = words[len(words)-3]
			}
		}
		h.Notes = append(h.Notes, t)
	}
}

// consumeBannerTail absorbs optional Tip paragraphs and dim startup help /
// extension-ready notices immediately following a startup banner.
func consumeBannerTail(ls []line, from int, h *Header) int {
	cur := from
	for {
		j := cur
		for j < len(ls) && ls[j].blank {
			j++
		}
		if j >= len(ls) {
			break
		}
		t := strings.TrimSpace(ls[j].text)
		low := strings.ToLower(t)
		if strings.HasPrefix(t, "Tip: ") || strings.HasPrefix(t, "Tips: ") || strings.HasPrefix(low, "tips for getting started:") {
			var tip []string
			for ; j < len(ls) && !ls[j].blank && !isBottomCapRule(&ls[j]) && !isHorizRule(&ls[j]) && ls[j].bg == ""; j++ {
				tip = append(tip, strings.TrimSpace(ls[j].text))
			}
			h.Notes = append(h.Notes, strings.Join(tip, " "))
			cur = j
			continue
		}
		// Dim startup help / onboarding hints (Pi "Press ctrl+o to show full startup help...",
		// Goose "⏳ loading extensions...", "✓ extensions ready", empty ">" before extensions ready).
		isStartupHint := (allMutedText(&ls[j], ls[j].indent) && (strings.Contains(low, "startup help") ||
			strings.Contains(low, "loading extensions") || strings.Contains(low, "explain its own features"))) ||
			strings.HasPrefix(t, "⏳ ") ||
			(strings.HasPrefix(t, "✓ ") && strings.Contains(low, "extensions ready")) ||
			(isMeterRule(&ls[j]) && j+2 < len(ls) && strings.Contains(strings.ToLower(ls[j+2].text), "extensions ready")) ||
			(t == ">" && j+1 < len(ls) && strings.Contains(strings.ToLower(ls[j+1].text), "extensions ready"))
		if isStartupHint {
			if t != ">" && !isMeterRule(&ls[j]) {
				h.Notes = append(h.Notes, t)
			}
			cur = j + 1
			continue
		}
		break
	}
	return cur - from
}

func matchSpinner(l *line) (string, bool) {
	if l.blank || l.indent > 6 {
		return "", false
	}
	t := strings.TrimSpace(l.text)
	if strings.HasPrefix(t, "⎋ ") && l.indent <= 2 {
		return strings.TrimSpace(strings.TrimPrefix(t, "⎋ ")), true
	}
	r, sz := utf8.DecodeRuneInString(t)
	if !strings.ContainsRune(spinnerGlyphs, r) {
		return "", false
	}
	if l.indent > 2 && !(r >= 0x2800 && r <= 0x28ff) {
		return "", false
	}
	rest := t[sz:]
	if !strings.HasPrefix(rest, " ") {
		return "", false
	}
	text := strings.TrimSpace(rest)
	if text == "" {
		return "", false
	}
	if r >= 0x2800 && r <= 0x28ff {
		// Reject a full status-bar ribbon ("⠸ 0s > ◒ Opus 5.5 > ... ▶─1%───1M─")
		// from becoming spinner status when it is a meter rule.
		if isMeterRule(l) {
			return "", false
		}
		return text, true
	}
	low := strings.ToLower(text)
	if strings.Contains(text, "…") || strings.Contains(low, "esc to interrupt") ||
		strings.Contains(low, "ctrl+c to") || strings.Contains(low, "thinking...") ||
		strings.Contains(low, "working...") || strings.Contains(low, "generating...") {
		return text, true
	}
	return "", false
}

func isSpinnerLine(l *line) bool {
	_, ok := matchSpinner(l)
	return ok
}

func matchFooter(l *line) (Footer, bool) {
	if l.blank || l.indent > 6 {
		return Footer{}, false
	}
	t := strings.TrimSpace(l.text)
	if m := timerFootRE.FindStringSubmatch(t); m != nil {
		return Footer{Text: t, Duration: m[1]}, true
	}
	if l.indent <= 2 && tokenFootRE.MatchString(t) && len(t) <= 80 {
		return Footer{Text: t}, true
	}
	// Metadata footer with elapsed duration and wall clock ("◇ Model via provider in 0s • 22:51 ────").
	if m := clockFootRE.FindStringSubmatch(t); m != nil && !isKeybindHint(t) {
		clean := strings.TrimRight(t, "─━═ ")
		clean = strings.TrimSpace(strings.TrimPrefix(clean, "◇"))
		if clean != "" && len(clean) <= 90 {
			return Footer{Text: clean, Duration: m[1]}, true
		}
	}
	// OpenCode turn metadata footer: "▣  Build · Probe Model · 1.1s" or "Build · Big Pickle · 5.4s · 141.9 tok/s"
	if strings.Contains(t, " · ") && len(t) <= 80 && !isKeybindHint(t) {
		clean := strings.TrimSpace(strings.TrimPrefix(t, "▣"))
		parts := strings.Split(clean, " · ")
		if len(parts) >= 3 {
			for _, part := range parts[1:] {
				p := strings.TrimSpace(part)
				if bareDurRE.FindString(p) == p {
					return Footer{Text: clean, Duration: p}, true
				}
			}
		}
	}
	if l.indent > 4 {
		return Footer{}, false
	}
	// Strip labeled horizontal rule ("─ Worked for 1m 05s ───").
	if lbl, ok := labeledRule(l); ok {
		t = lbl
	} else {
		// Strip optional leading spinner/collapse rune ("✻ Brewed for 1s", "▸ Worked for <1s").
		if r, sz := utf8.DecodeRuneInString(t); (strings.ContainsRune(spinnerGlyphs, r) || strings.ContainsRune("▸▾▶▼", r)) && strings.HasPrefix(t[sz:], " ") {
			t = strings.TrimSpace(t[sz:])
		}
	}
	if strings.Contains(t, "…") || strings.Contains(t, "...") {
		return Footer{}, false
	}
	if strings.HasPrefix(strings.ToLower(t), "thought ") {
		return Footer{}, false
	}
	if !footerRE.MatchString(t) {
		return Footer{}, false
	}
	dur := extractDuration(t)
	if dur == "" {
		return Footer{}, false
	}
	if len(t) > 72 || strings.HasSuffix(t, ".") {
		return Footer{}, false
	}
	return Footer{Text: t, Duration: dur}, true
}

func isFooterLine(l *line) bool {
	_, ok := matchFooter(l)
	return ok
}

func extractDuration(text string) string {
	if m := durationRE.FindStringSubmatch(text); m != nil {
		return strings.TrimSpace(m[1])
	}
	return ""
}

func isStatusGlyphNotice(l *line) bool {
	if l.blank || l.indent > 2 {
		return false
	}
	t := strings.TrimSpace(l.text)
	for _, pfx := range []string{"✓ ", "✔ ", "✗ ", "✘ ", "✕ ", "✖ "} {
		if strings.HasPrefix(t, pfx) {
			return !hasToolActionHead(strings.TrimPrefix(t, pfx))
		}
	}
	return false
}

func matchNotice(l *line) (Level, string, bool) {
	if l.blank {
		return "", "", false
	}
	t := strings.TrimSpace(l.text)
	if l.indent == 0 {
		switch {
		case strings.HasPrefix(t, "※ "):
			return LevelInfo, strings.TrimSpace(strings.TrimPrefix(t, "※ ")), true
		case strings.HasPrefix(t, "ℹ "):
			return LevelInfo, strings.TrimSpace(strings.TrimPrefix(t, "ℹ ")), true
		case strings.HasPrefix(t, "■ "):
			body := strings.TrimSpace(strings.TrimPrefix(t, "■ "))
			if strings.Contains(strings.ToLower(body), "interrupted") || strings.Contains(strings.ToLower(body), "cancel") {
				return LevelWarn, body, true
			}
			return LevelError, body, true
		case strings.HasPrefix(t, "⚠ "):
			return LevelWarn, strings.TrimSpace(strings.TrimPrefix(t, "⚠ ")), true
		case strings.HasPrefix(t, "WARNING: "):
			return LevelWarn, t, true
		case strings.HasPrefix(t, "ERROR: "):
			return LevelError, t, true
		}
	}
	if l.indent <= 2 {
		switch {
		case strings.HasPrefix(t, "⏳ "):
			return LevelInfo, strings.TrimSpace(strings.TrimPrefix(t, "⏳ ")), true
		case strings.HasPrefix(t, "✓ "), strings.HasPrefix(t, "✔ "):
			_, sz := utf8.DecodeRuneInString(t)
			rest := strings.TrimSpace(t[sz:])
			if rest != "" && !hasToolActionHead(rest) {
				return LevelInfo, rest, true
			}
		case strings.HasPrefix(t, "✗ "), strings.HasPrefix(t, "✘ "), strings.HasPrefix(t, "✕ "), strings.HasPrefix(t, "✖ "):
			_, sz := utf8.DecodeRuneInString(t)
			rest := strings.TrimSpace(t[sz:])
			if rest != "" && !hasToolActionHead(rest) {
				return LevelError, rest, true
			}
		}
	}
	if l.indent <= 6 && plusThoughtOnlyRE.MatchString(strings.ToLower(t)) {
		if sp, ok := l.firstNonSpaceSpan(); ok && isMuted(sp) {
			return LevelInfo, strings.TrimSpace(strings.TrimPrefix(t, "+")), true
		}
	}
	if l.indent <= 4 {
		for _, prefix := range []string{"⎿  Interrupted", "⎿ \u00a0Interrupted", "└ Interrupted", "⎿  Canceled", "└ Canceled"} {
			if strings.HasPrefix(t, prefix) {
				_, sz := utf8.DecodeRuneInString(t)
				return LevelWarn, strings.TrimSpace(t[sz:]), true
			}
		}
	}
	return "", "", false
}

func isNoticeLine(l *line) bool {
	_, _, ok := matchNotice(l)
	return ok
}

func extractStatusModel(l *line) string {
	t := strings.TrimSpace(l.text)
	if l.indent < 1 || isKeybindHint(t) || isMeterRule(l) {
		return ""
	}
	model, rest, ok := strings.Cut(t, " · ")
	if !ok {
		return ""
	}
	if !(strings.HasPrefix(rest, "/") || strings.HasPrefix(rest, "~")) {
		return ""
	}
	m := strings.TrimSpace(model)
	if len(m) > 48 || isKeybindHint(m) {
		return ""
	}
	return m
}

func mergeHeader(h, o Header) Header {
	if o.Product != "" {
		h.Product = o.Product
	}
	if o.Version != "" {
		h.Version = o.Version
	}
	if o.Model != "" && h.Model == "" {
		h.Model = o.Model
	}
	if o.Cwd != "" {
		h.Cwd = o.Cwd
	}
	if len(o.Notes) > 0 {
		h.Notes = o.Notes
	}
	return h
}

func (p *parser) doc(regions []region, live *Live) Doc {
	d := Doc{Turns: []Turn{}, Live: live}
	var h Header
	for _, r := range regions {
		h = mergeHeader(h, r.header)
		if r.turn != nil {
			d.Turns = append(d.Turns, *r.turn)
		}
	}
	if h.Product != "" || h.Version != "" || h.Model != "" {
		d.Header = &h
	}
	return d
}

func itemID(l *line) string { return "i" + strconv.FormatUint(uint64(l.row.ID), 10) }

func trimRows(rows []termlog.Row) []termlog.Row {
	blank := func(r termlog.Row) bool { return strings.TrimSpace(spansText(r.Spans)) == "" }
	for len(rows) > 0 && blank(rows[0]) {
		rows = rows[1:]
	}
	for len(rows) > 0 && blank(rows[len(rows)-1]) {
		rows = rows[:len(rows)-1]
	}
	if len(rows) == 0 {
		return nil
	}
	return rows
}

func trimOutput(out [][]termlog.Span) [][]termlog.Span {
	for len(out) > 0 && len(out[len(out)-1]) == 0 {
		out = out[:len(out)-1]
	}
	return out
}

func anyOnScreen(rows []*line) bool {
	for _, l := range rows {
		if l.screen {
			return true
		}
	}
	return false
}
