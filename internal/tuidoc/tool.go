package tuidoc

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/ChrAlpha/tuidoc/internal/termlog"
)

// canonicalTools maps universal software-engineering action verbs and tool
// names (lowercased) to canonical tool categories.
var canonicalTools = map[string]string{
	// Shell / command execution
	"bash": "Bash", "bashoutput": "Bash", "sh": "Bash", "shell": "Bash",
	"cmd": "Bash", "command": "Bash", "exec": "Bash", "execute": "Bash",
	"run": "Bash", "ran": "Bash", "running": "Bash", "terminal": "Bash",
	"waited": "Bash", "waiting": "Bash", "run_command": "Bash", "shell_command": "Bash",
	// File reading
	"read": "Read", "reading": "Read", "view": "Read", "viewed": "Read",
	"viewing": "Read", "cat": "Read", "open": "Read", "read_file": "Read", "readfile": "Read",
	// File editing / deleting
	"edit": "Edit", "edited": "Edit", "editing": "Edit",
	"update": "Edit", "updated": "Edit", "updating": "Edit",
	"patch": "Edit", "patched": "Edit", "modify": "Edit", "modified": "Edit",
	"replace": "Edit", "multiedit": "Edit", "notebookedit": "Edit",
	"text_editor": "Edit", "edit_file": "Edit", "apply_patch": "Edit",
	"delete": "Edit", "deleted": "Edit", "remove": "Edit", "removed": "Edit",
	// File creation / writing
	"write": "Write", "wrote": "Write", "writing": "Write",
	"create": "Write", "created": "Write", "add": "Write", "added": "Write",
	"save": "Write", "write_file": "Write", "writefile": "Write",
	// Directory listing
	"list": "List", "listed": "List", "listing": "List", "ls": "List",
	"tree": "List", "list_dir": "List", "list_files": "List",
	// Search / grep / glob
	"search": "Search", "searched": "Search", "searching": "Search",
	"grep": "Search", "glob": "Search", "find": "Search", "found": "Search",
	"ripgrep": "Search", "rg": "Search", "websearch": "Search", "web search": "Search", "web_search": "Search",
	// Multi-step explore
	"explore": "Explore", "explored": "Explore", "exploring": "Explore",
	// Web fetch
	"fetch": "Fetch", "fetched": "Fetch", "fetching": "Fetch",
	"webfetch": "Fetch", "web_fetch": "Fetch", "curl": "Fetch",
	// Plan / todos
	"plan": "Plan", "todo": "Plan", "todowrite": "Plan",
	"update todos": "Plan", "updated plan": "Plan", "todo_write": "Plan",
	// Subagent / generic MCP / tool call
	"task": "Task", "agent": "Task", "subagent": "Task",
	"call": "Task", "called": "Task", "calling": "Task",
}

func canonicalToolName(name string) (string, bool) {
	if c, ok := canonicalTools[strings.ToLower(strings.TrimSpace(name))]; ok {
		return c, true
	}
	return "", false
}

var (
	// Name(args) or Name (MCP)(args)
	toolCallRE = regexp.MustCompile(`^(.+? \(MCP\)|[A-Za-z][\w.-]*(?: [A-Za-z][\w.-]*){0,2})\((.*)$`)
	// Universal collapsed output fold lines:
	//   "… +117 lines (ctrl+o to expand)"
	//   "+117 lines (^t to view transcript)"
	//   "... (117 more lines, ctrl+o to expand)"
	//   "... +117 more lines"
	//   "117 lines truncated"
	moreFoldRE = regexp.MustCompile(`^(?:…\s*|\.{3}\s*)?(?:\(\s*)?\+?(\d+)\s+(?:more\s+)?lines?(?:\s+(?:hidden|truncated|omitted))?(?:\s*[,(]\s*([^)]+)\))?\)?$`)
	// Summary row: "Listed 1 directory (ctrl+o to expand)", "Read 2 files · 1 failed (ctrl+o to expand)"
	summaryCountRE = regexp.MustCompile(`^([A-Za-z]+)\s+\d+\s+`)
	// Numbered diff line: "12 -old", "12 +new", "12  ctx", "12 │ -old", or blank "2"
	numberedDiffRE = regexp.MustCompile(`^\s*(\d+)(?:\s*(?:[│┃|]\s*)?([-+ ])(.*))?$`)
	// Unified diff hunk header
	unifiedHunkRE = regexp.MustCompile(`^@@\s+-\d+(?:,\d+)?\s+\+\d+(?:,\d+)?\s+@@`)
	// Diff counts badge at end of target: "(+12 -3)"
	countsBadgeRE = regexp.MustCompile(`\s+\(\+\d+\s+-\d+\)$`)
	// Step exit status: "(exit 1)"
	stepExitRE = regexp.MustCompile(`\s+\(exit\s+\d+\)$`)
)

