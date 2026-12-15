package tuidoc

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Profile holds the visual vocabulary inferred automatically from a
// session's terminal rows without any agent-specific configuration.
type Profile struct {
	CanvasBg      string `json:"canvas_bg,omitempty"`
	PromptGlyph   string `json:"prompt_glyph,omitempty"`
	PromptFg      string `json:"prompt_fg,omitempty"`
	ComposerBg    string `json:"composer_bg,omitempty"`
	UserBg        string `json:"user_bg,omitempty"`
	UserBar       string `json:"user_bar,omitempty"`
	UserBarFg     string `json:"user_bar_fg,omitempty"`
	HasVisualUser bool   `json:"has_visual_user,omitempty"`
	BulletMode    bool   `json:"bullet_mode"`
	BodyFg        string `json:"body_fg,omitempty"`
	CodeFg        string `json:"code_fg,omitempty"`
	HasCodeBg     bool   `json:"has_code_bg,omitempty"`
	SplitPane     bool   `json:"split_pane,omitempty"`
}

// composerSpan marks a detected composer + trailing status area on the screen.
type composerSpan struct {
	start      int // first row of bottom chrome (including adjacent status/hint above composer)
	inputStart int // first input row inside the composer
	inputEnd   int // exclusive end of input rows
	end        int // last row of the composer itself
	glyph      string
	promptFg   string
	bg         string
	status     string // optional spinner text embedded in composer border/above it
	boxed      bool
}

var (
	dialogChoiceRE = regexp.MustCompile(`^\d+[.)]\s`)
	roleUserRE     = regexp.MustCompile(`^(?:You|User|Human)\s*:?(?:\s+(.*))?$`)
	roleAssistRE   = regexp.MustCompile(`^(?:Assistant|Agent|Model)\s*:?$`)
)

// detectCanvasBg identifies a full-screen background fill painted over the
// entire terminal canvas (e.g. OpenCode's #0a0a0a / #080808). Returns "" for
// ordinary transparent-background terminals (even short sessions with wide
// padded user/tool bands) by requiring the candidate background to cover a
// majority of all rows (including blank rows) as well as total cell width.
func detectCanvasBg(ls []line) string {
	if len(ls) < 8 {
		return ""
	}
	cellCounts := map[string]int{}
	rowCounts := map[string]int{}
	total := 0
	limit := min(len(ls), 200)
	for i := 0; i < limit; i++ {
		l := &ls[i]
		rowBgCells := map[string]int{}
		for j, s := range l.row.Spans {
			w := l.widths[j]
			if w <= 0 {
				continue
			}
			cellCounts[s.Bg] += w
			rowBgCells[s.Bg] += w
			total += w
		}
		if l.extent >= 20 {
			for bg, n := range rowBgCells {
				if bg != "" && n*100 >= l.extent*50 {
					rowCounts[bg]++
				}
			}
		}
	}
	if total < 200 {
		return ""
	}
	bestBg, bestN := "", 0
	for bg, n := range cellCounts {
		if bg == "" {
			continue
		}
		if n > bestN || (n == bestN && bg < bestBg) {
			bestBg, bestN = bg, n
		}
	}
	if bestBg != "" && bestN*100 >= total*45 && bestN > cellCounts[""]*2 && rowCounts[bestBg]*100 >= limit*60 {
		return bestBg
	}
	return ""
}

var modePromptRE = regexp.MustCompile(`^[a-z]{2,12}[>❯›](?: |$)`)

// matchPromptGlyph checks whether text (already left-trimmed) starts with a
// universal TUI input prompt sigil, returning the sigil, the display columns
// occupied by the sigil and its following separator space, and ok.
func matchPromptGlyph(text string) (glyph string, afterCol int, ok bool) {
	if text == "" {
		return "", 0, false
	}
	for _, p := range []string{"( O)>", ">>>", ":::", "You>", "User>", "Human>", "╰─"} {
		if strings.HasPrefix(text, p) {
			rest := text[len(p):]
			if rest == "" {
				return p, width(p), true
			}
			r, _ := utf8.DecodeRuneInString(rest)
			if isSpace(r) {
				return p, width(p) + 1, true
			}
		}
	}
	if m := modePromptRE.FindString(text); m != "" {
		g := strings.TrimRight(m, " ")
		return g, width(m), true
	}
	r, sz := utf8.DecodeRuneInString(text)
	switch r {
	case '❯', '›', '»', '➜', '▶', 'λ', '>':
		rest := text[sz:]
		if rest == "" {
			return string(r), runeWidth(r), true
		}
		next, _ := utf8.DecodeRuneInString(rest)
		if isSpace(next) {
			return string(r), runeWidth(r) + 1, true
		}
	}
	return "", 0, false
}

func isDialogOption(rest string) bool {
	return dialogChoiceRE.MatchString(strings.TrimSpace(rest))
}

func isKeybindHint(text string) bool {
	low := strings.ToLower(text)
	for _, kw := range []string{
		"ctrl+", "shift+", "shift + tab", "alt+", "cmd+", "esc ", "esc to", "escape interrupt",
		"^c", "^t", "^o", "for shortcuts", "for agents", "bypass permissions", "auto-accept",
		"plan mode", "accept edits", "tab to", "enter to", "enter send",
		"enter continue", "enter select", "↑/↓", "/effort", "/help", "/model",
		"to cycle", "to expand",
	} {
		if strings.Contains(low, kw) {
			return true
		}
	}
	return false
}

