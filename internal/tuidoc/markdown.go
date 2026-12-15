package tuidoc

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/ChrAlpha/tuidoc/internal/termlog"
)

// prose de-renders styled terminal rows into Markdown blocks using only
// universal structural rules and the session's calibrated color profile
// (no hardcoded vendor themes or glyphs).
type prose struct {
	bodyFg   string
	codeFg   string
	canvasBg string
	cols     int
}

// mrow is a row of prose and the column its content starts at.
type mrow struct {
	l   *line
	col int
}

func (m mrow) text() string { return m.l.from(m.col) }

func (m mrow) body() string { return strings.TrimLeftFunc(m.text(), isSpace) }

func (m mrow) at() int { return m.col + width(m.text()) - width(m.body()) }

// blocks de-renders rows of prose into blocks. Fenced code blocks may hold
// blank lines, so fences are split out before splitting other blocks on
// blank rows.
func (p *prose) blocks(rows []mrow) []Block {
	var out []Block
	blank := func(r mrow) bool { return strings.TrimSpace(r.text()) == "" }
	for i := 0; i < len(rows); {
		if blank(rows[i]) {
			i++
			continue
		}
		// Explicit Markdown code fence (``` or ~~~), allowing blank lines inside.
		if fence, ok := codeFence(rows[i].body()); ok {
			j := i + 1
			for j < len(rows) {
				if closeFence(rows[j].body(), fence) {
					break
				}
				j++
			}
			inner := rows[i+1 : j]
			out = append(out, codeBlockFenced(inner))
			if j < len(rows) {
				j++
			}
			i = j
			continue
		}
		j := i
		for j < len(rows) && !blank(rows[j]) {
			if j > i {
				if _, ok := codeFence(rows[j].body()); ok {
					break
				}
			}
			j++
		}
		out = append(out, p.group(rows[i:j])...)
		i = j
	}
	return mergeLists(out)
}

func codeFence(s string) (rune, bool) {
	t := strings.TrimSpace(s)
	if strings.HasPrefix(t, "```") {
		return '`', true
	}
	if strings.HasPrefix(t, "~~~") {
		return '~', true
	}
	return 0, false
}

func closeFence(s string, ch rune) bool {
	t := strings.TrimSpace(s)
	if len(t) < 3 {
		return false
	}
	for _, r := range t {
		if r != ch {
			return false
		}
	}
	return true
}

// mergeLists joins lists of one type that only blank rows separated: the
// items of a loose list.
func mergeLists(bs []Block) []Block {
	var out []Block
	for _, b := range bs {
		if n := len(out); n > 0 && (b.T == BlockList || b.T == BlockOrdered) && out[n-1].T == b.T {
			out[n-1].Items = append(out[n-1].Items, b.Items...)
			continue
		}
		out = append(out, b)
	}
	return out
}

// group de-renders contiguous non-blank rows.
func (p *prose) group(rows []mrow) []Block {
	if len(rows) == 0 {
		return nil
	}
	for i, r := range rows {
		// 1. Ruled table (header + "━━━  ━━━" or "───  ───").
		if i > 0 && tableRule(r.text()) {
			out := p.flow(rows[:i-1], false)
			return append(out, p.ruledTable(rows[i-1:]))
		}
		// 2. Box table (┌─┬─┐ or ╭─┬─╮ ... └─┴─┘ / ╰─┴─╯).
		if isBoxTableTop(r.text()) {
			end := i + 1
			for end < len(rows) && !isBoxTableBottom(rows[end].text()) {
				end++
			}
			end = min(end+1, len(rows))
			out := p.flow(rows[:i], false)
			out = append(out, p.boxTable(rows[i:end]))
			return append(out, p.group(rows[end:])...)
		}
		// 3. Pipe Markdown table (| a | b | followed by |---|---|).
		if i > 0 && isPipeSep(r.text()) && strings.Contains(rows[i-1].text(), "|") {
			end := i + 1
			for end < len(rows) && strings.Contains(rows[end].text(), "|") {
				end++
			}
			out := p.flow(rows[:i-1], false)
			out = append(out, p.pipeTable(rows[i-1:end]))
			return append(out, p.group(rows[end:])...)
		}
		// 4. Continuous-rule simple table (header + "──────" + aligned data rows).
		if i > 0 && i+1 < len(rows) && isRule(strings.TrimSpace(r.text())) {
			if cols := splitAlignedColumns(rows[i-1]); len(cols) >= 2 && alignedRowsMatch(rows[i+1:], cols) {
				out := p.flow(rows[:i-1], false)
				return append(out, p.alignedTable(rows[i-1], rows[i+1:], cols))
			}
		}
	}
	// 5. Borderless bold-header aligned table (bold columns separated by >= 2 spaces + aligned data rows).
	if len(rows) >= 2 {
		if cols := boldHeaderColumns(rows[0]); len(cols) >= 2 && alignedRowsMatch(rows[1:], cols) {
			return []Block{p.alignedTable(rows[0], rows[1:], cols)}
		}
	}
	// 6. Space-numbered ordered list ("1 Read file." / "2 Confirm result.", non-muted
	// number tokens and non-code bodies so line-numbered code stays BlockCode).
	if b, ok := p.dotlessOrderedList(rows); ok {
		return []Block{b}
	}
	if p.isCode(rows) {
		return []Block{codeBlock(rows)}
	}
	return p.flow(rows, len(rows) == 1)
}

