package tuidoc

import (
	"strings"
	"testing"

	"github.com/ChrAlpha/tuidoc/internal/termlog"
)

// rows builds rows from texts, IDs from 1. A text may hold styled spans as
// "{fg=p1,bg=p2,a=1}text", as testdata's styled dumps write them; a span
// ends where the next "{" starts.
func rows(texts ...string) []termlog.Row {
	out := make([]termlog.Row, len(texts))
	for i, t := range texts {
		out[i] = termlog.Row{ID: termlog.RowID(i + 1), Epoch: 1, Spans: spansOf(t)}
	}
	return out
}

func spansOf(t string) []termlog.Span {
	var out []termlog.Span
	for t != "" {
		var s termlog.Span
		if strings.HasPrefix(t, "{") {
			style, rest, _ := strings.Cut(t[1:], "}")
			for _, kv := range strings.Split(style, ",") {
				k, v, _ := strings.Cut(kv, "=")
				switch k {
				case "fg":
					s.Fg = v
				case "bg":
					s.Bg = v
				case "a":
					s.A = uint16(atoi(v))
				}
			}
			t = rest
		}
		n := strings.Index(t, "{")
		if n < 0 {
			n = len(t)
		}
		s.T, t = t[:n], t[n:]
		out = append(out, s)
	}
	return out
}

func atoi(s string) int {
	n := 0
	for _, c := range s {
		n = n*10 + int(c-'0')
	}
	return n
}

// claudeTurn wraps rows after an echoed user message.
// on a terminal 120 columns wide.
func claudeTurn(body ...string) []termlog.Row {
	return rows(append([]string{"{fg=p246,bg=p237}❯ {fg=p231,bg=p237}go{bg=p237}" + strings.Repeat(" ", 116), ""}, body...)...)
}

func codexTurn(body ...string) []termlog.Row {
	return rows(append([]string{"{fg=p255,bg=p238,a=3}› {fg=p255,bg=p238}go{bg=p238}" + strings.Repeat(" ", 116), ""}, body...)...)
}

func items(t *testing.T, d Doc) []Item {
	t.Helper()
	if len(d.Turns) != 1 {
		t.Fatalf("%d turns, want 1: %s", len(d.Turns), outline(d))
	}
	return d.Turns[0].Items
}

func TestProseBlocks(t *testing.T) {
	for _, c := range []struct {
		name  string
		agent string
		rows  []termlog.Row
		want  string
	}{
		{"code without token colors", "claude-code", claudeTurn(
			"{fg=p231}●{} Build it:", "",
			"  cd tools && make", "  ./bin/run --flag=1", "",
			"  Then it runs."),
			"Build it:\n```\ncd tools && make\n./bin/run --flag=1\n```\nThen it runs.\n"},
		{"indented lines without token colors", "claude-code", claudeTurn(
			"{fg=p231}●{} The layout:", "",
			"  src", "    main.go", "    util.go"),
			"The layout:\n```\nsrc\n  main.go\n  util.go\n```\n"},
		{"lines that are not code", "claude-code", claudeTurn(
			"{fg=p231}●{} First line of a note.", "  Second line of it."),
			"First line of a note. Second line of it.\n"},
		{"a loose list", "claude-code", claudeTurn(
			"{fg=p231}●{} Items:", "", "  - one", "", "  - two", "", "  1. first", "", "  2. second"),
			"Items:\n- one\n- two\n1. first\n2. second\n"},
		{"wide characters join without a space", "claude-code", claudeTurn(
			"{fg=p231}●{} 第一行文字", "  第二行文字 and more"),
			"第一行文字第二行文字 and more\n"},
		{"a bare URL", "claude-code", claudeTurn(
			"{fg=p231}●{} See https://go.dev/doc/effective_go. Then {fg=p153}go vet{}."),
			"See [https://go.dev/doc/effective_go](https://go.dev/doc/effective_go). Then `go vet`.\n"},
		{"a bold paragraph of two rows is no heading", "claude-code", claudeTurn(
			"{fg=p231}●{} {a=1}Bold words", "  {a=1}going on"),
			"**Bold words going on**\n"},
		{"Codex keeps heading marks only in bold", "codex", codexTurn(
			"{a=2}• {fg=p216,a=1}## Plan", "", "  {fg=#cdd6f4}# a shell comment", "  {fg=#89b4fa}ls"),
			"## Plan\n```\n# a shell comment\nls\n```\n"},
		{"a Codex quote of two rows", "codex", codexTurn(
			"{a=2}• {}Note:", "{fg=p225}  > one", "{fg=p225}  > two"),
			"Note:\n> one two\n"},
		{"a box table that wraps a cell", "claude-code", claudeTurn(
			"{fg=p231}●{} Files:", "",
			"  ┌──────┬────────────┐",
			"  │ File │  Purpose   │",
			"  ├──────┼────────────┤",
			"  │ a.go │ Does one   │",
			"  │      │ thing      │",
			"  ├──────┼────────────┤",
			"  │ b.go │ Another    │",
			"  └──────┴────────────┘"),
			"Files:\n| File | Purpose |\n||l|\n| a.go | Does one thing |\n| b.go | Another |\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			its := items(t, Parse(c.agent, c.rows, nil, false))
			if len(its) != 1 || its[0].Kind != KindText {
				t.Fatalf("items %+v, want one text item", its)
			}
			var b strings.Builder
			for _, bl := range its[0].Blocks {
				writeBlock(&b, bl, "")
			}
			if b.String() != c.want {
				t.Errorf("got\n%s\nwant\n%s", b.String(), c.want)
			}
		})
	}
}