// isStatusBarLike reports whether l looks like a TUI bottom status/hint line
// (dim metadata, keybind hints, context meter, model/path/token bar).
func isStatusBarLike(l *line) bool {
	if l.blank {
		return false
	}
	if isMeterRule(l) || isKeybindHint(l.text) {
		return true
	}
	low := strings.ToLower(l.text)
	for _, kw := range []string{"tokens", "context", "% left", "usage", "tok/s", "0% ", "%/", "/directory", "no sandbox"} {
		if strings.Contains(low, kw) {
			return true
		}
	}
	// Multi-column bottom status bar starting with a working directory path ("/tmp/...   no sandbox   model").
	tTrim := strings.TrimSpace(l.text)
	if (strings.HasPrefix(tTrim, "/") || strings.HasPrefix(tTrim, "~/")) && strings.Contains(tTrim, "   ") && !strings.HasSuffix(tTrim, ".") {
		return true
	}
	if strings.Contains(l.text, " · ") || strings.Contains(l.text, " │ ") || strings.Contains(l.text, " | ") {
		if strings.HasPrefix(strings.TrimSpace(l.text), "➜ ") ||
			strings.Contains(l.text, "/") || strings.Contains(l.text, "~") ||
			hasMutedSeparator(l) ||
			strings.Contains(low, "default") || strings.Contains(low, "auto") || strings.Contains(low, "model") {
			return true
		}
	}
	allMuted := true
	for _, s := range l.row.Spans {
		if strings.TrimSpace(s.T) != "" && !isMuted(s) {
			allMuted = false
			break
		}
	}
	return allMuted
}

func hasMutedSeparator(l *line) bool {
	for _, s := range l.row.Spans {
		if isMuted(s) && (strings.Contains(s.T, "·") || strings.Contains(s.T, "│") || strings.Contains(s.T, "|")) {
			return true
		}
	}
	return false
}

// isPinnedAboveComposer reports whether a row immediately above a detected
// composer belongs to bottom chrome (e.g. Claude's right-aligned "◐ medium · /effort",
// omp's "⎋ Working…" or status ribbon "π > ◒ Opus 5.5 > ... ▶─0.9%───1M─").
func isPinnedAboveComposer(l *line) (status string, ok bool) {
	if l.blank {
		return "", false
	}
	if st, isSpin := matchSpinner(l); isSpin {
		return st, true
	}
	if isMeterRule(l) {
		return "", true
	}
	t := strings.TrimSpace(l.text)
	// Explicit escape/working indicator above composer ("⎋ Working…").
	if strings.HasPrefix(t, "⎋ ") {
		return strings.TrimSpace(strings.TrimPrefix(t, "⎋ ")), true
	}
	// Right-aligned, short, or muted shortcut/effort hint ("◐ medium · /effort", "YOLO Ctrl+Y").
	if l.indent >= 40 && isKeybindHint(t) {
		return "", true
	}
	if isKeybindHint(t) && (allMutedText(l, l.indent) || len(t) <= 32) {
		return "", true
	}
	return "", false
}

// isBadgePromptLine reports whether l begins at indent <= 2 with a short
// colored badge prompt (e.g. a 1-6 char highlighted mode badge directly above
// continuation ":::" editor lines) rather than a full shaded row.
func isBadgePromptLine(l *line) bool {
	if l.blank || l.bg != "" || l.indent > 2 {
		return false
	}
	sp, ok := l.firstNonSpaceSpan()
	if !ok || sp.Bg == "" {
		return false
	}
	bt := strings.TrimSpace(sp.T)
	return bt != "" && width(bt) <= 6
}

// badgePromptEndCol returns the column immediately following the leading badge
// span and any separator spaces on a badge-prompt editor line.
func badgePromptEndCol(l *line) int {
	col := 0
	for _, s := range l.row.Spans {
		w := width(s.T)
		if strings.TrimSpace(s.T) == "" {
			col += w
			continue
		}
		col += w
		for col < l.width && isSpace(l.runeAt(col)) {
			col++
		}
		return col
	}
	return l.indent
}