// isProseBullet reports whether l starts at col 0 with a prose-capable entry
// bullet (●, •, ◆, ✦, ◈, ◉), as used by bullet-gutter TUIs like Claude Code
// and Codex.
func isProseBullet(l *line) bool {
	if l.blank || l.indent != 0 {
		return false
	}
	r, sz := utf8.DecodeRuneInString(l.text)
	switch r {
	case '●', '•', '◆', '✦', '◈', '◉':
		rest := l.text[sz:]
		if rest == "" {
			return true
		}
		next, _ := utf8.DecodeRuneInString(rest)
		return isSpace(next)
	}
	return false
}

// isEntryBullet reports whether l starts with a universal conversation/tool
// entry bullet: prose bullets (●, •, ◆, ✦, ◈, ◉) at column 0 (◆/✦ up to
// indent 2), or explicit tool action glyphs (▸, ✓, ✗, ⚙, →, ←, ✱) up to
// indent 4.
func isEntryBullet(l *line) bool {
	if l.blank || l.indent > 4 {
		return false
	}
	t := l.from(l.indent)
	r, sz := utf8.DecodeRuneInString(t)
	if isToolActionGlyph(r) {
		if isKeybindHint(l.text) {
			return false
		}
		rest := t[sz:]
		if rest == "" {
			return true
		}
		next, _ := utf8.DecodeRuneInString(rest)
		return isSpace(next)
	}
	// Indented collapsed tool summary chevron ("  › Ran ...").
	if r == '›' && l.indent >= 1 && l.indent <= 4 {
		rest := strings.TrimSpace(t[sz:])
		if hasToolActionHead(rest) {
			return true
		}
	}
	if l.indent > 2 {
		return false
	}
	if l.indent != 0 {
		if r == '◆' || r == '✦' {
			rest := t[sz:]
			if rest == "" {
				return true
			}
			next, _ := utf8.DecodeRuneInString(rest)
			return isSpace(next)
		}
		return false
	}
	switch r {
	case '●', '•', '◆', '✦', '◈', '◉':
		rest := t[sz:]
		if rest == "" {
			return true
		}
		next, _ := utf8.DecodeRuneInString(rest)
		return isSpace(next)
	}
	return false
}

// isToolActionGlyph reports whether rune r explicitly denotes a tool action
// or outcome (never used for plain prose bullets).
func isToolActionGlyph(r rune) bool {
	switch r {
	case '✓', '✔', '✗', '✘', '⚙', '⚡', '→', '←', '✱', '▸':
		return true
	}
	return false
}

var (
	plusActionSummaryRE = regexp.MustCompile(`^\+\s+(?:[^,]+,\s*)*\d+\s+(?:reads?|edits?|writes?|tools?|commands?|searches?|files?|steps?|shells?)\b`)
	plusThoughtOnlyRE   = regexp.MustCompile(`^\+\s+\d+\s+thoughts?$`)
)

// isCollapsedSummary reports whether l is a standalone muted summary of
// collapsed tool calls (e.g. "Listed 1 directory (ctrl+o to expand)",
// "+ 2 thoughts, 1 read", or "+ 1 command"). Thought-only summaries without
// any tool action are NOT classified as tools.
func isCollapsedSummary(l *line) bool {
	if l.blank || l.indent > 6 {
		return false
	}
	s, ok := l.firstNonSpaceSpan()
	if !ok || !isMuted(s) {
		return false
	}
	t := strings.TrimSpace(l.text)
	if plusActionSummaryRE.MatchString(strings.ToLower(t)) {
		return true
	}
	if l.indent > 2 {
		return false
	}
	hasExpandHint := strings.HasSuffix(t, "to expand)") || strings.HasSuffix(t, "to view transcript)")
	if m := summaryCountRE.FindStringSubmatch(t); m != nil {
		if _, known := canonicalToolName(m[1]); known {
			return hasExpandHint || strings.Contains(t, " · ") || len(t) < 60
		}
	}
	return false
}

// parseCollapsedSummary turns a muted summary row into a KindTool item.
func parseCollapsedSummary(l *line) Item {
	t := strings.TrimSpace(l.text)
	if plusActionSummaryRE.MatchString(strings.ToLower(t)) {
		body := strings.TrimSpace(strings.TrimPrefix(t, "+"))
		tool := "Explore"
		low := strings.ToLower(body)
		if !strings.Contains(low, ",") {
			switch {
			case strings.Contains(low, "read"):
				tool = "Read"
			case strings.Contains(low, "command") || strings.Contains(low, "shell"):
				tool = "Bash"
			case strings.Contains(low, "edit"):
				tool = "Edit"
			case strings.Contains(low, "write"):
				tool = "Write"
			case strings.Contains(low, "search"):
				tool = "Search"
			}
		}
		return Item{Kind: KindTool, Tool: tool, Verb: body, Status: StatusOK}
	}
	hint := ""
	if idx := strings.LastIndex(t, " ("); idx > 0 && strings.HasSuffix(t, ")") {
		cand := t[idx+2 : len(t)-1]
		low := strings.ToLower(cand)
		if strings.Contains(low, "expand") || strings.Contains(low, "transcript") || strings.Contains(low, "ctrl+") || strings.Contains(low, "^") {
			hint = cand
			t = strings.TrimSpace(t[:idx])
		}
	}
	word, _, _ := strings.Cut(t, " ")
	tool, ok := canonicalToolName(word)
	if !ok {
		tool = word
	}
	if strings.Contains(t, ", ") {
		tool = "Explore"
	}
	it := Item{Kind: KindTool, Tool: tool, Verb: t, Status: StatusOK}
	if hint != "" {
		it.More = &More{Hint: hint}
	}
	for _, s := range l.row.Spans {
		if isRed(s.Fg) {
			it.Status = StatusError
		}
	}
	lowWord := strings.ToLower(word)
	if strings.HasSuffix(lowWord, "ing") || strings.HasSuffix(t, "…") {
		it.Status = StatusRunning
	}
	return it
}

