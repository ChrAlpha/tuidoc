package tuidoc

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/ChrAlpha/tuidoc/internal/termlog"
)

var update = flag.Bool("update", false, "rewrite testdata/*.doc.json")

// sessions are the recorded sessions of the corpus: the journal of a row
// log after the run ended (testdata/<name>.jsonl).
var sessions = []struct {
	name  string
	agent string
}{
	{"claude-scripted", "claude-code"}, // scripted model: Markdown, four tool rounds, 3 lines, CJK, a paste
	{"codex-scripted", "codex"},
	{"codex-real", "codex"}, // a real model; its later turns lost blank rows to the old replay rule
}

func marshal(t testing.TB, v any) []byte {
	t.Helper()
	b, err := json.MarshalIndent(v, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	return append(b, '\n')
}

// Each session's document matches its golden file, which -update rewrites
// for review by eye.
func TestGolden(t *testing.T) {
	for _, s := range sessions {
		t.Run(s.name, func(t *testing.T) {
			got := marshal(t, Parse(s.agent, journal(t, "testdata/"+s.name+".jsonl"), nil, false))
			path := "testdata/" + s.name + ".doc.json"
			if *update {
				if err := os.WriteFile(path, got, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, want) {
				t.Errorf("Parse differs from %s; rerun with -update and review the diff", path)
			}
		})
	}
}

// outline renders a document's turns as Markdown-like text: what these tests
// read.
func outline(d Doc) string {
	var b strings.Builder
	for _, tn := range d.Turns {
		if tn.User != nil {
			b.WriteString("> " + strings.ReplaceAll(tn.User.Text, "\n", " / ") + "\n")
		}
		for _, it := range tn.Items {
			switch it.Kind {
			case KindText:
				for _, bl := range it.Blocks {
					writeBlock(&b, bl, "")
				}
			case KindTool:
				b.WriteString("[" + it.Tool + "] " + it.Verb + " " + it.Target + " " + string(it.Status))
				if it.More != nil {
					b.WriteString(" +" + itoa(it.More.Lines))
				}
				b.WriteString("\n")
				for _, o := range it.Output {
					b.WriteString("| " + spansText(o) + "\n")
				}
				for _, s := range it.Steps {
					b.WriteString("- " + s.Verb + " " + s.Target + " " + string(s.Status) + "\n")
				}
				for _, dl := range it.Diff {
					b.WriteString(itoa(dl.N) + dl.Op + dl.Text + "\n")
				}
			case KindNotice:
				b.WriteString("! " + string(it.Level) + " " + it.Text + "\n")
			case KindRaw:
				for _, r := range it.Rows {
					b.WriteString("~ " + spansText(r.Spans) + "\n")
				}
			}
		}
		if tn.Footer != nil {
			b.WriteString("= " + tn.Footer.Text + " (" + tn.Footer.Duration + ")\n")
		}
	}
	return b.String()
}

func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }

func writeBlock(b *strings.Builder, bl Block, ind string) {
	switch bl.T {
	case BlockParagraph:
		b.WriteString(ind + inlineText(bl.C) + "\n")
	case BlockHeading:
		b.WriteString(ind + strings.Repeat("#", bl.Level) + " " + inlineText(bl.C) + "\n")
	case BlockList, BlockOrdered:
		for k, item := range bl.Items {
			m := "- "
			if bl.T == BlockOrdered {
				m = itoa(bl.Start+k) + ". "
			}
			for j, sub := range item {
				if j == 0 && sub.T == BlockParagraph {
					b.WriteString(ind + m + inlineText(sub.C) + "\n")
					continue
				}
				writeBlock(b, sub, ind+"  ")
			}
		}
	case BlockCode:
		b.WriteString(ind + "```\n")
		for _, l := range bl.Lines {
			b.WriteString(ind + spansText(l) + "\n")
		}
		b.WriteString(ind + "```\n")
	case BlockQuote:
		for _, sub := range bl.Blocks {
			writeBlock(b, sub, ind+"> ")
		}
	case BlockTable:
		row := func(cells [][]Inline) string {
			var parts []string
			for _, c := range cells {
				parts = append(parts, inlineText(c))
			}
			return ind + "| " + strings.Join(parts, " | ") + " |\n"
		}
		b.WriteString(row(bl.Head))
		b.WriteString(ind + "|" + strings.Join(bl.Align, "|") + "|\n")
		for _, r := range bl.Rows {
			b.WriteString(row(r))
		}
	case BlockRule:
		b.WriteString(ind + "---\n")
	}
}

func inlineText(c []Inline) string {
	var b strings.Builder
	for _, x := range c {
		switch x.T {
		case InlineStrong:
			b.WriteString("**" + x.V + "**")
		case InlineEm:
			b.WriteString("*" + x.V + "*")
		case InlineCode:
			b.WriteString("`" + x.V + "`")
		case InlineLink:
			b.WriteString("[" + x.V + "](" + x.Href + ")")
		default:
			b.WriteString(x.V)
		}
	}
	return b.String()
}

// The Markdown showcase comes back as the blocks the answer was written in,
// in both agents' renderings; only what the screen does not show is lost
// (Claude's heading levels past 2, the link text Claude prints plain).
func TestShowcase(t *testing.T) {
	common := `This answer exercises every Markdown form an agent writes. The paragraph you are reading is deliberately long, so that it wraps across several terminal rows at 120 columns and a parser has to join those rows back into one paragraph without losing or doubling a single word of it.
## Inline styles
%LINK%
## Lists
- First item
- Second item with a longer sentence that keeps going until it is long enough to wrap onto a second row of the terminal output
  - Nested item one
  - Nested item two
- Third item
1. Prepare the branch
2. Run the tests
3. Open the pull request
> A quoted note: release only from main.
## Code
¶¶¶
func add(a, b int) int {
%TAB%return a + b // the sum
}
¶¶¶
¶¶¶
git switch -c release/1.2
go test ./... && echo "ok"
¶¶¶
¶¶¶
{"name": "demo", "version": "1.2.0", "private": true}
¶¶¶
## Table
| Step | Owner | Status |
|l|c|r|
| Build | CI | done |
| Review | Alice | pending |
| Release | Bob | blocked |
---
%H3% 中文段落
这是一段中文内容，用来检查宽字符的换行与拼接是否正确，以及 **加粗**、¶代码¶ 在中文里的表现。
That is all for the checklist.
`
	for _, c := range []struct {
		name, link, tab, h3 string
	}{
		{"claude-scripted", "Text can be **bold**, *italic*, `inline code`, or a link to the docs ([https://example.com/docs](https://example.com/docs)). Mixed **bold with** `code` **inside** also happens.", "        ", "##"},
		{"codex-scripted", "Text can be **bold**, *italic*, `inline code`, or a [link to the docs](https://example.com/docs). Mixed **bold with** `code` **inside** also happens.", "", "###"},
	} {
		agent := "claude-code"
		if strings.HasPrefix(c.name, "codex") {
			agent = "codex"
		}
		d := Parse(agent, journal(t, "testdata/"+c.name+".jsonl"), nil, false)
		if len(d.Turns) != 5 || d.Turns[0].Items[0].Kind != KindText {
			t.Fatalf("%s: %d turns, want 5 with the showcase first", c.name, len(d.Turns))
		}
		var b strings.Builder
		for _, bl := range d.Turns[0].Items[0].Blocks[1:] {
			writeBlock(&b, bl, "")
		}
		want := strings.NewReplacer("¶", "`", "%LINK%", c.link, "%TAB%", c.tab, "%H3%", c.h3).Replace(common)
		if got := b.String(); got != want {
			t.Errorf("%s showcase:\n%s\nwant:\n%s", c.name, got, want)
		}
		if h := d.Turns[0].Items[0].Blocks[0]; h.T != BlockHeading || h.Level != 1 || inlineText(h.C) != "Release checklist" {
			t.Errorf("%s: first block %+v, want the level 1 heading", c.name, h)
		}
	}
}

// Turns, users, tools, footers and the header of each session, as the
// screen showed them.
func TestTurns(t *testing.T) {
	want := map[string]string{
		"claude-scripted": `> Run the tool checks [[bench:tools]]
Let me list the files first.
[List] Listed 1 directory  ok +0
Now I will read a file that does not exist.
[Read] Read 1 file · 1 failed  error +0
Next, a command with long output.
[Bash] Ran seq -f 'line %03g of the long output' 1 120 ok +117
| line 001 of the long output
| line 002 of the long output
| line 003 of the long output
The listing worked, the missing file failed as expected, and the long command printed **120 lines**.
= Cogitated for 1s · done 2:47 PM (1s)
> Line one of a longer request / Line two with more detail / Line three closes it [[bench:short]]
Got it: I read all of your lines.
= Sautéed for 0s · done 2:47 PM (0s)
`,
		"codex-scripted": `> Run the tool checks [[bench:tools]]
Let me list the files first.
[Explore] Explored  ok
- List ls -la ok
Now I will read a file that does not exist.
[Explore] Explored  error
- Read missing-file.txt error
Next, a command with long output.
[Bash] Ran seq -f 'line %03g of the long output' 1 120 ok +117
| line 001 of the long output
| line 002 of the long output
| line 003 of the long output
The listing worked, the missing file failed as expected, and the long command printed **120 lines**.
= Worked for 1s • 14:50 (1s)
> Line one of a longer request / Line two with more detail / Line three closes it [[bench:short]]
Got it: I read all of your lines.
= Worked for <1s • 14:50 (<1s)
`,
		"codex-real": `> Create hello.go with a main function that prints hello, then run it with go run.
I’ll add ` + "`hello.go`" + ` in the project root and run it with ` + "`go run`" + `.
[Write] Added hello.go ok
1+package main
2+
3+import "fmt"
4+
5+func main() {
6+    fmt.Println("hello")
7+}
[Bash] Ran go run hello.go ok
| hello
Created ` + "`hello.go`" + `. ` + "`go run hello.go`" + ` printed ` + "`hello`" + ` and exited successfully.
= Worked for 7s • 14:48 (7s)
> Change the README title to 'Playground demo' and show me what changed.
I’ll update the README heading and inspect the diff so I can show the exact change.
[Bash] Ran pwd && sed -n '1,40p' README.md && git diff -- README.md ok +1
| /home/demo/projects/tuidoc-playground/real-model-session/codex-playground
| # Scratch project
[Edit] Edited README.md ok
1-# Scratch project
1+# Playground demo
2 
[Bash] Ran git diff -- README.md ok
| (no output)
`,
	}
	headers := map[string]Header{
		"claude-scripted": {Product: "Claude Code", Version: "2.1.340", Model: "Opus 5.5", Cwd: "/home/demo/projects/tuidoc-playground/scripted-sessions/work", Notes: []string{"API Usage Billing"}},
		"codex-scripted": {Product: "OpenAI Codex", Version: "0.175.0", Model: "GPT-6.2-Sol default", Cwd: "/home/demo/projects/tuidoc-playground/scripted-sessions/work",
			Notes: []string{"permissions: YOLO mode", "Tip: Maximize usage with GPT-6.1 Sol. Try it on complex work for near-Astra performance at a lower cost."}},
	}
	for _, s := range sessions {
		d := Parse(s.agent, journal(t, "testdata/"+s.name+".jsonl"), nil, false)
		got := outline(d)
		if !strings.Contains(got, want[s.name]) {
			t.Errorf("%s: outline lacks\n%s\ngot:\n%s", s.name, want[s.name], got)
		}
		for _, bad := range []string{"────", "bypass permissions", "Ask Codex to do anything", "for shortcuts", "~ "} {
			if strings.Contains(got, bad) {
				t.Errorf("%s: outline holds chrome or raw rows (%q):\n%s", s.name, bad, got)
			}
		}
		if h, ok := headers[s.name]; ok && (d.Header == nil || !slicesEqualHeader(*d.Header, h)) {
			t.Errorf("%s: header %+v, want %+v", s.name, d.Header, h)
		}
		if d.Live != nil {
			t.Errorf("%s: live %+v for a log with no screen", s.name, d.Live)
		}
		users := 0
		for _, tn := range d.Turns {
			if tn.User != nil {
				users++
			}
			if tn.Live {
				t.Errorf("%s: turn %s is live", s.name, tn.ID)
			}
		}
		if users != 5 {
			t.Errorf("%s: %d user messages, want 5", s.name, users)
		}
	}
}

func slicesEqualHeader(a, b Header) bool {
	return a.Product == b.Product && a.Version == b.Version && a.Model == b.Model && a.Cwd == b.Cwd && slices.Equal(a.Notes, b.Notes)
}

// chrome holds texts that only the composer, its status rows and spinners
// show.
var chrome = []string{"────", "bypass permissions", "esc to interrupt", "Ask Codex to do anything", "for shortcuts", "Seasoning", "Working (", "/effort"}

// A turn in progress: the spinner is the status line, the answer streams
// into a live text item, the composer's draft is read, and no chrome is an
// item.
func TestLive(t *testing.T) {
	for _, c := range []struct {
		name   string
		agent  string
		status string
	}{
		{"claude-live", "claude-code", "Seasoning… (0s · ↓ 3 tokens)"},
		{"codex-live", "codex", "Working (0s • esc to interrupt)"},
	} {
		t.Run(c.name, func(t *testing.T) {
			sawStatus, sawPartial, sawWord, sawDraft := false, false, false, false
			for i, f := range readCapture(t, "testdata/"+c.name+".sse").frames() {
				d := Parse(c.agent, f.sealed, f.screen, f.alt)
				if d.Live == nil {
					t.Fatalf("frame %d: no live parts on a live screen", i)
				}
				for _, tn := range d.Turns {
					b := string(marshal(t, tn.Items))
					for _, s := range chrome {
						if strings.Contains(b, s) {
							t.Errorf("frame %d: an item holds chrome %q: %s", i, s, b)
						}
					}
				}
				sawStatus = sawStatus || d.Live.Status == c.status
				sawDraft = sawDraft || d.Live.Draft == "Walk me through it slowly [[bench:slow]]"
				if n := len(d.Turns); n > 0 && d.Turns[n-1].Live && d.Turns[n-1].Footer == nil {
					last := d.Turns[n-1]
					if k := len(last.Items); k > 0 && last.Items[k-1].Kind == KindText {
						sawPartial = true
						bl := last.Items[k-1].Blocks
						text := inlineText(bl[len(bl)-1].C)
						full := "a sentence that streams slowly so the screen shows a turn in progress."
						_, part, _ := strings.Cut(text, ": ")
						sawWord = sawWord || (part != full && strings.HasPrefix(full, part))
					}
				}
			}
			if !sawStatus || !sawPartial {
				t.Errorf("status %q seen: %v; a partial answer seen: %v", c.status, sawStatus, sawPartial)
			}
			// Codex prints a line as it streams; Claude only whole lines.
			if c.agent == "codex" && !sawWord {
				t.Error("no frame showed a line cut short")
			}
			if c.agent == "claude-code" && !sawDraft {
				t.Error("the draft the GUI typed was never read")
			}
		})
	}
}

// A dialog on the screen, here Codex's folder trust prompt, is the live
// dialog, not a turn.
func TestDialog(t *testing.T) {
	fs := readCapture(t, "testdata/codex-dialog.sse").frames()
	f := fs[len(fs)-1]
	d := Parse("codex", f.sealed, f.screen, f.alt)
	if len(d.Turns) != 0 || d.Live == nil {
		t.Fatalf("turns %+v, live %+v; want only a live dialog", d.Turns, d.Live)
	}
	var texts []string
	for _, r := range d.Live.Dialog {
		texts = append(texts, strings.TrimSpace(spansText(r.Spans)))
	}
	if len(texts) != 11 || texts[0] != "Folder access" || texts[7] != "› 1. Trust and continue" || texts[10] != "enter continue · esc back · ^c quit" {
		t.Errorf("dialog rows %q", texts)
	}

	alt := Parse("codex", nil, f.screen, true)
	if alt.Live == nil || !alt.Live.Alt || len(alt.Live.Dialog) != 11 || len(alt.Turns) != 0 {
		t.Errorf("alternate screen: %+v, want its rows as the dialog", alt.Live)
	}
	if Parse("codex", f.sealed, nil, false).Live != nil {
		t.Error("an empty screen has live parts")
	}
}

// A tracker fed a log's ops holds the document Parse makes of the same rows,
// and its updates bring a reader's copy to that document.
func TestTrackerMatchesParse(t *testing.T) {
	check := func(t *testing.T, agent string, snap termlog.Snapshot, ops []termlog.Op) {
		tr := NewTracker(agent, snap.Sealed, snap)
		reader := tr.Doc()
		c := capture{snap: snap, ops: ops}
		fs := c.frames()
		for i, op := range ops {
			u, changed := tr.Apply(op)
			f := fs[i+1]
			want := marshal(t, Parse(agent, f.sealed, f.screen, f.alt))
			if got := marshal(t, tr.Doc()); !bytes.Equal(got, want) {
				t.Fatalf("op %d: tracker\n%s\nParse\n%s", i, got, want)
			}
			if changed {
				reader = applyUpdate(reader, u)
			}
			if got := marshal(t, reader); !bytes.Equal(got, want) {
				t.Fatalf("op %d: the reader's copy\n%s\nwant\n%s", i, got, want)
			}
		}
	}
	for _, name := range []string{"claude-live", "codex-live", "codex-dialog"} {
		agent := "codex"
		if strings.HasPrefix(name, "claude") {
			agent = "claude-code"
		}
		t.Run(name, func(t *testing.T) {
			c := readCapture(t, "testdata/"+name+".sse")
			check(t, agent, c.snap, c.ops)
		})
	}
	// The recorded sessions, their rows sealed a few at a time under a
	// screen of the next ones.
	for _, s := range sessions {
		t.Run(s.name, func(t *testing.T) {
			rows := journal(t, "testdata/"+s.name+".jsonl")
			const screen = 12
			var ops []termlog.Op
			for i := 0; i < len(rows); i += 5 {
				op := termlog.Op{Type: "frame", Seal: rows[i:min(i+5, len(rows))]}
				for _, r := range rows[min(i+5, len(rows)):min(i+5+screen, len(rows))] {
					op.Screen = append(op.Screen, r.ID)
					op.Rows = append(op.Rows, r)
				}
				ops = append(ops, op)
			}
			check(t, s.agent, termlog.Snapshot{Screen: rows[:min(screen, len(rows))]}, ops)
		})
	}
}

// Live parts are null exactly while no run is attached: a run's start has
// them before its first frame, its end's empty frame takes them away.
func TestTrackerLive(t *testing.T) {
	tr := NewTracker("claude-code", nil, termlog.Snapshot{Live: true})
	if tr.Doc().Live == nil {
		t.Fatal("a run attached before its first frame has no live parts")
	}
	if u, ok := tr.Apply(termlog.Op{Type: "frame"}); !ok || u.Live != nil || tr.Doc().Live != nil {
		t.Fatalf("after the end's frame: update %+v (%v), want live parts gone", u, ok)
	}
	if _, ok := tr.Apply(termlog.Op{Type: "epoch", Epoch: &termlog.Epoch{N: 2, Origin: termlog.OriginGUI}}); ok {
		t.Error("an input's epoch changed the document")
	}
	if u, ok := tr.Apply(termlog.Op{Type: "epoch", Epoch: &termlog.Epoch{N: 3, Origin: termlog.OriginResume}}); !ok || u.Live == nil {
		t.Errorf("a resume: update %+v (%v), want live parts", u, ok)
	}
}

// applyUpdate is what a reader does with an update.
func applyUpdate(d Doc, u Update) Doc {
	byID := map[string]Turn{}
	for _, tn := range d.Turns {
		byID[tn.ID] = tn
	}
	for _, tn := range u.Turns {
		byID[tn.ID] = tn
	}
	out := Doc{Agent: d.Agent, Header: d.Header, Turns: []Turn{}, Live: u.Live}
	if u.Header != nil {
		out.Header = u.Header
	}
	for _, id := range u.Order {
		out.Turns = append(out.Turns, byID[id])
	}
	return out
}