// findBottomComposer locates an active composer anchored near the bottom of
// a live screen using four universal geometric patterns, requiring positive
// input-region evidence and rejecting tool/notice/dialog boxes.
func findBottomComposer(ls []line) (composerSpan, bool) {
	n := len(ls)
	if n == 0 {
		return composerSpan{}, false
	}
	last := n - 1
	for last >= 0 && ls[last].blank {
		last--
	}
	if last < 0 {
		return composerSpan{}, false
	}

	finalize := func(c composerSpan) (composerSpan, bool) {
		// Absorb up to 3 immediately adjacent pinned status/hint/spinner rows
		// directly above the composer (allowing one horizontal divider directly
		// between a right-aligned shortcut hint and the mode hint below it).
		for steps := 0; steps < 3 && c.start > 0; steps++ {
			st, ok := isPinnedAboveComposer(&ls[c.start-1])
			if !ok && isHorizRule(&ls[c.start-1]) && c.start >= 2 {
				if _, aboveOK := isPinnedAboveComposer(&ls[c.start-2]); aboveOK {
					ok = true
				}
			}
			if !ok {
				break
			}
			if st != "" && c.status == "" {
				c.status = st
			}
			c.start--
		}
		return c, true
	}

	// Pattern 1: Rule-sandwiched composer near the bottom (allowing a
	// spinner-labeled top rule such as Pi's "── ⠋ Working ────", a
	// keybind-labeled closing rule such as "── YOLO mode (shift + tab to cycle) ──",
	// and wrapped status continuation lines below the closing rule).
	scanTop := max(0, last-20)
	for i := last; i >= scanTop; i-- {
		isCloseRule := isHorizRule(&ls[i])
		if !isCloseRule {
			if lbl, ok := labeledRule(&ls[i]); ok && isKeybindHint(lbl) {
				isCloseRule = true
			}
		}
		if !isCloseRule {
			continue
		}
		if nonBlankBetween(ls, i+1, last+1) <= 4 && isTrailingStatusArea(ls[i+1:last+1]) {
			for top := i - 1; top >= max(0, i-16); top-- {
				spinText, isSpinRule := spinnerLabeledRule(&ls[top])
				if !isHorizRule(&ls[top]) && !isSpinRule {
					continue
				}
				if i-top < 2 {
					break
				}
				inner := ls[top+1 : i]
				if isSpinRule || hasActiveEditorEvidence(inner) {
					if !isSpinRule && !hasInverseCursor(inner) && looksLikeBannerContent(inner) {
						break
					}
					glyph, pFg, bg := probeComposerInput(inner)
					return finalize(composerSpan{
						start: top, inputStart: top + 1, inputEnd: i, end: i,
						glyph: glyph, promptFg: pFg, bg: bg, status: spinText,
					})
				}
				if looksLikeDialogBlock(inner) || looksLikeBannerContent(inner) || looksLikeToolCard(inner) || looksLikeNoticeBlock(inner) {
					break
				}
				if !looksLikeInputBand(inner) {
					break
				}
				glyph, pFg, bg := probeComposerInput(inner)
				return finalize(composerSpan{
					start: top, inputStart: top + 1, inputEnd: i, end: i,
					glyph: glyph, promptFg: pFg, bg: bg, status: spinText,
				})
			}
		}
		// Opening rule right above a prompt line (no closing rule).
		if isHorizRule(&ls[i]) && i+1 <= last && nonBlankBetween(ls, i+2, last+1) <= 4 && allStatusOrBlank(ls[i+2:last+1]) {
			t := strings.TrimSpace(ls[i+1].text)
			if g, after, ok := matchPromptGlyph(t); ok && ls[i+1].indent <= 2 && ls[i+1].bg == "" && !isDialogOption(ls[i+1].from(ls[i+1].indent+after)) {
				sp, _ := ls[i+1].firstNonSpaceSpan()
				return finalize(composerSpan{
					start: i, inputStart: i + 1, inputEnd: i + 2, end: i + 1,
					glyph: g, promptFg: sp.Fg,
				})
			}
		}
	}

	// Pattern 2: Bordered box composer (╭──╮ ... ╰──╯) near bottom.
	for i := last; i >= scanTop; i-- {
		if !isBoxBottom(&ls[i]) || nonBlankBetween(ls, i+1, last+1) > 4 || !allStatusOrBlank(ls[i+1:last+1]) {
			continue
		}
		// A box bottom carrying a tool footer ("Wall: 0.04s · Timeout: ...") is a tool, not a composer.
		if strings.Contains(strings.ToLower(ls[i].text), "wall:") || strings.Contains(strings.ToLower(ls[i].text), "timeout:") {
			continue
		}
		for top := i - 1; top >= max(0, i-16); top-- {
			if !isBoxTop(&ls[top]) {
				continue
			}
			if i-top < 2 {
				break
			}
			if nonBlankBetween(ls, 0, top) == 0 && looksLikeBannerContent(ls[top+1:i]) {
				break
			}
			// Any internal section divider (├─── Output ───┤) marks a tool/panel box, not a composer.
			if hasBoxDivider(ls[top+1 : i]) {
				break
			}
			inner := stripBoxSlice(ls[top+1:i], ls[top].indent)
			if hasActiveEditorEvidence(inner) {
				if !hasInverseCursor(inner) && looksLikeBannerContent(inner) {
					break
				}
				glyph, pFg, bg := probeComposerInput(inner)
				return finalize(composerSpan{
					start: top, inputStart: top + 1, inputEnd: i, end: i,
					glyph: glyph, promptFg: pFg, bg: bg, boxed: true,
				})
			}
			if looksLikeDialogBlock(inner) || looksLikeBannerContent(inner) || looksLikeToolCard(inner) || looksLikeNoticeBlock(inner) {
				break
			}
			if !looksLikeInputBand(inner) {
				break
			}
			glyph, pFg, bg := probeComposerInput(inner)
			return finalize(composerSpan{
				start: top, inputStart: top + 1, inputEnd: i, end: i,
				glyph: glyph, promptFg: pFg, bg: bg, boxed: true,
			})
		}
	}

	// Pattern 3: Shaded bottom or centered input band (e.g. OpenCode ┃ + elevated bg + ╹▀▀▀ cap + status).
	for i := last; i >= max(0, last-24); i-- {
		// Allow an optional lower half-block cap row (╹▀▀▀▀...) directly below the shaded band.
		bandEnd := i
		capRow := -1
		if isBottomCapRule(&ls[i]) && i > 0 && ls[i-1].bg != "" {
			capRow = i
			bandEnd = i - 1
		}
		if ls[bandEnd].bg == "" || nonBlankBetween(ls, i+1, last+1) > 4 {
			continue
		}
		if !allStatusOrBlank(ls[i+1 : last+1]) {
			continue
		}
		bg := ls[bandEnd].bg
		top := bandEnd
		for top > 0 && ls[top-1].bg == bg && bandEnd-top < 10 {
			top--
		}
		startIdx := top
		if top > 0 && isBottomCapRule(&ls[top-1]) {
			startIdx = top - 1
		}
		band := ls[top : bandEnd+1]
		// A lone shaded status bar at the bottom (e.g. "BUILD   8.4K · ctrl+p cmd") is chrome, not a draft editor.
		if capRow < 0 && len(band) == 1 && !hasActiveEditorEvidence(band) && isStatusBarLike(&band[0]) {
			continue
		}
		if capRow >= 0 || hasActiveEditorEvidence(band) {
			if capRow < 0 && !hasInverseCursor(band) && looksLikeToolCard(band) {
				continue
			}
			glyph, pFg, _ := probeComposerInput(band)
			endIdx := bandEnd
			if capRow >= 0 {
				endIdx = capRow
			}
			return finalize(composerSpan{
				start: startIdx, inputStart: top, inputEnd: bandEnd + 1, end: endIdx,
				glyph: glyph, promptFg: pFg, bg: bg,
			})
		}
		if looksLikeDialogBlock(band) || looksLikeToolCard(band) || looksLikeNoticeBlock(band) {
			continue
		}
		if looksLikeInputBand(band) {
			glyph, pFg, _ := probeComposerInput(band)
			return finalize(composerSpan{
				start: startIdx, inputStart: top, inputEnd: bandEnd + 1, end: bandEnd,
				glyph: glyph, promptFg: pFg, bg: bg,
			})
		}
	}

	// Pattern 4: Bare prompt line (Goose ">", omp "╰─ ", Aider "> ") or bare
	// left-bar input line (OpenCode mini "┃" above status bar) near bottom.
	for i := last; i >= max(0, last-4); i-- {
		if ls[i].blank || ls[i].indent > 2 || ls[i].bg != "" {
			continue
		}
		if !allStatusOrBlank(ls[i+1 : last+1]) {
			continue
		}
		t := strings.TrimSpace(ls[i].text)
		// Bare left-bar input band ("┃" / "┃ draft...") anchored directly above a status bar.
		if (t == "┃" || t == "▌" || strings.HasPrefix(t, "┃ ") || strings.HasPrefix(t, "▌ ")) &&
			nonBlankBetween(ls, i+1, last+1) >= 1 {
			bar, _ := utf8.DecodeRuneInString(t)
			top := i
			for top > 0 && ls[top-1].indent == ls[i].indent && strings.HasPrefix(strings.TrimSpace(ls[top-1].text), string(bar)) && i-top < 6 {
				top--
			}
			return finalize(composerSpan{
				start: top, inputStart: top, inputEnd: i + 1, end: i,
				glyph: string(bar),
			})
		}
		g, after, ok := matchPromptGlyph(t)
		if !ok {
			continue
		}
		rest := strings.TrimSpace(ls[i].from(ls[i].indent + after))
		if isDialogOption(rest) {
			continue
		}
		if g == ">" && rest != "" && !allMutedText(&ls[i], ls[i].indent+after) && i < last {
			continue
		}
		sp, _ := ls[i].firstNonSpaceSpan()
		top := i
		if g == ":::" {
			for top > 0 && ls[top-1].indent == ls[i].indent && strings.HasPrefix(strings.TrimSpace(ls[top-1].text), ":::") && i-top < 6 {
				top--
			}
			// Include an immediately adjacent badge-prompt first line (e.g. " !  <draft>")
			// in the editable input span so typed drafts are preserved while muted
			// placeholders still extract as empty.
			if top > 0 && isBadgePromptLine(&ls[top-1]) {
				top--
			}
		}
		return finalize(composerSpan{
			start: top, inputStart: top, inputEnd: i + 1, end: i,
			glyph: g, promptFg: sp.Fg,
		})
	}

	return composerSpan{}, false
}