// isCode reports whether a group of rows is a code block using four
// theme-agnostic signals:
//  1. Uniform non-empty background tint across the group.
//  2. Multi-color syntax highlighting (>= 2 distinct non-body, non-codeFg
//     unstyled token colors).
//  3. Single-color syntax block (no plain body prose, unstyled token color,
//     not a quote/heading/list/sentence).
//  4. Structural uncolored code (short lines with code punctuation or
//     indentation, not a wrapped paragraph).
func (p *prose) isCode(rows []mrow) bool {
	if len(rows) == 0 {
		return false
	}
	// Never hijack a list, quote, thematic rule, or bold/colored "# " heading.
	if p.startsNonCodeBlock(rows[0]) {
		return false
	}
	if len(rows) == 1 && hashHeading(rows[0].body()) > 0 {
		spans := rows[0].l.spans(rows[0].at(), -1)
		if len(spans) > 0 && spans[0].Fg != p.bodyFg && !isGray(spans[0].Fg) {
			return false
		}
	}

	// Signal 1: uniform background tint across all rows in the group
	// (skip a lone all-bold heading banner).
	bg0 := rows[0].l.bg
	if bg0 != "" && !(len(rows) == 1 && isAllBoldRow(rows[0])) {
		sameBg := true
		for _, r := range rows[1:] {
			if r.l.bg != bg0 {
				sameBg = false
				break
			}
		}
		if sameBg {
			return true
		}
	}

	// Signal 2 & 3: syntax token colors.
	syntaxColors := map[string]bool{}
	allNonBody := map[string]bool{}
	bodyLetters, syntaxLetters := 0, 0
	for _, r := range rows {
		if p.startsNonCodeBlock(r) {
			return false
		}
		for _, s := range r.l.spans(r.col, -1) {
			t := strings.TrimSpace(s.T)
			if t == "" {
				continue
			}
			if s.Fg == p.bodyFg && s.A&(attrBold|attrItalic|attrUnderline) == 0 {
				bodyLetters += letterCount(t)
				continue
			}
			if s.Fg != "" && s.Fg != p.bodyFg && !isGray(s.Fg) && s.A&(attrBold|attrItalic|attrUnderline) == 0 {
				allNonBody[s.Fg] = true
				if s.Fg != p.codeFg {
					syntaxColors[s.Fg] = true
					syntaxLetters += len(t)
				}
			}
		}
	}
	if len(syntaxColors) >= 2 {
		return true
	}
	// When an entire isolated block has zero default-foreground body letters
	// and >= 2 distinct non-body token colors (including p.codeFg, which is
	// often also the syntax highlighter's string color), it is a syntax block.
	if bodyLetters == 0 && len(allNonBody) >= 2 {
		return true
	}
	if len(syntaxColors) == 1 && bodyLetters == 0 && syntaxLetters > 0 {
		// A single non-body color counts as code only when at least one row
		// looks code-like (so a monochrome colored quote or callout stays prose).
		hasCode := false
		for _, r := range rows {
			if codeLike(strings.TrimSpace(r.text())) {
				hasCode = true
				break
			}
		}
		if hasCode && !isProseSentence(strings.TrimSpace(rows[0].text())) {
			return true
		}
	}

	// Signal 4: structural uncolored code heuristic.
	if len(rows) < 2 {
		return false
	}
	code, widest := 0, 0
	for _, r := range rows {
		if p.startsBlock(r) {
			return false
		}
		widest = max(widest, r.l.width)
		if codeLike(strings.TrimSpace(r.text())) || r.at() > rows[0].at() {
			code++
		}
	}
	limit := 100
	if p.cols > 20 {
		limit = min(100, p.cols-15)
	}
	if widest >= limit {
		return false // a paragraph that wraps
	}
	return code*2 >= len(rows)+1
}

func (p *prose) startsNonCodeBlock(r mrow) bool {
	body := r.body()
	if quotePrefix(body) != "" || listMarker(body) != nil || isRule(strings.TrimSpace(body)) {
		return true
	}
	// A bold "# heading" is a heading, whereas an unbolded "# comment" may be shell/Python code.
	if hashHeading(body) > 0 {
		spans := r.l.spans(r.at(), -1)
		if len(spans) > 0 && spans[0].A&attrBold != 0 {
			return true
		}
	}
	return false
}

var codeChars = regexp.MustCompile(`[{}();=<>|&$\[\]]|::|->|=>|^\s*(#|//|--)`)

func codeLike(s string) bool {
	if !codeChars.MatchString(s) {
		return false
	}
	r, _ := utf8.DecodeLastRuneInString(s)
	return !strings.ContainsRune(".!?。！？", r)
}