// looksLikeToolCard reports whether a shaded card or bordered box holds a
// tool call rather than a user message or plain prose.
func looksLikeToolCard(ls []line) bool {
	// A bordered panel with an internal "├─── Output ───" divider is a tool card.
	if hasBoxDivider(ls) {
		return true
	}
	for i := range ls {
		if ls[i].blank {
			continue
		}
		t := strings.TrimSpace(ls[i].text)
		// Strip optional left accent bar inside card ("┃  $ cat ...").
		if strings.HasPrefix(t, "┃") || strings.HasPrefix(t, "▌") || strings.HasPrefix(t, "│") {
			_, sz := utf8.DecodeRuneInString(t)
			t = strings.TrimSpace(t[sz:])
		}
		if t == "" {
			continue
		}
		// Shell command card: "$ ls -la"
		if strings.HasPrefix(t, "$ ") {
			return true
		}
		// Explicit tool glyph at start requires positive tool head or body evidence
		// so status-only announcements (e.g. "✓ extensions ready") never become tools.
		r, sz := utf8.DecodeRuneInString(t)
		if isToolActionGlyph(r) {
			rest := strings.TrimSpace(t[sz:])
			if rest != "" && (hasToolActionHead(rest) || hasToolBodyCues(ls[i+1:]) || hasKeyValueParamLines(ls[i+1:])) {
				return true
			}
			continue
		}
		// Name(args) on first line.
		if m := toolCallRE.FindStringSubmatch(t); m != nil {
			if _, ok := canonicalToolName(m[1]); ok || strings.Contains(m[1], "(MCP)") {
				return true
			}
			if sp, ok := ls[i].firstNonSpaceSpan(); ok && sp.A&attrBold != 0 {
				return true
			}
		}
		// First line starts with a known tool verb (bold or followed by path/cmd/exit/counts).
		verb, rest := splitToolVerb(t)
		if verb != "" {
			sp, _ := ls[i].firstNonSpaceSpan()
			if sp.A&attrBold != 0 || sp.Fg != "" && !isGray(sp.Fg) ||
				looksLikeToolTarget(rest) || hasToolBodyCues(ls[i+1:]) {
				return true
			}
		}
		// Syntax-colored command snippet inside a bordered/running tool box (e.g. omp "cat probe.txt").
		if looksLikeShellCommandLine(&ls[i], t) {
			return true
		}
		return hasToolBodyCues(ls[i+1:])
	}
	return false
}

func looksLikeShellCommandLine(l *line, t string) bool {
	if l.indent < 2 {
		return false
	}
	fields := strings.Fields(t)
	if len(fields) == 0 {
		return false
	}
	switch fields[0] {
	case "cat", "ls", "rg", "grep", "find", "sed", "awk", "head", "tail", "git", "go", "npm", "pnpm", "python", "python3", "sh", "bash", "echo", "printf", "curl", "mkdir", "rm", "cp", "mv", "cd":
		if sp, ok := l.firstNonSpaceSpan(); ok && (sp.Fg != "" && !isGray(sp.Fg) || sp.A&attrBold != 0) {
			return true
		}
	}
	return false
}

// isDividerToolLabel reports whether a labeled horizontal rule has positive
// evidence of naming a tool section (never a percentage meter or spinner).
func isDividerToolLabel(label string, next *line) bool {
	if label == "" || strings.Contains(label, "%") {
		return false
	}
	left, right, hasPipe := strings.Cut(label, "|")
	left = strings.TrimSpace(left)
	if _, ok := canonicalToolName(left); ok {
		return true
	}
	if hasPipe {
		right = strings.TrimSpace(right)
		if left != "" && right != "" && !strings.ContainsAny(left, " \t0123456789") && !strings.ContainsAny(right, " \t") {
			return true
		}
	}
	if next != nil && !next.blank {
		t := strings.TrimSpace(next.text)
		if k, _, ok := strings.Cut(t, ":"); ok && !strings.ContainsAny(k, " \t") {
			switch strings.ToLower(strings.TrimSpace(k)) {
			case "command", "cmd", "path", "file_path", "file", "query", "pattern", "url":
				return true
			}
		}
	}
	return false
}

func hasToolBodyCues(ls []line) bool {
	diffs := 0
	for i := range ls {
		t := strings.TrimSpace(ls[i].text)
		if t == "" {
			continue
		}
		if moreFoldRE.MatchString(t) || unifiedHunkRE.MatchString(t) {
			return true
		}
		if isTreeGlyphPrefix(t) {
			return true
		}
		if m := numberedDiffRE.FindStringSubmatch(t); m != nil && (m[2] == "+" || m[2] == "-") {
			diffs++
			if diffs >= 2 {
				return true
			}
		}
	}
	return false
}