func hasBoxDivider(ls []line) bool {
	for i := range ls {
		if _, ok := isBoxDivider(&ls[i]); ok {
			return true
		}
	}
	return false
}

func hasInverseCursor(inner []line) bool {
	for i := range inner {
		for _, s := range inner[i].row.Spans {
			if s.A&attrInverse != 0 {
				return true
			}
			// Painted 1-cell block cursor (e.g. Ink TUIs painting " " with a solid cursor Bg on a transparent row).
			if s.T == " " && s.Bg != "" && inner[i].bg == "" {
				return true
			}
		}
	}
	return false
}

// hasActiveEditorEvidence reports strong terminal/structural evidence that
// inner is an active editable input field: an inverse-video cursor cell or a
// non-dialog prompt glyph. This establishes composer ownership ahead of
// content-word heuristics so ordinary user drafts cannot be stolen by modal
// or notice classifiers.
func hasActiveEditorEvidence(inner []line) bool {
	if len(inner) == 0 {
		return false
	}
	if hasInverseCursor(inner) {
		return true
	}
	for i := range inner {
		if inner[i].blank {
			continue
		}
		t := strings.TrimSpace(inner[i].text)
		if strings.HasPrefix(t, "┃ ") || strings.HasPrefix(t, "▌ ") {
			_, sz := utf8.DecodeRuneInString(t)
			t = strings.TrimSpace(t[sz:])
		}
		if g, after, ok := matchPromptGlyph(t); ok {
			rest := strings.TrimSpace(t[len(g):])
			if !isDialogOption(rest) && !isDialogOption(inner[i].from(inner[i].indent+after)) {
				return true
			}
		}
	}
	return false
}

// hasComposerInputEvidence reports whether inner represents an input field
// (active editor evidence or a placeholder/empty input band).
func hasComposerInputEvidence(inner []line) bool {
	return hasActiveEditorEvidence(inner) || looksLikeInputBand(inner)
}

func isExplicitNoticeLead(text string) bool {
	low := strings.ToLower(strings.TrimSpace(text))
	for _, pfx := range []string{
		"update available", "new version ", "release notes",
		"warning:", "error:", "deprecated:",
	} {
		if strings.HasPrefix(low, pfx) {
			return true
		}
	}
	return false
}

func looksLikeNoticeBlock(ls []line) bool {
	for i := range ls {
		if ls[i].blank {
			continue
		}
		if isExplicitNoticeLead(ls[i].text) {
			return true
		}
		// A standalone bold title row followed by explanatory prose is a notice card, not an input draft.
		if sp, ok := ls[i].firstNonSpaceSpan(); ok && sp.A&attrBold != 0 && i+1 < len(ls) && !ls[i+1].blank {
			return true
		}
		break
	}
	return false
}

func nonBlankBetween(ls []line, a, b int) int {
	n := 0
	for i := max(0, a); i < min(len(ls), b); i++ {
		if !ls[i].blank {
			n++
		}
	}
	return n
}

func allStatusOrBlank(ls []line) bool {
	for i := range ls {
		if !ls[i].blank && !isStatusBarLike(&ls[i]) {
			return false
		}
	}
	return true
}