func codeBlock(rows []mrow) Block {
	lines := make([][]termlog.Span, len(rows))
	for i, r := range rows {
		lines[i] = trimSpans(r.l.spans(r.col, -1))
	}
	return Block{T: BlockCode, Lines: lines}
}

// codeBlockFenced strips uniform presentation-gutter indentation shared by
// all non-blank lines of a fenced code block, preserving relative indents.
func codeBlockFenced(rows []mrow) Block {
	minCol := -1
	for _, r := range rows {
		if strings.TrimSpace(r.text()) == "" {
			continue
		}
		at := r.at()
		if minCol < 0 || at < minCol {
			minCol = at
		}
	}
	if minCol < 0 {
		minCol = 0
	}
	lines := make([][]termlog.Span, len(rows))
	for i, r := range rows {
		c := max(r.col, minCol)
		lines[i] = trimSpans(r.l.spans(c, -1))
	}
	return Block{T: BlockCode, Lines: lines}
}

// flow de-renders rows without blank rows between them: headings, rules,
// quotes, lists and paragraphs.
func (p *prose) flow(rows []mrow, single bool) []Block {
	var out []Block
	for i := 0; i < len(rows); {
		r := rows[i]
		text := strings.TrimSpace(r.body())
		if b, ok := p.heading(r, single); ok {
			out = append(out, b)
			i++
			continue
		}
		if isRule(text) {
			out = append(out, Block{T: BlockRule})
			i++
			continue
		}
		if q := quotePrefix(r.body()); q != "" {
			j := i
			var inner []mrow
			for j < len(rows) && rows[j].at() == r.at() && quotePrefix(rows[j].body()) == q {
				c := rows[j].at() + width(q)
				if rows[j].l.startsWith(c, " ") {
					c++
				}
				inner = append(inner, mrow{rows[j].l, c})
				j++
			}
			out = append(out, Block{T: BlockQuote, Blocks: p.quoteBlocks(inner)})
			i = j
			continue
		}
		if listMarker(r.body()) != nil {
			b, j := p.list(rows, i)
			out = append(out, b)
			i = j
			continue
		}
		j := i + 1
		for j < len(rows) && !p.startsBlock(rows[j]) {
			j++
		}
		out = append(out, Block{T: BlockParagraph, C: p.inlines(rows[i:j])})
		i = j
	}
	return out
}

func (p *prose) startsBlock(r mrow) bool {
	body := r.body()
	if quotePrefix(body) != "" || listMarker(body) != nil || isRule(strings.TrimSpace(body)) {
		return true
	}
	if hashHeading(body) > 0 {
		spans := r.l.spans(r.at(), -1)
		if len(spans) > 0 && (spans[0].A&attrBold != 0 || spans[0].Fg != p.bodyFg) {
			return true
		}
	}
	return false
}

// quotePrefix returns the universal blockquote glyph starting body (">", "▎",
// "▏", "│", "┃", "▌"), or "".
func quotePrefix(body string) string {
	trimmed := strings.TrimRight(body, " ")
	for _, q := range []string{"▎", "▏", ">", "┃", "▌", "│"} {
		if trimmed == q || strings.HasPrefix(trimmed, q+" ") {
			return q
		}
	}
	return ""
}

func (p *prose) quoteBlocks(rows []mrow) []Block {
	bs := p.blocks(rows)
	// If the TUI renders the entire blockquote in italic (no plain InlineText),
	// demote italic so it is not misread as emphasis.
	if allQuoteItalic(bs) {
		demoteBlocks(bs, InlineEm)
	}
	return bs
}

func allQuoteItalic(bs []Block) bool {
	sawEm := false
	var walk func([]Block) bool
	walk = func(list []Block) bool {
		for _, b := range list {
			for _, in := range b.C {
				if strings.TrimSpace(in.V) == "" {
					continue
				}
				if in.T == InlineEm {
					sawEm = true
				} else if in.T == InlineText {
					return false
				}
			}
			for _, it := range b.Items {
				if !walk(it) {
					return false
				}
			}
			if !walk(b.Blocks) {
				return false
			}
		}
		return true
	}
	return walk(bs) && sawEm
}

func demoteBlocks(bs []Block, t InlineType) {
	for i := range bs {
		bs[i].C = demote(bs[i].C, t)
		for _, item := range bs[i].Items {
			demoteBlocks(item, t)
		}
		demoteBlocks(bs[i].Blocks, t)
	}
}