// looksLikeToolTarget reports whether rest looks like a command, path, flag
// or compact tool argument rather than a natural-language sentence.
func looksLikeToolTarget(rest string) bool {
	rest = strings.TrimSpace(rest)
	if rest == "" {
		return true
	}
	if countsBadgeRE.MatchString(rest) || stepExitRE.MatchString(rest) {
		return true
	}
	if strings.ContainsAny(rest, "/\\|`$") || strings.HasPrefix(rest, "-") || strings.HasPrefix(rest, ".") || strings.HasPrefix(rest, "~") {
		return true
	}
	// A filename with extension (e.g. README.md, main.go).
	fields := strings.Fields(rest)
	if len(fields) <= 3 && strings.Contains(fields[0], ".") && !strings.HasSuffix(fields[0], ".") {
		return true
	}
	return false
}

// splitToolVerb matches a known 2-word or 1-word tool verb at the start of s.
func splitToolVerb(s string) (verb, rest string) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", ""
	}
	// Check 2-word verbs first ("Update Todos", "Updated Plan", "Web Search").
	fields := strings.Fields(s)
	if len(fields) >= 2 {
		two := fields[0] + " " + fields[1]
		if _, ok := canonicalToolName(two); ok {
			idx := strings.Index(s, fields[1]) + len(fields[1])
			return two, strings.TrimSpace(s[idx:])
		}
	}
	word := strings.TrimSuffix(fields[0], ":")
	if _, ok := canonicalToolName(word); ok {
		idx := len(fields[0])
		return word, strings.TrimSpace(s[idx:])
	}
	return "", ""
}

// isBulletTool decides whether a bullet-headed entry (rows[0] starts with
// ●/•/▸/✓/etc.) is a tool call rather than agent prose.
func isBulletTool(rows []*line) bool {
	if len(rows) == 0 {
		return false
	}
	first := rows[0]
	t := first.from(first.indent)
	bulletRune, bsz := utf8.DecodeRuneInString(t)
	contentCol := first.indent + runeWidth(bulletRune)
	if rest := t[bsz:]; len(rest) > 0 {
		if r2, _ := utf8.DecodeRuneInString(rest); isSpace(r2) {
			contentCol++
		}
	}
	content := trimSpans(first.spans(contentCol, -1))
	if len(content) == 0 {
		return false
	}
	head := strings.TrimSpace(spansText(content))
	headBold := content[0].A&attrBold != 0
	bulletSpan, _ := first.firstNonSpaceSpan()

	// Never misclassify a bullet-headed Markdown table (header + rule) as a tool.
	if len(rows) >= 2 && (tableRule(rows[1].text) || isPipeSep(rows[1].text)) {
		return false
	}
	// 1. Explicit tool action glyph (✓ ✗ ⚙ → ← ✱ ▸) requires positive tool evidence
	// (canonical tool verb, Name(args), "$ cmd", or tool body/param structure)
	// so status-only rows like "✓ extensions ready" never fabricate a tool call.
	if isToolActionGlyph(bulletRune) || (bulletRune == '›' && first.indent >= 1) {
		return hasToolActionHead(head) || hasTreeChildren(rows[1:]) || hasDiffLines(rows[1:]) || hasKeyValueParam(rows[1:])
	}
	// 2. Shell "$ cmd"
	if strings.HasPrefix(head, "$ ") {
		return true
	}
	// 3. Name(args) signature with bold head or colored status bullet or known tool.
	if m := toolCallRE.FindStringSubmatch(head); m != nil {
		if headBold || isGreen(bulletSpan.Fg) || isRed(bulletSpan.Fg) {
			return true
		}
		if _, ok := canonicalToolName(m[1]); ok && hasTreeChildren(rows[1:]) {
			return true
		}
	}
	// 4. Bold known tool verb ("Ran", "Explored", "Edited", "Added", "Update Todos", ...).
	if headBold {
		boldHead := strings.TrimSpace(content[0].T)
		if _, ok := canonicalToolName(boldHead); ok {
			rest := strings.TrimSpace(strings.TrimPrefix(head, boldHead))
			if rest == "" || hasTreeChildren(rows[1:]) || looksLikeToolTarget(rest) || hasDiffLines(rows[1:]) {
				return true
			}
			// Also accept bold verb when followed by syntax-colored command spans (e.g. Codex "Ran ls").
			if len(content) >= 2 && hasColoredNonBold(content[1:]) {
				return true
			}
		}
		// Non-default colored status bullet + bold head + tree output (custom MCP tools).
		if bulletSpan.Fg != "" && !isGray(bulletSpan.Fg) && hasTreeChildren(rows[1:]) {
			return true
		}
	}
	// 5. Tree children (⎿ / └) with a known tool verb or diff/fold.
	if hasTreeChildren(rows[1:]) {
		if verb, _ := splitToolVerb(head); verb != "" {
			return true
		}
	}
	return false
}