// isTrailingStatusArea accepts ordinary status/blank rows below a composer as
// well as a short wrapped status bar (where the first and last non-blank rows
// are status-bar-like and any middle row is a wrapped continuation rather than
// conversation structure).
func isTrailingStatusArea(ls []line) bool {
	if allStatusOrBlank(ls) {
		return true
	}
	var nb []*line
	for i := range ls {
		if !ls[i].blank {
			nb = append(nb, &ls[i])
		}
	}
	if len(nb) < 2 || len(nb) > 4 {
		return false
	}
	if !isStatusBarLike(nb[0]) || !isStatusBarLike(nb[len(nb)-1]) {
		return false
	}
	for _, l := range nb[1 : len(nb)-1] {
		if isStatusBarLike(l) {
			continue
		}
		if isHorizRule(l) || isBoxTop(l) || isBoxBottom(l) || isEntryBullet(l) {
			return false
		}
		if _, _, ok := matchPromptGlyph(strings.TrimSpace(l.text)); ok {
			return false
		}
	}
	return true
}

func allMutedText(l *line, fromCol int) bool {
	saw := false
	for _, s := range l.spans(fromCol, -1) {
		if strings.TrimSpace(s.T) == "" {
			continue
		}
		saw = true
		if !isMuted(s) {
			return false
		}
	}
	return saw
}

func probeComposerInput(inner []line) (glyph, promptFg, bg string) {
	for i := range inner {
		if inner[i].bg != "" && bg == "" {
			bg = inner[i].bg
		}
		if inner[i].blank {
			continue
		}
		t := strings.TrimSpace(inner[i].text)
		if strings.HasPrefix(t, "┃ ") || strings.HasPrefix(t, "▌ ") {
			_, sz := utf8.DecodeRuneInString(t)
			t = strings.TrimSpace(t[sz:])
		}
		if g, _, ok := matchPromptGlyph(t); ok {
			sp, _ := inner[i].firstNonSpaceSpan()
			return g, sp.Fg, bg
		}
		if strings.HasPrefix(t, "* ") {
			sp, _ := inner[i].firstNonSpaceSpan()
			return "*", sp.Fg, bg
		}
		break
	}
	return "", "", bg
}

// looksLikeDialogBlock reports positive evidence of an interactive modal,
// selector, login prompt, or help overlay (requiring >= 2 non-blank rows and
// either a cursor-marked choice list or structural modal/help cues so single
// user sentences or ordinary Markdown ordered lists never trigger it).
func looksLikeDialogBlock(ls []line) bool {
	nonBlank := 0
	cursorChoices := 0
	plainChoices := 0
	modalCues := 0
	helpCues := 0
	for i := range ls {
		t := strings.TrimSpace(ls[i].text)
		if t == "" {
			continue
		}
		nonBlank++
		if g, after, ok := matchPromptGlyph(t); ok && g != "" {
			if isDialogOption(strings.TrimSpace(t[len(g):])) || isDialogOption(ls[i].from(ls[i].indent+after)) {
				cursorChoices++
			}
		} else if strings.HasPrefix(t, "● ") && isDialogOption(strings.TrimPrefix(t, "● ")) {
			cursorChoices++
		} else if dialogChoiceRE.MatchString(t) {
			plainChoices++
		}
		low := strings.ToLower(t)
		if strings.Contains(low, "trust this folder") || strings.Contains(low, "trust and continue") ||
			strings.Contains(low, "do you trust") || strings.Contains(low, "trust folder") ||
			strings.Contains(low, "do you want to") || strings.Contains(low, "allow once") ||
			strings.Contains(low, "enter continue") || strings.Contains(low, "enter confirm") ||
			strings.Contains(low, "not signed in") || strings.Contains(low, "select login") ||
			strings.Contains(low, "choose your") || strings.Contains(low, "choose a provider") ||
			strings.Contains(low, "setup wizard") || strings.Contains(low, "↑/↓ navigate") ||
			strings.Contains(low, "↑/↓ choose") || strings.Contains(low, "enter select") ||
			strings.Contains(low, "use enter to select") {
			modalCues++
		}
		if strings.Contains(low, "keyboard shortcuts") || strings.Contains(low, "esc to close") ||
			strings.Contains(low, "press esc") ||
			(strings.Contains(low, "general") && strings.Contains(low, "commands")) {
			helpCues++
		}
	}
	if nonBlank < 2 {
		return false
	}
	return (cursorChoices >= 1 && cursorChoices+plainChoices >= 2) || modalCues >= 1 || helpCues >= 1
}

// looksLikeConversation reports whether an alternate-screen frame holds an
// active conversation (elevated user/tool cards, bullet entries, or a turn
// footer) rather than an empty splash/login dialog.
func looksLikeConversation(ls []line) bool {
	for i := range ls {
		l := &ls[i]
		if l.blank {
			continue
		}
		if l.bg != "" && l.indent <= 4 {
			return true
		}
		if isProseBullet(l) {
			return true
		}
		if _, ok := matchFooter(l); ok {
			return true
		}
	}
	return false
}

func looksLikeBannerContent(ls []line) bool {
	for i := range ls {
		t := strings.TrimSpace(ls[i].text)
		low := strings.ToLower(t)
		if versionRE.MatchString(t) || strings.HasPrefix(t, ">_ ") ||
			strings.HasPrefix(low, "directory:") ||
			strings.HasPrefix(low, "welcome to ") ||
			strings.Contains(low, "new session") && strings.Contains(low, "·") {
			return true
		}
	}
	return false
}