// heading de-renders both "# Heading" (bold/colored/standalone) and
// style-only headings (a single-row block whose text is all bold).
func (p *prose) heading(r mrow, single bool) (Block, bool) {
	text := strings.TrimSpace(r.body())
	if text == "" {
		return Block{}, false
	}
	spans := r.l.spans(r.at(), -1)
	if n := hashHeading(text); n > 0 {
		styled := len(spans) > 0 && (spans[0].A&attrBold != 0 || spans[0].Fg != p.bodyFg)
		if styled || single {
			c := p.inlines([]mrow{{r.l, r.at() + n + 1}})
			return Block{T: BlockHeading, Level: n, C: demoteHeadingInlines(c)}, true
		}
	}
	if !single {
		return Block{}, false
	}
	var all uint16 = attrBold | attrItalic | attrUnderline
	hasNonBlank := false
	allBold := true
	allUnder := true
	for _, s := range spans {
		if strings.TrimSpace(s.T) == "" {
			continue
		}
		hasNonBlank = true
		relBg := s.Bg
		if relBg == p.canvasBg {
			relBg = ""
		}
		if (p.codeFg != "" && s.Fg == p.codeFg) || (relBg != "" && relBg != r.l.bg && s.A&attrBold == 0) {
			return Block{}, false
		}
		if s.A&attrBold == 0 {
			allBold = false
		}
		if s.A&attrUnderline == 0 {
			allUnder = false
		}
		all &= s.A
	}
	if !hasNonBlank {
		return Block{}, false
	}
	if !allBold {
		if !allUnder || urlRE.MatchString(text) || len(text) > 80 || isProseSentence(text) {
			return Block{}, false
		}
	}
	level := 2
	if allBold && all&attrUnderline != 0 {
		level = 1
	}
	// If every non-space span on the heading shares a uniform badge background,
	// treat that background as the heading's row background so inlineType does
	// not wrap the entire heading text in InlineCode backticks.
	headBg := r.l.bg
	if headBg == "" {
		sameBg := ""
		uniform := true
		for _, s := range spans {
			if strings.TrimSpace(s.T) == "" {
				continue
			}
			relBg := s.Bg
			if relBg == p.canvasBg {
				relBg = ""
			}
			if relBg == "" {
				uniform = false
				break
			}
			if sameBg == "" {
				sameBg = relBg
			} else if sameBg != relBg {
				uniform = false
				break
			}
		}
		if uniform && sameBg != "" {
			headBg = sameBg
		}
	}
	c := tidy(p.spanInlines(spans, headBg))
	return Block{T: BlockHeading, Level: level, C: demoteHeadingInlines(c)}, true
}

func isAllBoldRow(r mrow) bool {
	saw := false
	for _, s := range r.l.spans(r.at(), -1) {
		if strings.TrimSpace(s.T) == "" {
			continue
		}
		saw = true
		if s.A&attrBold == 0 {
			return false
		}
	}
	return saw
}

// demoteHeadingInlines strips heading-wide bold, italic and bare-underline
// styling while keeping real links (with an Href) and inline code.
func demoteHeadingInlines(in []Inline) []Inline {
	for i := range in {
		switch in[i].T {
		case InlineStrong, InlineEm:
			in[i].T = InlineText
		case InlineLink:
			if in[i].Href == "" {
				in[i].T = InlineText
			}
		}
	}
	return merge(in)
}

func hashHeading(text string) int {
	text = strings.TrimSpace(text)
	n := 0
	for n < len(text) && text[n] == '#' {
		n++
	}
	if n == 0 || n > 6 || n >= len(text) || text[n] != ' ' {
		return 0
	}
	return n
}

func isRule(text string) bool {
	if utf8.RuneCountInString(text) < 3 {
		return false
	}
	first, _ := utf8.DecodeRuneInString(text)
	if !strings.ContainsRune("-*_—─━═", first) {
		return false
	}
	for _, r := range text {
		if r != first {
			return false
		}
	}
	return true
}

type marker struct {
	ordered bool
	n       int
	width   int
}

var orderedMarker = regexp.MustCompile(`^(\d{1,9})[.)] `)

func listMarker(text string) *marker {
	for _, b := range []string{"- ", "* ", "• ", "◦ ", "▪ ", "▸ "} {
		if strings.HasPrefix(text, b) && strings.TrimSpace(text[len(b):]) != "" {
			return &marker{width: width(b)}
		}
	}
	if m := orderedMarker.FindStringSubmatch(text); m != nil && strings.TrimSpace(text[len(m[0]):]) != "" {
		n, _ := strconv.Atoi(m[1])
		return &marker{ordered: true, n: n, width: len(m[0])}
	}
	return nil
}

func (p *prose) list(rows []mrow, i int) (Block, int) {
	col := rows[i].at()
	first := listMarker(rows[i].body())
	b := Block{T: BlockList}
	if first.ordered {
		b.T, b.Start = BlockOrdered, first.n
	}
	var item []Block
	var para []mrow
	content, started := col, false
	flush := func() {
		if len(para) > 0 {
			item = append(item, Block{T: BlockParagraph, C: p.inlines(para)})
			para = nil
		}
	}
	for i < len(rows) {
		r := rows[i]
		m := listMarker(r.body())
		if m != nil && r.at() == col {
			if m.ordered != first.ordered {
				break
			}
			flush()
			if started {
				b.Items = append(b.Items, item)
			}
			item, content, started = nil, col+m.width, true
			para = []mrow{{r.l, content}}
			i++
			continue
		}
		// Any deeper indented list marker nests under the current item (even
		// when indented by 2 spaces under a 3-wide ordered marker like "3. ").
		if m != nil && r.at() > col {
			flush()
			nested, j := p.list(rows, i)
			item = append(item, nested)
			i = j
			continue
		}
		if r.at() < content {
			break
		}
		para = append(para, mrow{r.l, content})
		i++
	}
	flush()
	b.Items = append(b.Items, item)
	return b, i
}