func hasToolActionHead(head string) bool {
	head = strings.TrimSpace(head)
	if head == "" {
		return false
	}
	if strings.HasPrefix(head, "$ ") {
		return true
	}
	if toolCallRE.MatchString(head) {
		return true
	}
	if verb, rest := splitToolVerb(head); verb != "" {
		if rest == "" || looksLikeToolTarget(rest) {
			return true
		}
		// Capitalized canonical tool name with a parenthesized timing/status badge
		// or prose description under an explicit tool glyph ("✓ Bash Read the file (took=1s)").
		if r, _ := utf8.DecodeRuneInString(verb); unicode.IsUpper(r) && !strings.HasSuffix(rest, ".") {
			return true
		}
	}
	return false
}

func isToolParamLine(t string) bool {
	k, _, ok := strings.Cut(strings.TrimSpace(t), ":")
	if !ok || strings.ContainsAny(k, " \t") {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(k)) {
	case "command", "cmd", "path", "file_path", "file", "query", "pattern", "url":
		return true
	}
	return false
}

func hasKeyValueParam(rows []*line) bool {
	for _, l := range rows {
		if l.blank {
			continue
		}
		return isToolParamLine(l.text)
	}
	return false
}

func hasKeyValueParamLines(rows []line) bool {
	for i := range rows {
		if rows[i].blank {
			continue
		}
		return isToolParamLine(rows[i].text)
	}
	return false
}

// hasTreeChildren reports whether rows immediately below a candidate tool
// header begin with real tool tree output (⎿, └, ├, │), rejecting box tables
// and italic blockquotes and never scanning past unrelated prose paragraphs.
func hasTreeChildren(rows []*line) bool {
	blanks, skippedCont := 0, 0
	for _, l := range rows {
		if l.blank {
			blanks++
			if blanks > 1 {
				return false
			}
			continue
		}
		t := strings.TrimSpace(l.text)
		if isBoxTableTop(t) {
			return false
		}
		if isTreeGlyphPrefix(t) {
			if strings.HasPrefix(t, "│") && (strings.HasSuffix(t, "│") || isAllItalicRow(l)) {
				return false
			}
			return true
		}
		// Allow at most one wrapped command/header continuation line when no
		// blank row intervened; otherwise stop immediately at prose.
		if blanks == 0 && skippedCont == 0 && l.indent >= 2 && !isProseSentence(t) {
			skippedCont++
			continue
		}
		return false
	}
	return false
}

func isAllItalicRow(l *line) bool {
	saw := false
	for _, s := range l.row.Spans {
		t := strings.TrimSpace(s.T)
		if t == "" || t == "│" || t == "┃" {
			continue
		}
		saw = true
		if s.A&attrItalic == 0 {
			return false
		}
	}
	return saw
}

func hasDiffLines(rows []*line) bool {
	for _, l := range rows {
		t := strings.TrimSpace(l.text)
		if unifiedHunkRE.MatchString(t) {
			return true
		}
		if m := numberedDiffRE.FindStringSubmatch(t); m != nil && (m[2] == "+" || m[2] == "-") {
			return true
		}
	}
	return false
}

func hasColoredNonBold(spans []termlog.Span) bool {
	for _, s := range spans {
		if strings.TrimSpace(s.T) != "" && s.Fg != "" && !isGray(s.Fg) && s.A&attrBold == 0 {
			return true
		}
	}
	return false
}

func isProseSentence(s string) bool {
	r, _ := utf8.DecodeLastRuneInString(strings.TrimSpace(s))
	return strings.ContainsRune(".!?。！？", r) && len(strings.Fields(s)) >= 5
}