func looksLikeInputBand(band []line) bool {
	nonBlank := 0
	allMuted := true
	hasPrompt := false
	hasPlaceholderWord := false
	hasMetaRow := false
	for i := range band {
		if band[i].blank {
			continue
		}
		nonBlank++
		t := strings.TrimSpace(band[i].text)
		if strings.HasPrefix(t, "┃") || strings.HasPrefix(t, "▌") {
			_, sz := utf8.DecodeRuneInString(t)
			t = strings.TrimSpace(t[sz:])
		}
		if t == "" {
			nonBlank--
			continue
		}
		if g, _, ok := matchPromptGlyph(t); ok && g != "" {
			hasPrompt = true
		}
		low := strings.ToLower(t)
		if strings.Contains(low, "ask ") || strings.Contains(low, "type a ") ||
			strings.Contains(low, "send a ") || strings.Contains(low, "message") ||
			strings.Contains(low, "enter a prompt") || strings.Contains(low, "what can i") {
			hasPlaceholderWord = true
		}
		if strings.Contains(t, " · ") && (strings.Contains(low, "auto") || strings.Contains(low, "build") || strings.Contains(low, "model")) {
			hasMetaRow = true
		}
		for _, s := range band[i].row.Spans {
			if strings.TrimSpace(s.T) != "" && !isMuted(s) {
				allMuted = false
			}
		}
	}
	return nonBlank == 0 || hasPrompt || allMuted || hasPlaceholderWord || hasMetaRow
}

func stripBoxSlice(ls []line, boxCol int) []line {
	out := make([]line, len(ls))
	for i := range ls {
		if isBoxSide(&ls[i], boxCol) {
			out[i] = stripBoxRow(&ls[i], boxCol)
		} else {
			out[i] = ls[i]
		}
	}
	return out
}