// --- Universal Tables: Ruled, Box-Drawn, and Pipe Markdown ---

func tableRule(text string) bool {
	t := strings.TrimSpace(text)
	if t == "" {
		return false
	}
	if strings.HasPrefix(t, "━") && strings.Trim(t, "━ ") == "" {
		return true
	}
	// Multi-column "───  ───" underline separator (must have at least 2 groups).
	if strings.HasPrefix(t, "─") && strings.Trim(t, "─ ") == "" && strings.Contains(t, "  ") {
		return true
	}
	// Cross-junction ruled table ("──────┼──────" or "━━━━━━╋━━━━━━").
	if (strings.ContainsRune(t, '┼') || strings.ContainsRune(t, '╋')) && strings.Trim(t, "─━┼╋ ") == "" {
		return true
	}
	return false
}

func (p *prose) ruledTable(rows []mrow) Block {
	rule := rows[1].l
	// Cross-junction separator ("────┼────"): split columns around each ┼/╋.
	if strings.ContainsRune(rule.text, '┼') || strings.ContainsRune(rule.text, '╋') {
		var seps []int
		startCol, endCol := -1, 0
		c := 0
		for _, r := range rule.text {
			if r == '─' || r == '━' || r == '┼' || r == '╋' {
				if startCol < 0 {
					startCol = c
				}
				endCol = c + runeWidth(r)
				if r == '┼' || r == '╋' {
					seps = append(seps, c)
				}
			}
			c += runeWidth(r)
		}
		if startCol >= 0 && len(seps) > 0 {
			bounds := make([][2]int, 0, len(seps)+1)
			prev := startCol
			for _, x := range seps {
				bounds = append(bounds, [2]int{prev, x})
				prev = x + 1
			}
			bounds = append(bounds, [2]int{prev, endCol})
			var logical [][]*line
			for _, r := range rows[2:] {
				if tableRule(r.text()) {
					continue
				}
				logical = append(logical, []*line{r.l})
			}
			cut := func(k int) (int, int) { return bounds[k][0], bounds[k][1] }
			return p.table([][]*line{{rows[0].l}}, logical, len(bounds), cut, cut)
		}
	}
	ruleCh := '━'
	if strings.ContainsRune(rule.text, '─') && !strings.ContainsRune(rule.text, '━') {
		ruleCh = '─'
	}
	var cols [][2]int
	c := 0
	for _, r := range rule.text {
		if r == ruleCh {
			if n := len(cols); n > 0 && cols[n-1][1] == c {
				cols[n-1][1]++
			} else {
				cols = append(cols, [2]int{c, c + 1})
			}
		}
		c += runeWidth(r)
	}
	if len(cols) == 0 {
		return codeBlock(rows)
	}
	cut := func(k int) (int, int) {
		c1 := -1
		if k+1 < len(cols) {
			c1 = cols[k+1][0]
		}
		return cols[k][0], c1
	}
	var logical [][]*line
	for _, r := range rows[2:] {
		if t := strings.TrimSpace(r.text()); (strings.HasPrefix(t, "─") && strings.Trim(t, "─ ") == "") ||
			(strings.HasPrefix(t, "━") && strings.Trim(t, "━ ") == "") {
			logical = append(logical, nil)
			continue
		}
		if len(logical) == 0 {
			logical = append(logical, nil)
		}
		logical[len(logical)-1] = append(logical[len(logical)-1], r.l)
	}
	return p.table([][]*line{{rows[0].l}}, logical, len(cols), cut, func(k int) (int, int) { return cols[k][0], cols[k][1] })
}

func isBoxTableTop(text string) bool {
	t := strings.TrimSpace(text)
	return (strings.HasPrefix(t, "┌") || strings.HasPrefix(t, "╭")) && strings.ContainsRune(t, '┬')
}

func isBoxTableBottom(text string) bool {
	t := strings.TrimSpace(text)
	return strings.HasPrefix(t, "└") || strings.HasPrefix(t, "╰")
}

func (p *prose) boxTable(rows []mrow) Block {
	top := rows[0].l
	var seps []int
	c := 0
	for _, r := range top.text {
		if strings.ContainsRune("┌┬┐╭╮", r) {
			seps = append(seps, c)
		}
		c += runeWidth(r)
	}
	if len(seps) < 2 {
		return codeBlock(rows)
	}
	var logical [][]*line
	var cur []*line
	for _, r := range rows[1:] {
		t := strings.TrimSpace(r.text())
		if strings.HasPrefix(t, "├") || strings.HasPrefix(t, "└") || strings.HasPrefix(t, "╰") {
			if cur != nil {
				logical = append(logical, cur)
			}
			cur = nil
			continue
		}
		cur = append(cur, r.l)
	}
	if cur != nil {
		logical = append(logical, cur)
	}
	if len(logical) == 0 {
		return codeBlock(rows)
	}
	extent := func(k int) (int, int) { return seps[k] + 1, seps[k+1] }
	return p.table(logical[:1], logical[1:], len(seps)-1, extent, extent)
}