// parseToolBlock builds a KindTool Item from any recognized tool entry
// (bullet entry, shaded card, bordered box, or left-bar block).
// contentCol is the column offset of the first line's content (e.g. 2 after "● ",
// or 0 for already-stripped box/card rows).
func parseToolBlock(rows []*line, contentCol, cols int, cardBg string) Item {
	if len(rows) == 0 {
		return Item{}
	}
	first := rows[0]
	head := strings.TrimSpace(first.from(contentCol))
	// Strip an optional left accent bar inside shaded cards ("┃  $ cat ...").
	if strings.HasPrefix(head, "┃") || strings.HasPrefix(head, "▌") {
		_, sz := utf8.DecodeRuneInString(head)
		head = strings.TrimSpace(head[sz:])
	}
	// Strip an optional tool-status glyph if contentCol == 0.
	var statusGlyph rune
	if contentCol == 0 {
		if r, sz := utf8.DecodeRuneInString(head); isToolActionGlyph(r) || r == '●' || r == '•' {
			statusGlyph = r
			head = strings.TrimSpace(head[sz:])
		}
	} else {
		statusGlyph, _ = utf8.DecodeRuneInString(first.from(first.indent))
	}

	var tool, verb, target string
	var callParens bool
	bodyStart := 1

	switch {
	case strings.HasPrefix(head, "$ "):
		tool, verb, target = "Bash", "Ran", strings.TrimSpace(strings.TrimPrefix(head, "$ "))
	case toolCallRE.MatchString(head):
		m := toolCallRE.FindStringSubmatch(head)
		verb, target, callParens = m[1], m[2], true
		if c, ok := canonicalToolName(verb); ok {
			tool = c
		} else {
			tool = verb
		}
		if tool == "Bash" && strings.EqualFold(verb, "Bash") {
			verb = "Ran"
		}
		// Collect wrapped argument rows before tree output (⎿ / └) or blank line.
		for prev := first; bodyStart < len(rows) && !rows[bodyStart].blank && !startsTreeOutput(rows[bodyStart]); bodyStart++ {
			part := strings.TrimSpace(rows[bodyStart].from(contentCol))
			if wrapped(prev, part, cols) {
				target += " " + part
			} else {
				target += "\n" + part
			}
			prev = rows[bodyStart]
		}
		if callParens {
			target = strings.TrimSuffix(target, ")")
		}
	default:
		if v, rest := splitToolVerb(head); v != "" {
			verb, target = v, rest
			if c, ok := canonicalToolName(v); ok {
				tool = c
			} else {
				tool = v
			}
		} else {
			w, rest, _ := strings.Cut(head, " ")
			tool, verb, target = w, w, strings.TrimSpace(rest)
		}
		// Collect continuation lines marked with "│ " (e.g. Codex multi-line command).
		for prev := first; bodyStart < len(rows) && isPipeContinuation(rows[bodyStart]); bodyStart++ {
			cCol := pipeContentCol(rows[bodyStart])
			part := strings.TrimSpace(rows[bodyStart].from(cCol))
			if wrapped(prev, part, cols) {
				target += " " + part
			} else {
				target += "\n" + part
			}
			prev = rows[bodyStart]
		}
	}

	target = strings.TrimSpace(countsBadgeRE.ReplaceAllString(target, ""))

	it := Item{
		Kind:   KindTool,
		Tool:   tool,
		Verb:   verb,
		Target: target,
		Status: StatusOK,
	}

	// Special case: multi-step Explore group ("• Explored" + "└ Read a.go", "  Search ...").
	if tool == "Explore" && target == "" && bodyStart < len(rows) {
		it.Steps = parseExploreSteps(rows[bodyStart:], &it.Status)
		if strings.HasSuffix(strings.ToLower(verb), "ing") {
			it.Status = StatusRunning
		}
		return it
	}

	// Extract body rows (stripping tree connectors ⎿ / └ / ├ / │ and uniform indent).
	bodyRows := rows[bodyStart:]
	if cardBg != "" || strings.HasPrefix(head, "$ ") {
		for len(bodyRows) > 0 && bodyRows[0].blank {
			bodyRows = bodyRows[1:]
		}
	}
	// If Target is empty and leading body rows hold key: value parameters
	// (e.g. Goose's "▸ shell" + "command: cat probe.txt"), lift primary param into Target.
	if it.Target == "" {
		k := 0
		for k < len(bodyRows) && !bodyRows[k].blank {
			bt := strings.TrimSpace(bodyRows[k].text)
			key, val, ok := strings.Cut(bt, ":")
			if !ok || strings.ContainsAny(key, " \t") || len(key) > 24 {
				break
			}
			kl := strings.ToLower(strings.TrimSpace(key))
			val = strings.TrimSpace(val)
			switch kl {
			case "command", "cmd", "path", "file_path", "file", "query", "pattern", "url":
				if it.Target == "" {
					it.Target = val
				}
			default:
				if it.Target == "" && val != "" {
					it.Target = kl + "=" + val
				}
			}
			k++
		}
		if k > 0 {
			for k < len(bodyRows) && bodyRows[k].blank {
				k++
			}
			bodyRows = bodyRows[k:]
		}
	}

	outCol := detectBodyOutputCol(bodyRows, contentCol)
	for idx, l := range bodyRows {
		spans := extractBodySpans(l, outCol)
		// Strip optional left accent bar inside shaded card outputs ("┃  probe-file-content-42").
		if t := strings.TrimSpace(spansText(spans)); strings.HasPrefix(t, "┃") || strings.HasPrefix(t, "▌") {
			c0 := l.indent + 1
			for c0 < l.width && isSpace(l.runeAt(c0)) {
				c0++
			}
			spans = trimSpans(l.spans(c0, -1))
		}
		txt := strings.TrimSpace(spansText(spans))
		if idx == len(bodyRows)-1 {
			if m := moreFoldRE.FindStringSubmatch(txt); m != nil {
				n, _ := strconv.Atoi(m[1])
				it.More = &More{Lines: n, Hint: strings.TrimSpace(m[2])}
				continue
			}
			// Drop trailing dim duration line inside a shell card (e.g. Pi's "Took 0.0s").
			if strings.HasPrefix(txt, "Took ") && durationRE.MatchString("for "+strings.TrimPrefix(txt, "Took ")) {
				continue
			}
		}
		it.Output = append(it.Output, spans)
	}
	it.Output = trimOutput(it.Output)

	// Extract diff lines (numbered or unified) for Edit/Write or whenever diff
	// hunks are present.
	if it.Tool == "Edit" || it.Tool == "Write" || hasUnifiedDiff(it.Output) {
		rest, diff := extractDiff(it.Output, it.Tool == "Write" && strings.EqualFold(it.Verb, "Write"))
		if len(diff) > 0 {
			it.Output, it.Diff = rest, diff
		}
	}

	// Determine status from universal cues: color, glyph, verb tense, error text.
	it.Status = inferToolStatus(first, rows, it, statusGlyph, cardBg)
	return it
}