// calibrate runs Pass 0 over the session rows to infer its visual profile
// purely from statistical and structural cues.
func calibrate(ls []line, nSealed int, splitPane bool, canvasBg string) Profile {
	var prof Profile
	prof.CanvasBg = canvasBg
	prof.SplitPane = splitPane

	// 1. Probe live composer (if screen rows exist).
	liveStart := len(ls)
	if nSealed < len(ls) {
		screen := ls[nSealed:]
		if comp, ok := findBottomComposer(screen); ok {
			prof.PromptGlyph = comp.glyph
			prof.PromptFg = comp.promptFg
			prof.ComposerBg = comp.bg
			liveStart = nSealed + comp.start
		}
	}

	// Bound history pre-scan to the first 400 rows so incremental updates stay
	// O(1) even on 10,000+ row sessions.
	scanEnd := min(liveStart, 400)

	// Inspect sealed composer boxes when no live screen is attached.
	if prof.PromptGlyph == "" {
		for i := 0; i+1 < scanEnd; i++ {
			if !isHorizRule(&ls[i]) {
				continue
			}
			l := &ls[i+1]
			if l.indent <= 2 && l.bg == "" {
				if g, after, ok := matchPromptGlyph(strings.TrimSpace(l.text)); ok && !isDialogOption(l.from(l.indent+after)) {
					prof.PromptGlyph = g
					break
				}
			}
		}
	}

	// 2. Discover user message background (UserBg) or left accent bar (UserBar).
	// Priority A: prompt glyph on an elevated background (Claude, Codex).
	for i := 0; i < scanEnd; i++ {
		l := &ls[i]
		if l.blank || l.indent > 2 {
			continue
		}
		bg := l.bg
		if bg == "" && l.first().Bg != canvasBg {
			bg = l.first().Bg
		}
		if bg == "" {
			continue
		}
		if g, after, ok := matchPromptGlyph(strings.TrimSpace(l.text)); ok && !isDialogOption(l.from(l.indent+after)) {
			prof.UserBg = bg
			prof.HasVisualUser = true
			if prof.PromptGlyph == "" {
				prof.PromptGlyph = g
			}
			break
		}
	}

	// Priority B: neutral elevated shaded band (omp, Pi themed, OpenCode) or
	// inset left-bar user bubble (OpenCode ┃ / Crush chromatic │). Skip shaded
	// UserBg discovery when the live composer is unshaded and already echoed in
	// history (so shaded syntax code blocks like Aider's #f8f8f8 never hijack
	// user ownership).
	unshadedPromptEchoed := false
	if prof.PromptGlyph != "" && prof.ComposerBg == "" {
		for i := 0; i < scanEnd; i++ {
			l := &ls[i]
			if l.blank || l.indent > 2 || l.bg != "" {
				continue
			}
			if g, after, ok := matchPromptGlyph(strings.TrimSpace(l.text)); ok && g == prof.PromptGlyph && strings.TrimSpace(l.from(l.indent+after)) != "" {
				unshadedPromptEchoed = true
				prof.HasVisualUser = true
				break
			}
		}
	}
	if prof.UserBg == "" && !unshadedPromptEchoed {
		i := skipLeadingBanner(ls[:scanEnd])
		for i < scanEnd {
			l := &ls[i]
			if l.blank && l.bg == "" {
				i++
				continue
			}
			if l.bg != "" && !isRed(l.bg) && !isGreen(l.bg) && !isMeterRule(l) && !isStatusBarLike(l) {
				j := i
				for j < scanEnd && ls[j].bg == l.bg {
					j++
				}
				band := ls[i:j]
				if !looksLikeToolCard(band) && !looksLikeBoxTable(band) && !looksLikeSyntaxCode(band, "") &&
					!looksLikeBannerContent(band) && !looksLikeNoticeBlock(band) && bandHasText(band) &&
					!isBoxTop(&band[0]) {
					prof.UserBg = l.bg
					prof.HasVisualUser = true
					break
				}
				i = j
				continue
			}
			if l.indent <= 2 && !isClosedBoxRow(ls, i) {
				tTrim := strings.TrimSpace(l.text)
				isAccentBar := strings.HasPrefix(tTrim, "┃ ") || strings.HasPrefix(tTrim, "▌ ")
				isChromaticBar := false
				if strings.HasPrefix(tTrim, "│ ") && !isAllItalicRow(l) {
					if sp, ok := l.firstNonSpaceSpan(); ok && sp.Fg != "" && !isGray(sp.Fg) {
						isChromaticBar = true
					}
				}
				if isAccentBar || isChromaticBar {
					bar, _ := utf8.DecodeRuneInString(tTrim)
					sp, _ := l.firstNonSpaceSpan()
					barFg := sp.Fg
					j := i
					for j < scanEnd && ls[j].indent == l.indent && strings.HasPrefix(strings.TrimSpace(ls[j].text), string(bar)) && !isClosedBoxRow(ls, j) {
						j++
					}
					blk := ls[i:j]
					if !looksLikeToolCard(blk) && !looksLikeThinking(blk) && !looksLikeBannerContent(blk) && bandHasText(blk) {
						prof.UserBar = string(bar)
						prof.UserBarFg = barFg
						prof.HasVisualUser = true
						break
					}
					i = j
					continue
				}
			}
			i++
		}
	}

	// Check if bare prompt echoes or explicit role headers appear in history.
	if !prof.HasVisualUser {
		for i := 0; i < scanEnd; i++ {
			l := &ls[i]
			if l.blank || l.indent > 2 || l.bg != "" {
				continue
			}
			t := strings.TrimSpace(l.text)
			if strings.HasPrefix(t, "You:") || strings.HasPrefix(t, "User:") || strings.HasPrefix(t, "Human:") {
				prof.HasVisualUser = true
				break
			}
			if l.indent == 0 {
				if g, after, ok := matchPromptGlyph(t); ok {
					rest := strings.TrimSpace(l.from(after))
					if rest != "" && !isDialogOption(rest) {
						if len(g) > 1 && strings.HasSuffix(g, ">") && prof.PromptGlyph != g && (i == 0 || !isHorizRule(&ls[i-1])) {
							continue
						}
						if g != ">" || prof.PromptGlyph == ">" || prof.PromptGlyph == "" {
							if sp, ok := l.spanAt(after); !ok || (sp.A&attrItalic == 0 && (sp.Fg == "" || isGray(sp.Fg) || (prof.PromptFg != "" && sp.Fg == prof.PromptFg))) {
								prof.HasVisualUser = true
								break
							}
						}
					}
				}
			}
		}
	}

	// 3. Discover BulletMode (prose gutter bullets ●/•/◆/✦ at col 0 + indented
	// continuations) vs col-0 prose.
	proseBullets, bulletConts, col0Prose := 0, 0, 0
	for i := 0; i < scanEnd; i++ {
		l := &ls[i]
		if l.blank || (l.bg != "" && l.bg == prof.UserBg) || isHorizRule(l) || isBoxTop(l) || isBoxBottom(l) || isMeterRule(l) {
			continue
		}
		if isProseBullet(l) {
			proseBullets++
			for j := i + 1; j < scanEnd; j++ {
				if ls[j].blank {
					continue
				}
				if ls[j].indent >= 2 {
					bulletConts++
					continue
				}
				break
			}
		} else if !isEntryBullet(l) && l.indent <= 2 && !isSpinnerLine(l) && !isFooterLine(l) && !isNoticeLine(l) && !isLogoLine(l) {
			if _, _, ok := matchPromptGlyph(strings.TrimSpace(l.text)); !ok {
				if _, ok := labeledRule(l); !ok {
					if !(prof.UserBar != "" && strings.HasPrefix(strings.TrimSpace(l.text), prof.UserBar)) {
						col0Prose++
					}
				}
			}
		}
	}
	if proseBullets > 0 && (bulletConts >= 1 || proseBullets >= col0Prose) && col0Prose <= proseBullets*2+2 {
		prof.BulletMode = true
	}

	// 4. Calibrate prose foreground palette: BodyFg and CodeFg.
	bodyCounts := map[string]int{}
	bodyRows := map[string]int{}
	proseScanStart := skipLeadingBanner(ls[:scanEnd])
	for i := proseScanStart; i < scanEnd; i++ {
		l := &ls[i]
		if l.blank || (l.bg != "" && l.bg == prof.UserBg) || isHorizRule(l) || isBoxTop(l) || isBoxBottom(l) || isMeterRule(l) ||
			isLogoLine(l) || isSpinnerLine(l) || isFooterLine(l) || isNoticeLine(l) {
			continue
		}
		if l.indent <= 2 {
			if _, _, ok := matchPromptGlyph(strings.TrimSpace(l.text)); ok {
				continue
			}
		}
		startCol := 0
		if prof.BulletMode {
			if isEntryBullet(l) {
				startCol = 2
			} else if l.indent >= 2 {
				startCol = 2
			} else {
				continue
			}
		}
		trimmed := strings.TrimSpace(l.from(startCol))
		if strings.HasPrefix(trimmed, "# ") || strings.HasPrefix(trimmed, "//") {
			continue
		}
		seenFg := map[string]bool{}
		for _, s := range l.spans(startCol, -1) {
			if s.A&(attrBold|attrItalic|attrUnderline|attrFaint) != 0 || (s.Bg != "" && s.Bg != canvasBg) {
				continue
			}
			n := letterCount(s.T)
			if n > 0 {
				bodyCounts[s.Fg] += n
				seenFg[s.Fg] = true
			}
		}
		for fg := range seenFg {
			bodyRows[fg]++
		}
	}
	defaultBodyN := bodyCounts[""]
	bestBodyFg, bestBodyN := "", defaultBodyN
	for fg, n := range bodyCounts {
		if fg == "" {
			continue
		}
		if bodyRows[fg] >= 2 && n >= 20 && (defaultBodyN == 0 || n >= defaultBodyN*2 || (bodyRows[fg] >= 3 && n > defaultBodyN)) {
			if n > bestBodyN || (n == bestBodyN && fg < bestBodyFg) {
				bestBodyFg, bestBodyN = fg, n
			}
		}
	}
	prof.BodyFg = bestBodyFg

	// Identify CodeFg: a non-body, non-styled foreground color that occurs
	// inline on the same prose row alongside BodyFg prose spans.
	codeCounts := map[string]int{}
	for i := 0; i < scanEnd; i++ {
		l := &ls[i]
		if l.blank || (l.bg != "" && l.bg == prof.UserBg) || isHorizRule(l) || isBoxTop(l) || isBoxBottom(l) || isMeterRule(l) {
			continue
		}
		startCol := 0
		if prof.BulletMode {
			if isEntryBullet(l) {
				startCol = 2
			} else if l.indent >= 2 {
				startCol = 2
			} else {
				continue
			}
		}
		spans := l.spans(startCol, -1)
		bodyLetters := 0
		distinctUnstyled := map[string]bool{}
		for _, s := range spans {
			t := strings.TrimSpace(s.T)
			if t == "" {
				continue
			}
			relBg := s.Bg
			if relBg == canvasBg {
				relBg = ""
			}
			if s.Fg == prof.BodyFg && relBg == "" && s.A&(attrBold|attrItalic|attrUnderline|attrFaint) == 0 {
				bodyLetters += letterCount(t)
			} else if s.Fg != prof.BodyFg && s.A&(attrBold|attrItalic|attrUnderline|attrFaint) == 0 && !isGray(s.Fg) {
				distinctUnstyled[s.Fg] = true
			}
			if relBg != "" && relBg != l.bg {
				prof.HasCodeBg = true
			}
		}
		trimmed := strings.TrimSpace(l.from(startCol))
		if bodyLetters < 6 || len(distinctUnstyled) > 2 || codeLike(trimmed) {
			continue
		}
		for idx, s := range spans {
			t := strings.TrimSpace(s.T)
			if t == "" {
				continue
			}
			relBg := s.Bg
			if relBg == canvasBg {
				relBg = ""
			}
			if idx == 0 && (listMarker(strings.TrimLeft(l.from(startCol), " ")) != nil || isTreeGlyphPrefix(t)) {
				continue
			}
			if s.Fg != prof.BodyFg && relBg == "" && s.A&(attrBold|attrItalic|attrUnderline|attrFaint) == 0 && !isGray(s.Fg) {
				codeCounts[s.Fg] += len(t)
			}
		}
	}
	bestCodeN := 0
	for fg, n := range codeCounts {
		if n > bestCodeN || (n == bestCodeN && fg < prof.CodeFg) {
			prof.CodeFg, bestCodeN = fg, n
		}
	}

	return prof
}