var pipeSepRE = regexp.MustCompile(`^\|?(?:\s*:?-{2,}:?\s*\|)+\s*:?-{2,}:?\s*\|?$`)

func isPipeSep(text string) bool {
	return pipeSepRE.MatchString(strings.TrimSpace(text))
}

func (p *prose) pipeTable(rows []mrow) Block {
	split := func(s string) []string {
		t := strings.TrimSpace(s)
		t = strings.TrimPrefix(t, "|")
		t = strings.TrimSuffix(t, "|")
		parts := strings.Split(t, "|")
		for i := range parts {
			parts[i] = strings.TrimSpace(parts[i])
		}
		return parts
	}
	headParts := split(rows[0].text())
	sepParts := split(rows[1].text())
	n := len(headParts)
	b := Block{T: BlockTable, Head: make([][]Inline, n), Rows: [][][]Inline{}}
	for k := range n {
		if headParts[k] != "" {
			b.Head[k] = tidy([]Inline{{T: InlineText, V: headParts[k]}})
		} else {
			b.Head[k] = []Inline{}
		}
	}
	align := make([]string, n)
	hasAlign := false
	for k := 0; k < n && k < len(sepParts); k++ {
		s := sepParts[k]
		l, r := strings.HasPrefix(s, ":"), strings.HasSuffix(s, ":")
		switch {
		case l && r:
			align[k], hasAlign = "c", true
		case l:
			align[k], hasAlign = "l", true
		case r:
			align[k], hasAlign = "r", true
		}
	}
	if hasAlign {
		b.Align = align
	}
	for _, r := range rows[2:] {
		parts := split(r.text())
		row := make([][]Inline, n)
		for k := range n {
			if k < len(parts) && parts[k] != "" {
				row[k] = tidy([]Inline{{T: InlineText, V: parts[k]}})
			} else {
				row[k] = []Inline{}
			}
		}
		b.Rows = append(b.Rows, row)
	}
	return b
}

// splitAlignedColumns splits a row into column start positions separated by
// runs of >= 2 spaces (used by continuous-rule and borderless aligned tables).
func splitAlignedColumns(r mrow) []int {
	text := strings.TrimRight(r.l.text, " ")
	var cols []int
	c, spaces := 0, 2
	inCell := false
	for _, ch := range text {
		w := runeWidth(ch)
		if ch == ' ' {
			spaces++
			if spaces >= 2 {
				inCell = false
			}
		} else {
			if c >= r.col && !inCell && spaces >= 2 {
				cols = append(cols, c)
				inCell = true
			}
			spaces = 0
		}
		c += w
	}
	return cols
}

func boldHeaderColumns(r mrow) []int {
	if !isAllBoldRow(r) || isProseSentence(strings.TrimSpace(r.text())) {
		return nil
	}
	cols := splitAlignedColumns(r)
	if len(cols) < 2 {
		return nil
	}
	return cols
}

func alignedRowsMatch(rows []mrow, cols []int) bool {
	if len(rows) == 0 || len(cols) < 2 {
		return false
	}
	for _, r := range rows {
		if strings.TrimSpace(r.text()) == "" {
			return false
		}
		rc := splitAlignedColumns(r)
		if len(rc) < 2 || len(rc) > len(cols) {
			return false
		}
		// Column 2..k must align near the corresponding header column start
		// (within +-2 cells, never crossing into column 0's text).
		for k := 1; k < len(rc); k++ {
			diff := rc[k] - cols[k]
			if diff < -2 || diff > 2 {
				return false
			}
		}
	}
	return true
}

func (p *prose) alignedTable(head mrow, body []mrow, cols []int) Block {
	cut := func(k int) (int, int) {
		c0 := cols[k]
		if k == 0 {
			c0 = head.col
		}
		c1 := -1
		if k+1 < len(cols) {
			c1 = cols[k+1]
		}
		return c0, c1
	}
	logical := make([][]*line, 0, len(body))
	for _, r := range body {
		logical = append(logical, []*line{r.l})
	}
	return p.table([][]*line{{head.l}}, logical, len(cols), cut, func(k int) (int, int) {
		c0, c1 := cut(k)
		if c1 < 0 {
			c1 = head.l.width
		}
		return c0, c1
	})
}

var dotlessNumRE = regexp.MustCompile(`^(\d{1,3}) (.+)$`)