func TestTools(t *testing.T) {
	for _, c := range []struct {
		name   string
		agent  string
		sealed []termlog.Row
		screen bool
		want   string
	}{
		{"a failed Claude command", "claude-code", claudeTurn(
			"{fg=p211}●{} {a=1}Bash{}(false)", "{fg=p246}  ⎿  {fg=p211}Error: Exit code 1"), false,
			"[Bash] Ran false error\n| Error: Exit code 1\n"},
		{"a Claude command still running", "claude-code", claudeTurn(
			"{fg=p246}●{} {a=1}Bash{}(sleep 5)", "{fg=p246}  ⎿  {}Running…"), true,
			"[Bash] Ran sleep 5 running\n| Running…\n"},
		{"a Claude edit", "claude-code", claudeTurn(
			"{fg=p114}●{} {a=1}Update{}(README.md)",
			"{fg=p246}  ⎿  {}Updated README.md with 1 addition and 1 removal",
			"       1 {bg=p52}-# Scratch project",
			"       1 {bg=p22}+# Playground demo",
			"       2  A tiny project."), false,
			"[Edit] Update README.md ok\n| Updated README.md with 1 addition and 1 removal\n1-# Scratch project\n1+# Playground demo\n2 A tiny project.\n"},
		{"Claude's to-do list", "claude-code", claudeTurn(
			"{fg=p114}●{} {a=1}Update Todos", "{fg=p246}  ⎿  {}☐ Write the test", "     ☐ Run it"), false,
			"[Plan] Update Todos  ok\n| ☐ Write the test\n| ☐ Run it\n"},
		{"a Codex command on two lines", "codex", codexTurn(
			"{fg=p2,a=1}•{} {a=1}Ran{} {fg=#89b4fa}cd{fg=#cdd6f4} src", "{a=2}  │ {fg=#89b4fa}make", "{a=2}  └ ok"), false,
			"[Bash] Ran cd src\nmake ok\n| ok\n"},
		{"a failed Codex command", "codex", codexTurn(
			"{fg=p1,a=1}•{} {a=1}Ran{} {fg=#89b4fa}false", "{a=2}  └ (no output)"), false,
			"[Bash] Ran false error\n| (no output)\n"},
		{"Codex exploring several files", "codex", codexTurn(
			"{a=2}•{} {a=1}Explored", "{a=2}  └ {fg=p75}Read{} a.go, b.go", "    {fg=p75}Search{} TODO in src", "    {fg=p75}List{} ls -la"), false,
			"[Explore] Explored  ok\n- Read a.go, b.go ok\n- Search TODO in src ok\n- List ls -la ok\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			var d Doc
			if c.screen {
				d = Parse(c.agent, nil, c.sealed, false)
			} else {
				d = Parse(c.agent, c.sealed, nil, false)
			}
			if got := outline(d); !strings.HasSuffix(got, c.want) {
				t.Errorf("got\n%s\nwant it to end with\n%s", got, c.want)
			}
		})
	}
}

// Notices, and a row no rule knows in a bullet-mode session, which stays as a
// raw item; in a session without bullet entries, column-0 rows parse as prose.
func TestNoticesAndRawRows(t *testing.T) {
	d := Parse("claude-code", claudeTurn(
		"{fg=p231}●{} Working on it.", "",
		"{fg=p246}  ⎿  {}Interrupted · What should Claude do instead?", "",
		"※ recap: the build was fixed", "",
		"Something at column 0", "with a second row"), nil, false)
	want := "! warn Interrupted · What should Claude do instead?\n! info recap: the build was fixed\n~ Something at column 0\n~ with a second row\n"
	if got := outline(d); !strings.HasSuffix(got, want) {
		t.Errorf("got\n%s\nwant it to end with\n%s", got, want)
	}
	d = Parse("codex", codexTurn(
		"{a=2}• {}Half an answer", "",
		"■ Conversation interrupted - tell the model what to do differently."), nil, false)
	if got := outline(d); !strings.HasSuffix(got, "! warn Conversation interrupted - tell the model what to do differently.\n") {
		t.Errorf("got\n%s", got)
	}
}

// A user message the TUI wrapped joins with a space; one of several lines
// keeps them, and a pasted placeholder is reported.
func TestUserMessage(t *testing.T) {
	long := strings.Repeat("word ", 23) + "wrapped"
	sealed := rows(
		"{bg=p238}"+strings.Repeat(" ", 120),
		"{fg=p255,bg=p238,a=3}› {fg=p255,bg=p238}"+long[:len(long)-8]+"{bg=p238}"+strings.Repeat(" ", 120-2-len(long)+8),
		"{fg=p255,bg=p238}  wrapped and a [Pasted Content 1200 chars]{bg=p238}"+strings.Repeat(" ", 70),
		"{fg=p255,bg=p238}  next line{bg=p238}"+strings.Repeat(" ", 109),
		"{bg=p238}"+strings.Repeat(" ", 120),
	)
	d := Parse("codex", sealed, nil, false)
	u := items(t, d)
	_ = u
	got := d.Turns[0].User
	if got.Text != long+" and a [Pasted Content 1200 chars]\nnext line" || got.Collapsed != "[Pasted Content 1200 chars]" || d.Turns[0].ID != "t2" {
		t.Errorf("user %+v in turn %s", got, d.Turns[0].ID)
	}
}