func letterCount(s string) int {
	n := 0
	for _, r := range s {
		if unicode.IsLetter(r) {
			n++
		}
	}
	return n
}

func bandHasText(ls []line) bool {
	for i := range ls {
		if !ls[i].blank {
			return true
		}
	}
	return false
}

func skipLeadingBanner(ls []line) int {
	i := 0
	for i < len(ls) && ls[i].blank && ls[i].bg == "" {
		i++
	}
	if i < len(ls) {
		if n, _ := matchBanner(ls, i); n > 0 {
			i += n
		}
	}
	return i
}

func looksLikeBoxTable(ls []line) bool {
	for i := range ls {
		t := strings.TrimSpace(ls[i].text)
		if strings.HasPrefix(t, "┌") && strings.Contains(t, "┬") {
			return true
		}
		if strings.HasPrefix(t, "╭") && strings.Contains(t, "┬") {
			return true
		}
	}
	return false
}

func looksLikeSyntaxCode(ls []line, bodyFg string) bool {
	colors := map[string]bool{}
	for i := range ls {
		for _, s := range ls[i].row.Spans {
			if strings.TrimSpace(s.T) != "" && s.Fg != "" && s.Fg != bodyFg && !isGray(s.Fg) && s.A&(attrBold|attrUnderline) == 0 {
				colors[s.Fg] = true
			}
		}
	}
	return len(colors) >= 2
}

func looksLikeThinking(ls []line) bool {
	nonBlank, mutedOrItalic := 0, 0
	for i := range ls {
		if ls[i].blank {
			continue
		}
		nonBlank++
		low := strings.ToLower(strings.TrimSpace(ls[i].text))
		if i == 0 && (strings.Contains(low, "thinking") || strings.Contains(low, "reasoning") || strings.Contains(low, "thought for")) {
			return true
		}
		allSoft := true
		for _, s := range ls[i].row.Spans {
			if strings.TrimSpace(s.T) != "" && !isMuted(s) && s.A&attrItalic == 0 {
				allSoft = false
				break
			}
		}
		if allSoft {
			mutedOrItalic++
		}
	}
	return nonBlank > 0 && mutedOrItalic == nonBlank
}

func isLogoLine(l *line) bool {
	if l.blank {
		return false
	}
	trimmed := strings.TrimLeft(l.text, " ")
	r, _ := utf8.DecodeRuneInString(trimmed)
	if r >= 0x2580 && r <= 0x259f {
		return true
	}
	// Double-line box-art banners (e.g. ASCII-art "╚███╔╝" / "╚══▀▀═╝") that pair
	// with block elements on the same line.
	if r >= 0x2550 && r <= 0x256c {
		for _, ch := range trimmed {
			if ch >= 0x2580 && ch <= 0x259f {
				return true
			}
		}
	}
	return false
}

func isTreeGlyphPrefix(s string) bool {
	for _, p := range []string{"⎿", "└", "├", "│"} {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}

// isClosedBoxRow reports whether ls[i] sits inside a closed box frame
// (e.g. "┏━━━┓ / ┃ Heading ┃ / ┗━━━┛" or "┌───┐ / │ text │ / └───┘"), so
// framed headings and callout boxes are never mistaken for left-bar user cards.
func isClosedBoxRow(ls []line, i int) bool {
	t := strings.TrimSpace(ls[i].text)
	if t == "" {
		return false
	}
	r, sz := utf8.DecodeRuneInString(t)
	if (r == '┃' || r == '│' || r == '║') && len(t) > sz {
		if last, _ := utf8.DecodeLastRuneInString(t); last == r {
			return true
		}
	}
	if i > 0 && isBoxTop(&ls[i-1]) {
		return true
	}
	if i+1 < len(ls) && isBoxBottom(&ls[i+1]) {
		return true
	}
	return false
}