// parseDividerTool parses a labeled-divider tool block such as Goose's:
//
//	─── shell | developer ───
//	command: git status
//	output...
func parseDividerTool(label string, body []*line) Item {
	toolRaw, _, _ := strings.Cut(label, "|")
	toolRaw = strings.TrimSpace(toolRaw)
	verb := toolRaw
	tool := toolRaw
	if c, ok := canonicalToolName(toolRaw); ok {
		tool = c
	}
	it := Item{Kind: KindTool, Tool: tool, Verb: verb, Status: StatusOK}
	i := 0
	// Leading key: value parameter lines.
	for i < len(body) && !body[i].blank {
		t := strings.TrimSpace(body[i].text)
		k, v, ok := strings.Cut(t, ":")
		if !ok || strings.ContainsAny(k, " \t") || len(k) > 24 {
			break
		}
		kl := strings.ToLower(strings.TrimSpace(k))
		v = strings.TrimSpace(v)
		switch kl {
		case "command", "cmd", "path", "file_path", "file", "query", "pattern", "url":
			if it.Target == "" {
				it.Target = v
			}
		default:
			if it.Target == "" && v != "" {
				it.Target = kl + "=" + v
			}
		}
		i++
	}
	for i < len(body) && body[i].blank {
		i++
	}
	for idx := i; idx < len(body); idx++ {
		spans := trimSpans(body[idx].spans(body[idx].indent, -1))
		txt := strings.TrimSpace(spansText(spans))
		if idx == len(body)-1 {
			if m := moreFoldRE.FindStringSubmatch(txt); m != nil {
				n, _ := strconv.Atoi(m[1])
				it.More = &More{Lines: n, Hint: strings.TrimSpace(m[2])}
				continue
			}
		}
		it.Output = append(it.Output, spans)
	}
	it.Output = trimOutput(it.Output)
	if hasUnifiedDiff(it.Output) {
		if rest, diff := extractDiff(it.Output, false); len(diff) > 0 {
			it.Output, it.Diff = rest, diff
		}
	}
	if len(it.Output) > 0 {
		low := strings.ToLower(strings.TrimSpace(spansText(it.Output[0])))
		if strings.HasPrefix(low, "error") || strings.HasPrefix(low, "failed") {
			it.Status = StatusError
		}
	}
	return it
}

func startsTreeOutput(l *line) bool {
	t := strings.TrimSpace(l.text)
	return strings.HasPrefix(t, "⎿") || strings.HasPrefix(t, "└") || strings.HasPrefix(t, "├")
}

func isPipeContinuation(l *line) bool {
	if l.blank {
		return false
	}
	t := strings.TrimSpace(l.text)
	return strings.HasPrefix(t, "│ ") || t == "│"
}

func pipeContentCol(l *line) int {
	c := l.indent + 1
	if l.runeAt(c) == ' ' {
		c++
	}
	return c
}

func detectBodyOutputCol(rows []*line, contentCol int) int {
	for _, l := range rows {
		if l.blank {
			continue
		}
		t := l.from(l.indent)
		switch {
		case strings.HasPrefix(t, "⎿"):
			// Skip "⎿" and any following spaces/NBSP.
			c := l.indent + 1
			for c < l.width && isSpace(l.runeAt(c)) {
				c++
			}
			return c
		case strings.HasPrefix(t, "└") || strings.HasPrefix(t, "├"):
			c := l.indent + 1
			for c < l.width && isSpace(l.runeAt(c)) {
				c++
			}
			return c
		}
	}
	return contentCol
}

func extractBodySpans(l *line, outCol int) []termlog.Span {
	if l.blank {
		return []termlog.Span{}
	}
	// Strip tree connector on this line if present.
	t := l.from(l.indent)
	if strings.HasPrefix(t, "⎿") || strings.HasPrefix(t, "└") || strings.HasPrefix(t, "├") {
		c := l.indent + 1
		for c < l.width && isSpace(l.runeAt(c)) {
			c++
		}
		return trimSpans(l.spans(c, -1))
	}
	if l.indent >= outCol {
		return trimSpans(l.spans(outCol, -1))
	}
	return trimSpans(l.spans(l.indent, -1))
}

func parseExploreSteps(rows []*line, status *Status) []Step {
	var steps []Step
	for _, l := range rows {
		if l.blank {
			continue
		}
		t := strings.TrimSpace(l.text)
		for _, p := range []string{"└ ", "├ ", "⎿ ", "│ "} {
			t = strings.TrimPrefix(t, p)
		}
		t = strings.TrimSpace(t)
		if t == "" {
			continue
		}
		step := Step{Status: StatusOK}
		if stepExitRE.MatchString(t) {
			t = strings.TrimSpace(stepExitRE.ReplaceAllString(t, ""))
			step.Status = StatusError
			*status = StatusError
		}
		word, rest, _ := strings.Cut(t, " ")
		if n := len(steps); n > 0 && (word == "" || !unicode.IsUpper(rune(word[0]))) {
			steps[n-1].Target += " " + t
			continue
		}
		step.Verb, step.Target = word, strings.TrimSpace(rest)
		steps = append(steps, step)
	}
	return steps
}