func (p *prose) dotlessOrderedList(rows []mrow) (Block, bool) {
	if len(rows) < 2 {
		return Block{}, false
	}
	want := -1
	baseCol := rows[0].at()
	b := Block{T: BlockOrdered}
	for _, r := range rows {
		if r.at() != baseCol {
			return Block{}, false
		}
		m := dotlessNumRE.FindStringSubmatch(r.body())
		if m == nil {
			return Block{}, false
		}
		n, _ := strconv.Atoi(m[1])
		if want < 0 {
			if n != 1 {
				return Block{}, false
			}
			want = n
			b.Start = n
		} else if n != want {
			return Block{}, false
		}
		if sp, ok := r.l.spanAt(r.at()); ok && isMuted(sp) {
			return Block{}, false
		}
		rest := strings.TrimSpace(m[2])
		if rest == "" || codeLike(rest) {
			return Block{}, false
		}
		contentCol := r.at() + len(m[1]) + 1
		b.Items = append(b.Items, []Block{{T: BlockParagraph, C: p.inlines([]mrow{{r.l, contentCol}})}})
		want++
	}
	return b, true
}

func (p *prose) table(head, body [][]*line, n int, cut, extent func(k int) (int, int)) Block {
	cells := func(ls []*line) [][]Inline {
		row := make([][]Inline, n)
		for k := range n {
			c0, c1 := cut(k)
			var parts [][]Inline
			for _, l := range ls {
				if cell := p.spanInlines(l.spans(c0, c1), l.bg); len(cell) > 0 {
					parts = append(parts, cell)
				}
			}
			row[k] = tidy(joinInlines(parts))
			if row[k] == nil {
				row[k] = []Inline{}
			}
		}
		return row
	}
	b := Block{T: BlockTable, Rows: [][][]Inline{}}
	if len(head) > 0 {
		b.Head = cells(head[0])
		allCode := true
		nonEmpty := 0
		for k := range b.Head {
			if b.Head[k] = demote(b.Head[k], InlineStrong); b.Head[k] == nil {
				b.Head[k] = []Inline{}
			}
			if len(b.Head[k]) > 0 {
				nonEmpty++
				if len(b.Head[k]) != 1 || b.Head[k][0].T != InlineCode {
					allCode = false
				}
			}
		}
		// If every header cell shares a uniform header-wide accent color (no
		// plain body spans anywhere in the header row), demote InlineCode too.
		if allCode && nonEmpty >= 2 {
			for k := range b.Head {
				b.Head[k] = demote(b.Head[k], InlineCode)
			}
		}
	}
	for _, ls := range body {
		b.Rows = append(b.Rows, cells(ls))
	}
	b.Align = make([]string, n)
	aligned := false
	for k := range n {
		var pads [][2]int
		for _, ls := range body {
			for _, l := range ls {
				c0, c1 := extent(k)
				t := spansText(l.spans(c0, c1))
				if strings.TrimSpace(t) == "" {
					continue
				}
				lead := width(t) - width(strings.TrimLeft(t, " "))
				trail := (c1 - c0) - width(strings.TrimRight(t, " "))
				pads = append(pads, [2]int{lead, trail})
			}
		}
		b.Align[k] = alignOf(pads)
		aligned = aligned || b.Align[k] != ""
	}
	if !aligned {
		b.Align = nil
	}
	return b
}

func alignOf(pads [][2]int) string {
	var l, r, c, odd bool
	for _, pd := range pads {
		lp, rp := pd[0], pd[1]
		switch {
		case lp <= 1 && rp <= 1:
		case lp <= 1:
			l = true
			odd = odd || rp-lp > 1
		case rp <= 1:
			r = true
			odd = odd || lp-rp > 1
		case lp-rp <= 1 && rp-lp <= 1:
			c = true
		default:
			return ""
		}
	}
	switch {
	case c && !odd:
		return "c"
	case l && !r && !c:
		return "l"
	case r && !l && !c:
		return "r"
	}
	return ""
}

// --- Theme-agnostic inline mapping ---

func (p *prose) inlines(rows []mrow) []Inline {
	parts := make([][]Inline, 0, len(rows))
	for _, r := range rows {
		parts = append(parts, p.spanInlines(r.l.spans(r.col, -1), r.l.bg))
	}
	return tidy(joinInlines(parts))
}

func (p *prose) spanInlines(spans []termlog.Span, rowBg string) []Inline {
	lineHasBody := false
	for _, s := range spans {
		relBg := s.Bg
		if relBg == p.canvasBg {
			relBg = ""
		}
		if s.Fg == p.bodyFg && relBg == rowBg && s.A&(attrBold|attrItalic|attrUnderline|attrFaint) == 0 && letterCount(s.T) > 0 {
			lineHasBody = true
			break
		}
	}
	var out []Inline
	for _, s := range spans {
		it := p.inlineType(s, rowBg, lineHasBody)
		v := s.T
		// Strip redundant literal Markdown wrappers when a TUI keeps them on styled spans (e.g. Goose).
		if it == InlineCode && len(v) >= 2 && strings.HasPrefix(v, "`") && strings.HasSuffix(v, "`") {
			v = v[1 : len(v)-1]
		} else if it == InlineStrong && len(v) >= 4 && strings.HasPrefix(v, "**") && strings.HasSuffix(v, "**") {
			v = v[2 : len(v)-2]
		}
		out = append(out, Inline{T: it, V: v})
	}
	return trimInlines(merge(out))
}