func hasUnifiedDiff(out [][]termlog.Span) bool {
	for _, spans := range out {
		t := strings.TrimSpace(spansText(spans))
		if unifiedHunkRE.MatchString(t) {
			return true
		}
	}
	return false
}

// extractDiff pulls numbered diff lines ("1 -old", "1 +new", "1  ctx") and
// unified diff lines ("@@ ... @@", "-old", "+new") into DiffLine entries.
func extractDiff(out [][]termlog.Span, writeNumbered bool) ([][]termlog.Span, []DiffLine) {
	var rest [][]termlog.Span
	var diff []DiffLine
	inUnified := false
	for _, spans := range out {
		text := spansText(spans)
		trim := strings.TrimSpace(text)
		if trim == "" {
			if len(diff) > 0 {
				continue
			}
			rest = append(rest, spans)
			continue
		}
		if unifiedHunkRE.MatchString(trim) {
			inUnified = true
			diff = append(diff, DiffLine{Op: " ", Text: trim})
			continue
		}
		if inUnified {
			if strings.HasPrefix(text, "+") && !strings.HasPrefix(text, "+++") {
				diff = append(diff, DiffLine{Op: "+", Text: text[1:]})
				continue
			}
			if strings.HasPrefix(text, "-") && !strings.HasPrefix(text, "---") {
				diff = append(diff, DiffLine{Op: "-", Text: text[1:]})
				continue
			}
			if strings.HasPrefix(text, " ") {
				diff = append(diff, DiffLine{Op: " ", Text: text[1:]})
				continue
			}
			inUnified = false
		}
		if writeNumbered {
			if n, body, ok := strings.Cut(strings.TrimLeft(text, " "), " "); ok && n != "" && isDigits(n) {
				k, _ := strconv.Atoi(n)
				diff = append(diff, DiffLine{N: k, Op: "+", Text: body})
				continue
			}
		}
		if m := numberedDiffRE.FindStringSubmatch(text); m != nil {
			k, _ := strconv.Atoi(m[1])
			op := m[2]
			body := m[3]
			if op == "" {
				// Bare line number (a blank diff context line whose trailing space was trimmed).
				if len(diff) > 0 {
					diff = append(diff, DiffLine{N: k, Op: " ", Text: ""})
					continue
				}
			} else if op == "+" || op == "-" || len(diff) > 0 || spanHasDiffColor(spans) {
				diff = append(diff, DiffLine{N: k, Op: op, Text: strings.TrimRight(body, " ")})
				continue
			}
		}
		// Codex multi-file edit header inside diff: "└ path (+a -b)"
		if strings.HasPrefix(trim, "└ ") && len(diff) > 0 {
			diff = append(diff, DiffLine{Op: " ", Text: strings.TrimPrefix(trim, "└ ")})
			continue
		}
		// Color-only unified diff lines (+ / - colored green or red).
		if (strings.HasPrefix(trim, "+") || strings.HasPrefix(trim, "-")) && spanHasDiffColor(spans) {
			diff = append(diff, DiffLine{Op: trim[:1], Text: trim[1:]})
			continue
		}
		rest = append(rest, spans)
	}
	return rest, diff
}

func isDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return len(s) > 0
}

func spanHasDiffColor(spans []termlog.Span) bool {
	for _, s := range spans {
		if isRed(s.Fg) || isRed(s.Bg) || isGreen(s.Fg) || isGreen(s.Bg) {
			return true
		}
	}
	return false
}

func inferToolStatus(first *line, rows []*line, it Item, glyph rune, cardBg string) Status {
	bullet := first.first()
	if glyph == '✗' || glyph == '✘' || isRed(bullet.Fg) || isRed(cardBg) {
		return StatusError
	}
	if len(it.Output) > 0 {
		out0 := strings.TrimSpace(spansText(it.Output[0]))
		if strings.HasPrefix(out0, "Error") || strings.HasPrefix(out0, "error:") || strings.HasPrefix(out0, "FAILED") {
			return StatusError
		}
	}
	if glyph == '✓' || glyph == '✔' || isGreen(bullet.Fg) || isGreen(cardBg) {
		return StatusOK
	}
	lowVerb := strings.ToLower(it.Verb)
	if strings.HasSuffix(lowVerb, "ing") {
		return StatusRunning
	}
	if anyOnScreen(rows) {
		// On screen with "Running…" output or a call-parens tool whose bullet
		// is still muted/neutral (not yet colored green/red on completion).
		if len(it.Output) > 0 && strings.HasSuffix(strings.TrimSpace(spansText(it.Output[0])), "…") {
			return StatusRunning
		}
		if isMuted(bullet) && toolCallRE.MatchString(strings.TrimSpace(first.from(2))) {
			return StatusRunning
		}
	}
	return StatusOK
}