func (p *prose) inlineType(s termlog.Span, rowBg string, lineHasBody bool) InlineType {
	relBg := s.Bg
	if relBg == p.canvasBg {
		relBg = ""
	}
	if relBg != "" && relBg != rowBg {
		return InlineCode
	}
	if s.A&attrUnderline != 0 && (urlOnlyRE.MatchString(strings.TrimSpace(s.T)) || (s.A&attrBold == 0 && s.Fg != p.bodyFg)) {
		return InlineLink
	}
	if p.codeFg != "" && s.Fg == p.codeFg {
		return InlineCode
	}
	if lineHasBody && s.Fg != p.bodyFg && s.A&(attrBold|attrItalic|attrUnderline|attrFaint) == 0 && !isGray(s.Fg) {
		return InlineCode
	}
	if s.A&attrBold != 0 {
		return InlineStrong
	}
	if s.A&attrItalic != 0 {
		return InlineEm
	}
	return InlineText
}

func joinInlines(parts [][]Inline) []Inline {
	var out []Inline
	for _, part := range parts {
		if len(part) == 0 {
			continue
		}
		if n := len(out); n > 0 {
			last, _ := utf8.DecodeLastRuneInString(out[n-1].V)
			first, _ := utf8.DecodeRuneInString(part[0].V)
			if !wide(last) && !wide(first) {
				if out[n-1].T == part[0].T && out[n-1].Href == part[0].Href {
					out[n-1].V += " "
				} else {
					out = append(out, Inline{T: InlineText, V: " "})
				}
			}
		}
		out = append(out, part...)
	}
	return merge(out)
}

func merge(in []Inline) []Inline {
	var out []Inline
	for _, x := range in {
		if x.V == "" {
			continue
		}
		if n := len(out); n > 0 && out[n-1].T == x.T && out[n-1].Href == x.Href && x.T != InlineLink {
			out[n-1].V += x.V
			continue
		}
		out = append(out, x)
	}
	return out
}

func trimInlines(in []Inline) []Inline {
	for len(in) > 0 {
		in[0].V = strings.TrimLeftFunc(in[0].V, unicode.IsSpace)
		if in[0].V != "" {
			break
		}
		in = in[1:]
	}
	for len(in) > 0 {
		n := len(in) - 1
		in[n].V = strings.TrimRightFunc(in[n].V, unicode.IsSpace)
		if in[n].V != "" {
			break
		}
		in = in[:n]
	}
	return in
}

var (
	urlRE     = regexp.MustCompile(`https?://[^\s()<>]*[^\s()<>.,;:!?'"]`)
	urlOnlyRE = regexp.MustCompile(`^https?://\S+$`)
)

func tidy(in []Inline) []Inline {
	var out []Inline
	for i := 0; i < len(in); i++ {
		x := in[i]
		if x.T == InlineLink && i+3 < len(in) && in[i+1].T == InlineText && in[i+1].V == " (" &&
			in[i+2].T == InlineLink && urlOnlyRE.MatchString(in[i+2].V) && in[i+3].T == InlineText && strings.HasPrefix(in[i+3].V, ")") {
			out = append(out, Inline{T: InlineLink, V: x.V, Href: in[i+2].V}, Inline{T: InlineText, V: in[i+3].V[1:]})
			i += 3
			continue
		}
		if x.T == InlineLink && x.Href == "" && urlOnlyRE.MatchString(x.V) {
			x.Href = x.V
		}
		if x.T == InlineText {
			out = append(out, autolink(x.V)...)
			continue
		}
		out = append(out, x)
	}
	return outerBlanks(out)
}

func autolink(text string) []Inline {
	var out []Inline
	last := 0
	for _, m := range urlRE.FindAllStringIndex(text, -1) {
		if m[0] > last {
			out = append(out, Inline{T: InlineText, V: text[last:m[0]]})
		}
		out = append(out, Inline{T: InlineLink, V: text[m[0]:m[1]], Href: text[m[0]:m[1]]})
		last = m[1]
	}
	if last < len(text) {
		out = append(out, Inline{T: InlineText, V: text[last:]})
	}
	return out
}

func outerBlanks(in []Inline) []Inline {
	var out []Inline
	for _, x := range in {
		if x.T == InlineText {
			out = append(out, x)
			continue
		}
		v := strings.TrimLeftFunc(x.V, unicode.IsSpace)
		if lead := x.V[:len(x.V)-len(v)]; lead != "" {
			out = append(out, Inline{T: InlineText, V: lead})
		}
		core := strings.TrimRightFunc(v, unicode.IsSpace)
		if core != "" {
			out = append(out, Inline{T: x.T, V: core, Href: x.Href})
		}
		if trail := v[len(core):]; trail != "" {
			out = append(out, Inline{T: InlineText, V: trail})
		}
	}
	return merge(out)
}

func demote(in []Inline, t InlineType) []Inline {
	for i := range in {
		if in[i].T == t {
			in[i].T = InlineText
		}
	}
	return merge(in)
}
