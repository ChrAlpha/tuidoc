package tuidoc

import (
	"reflect"
	"strings"
	"testing"

	"github.com/ChrAlpha/tuidoc/internal/termlog"
)

func TestUniversalMultiAgentLayouts(t *testing.T) {
	t.Run("pi-style shaded user card, tinted tool cards, col-0 prose and braille spinner", func(t *testing.T) {
		sealed := rows(
			"{bg=#2a2d3a}Explain main.go and run tests"+strings.Repeat(" ", 91),
			"",
			"{bg=#1e2b24}{a=1}$ go test ./...{bg=#1e2b24}"+strings.Repeat(" ", 103),
			"{bg=#1e2b24}ok  example.com/app 0.02s{bg=#1e2b24}"+strings.Repeat(" ", 95),
			"{bg=#1e2b24}... (42 more lines, ctrl+o to expand){bg=#1e2b24}"+strings.Repeat(" ", 82),
			"",
			"{a=1}## Summary",
			"",
			"The test suite in {bg=#313244}main.go{} passed.",
			"",
			"```go",
			"func main() ()",
			"",
			"    println(\"ok\")",
			"return",
			"```",
			"",
			"| File | Role |",
			"| :--- | ---: |",
			"| main.go | Entry |",
			"",
			"{bg=#3a1e22}{a=1}edit README.md{bg=#3a1e22}"+strings.Repeat(" ", 106),
			"{bg=#3a1e22}@@ -1,2 +1,2 @@{bg=#3a1e22}"+strings.Repeat(" ", 105),
			"{bg=#3a1e22}{fg=#f38ba8}-old title{bg=#3a1e22}"+strings.Repeat(" ", 110),
			"{bg=#3a1e22}{fg=#a6e3a1}+new title{bg=#3a1e22}"+strings.Repeat(" ", 110),
		)
		screen := rows(
			"⠋ Working on next step...",
			strings.Repeat("─", 120),
			"{a=2}Type a message...",
			strings.Repeat("─", 120),
			"{a=2}deepseek-flash · ~/repo · 12% context",
		)
		d, prof := ParseWithProfile(sealed, screen, false)
		if prof.UserBg != "#2a2d3a" || prof.BulletMode {
			t.Fatalf("profile %+v, want UserBg=#2a2d3a BulletMode=false", prof)
		}
		if d.Live == nil || d.Live.Status != "Working on next step..." || d.Live.Draft != "" {
			t.Fatalf("live %+v", d.Live)
		}
		if len(d.Turns) != 1 || d.Turns[0].User == nil || d.Turns[0].User.Text != "Explain main.go and run tests" {
			t.Fatalf("turns %+v", d.Turns)
		}
		got := outline(d)
		for _, want := range []string{
			"[Bash] Ran go test ./... ok +42",
			"| ok  example.com/app 0.02s",
			"## Summary",
			"The test suite in `main.go` passed.",
			"func main() ()",
			"| File | Role |",
			"|l|r|",
			"[Edit] edit README.md error",
			"0-old title",
			"0+new title",
		} {
			if !strings.Contains(got, want) {
				t.Errorf("outline missing %q:\n%s", want, got)
			}
		}
	})

	t.Run("goose-style bare prompt and labeled divider tool", func(t *testing.T) {
		sealed := rows(
			"╭──────────────────────────────────────────╮",
			"│ goose v1.4.0                             │",
			"│ directory: /home/dev/app                 │",
			"╰──────────────────────────────────────────╯",
			"",
			"( O)> Check git status",
			"",
			"─── shell | developer ───",
			"command: git status -s",
			"",
			"M main.go",
			"",
			"Working tree has one modified file.",
			"",
			"( O)> Thanks!",
			"",
			"You are welcome.",
		)
		screen := rows(
			"( O)> ",
		)
		d, prof := ParseWithProfile(sealed, screen, false)
		if prof.PromptGlyph != "( O)>" {
			t.Fatalf("profile %+v, want PromptGlyph=( O)>", prof)
		}
		if d.Header == nil || d.Header.Version != "1.4.0" || d.Header.Cwd != "/home/dev/app" {
			t.Fatalf("header %+v", d.Header)
		}
		if len(d.Turns) != 2 {
			t.Fatalf("got %d turns, want 2:\n%s", len(d.Turns), outline(d))
		}
		got := outline(d)
		for _, want := range []string{
			"> Check git status",
			"[Bash] shell git status -s ok",
			"| M main.go",
			"Working tree has one modified file.",
			"> Thanks!",
			"You are welcome.",
		} {
			if !strings.Contains(got, want) {
				t.Errorf("outline missing %q:\n%s", want, got)
			}
		}
	})

	t.Run("opencode-style alt-screen split-pane and virtual viewport scroll stitching", func(t *testing.T) {
		mkAltFrame := func(body []string) []termlog.Row {
			const leftW = 86
			const rightW = 33
			var out []termlog.Row
			addRow := func(id int, leftSpec, rightSpec string) {
				lSpans := spansOf(leftSpec)
				rSpans := spansOf(rightSpec)
				lw := width(spansText(lSpans))
				if lw < leftW {
					lSpans = append(lSpans, termlog.Span{T: strings.Repeat(" ", leftW-lw)})
				}
				rw := width(spansText(rSpans))
				if rw < rightW {
					rSpans = append(rSpans, termlog.Span{T: strings.Repeat(" ", rightW-rw)})
				}
				spans := append(lSpans, termlog.Span{T: "│"})
				spans = append(spans, rSpans...)
				out = append(out, termlog.Row{ID: termlog.RowID(id), Epoch: 1, Spans: spans})
			}
			// Row 0: pinned top header bar
			addRow(1, "{bg=#1e1e2e} Session: refactor", "{bg=#1e1e2e} Files")
			// Rows 1..12: scrollable conversation pane (12 rows)
			for i := range 12 {
				line := ""
				if i < len(body) {
					line = body[i]
				}
				side := ""
				if i == 0 {
					side = " main.go"
				}
				addRow(i+2, line, side)
			}
			// Rows 13..16: bottom boxed composer + status bar
			addRow(14, "╭"+strings.Repeat("─", leftW-2)+"╮", "")
			addRow(15, "│ {a=2}Ask anything..."+strings.Repeat(" ", leftW-18)+"│", "")
			addRow(16, "╰"+strings.Repeat("─", leftW-2)+"╯", "")
			addRow(17, "{a=2}ctrl+p commands · esc interrupt", "")
			return out
		}

		var vp Viewport
		vp.Push(mkAltFrame([]string{
			"{fg=#89b4fa}┃ {}Fix the parser",
			"",
			"{fg=#a6e3a1}→ {}Read internal/parser.go",
			"  line 1",
			"  line 2",
			"",
			"Here is the first paragraph.",
			"Second line of paragraph.",
			"",
			"Third line stays visible.",
			"Fourth line stays visible.",
			"Fifth line stays visible.",
		}))
		// Scroll up by 4 rows in frame 2.
		vp.Push(mkAltFrame([]string{
			"  line 2",
			"",
			"Here is the first paragraph.",
			"Second line of paragraph.",
			"",
			"Third line stays visible.",
			"Fourth line stays visible.",
			"Fifth line stays visible.",
			"",
			"{fg=#89b4fa}┃ {}Now run tests",
			"",
			"All tests pass.",
		}))

		if !vp.Active(false) {
			t.Fatal("expected Viewport to be active on full-screen alt TUI")
		}
		vSealed, vScreen := vp.State()
		if len(vSealed) != 4 {
			t.Fatalf("virtually sealed %d rows, want 4", len(vSealed))
		}
		d := ParseUniversal(vSealed, vScreen, false)
		got := outline(d)
		if len(d.Turns) != 2 {
			t.Fatalf("got %d turns, want 2:\n%s", len(d.Turns), got)
		}
		for _, want := range []string{
			"> Fix the parser",
			"[Read] Read internal/parser.go ok",
			"Here is the first paragraph. Second line of paragraph.",
			"> Now run tests",
			"All tests pass.",
		} {
			if !strings.Contains(got, want) {
				t.Errorf("outline missing %q:\n%s", want, got)
			}
		}
		// Sidebar content must never leak into the document.
		if strings.Contains(got, "main.go") || strings.Contains(got, "Files") {
			t.Errorf("sidebar leaked into document:\n%s", got)
		}
	})

	t.Run("nested ordered lists and multi-paragraph blockquotes", func(t *testing.T) {
		sealed := rows(
			"{fg=p246,bg=p237}❯ {fg=p231,bg=p237}show structure{bg=p237}"+strings.Repeat(" ", 104),
			"",
			"{fg=p231}●{} 3. Third item",
			"    1. Nested one",
			"    2. Nested two",
			"  4. Fourth item",
			"",
			"  {a=2}▎ {a=4}First quote paragraph.",
			"  {a=2}▎",
			"  {a=2}▎ {a=4}Second quote paragraph.",
		)
		d := ParseUniversal(sealed, nil, false)
		got := outline(d)
		want := "> show structure\n3. Third item\n  1. Nested one\n  2. Nested two\n4. Fourth item\n> First quote paragraph.\n> Second quote paragraph.\n"
		if got != want {
			t.Errorf("got:\n%s\nwant:\n%s", got, want)
		}
	})

	t.Run("full-canvas rgb normalization, elevated cards, bottom cap and centered startup draft", func(t *testing.T) {
		pad := func(s string) string {
			w := width(spansText(spansOf(s)))
			if w < 120 {
				return s + "{fg=#ffffff,bg=#0a0a0a}" + strings.Repeat(" ", 120-w)
			}
			return s
		}
		// Active conversation screen on an #0a0a0a full-screen canvas.
		convScreen := rows(
			pad("{fg=#ffffff,bg=#0a0a0a}"),
			pad("{fg=#ffffff,bg=#0a0a0a}  {fg=#5c9cf5,bg=#0a0a0a}┃{fg=#ffffff,bg=#141414}"+strings.Repeat(" ", 115)),
			pad("{fg=#ffffff,bg=#0a0a0a}  {fg=#5c9cf5,bg=#0a0a0a}┃{fg=#ffffff,bg=#141414}  {fg=#eeeeee,bg=#141414}Inspect probe.txt{fg=#ffffff,bg=#141414}"+strings.Repeat(" ", 96)),
			pad("{fg=#ffffff,bg=#0a0a0a}  {fg=#5c9cf5,bg=#0a0a0a}┃{fg=#ffffff,bg=#141414}"+strings.Repeat(" ", 115)),
			pad("{fg=#ffffff,bg=#0a0a0a}"),
			pad("{fg=#ffffff,bg=#0a0a0a}     {fg=#eeeeee,bg=#0a0a0a}I will inspect the scratch file."),
			pad("{fg=#ffffff,bg=#0a0a0a}"),
			pad("{fg=#ffffff,bg=#0a0a0a}     {fg=#808080,bg=#0a0a0a}+ 2 thoughts, 1 read"),
			pad("{fg=#ffffff,bg=#0a0a0a}"),
			pad("{fg=#ffffff,bg=#0a0a0a}  {fg=#0a0a0a,bg=#141414}┃{fg=#ffffff,bg=#141414}"+strings.Repeat(" ", 115)),
			pad("{fg=#ffffff,bg=#0a0a0a}  {fg=#0a0a0a,bg=#141414}┃{fg=#ffffff,bg=#141414}  {fg=#eeeeee,bg=#141414}$ cat probe.txt{fg=#ffffff,bg=#141414}"+strings.Repeat(" ", 98)),
			pad("{fg=#ffffff,bg=#0a0a0a}  {fg=#0a0a0a,bg=#141414}┃{fg=#ffffff,bg=#141414}"+strings.Repeat(" ", 115)),
			pad("{fg=#ffffff,bg=#0a0a0a}  {fg=#0a0a0a,bg=#141414}┃{fg=#ffffff,bg=#141414}  {fg=#eeeeee,bg=#141414}tool-proof-42{fg=#ffffff,bg=#141414}"+strings.Repeat(" ", 100)),
			pad("{fg=#ffffff,bg=#0a0a0a}  {fg=#0a0a0a,bg=#141414}┃{fg=#ffffff,bg=#141414}"+strings.Repeat(" ", 115)),
			pad("{fg=#ffffff,bg=#0a0a0a}"),
			pad("{fg=#ffffff,bg=#0a0a0a}     {fg=#9d7cd8,bg=#0a0a0a,a=9}Probe Heading"),
			pad("{fg=#ffffff,bg=#0a0a0a}"),
			pad("{fg=#ffffff,bg=#0a0a0a}     {fg=#eeeeee,bg=#0a0a0a}Result with {fg=#7fd88f,bg=#0a0a0a}inline_code{fg=#eeeeee,bg=#0a0a0a} and more text."),
			pad("{fg=#ffffff,bg=#0a0a0a}"),
			pad("{fg=#ffffff,bg=#0a0a0a}     {fg=#eeeeee,bg=#0a0a0a}Final probe sentence."),
			pad("{fg=#ffffff,bg=#0a0a0a}"),
			pad("{fg=#ffffff,bg=#0a0a0a}     {fg=#5c9cf5,bg=#0a0a0a}▣  {fg=#eeeeee,bg=#0a0a0a}Build{fg=#808080,bg=#0a0a0a} · Probe Model · 1.3s"),
			pad("{fg=#ffffff,bg=#0a0a0a}"),
			pad("{fg=#ffffff,bg=#0a0a0a}  {fg=#5c9cf5,bg=#0a0a0a}┃{fg=#ffffff,bg=#1e1e1e}"+strings.Repeat(" ", 115)),
			pad("{fg=#ffffff,bg=#0a0a0a}  {fg=#5c9cf5,bg=#0a0a0a}┃{fg=#ffffff,bg=#1e1e1e}  {fg=#5c9cf5,bg=#1e1e1e}Build{fg=#ffffff,bg=#1e1e1e} {fg=#808080,bg=#1e1e1e}auto · Probe Model bench{fg=#ffffff,bg=#1e1e1e}"+strings.Repeat(" ", 83)),
			pad("{fg=#ffffff,bg=#0a0a0a}  {fg=#5c9cf5,bg=#0a0a0a}╹{fg=#1e1e1e,bg=#0a0a0a}"+strings.Repeat("▀", 115)),
			pad("{fg=#ffffff,bg=#0a0a0a}  {fg=#808080,bg=#0a0a0a}/tmp/work   ctrl+p commands"),
		)
		d, prof := ParseWithProfile(nil, convScreen, true)
		if prof.CanvasBg != "#0a0a0a" || prof.UserBg != "#141414" || prof.ComposerBg != "#1e1e1e" {
			t.Fatalf("unexpected profile: %+v", prof)
		}
		if d.Live == nil || len(d.Live.Dialog) != 0 || d.Live.Draft != "" {
			t.Fatalf("unexpected live: %+v", d.Live)
		}
		got := outline(d)
		for _, want := range []string{
			"> Inspect probe.txt",
			"[Explore] 2 thoughts, 1 read  ok",
			"[Bash] Ran cat probe.txt ok",
			"| tool-proof-42",
			"# Probe Heading",
			"Result with `inline_code` and more text.",
			"Final probe sentence.",
			"= Build · Probe Model · 1.3s (1.3s)",
		} {
			if !strings.Contains(got, want) {
				t.Errorf("outline missing %q:\n%s", want, got)
			}
		}

		// Centered startup draft with pure block-art logo above and version below.
		startup := rows(
			pad("{fg=#ffffff,bg=#0a0a0a}"),
			pad("{fg=#ffffff,bg=#0a0a0a}                                        {fg=#808080,bg=#0a0a0a}█▀▀█ █▀▀█ █▀▀█ █▀▀▄"),
			pad("{fg=#ffffff,bg=#0a0a0a}                                        {fg=#808080,bg=#0a0a0a}▀▀▀▀ █▀▀▀ ▀▀▀▀ ▀▀▀▀"),
			pad("{fg=#ffffff,bg=#0a0a0a}"),
			pad("{fg=#ffffff,bg=#0a0a0a}                       {fg=#7699fe,bg=#0a0a0a}┃{fg=#ffffff,bg=#202020}"+strings.Repeat(" ", 74)),
			pad("{fg=#ffffff,bg=#0a0a0a}                       {fg=#7699fe,bg=#0a0a0a}┃{fg=#ffffff,bg=#202020}  draft_probe_unsubmitted"+strings.Repeat(" ", 49)),
			pad("{fg=#ffffff,bg=#0a0a0a}                       {fg=#7699fe,bg=#0a0a0a}┃{fg=#ffffff,bg=#202020}  Build auto · Probe Model bench"+strings.Repeat(" ", 42)),
			pad("{fg=#ffffff,bg=#0a0a0a}                       {fg=#7699fe,bg=#0a0a0a}╹{fg=#202020,bg=#0a0a0a}"+strings.Repeat("▀", 74)),
			pad("{fg=#ffffff,bg=#0a0a0a}                       {fg=#808080,bg=#0a0a0a}/tmp/work  ctrl+p commands"),
			pad("{fg=#ffffff,bg=#0a0a0a}"),
			pad("{fg=#ffffff,bg=#0a0a0a}"),
			pad("{fg=#ffffff,bg=#0a0a0a}                                                                                                      {fg=#808080,bg=#0a0a0a}2.4.3"),
		)
		ds := ParseUniversal(nil, startup, true)
		if len(ds.Turns) != 0 || ds.Live == nil || ds.Live.Draft != "draft_probe_unsubmitted" || len(ds.Live.Dialog) != 0 {
			t.Fatalf("centered startup draft: turns=%d live=%+v", len(ds.Turns), ds.Live)
		}
	})

	t.Run("bordered output tool box, update notice, left-bar quote and right-aligned hint suppression", func(t *testing.T) {
		sealed := rows(
			"   {fg=#bc5ae4}████   v18.18.6",
			"",
			"   {a=4}Tip: Use /btw for side questions",
			"",
			"{bg=#0f1216} {fg=#e5e5e7,bg=#0f1216}Run the check"+strings.Repeat(" ", 106),
			"",
			"{fg=#6b7280}╭"+strings.Repeat("─", 50)+"╮",
			"{fg=#6b7280}│   {fg=#00ff88}cat probe.txt"+strings.Repeat(" ", 34)+"{fg=#6b7280}│",
			"{fg=#6b7280}├─── Output "+strings.Repeat("─", 39)+"┤",
			"{fg=#6b7280}│ {fg=#9ca3b0}probe-file-content-42"+strings.Repeat(" ", 28)+"{fg=#6b7280}│",
			"{fg=#6b7280}╰─── Wall: 0.04s · Timeout: 300s "+strings.Repeat("─", 18)+"╯",
			"",
			" {fg=#2a3038}▏ {fg=#9ca3b0,a=4}quoted result",
			"",
			"{fg=#ffb347}"+strings.Repeat("─", 60),
			" {fg=#ffb347,a=1}Update Available",
			" {fg=#9ca3b0}New version 19.5.1 is available. Run: {fg=#00b4ff}omp update",
			"{fg=#ffb347}"+strings.Repeat("─", 60),
		)
		screen := rows(
			"{bg=#0f1216} π > ◒ Opus 5.5 > work ▶─0.9%─────────┃──1M─",
			"{fg=#00b4ff}╰─ {fg=#e5e5e7}                                                  {fg=#00b4ff}⇧⇥ {fg=#6b7280,a=4}to change thinking effort",
		)
		d := ParseUniversal(sealed, screen, false)
		if d.Header == nil || d.Header.Version != "18.18.6" {
			t.Fatalf("header: %+v", d.Header)
		}
		if d.Live == nil || d.Live.Draft != "" || len(d.Live.Dialog) != 0 {
			t.Fatalf("live: %+v", d.Live)
		}
		got := outline(d)
		for _, want := range []string{
			"> Run the check",
			"[Bash] Ran cat probe.txt ok",
			"| probe-file-content-42",
			"> quoted result",
			"! info Update Available\nNew version 19.5.1 is available. Run: omp update",
		} {
			if !strings.Contains(got, want) {
				t.Errorf("outline missing %q:\n%s", want, got)
			}
		}
	})

	t.Run("context meter, p7 prose, literal markdown wrappers, indented tool glyph and timer footer", func(t *testing.T) {
		sealed := rows(
			"  {fg=p7}  __( O)>  {fg=p2}● {a=2}new session · anthropic {fg=p6}claude-opus-5-5",
			"  {fg=p7} \\____)    {a=2}20261212_1 · /tmp/work",
			"  {fg=p7}   L L     goose is ready",
			"  {fg=p2,a=2}╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌ 0% 0/1.0M",
			"> Inspect probe.txt",
			"",
			"{fg=p7}I will inspect the file.",
			"  {a=2}────────────────────",
			"  {a=2}▸ shell",
			"    {a=2}command: {fg=p2}cat probe.txt",
			"",
			"    {a=2}probe-file-content-42",
			"{fg=p4}#{fg=p7} {fg=p4}Probe Heading",
			"",
			"{fg=p7}A paragraph with {fg=p2}`inline_code`{fg=p7} and {fg=p3,a=1}**bold words**{fg=p7}.",
			"{a=2}  ⏱ 0.72s",
		)
		screen := rows(
			"  {fg=p2,a=2}╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌ 0% 2k/1.0M",
			"> {a=2}Enter to send · Ctrl+J newline",
		)
		d, prof := ParseWithProfile(sealed, screen, false)
		if prof.BodyFg != "p7" || prof.CodeFg != "p2" {
			t.Fatalf("unexpected profile: %+v", prof)
		}
		if d.Header == nil || d.Header.Product != "goose" || d.Header.Cwd != "/tmp/work" {
			t.Fatalf("header: %+v", d.Header)
		}
		got := outline(d)
		for _, want := range []string{
			"> Inspect probe.txt",
			"[Bash] shell cat probe.txt ok",
			"| probe-file-content-42",
			"# Probe Heading",
			"A paragraph with `inline_code` and **bold words**.",
			"= ⏱ 0.72s (0.72s)",
		} {
			if !strings.Contains(got, want) {
				t.Errorf("outline missing %q:\n%s", want, got)
			}
		}
		if strings.Contains(got, "0/1.0M") || strings.Contains(got, "2k/1.0M") {
			t.Errorf("meter leaked into outline:\n%s", got)
		}
	})

	t.Run("epoch fallback for unstyled user echoes, spinner rule, fenced dedent and slash-command cwd hygiene", func(t *testing.T) {
		mkEpochRows := func(specs ...struct {
			ep int
			t  string
		}) []termlog.Row {
			out := make([]termlog.Row, len(specs))
			for i, s := range specs {
				out[i] = termlog.Row{ID: termlog.RowID(i + 1), Epoch: s.ep, Spans: spansOf(s.t)}
			}
			return out
		}
		sealed := mkEpochRows(
			struct {
				ep int
				t  string
			}{1, " {fg=#e48a7a}▀▀█  {a=2}v1.8.0"},
			struct {
				ep int
				t  string
			}{1, " {fg=#4f8eb3}█▀ █ {a=2}escape interrupt · / commands · ! bash"},
			struct {
				ep int
				t  string
			}{1, ""},
			struct {
				ep int
				t  string
			}{2, " First plain user prompt."},
			struct {
				ep int
				t  string
			}{2, ""},
			struct {
				ep int
				t  string
			}{2, " {a=1}$ cat probe.txt"},
			struct {
				ep int
				t  string
			}{2, ""},
			struct {
				ep int
				t  string
			}{2, " {a=2}probe-file-content-42"},
			struct {
				ep int
				t  string
			}{2, ""},
			struct {
				ep int
				t  string
			}{2, " {a=2}Took 0.0s"},
			struct {
				ep int
				t  string
			}{2, ""},
			struct {
				ep int
				t  string
			}{2, " {a=2}```python"},
			struct {
				ep int
				t  string
			}{2, "   value = {fg=p5}42"},
			struct {
				ep int
				t  string
			}{2, " {a=2}```"},
			struct {
				ep int
				t  string
			}{2, ""},
			struct {
				ep int
				t  string
			}{3, " Second plain user prompt."},
			struct {
				ep int
				t  string
			}{3, ""},
			struct {
				ep int
				t  string
			}{3, " Follow-up answer."},
		)
		screen := []termlog.Row{
			{ID: 100, Epoch: 3, Spans: spansOf("{a=2}── ⠋ Working " + strings.Repeat("─", 40))},
			{ID: 101, Epoch: 3, Spans: spansOf("{a=32} ")},
			{ID: 102, Epoch: 3, Spans: spansOf("{a=2}" + strings.Repeat("─", 53))},
			{ID: 103, Epoch: 3, Spans: spansOf("{a=2}/tmp/work")},
		}
		d := ParseUniversal(sealed, screen, false)
		if d.Header == nil || d.Header.Version != "1.8.0" || d.Header.Model != "" || d.Header.Cwd != "" {
			t.Fatalf("unexpected header: %+v", d.Header)
		}
		if d.Live == nil || d.Live.Status != "Working" || d.Live.Draft != "" {
			t.Fatalf("unexpected live: %+v", d.Live)
		}
		if len(d.Turns) != 2 || d.Turns[0].User == nil || d.Turns[1].User == nil {
			t.Fatalf("expected 2 user turns, got:\n%s", outline(d))
		}
		got := outline(d)
		for _, want := range []string{
			"> First plain user prompt.",
			"[Bash] Ran cat probe.txt ok",
			"| probe-file-content-42",
			"```\nvalue = 42\n```",
			"> Second plain user prompt.",
			"Follow-up answer.",
		} {
			if !strings.Contains(got, want) {
				t.Errorf("outline missing %q:\n%s", want, got)
			}
		}
	})

	t.Run("primary banner plus alt-screen session with wrapped status, single-line printf and ordered list", func(t *testing.T) {
		sealed := rows(
			"  {fg=#63a8f8}>_ {a=1}OpenAI Codex{a=2} (v0.177.1)",
			"     {a=2}/tmp/work",
			"{a=2}  permissions: {fg=p5,a=1}YOLO mode",
		)
		screen := rows(
			"{fg=#eeeeee,bg=#444444}"+strings.Repeat(" ", 120),
			"{fg=#eeeeee,bg=#444444,a=3}› {fg=#eeeeee,bg=#444444}Give the summary"+strings.Repeat(" ", 102),
			"{fg=#eeeeee,bg=#444444}"+strings.Repeat(" ", 120),
			"",
			"{a=2}▸ Worked for <1s • 7:46 PM",
			"",
			"{a=2}• {fg=#fab387,a=1}## Follow-up",
			"",
			"  {fg=p12}1. Read {fg=#a6e3a1}probe.txt.",
			"  {fg=p12}2. Confirm tool-proof-42.",
			"",
			"  {fg=#89b4fa}printf{fg=#cdd6f4} {fg=#a6e3a1}\"complete\\n\"",
			"",
			"{fg=#808080}"+strings.Repeat("─", 80),
			"{a=1}› {a=2}Ask Codex to do anything",
			"{fg=#808080}"+strings.Repeat("─", 80),
			"  {fg=#f6e2b7}GPT-6.2-Sol default · {fg=#abdfa7}/tmp/work · {fg=#89dceb}Long wrapped status",
			"  {fg=#89dceb}continuation line…",
			"  {a=1}← for agents · {a=1}? for shortcuts",
		)
		d := ParseUniversal(sealed, screen, true)
		if d.Header == nil || d.Header.Product != "OpenAI Codex" || d.Header.Version != "0.177.1" || d.Header.Model != "GPT-6.2-Sol default" {
			t.Fatalf("unexpected header: %+v", d.Header)
		}
		if d.Live == nil || !d.Live.Alt || len(d.Live.Dialog) != 0 {
			t.Fatalf("unexpected live: %+v", d.Live)
		}
		got := outline(d)
		for _, want := range []string{
			"> Give the summary",
			"## Follow-up",
			"1. Read `probe.txt.`",
			"2. Confirm tool-proof-42.",
			"```\nprintf \"complete\\n\"\n```",
			"= Worked for <1s • 7:46 PM (<1s)",
		} {
			if !strings.Contains(got, want) {
				t.Errorf("outline missing %q:\n%s", want, got)
			}
		}
	})

	t.Run("region-local chrome bounds regression never panics on adjacent user cards", func(t *testing.T) {
		// Reproduces the Round-1 region-local chrome slice bounds panic when a
		// shaded user band ends right at the boundary of the next user band.
		sealed := rows(
			"{bg=#141414}  First user prompt"+strings.Repeat(" ", 101),
			"",
			"{bg=#141414}  {fg=#eeeeee,bg=#141414}$ cat probe.txt"+strings.Repeat(" ", 103),
			"{bg=#141414}  {fg=#eeeeee,bg=#141414}ok"+strings.Repeat(" ", 116),
			"",
			"Assistant prose line.",
			"",
			"{bg=#141414}  Second user prompt"+strings.Repeat(" ", 100),
			"",
			"Second answer.",
		)
		d := ParseUniversal(sealed, nil, false)
		if len(d.Turns) != 2 {
			t.Fatalf("got %d turns, want 2:\n%s", len(d.Turns), outline(d))
		}
	})

	t.Run("status-only glyphs and thought-only summaries never fabricate tool calls", func(t *testing.T) {
		// Asynchronous "✓ extensions ready" arriving inside a Goose turn must be a notice, not a tool.
		gooseSealed := rows(
			"> Inspect probe.txt",
			"  {fg=p2}✓ extensions ready",
			"",
			"{fg=p7}Checking the file.",
			"  {a=2}▸ shell",
			"    {a=2}command: {fg=p2}cat probe.txt",
			"",
			"    {a=2}probe-file-content-42",
		)
		dg := ParseUniversal(gooseSealed, nil, false)
		if len(dg.Turns) != 1 {
			t.Fatalf("goose turns=%d, want 1:\n%s", len(dg.Turns), outline(dg))
		}
		tools, notices := 0, 0
		for _, it := range dg.Turns[0].Items {
			if it.Kind == KindTool {
				tools++
			}
			if it.Kind == KindNotice {
				notices++
			}
		}
		if tools != 1 || notices != 1 {
			t.Fatalf("goose tools=%d notices=%d, want 1 tool and 1 notice:\n%s", tools, notices, outline(dg))
		}

		// Thought-only "+ 1 thought" stays a notice; action-bearing "+ 1 command" and "+ 2 thoughts, 1 read" are tools.
		pad := func(s string) string {
			w := width(spansText(spansOf(s)))
			if w < 120 {
				return s + "{fg=#ffffff,bg=#080808}" + strings.Repeat(" ", 120-w)
			}
			return s
		}
		ocScreen := rows(
			pad("{fg=#ffffff,bg=#080808}  {fg=#7699fe,bg=#141414}┃{fg=#ffffff,bg=#141414}  First prompt"+strings.Repeat(" ", 100)),
			pad("{fg=#ffffff,bg=#080808}"),
			pad("{fg=#ffffff,bg=#080808}     {fg=#808080,bg=#080808}+ 1 command"),
			pad("{fg=#ffffff,bg=#080808}"),
			pad("{fg=#ffffff,bg=#080808}     {fg=#eeeeee,bg=#080808}First response sentence."),
			pad("{fg=#ffffff,bg=#080808}"),
			pad("{fg=#ffffff,bg=#080808}  {fg=#7699fe,bg=#141414}┃{fg=#ffffff,bg=#141414}  Second prompt"+strings.Repeat(" ", 99)),
			pad("{fg=#ffffff,bg=#080808}"),
			pad("{fg=#ffffff,bg=#080808}     {fg=#808080,bg=#080808}+ 1 thought"),
			pad("{fg=#ffffff,bg=#080808}"),
			pad("{fg=#ffffff,bg=#080808}     {fg=#eeeeee,bg=#080808}Second response sentence."),
			pad("{fg=#ffffff,bg=#080808}"),
			pad("{fg=#ffffff,bg=#080808}  {fg=#7699fe,bg=#080808}┃{fg=#ffffff,bg=#202020}  Build auto · Probe Model"+strings.Repeat(" ", 88)),
			pad("{fg=#ffffff,bg=#080808}  {fg=#7699fe,bg=#080808}╹{fg=#202020,bg=#080808}"+strings.Repeat("▀", 115)),
			pad("{fg=#ffffff,bg=#080808}  {fg=#808080,bg=#080808}/tmp/work   ctrl+p commands"),
		)
		doc := ParseUniversal(nil, ocScreen, true)
		if len(doc.Turns) != 2 {
			t.Fatalf("opencode turns=%d, want 2:\n%s", len(doc.Turns), outline(doc))
		}
		if got := outline(doc); !strings.Contains(got, "[Bash] 1 command  ok") || !strings.Contains(got, "! info 1 thought") || strings.Contains(got, "[Explore] 1 thought") {
			t.Fatalf("unexpected opencode summary outline:\n%s", got)
		}
	})

	t.Run("ordinary editable drafts with modal/help/notice keywords keep composer ownership", func(t *testing.T) {
		drafts := []string{
			"Please explain the sign in flow.",
			"Please list available commands.",
			"Explain this error: file not found.",
			"Update Available? check warning: something",
		}
		for _, text := range drafts {
			// Ruled editor with active inverse cursor (Pi-style).
			screen := rows(
				" {fg=#e48a7a}▀▀█  {a=2}v1.8.0",
				" {fg=#4f8eb3}█▀ █ {a=2}escape interrupt · / commands",
				"",
				"{a=2}"+strings.Repeat("─", 80),
				text+"{a=32} ",
				"{a=2}"+strings.Repeat("─", 80),
				"{a=2}/tmp/work",
				"{a=2}0.0%/200k (auto)",
			)
			d := ParseUniversal(nil, screen, false)
			if len(d.Turns) != 0 || d.Live == nil || d.Live.Draft != text || len(d.Live.Dialog) != 0 {
				t.Errorf("ruled draft %q: turns=%d live=%+v\n%s", text, len(d.Turns), d.Live, outline(d))
			}

			// Centered shaded editor with lower half-block cap (OpenCode-style).
			pad := func(s string) string {
				w := width(spansText(spansOf(s)))
				if w < 120 {
					return s + "{fg=#ffffff,bg=#080808}" + strings.Repeat(" ", 120-w)
				}
				return s
			}
			oc := rows(
				pad("{fg=#ffffff,bg=#080808}"),
				pad("{fg=#ffffff,bg=#080808}                                        {fg=#808080,bg=#080808}█▀▀█ █▀▀█"),
				pad("{fg=#ffffff,bg=#080808}                                        {fg=#808080,bg=#080808}▀▀▀▀ █▀▀▀"),
				pad("{fg=#ffffff,bg=#080808}"),
				pad("{fg=#ffffff,bg=#080808}                       {fg=#7699fe,bg=#080808}┃{fg=#ffffff,bg=#202020}"+strings.Repeat(" ", 74)),
				pad("{fg=#ffffff,bg=#080808}                       {fg=#7699fe,bg=#080808}┃{fg=#ffffff,bg=#202020}  "+text+strings.Repeat(" ", max(1, 72-len(text)))),
				pad("{fg=#ffffff,bg=#080808}                       {fg=#7699fe,bg=#080808}┃{fg=#ffffff,bg=#202020}  Build auto · Probe Model"+strings.Repeat(" ", 48)),
				pad("{fg=#ffffff,bg=#080808}                       {fg=#7699fe,bg=#080808}╹{fg=#202020,bg=#080808}"+strings.Repeat("▀", 74)),
				pad("{fg=#ffffff,bg=#080808}                       {fg=#808080,bg=#080808}/tmp/work  ctrl+p commands"),
				pad("{fg=#ffffff,bg=#080808}"),
			)
			doc := ParseUniversal(nil, oc, true)
			if len(doc.Turns) != 0 || doc.Live == nil || doc.Live.Draft != text || len(doc.Live.Dialog) != 0 {
				t.Errorf("capped shaded draft %q: turns=%d live=%+v\n%s", text, len(doc.Turns), doc.Live, outline(doc))
			}
		}

		// A generic login selector with cursor choices still parses as Live.Dialog without provider names.
		login := rows(
			"",
			" Welcome to the CLI. You are currently not signed in.",
			"",
			" Select login method:",
			" > 1. Continue with OAuth",
			"   2. Use enterprise SSO",
			"",
			"   ↑/↓ Navigate · enter Select",
		)
		dl := ParseUniversal(nil, login, true)
		if len(dl.Turns) != 0 || dl.Live == nil || len(dl.Live.Dialog) == 0 {
			t.Fatalf("login selector should remain Live.Dialog: turns=%d live=%+v", len(dl.Turns), dl.Live)
		}
	})

	t.Run("colored prompt after rule, token footer, and colored blockquote disambiguation", func(t *testing.T) {
		screen := rows(
			"ToolCLI v0.86.2",
			"Model: openai/probe-model with whole edit format",
			"Git repo: none",
			"",
			"{fg=#00cc00}"+strings.Repeat("─", 80),
			"{fg=p40}> Explain the layout.",
			"",
			"{fg=p7}A paragraph with {fg=p2}`inline_code`{fg=p7} and {fg=p3,a=1}**bold words**{fg=p7}.",
			"{fg=p9}> quoted{fg=p7} result",
			"",
			"Tokens: 593 sent, 4 received.",
			"{fg=#00cc00}"+strings.Repeat("─", 80),
			"{fg=p40}> ",
		)
		d := ParseUniversal(nil, screen, false)
		if d.Header == nil || d.Header.Product != "ToolCLI" || d.Header.Version != "0.86.2" {
			t.Fatalf("header = %+v", d.Header)
		}
		if len(d.Turns) != 1 || d.Turns[0].User == nil || d.Turns[0].User.Text != "Explain the layout." {
			t.Fatalf("turns = %d user = %+v\n%s", len(d.Turns), d.Turns, outline(d))
		}
		if d.Turns[0].Footer == nil || d.Turns[0].Footer.Text != "Tokens: 593 sent, 4 received." {
			t.Fatalf("footer = %+v", d.Turns[0].Footer)
		}
		if d.Live == nil || d.Live.Draft != "" {
			t.Fatalf("live = %+v", d.Live)
		}
		if !strings.Contains(outline(d), "> quoted result") {
			t.Fatalf("colored blockquote should stay a quote:\n%s", outline(d))
		}
	})

	t.Run("side-by-side double-box logo, labeled close rule, painted cursor, diamond prose, and cross error notice", func(t *testing.T) {
		screen := rows(
			"   {fg=#a594e8}▄▄▄▄▄▄  ▄▄   {fg=#44444b}┌──────────────────────────────────────────────┐",
			"  {fg=#a594e8}██╔═══██╗██║  {fg=#44444b}│ {fg=#cba6f7,a=1}>_ AgentCLI{fg=#92929b} (v0.29.9)                          {fg=#44444b}│",
			"  {fg=#a594e8}╚██████╔╝╚═╝  {fg=#44444b}│ {fg=#92929b}/tmp/work                                    {fg=#44444b}│",
			"   {fg=#a594e8}╚══▀▀═╝      {fg=#44444b}└──────────────────────────────────────────────┘",
			"  {fg=#92929b}Tips: Add a project file to give persistent context.",
			"",
			"  {fg=#cba6f7,bg=#242424}>{bg=#242424} {fg=#e1e1e1,bg=#242424}Say hello.                                                  ",
			"",
			"  {fg=#cba6f7}◆ {fg=#e1e1e1}Mock response complete.",
			"  {fg=#f38ba8}✕ [API Error: 404 unknown endpoint] {fg=#92929b}(Press Ctrl+Y to retry)",
			"",
			"  {fg=#8b3a4a}"+strings.Repeat("─", 80),
			"  {fg=#8b3a4a}* {bg=#d4d4d4} {fg=#92929b} Type your message or @path/to/file",
			"  {fg=#8b3a4a}"+strings.Repeat("─", 40)+" {fg=#f38ba8,a=2}YOLO mode (shift + tab to cycle){fg=#8b3a4a} ──",
			"  {fg=#a6e3a1}➜ work{fg=#92929b} · {fg=#cba6f7}probe-model",
		)
		d := ParseUniversal(nil, screen, true)
		if d.Header == nil || d.Header.Product != "AgentCLI" || d.Header.Version != "0.29.9" || d.Header.Cwd != "/tmp/work" {
			t.Fatalf("header = %+v", d.Header)
		}
		if len(d.Turns) != 1 || d.Turns[0].User == nil || d.Turns[0].User.Text != "Say hello." {
			t.Fatalf("turns = %d\n%s", len(d.Turns), outline(d))
		}
		if len(d.Turns[0].Items) != 2 || d.Turns[0].Items[0].Kind != KindText || len(d.Turns[0].Items[0].Blocks) == 0 || d.Turns[0].Items[1].Kind != KindNotice || d.Turns[0].Items[1].Level != LevelError {
			t.Fatalf("items = %+v\n%s", d.Turns[0].Items, outline(d))
		}
		if d.Live == nil || d.Live.Draft != "" || len(d.Live.Dialog) != 0 {
			t.Fatalf("live = %+v", d.Live)
		}
	})

	t.Run("inline mini shaded status bar, bare left-bar composer, and bold-underline heading", func(t *testing.T) {
		mini1 := rows(
			"{fg=p6}› Inspect probe.txt",
			"",
			"{a=9}Probe Heading",
			"Done.",
			"{fg=p6}▣ {fg=}Build{fg=p248} · Model default · 935ms",
			"",
			"{fg=#8abeb7,bg=#2b2c2e,a=1} BUILD {fg=#a9a9a9,bg=#1a1b1d}                              8.4K · ctrl+p cmd ",
		)
		d1 := ParseUniversal(nil, mini1, false)
		if len(d1.Turns) != 1 || d1.Live == nil || d1.Live.Draft != "" || len(d1.Live.Dialog) != 0 {
			t.Fatalf("mini1 turns=%d live=%+v\n%s", len(d1.Turns), d1.Live, outline(d1))
		}
		if strings.Contains(outline(d1), "BUILD") {
			t.Fatalf("mini1 leaked bottom shaded status bar:\n%s", outline(d1))
		}

		mini2 := rows(
			"{fg=p231}▪ oc mini{fg=p244} v2.4.3 · /tmp/work",
			"",
			"{fg=p231}› Inspect probe.txt",
			"",
			"{fg=p104,a=9}Prob",
			"{fg=p104,a=9}e Heading",
			"{fg=p255}Final probe sentence.",
			"{fg=p231}Build{fg=p244} · Probe Model · 668ms",
			"",
			"{fg=#7699fe}┃{fg=#ffffff}                                                                ",
			"{fg=#7699fe}Build{fg=#808080} · {fg=#ffffff}Probe Model{fg=#808080} · 7.1K (4%) · ctrl+p menu",
		)
		d2 := ParseUniversal(nil, mini2, false)
		if len(d2.Turns) != 1 || d2.Live == nil || d2.Live.Draft != "" {
			t.Fatalf("mini2 turns=%d live=%+v\n%s", len(d2.Turns), d2.Live, outline(d2))
		}
		if strings.Contains(outline(d2), "┃") || strings.Contains(outline(d2), "[](") || strings.Contains(outline(d2), "]()") {
			t.Fatalf("mini2 leaked composer or produced empty underline links:\n%s", outline(d2))
		}
	})

	t.Run("standalone bordered auth picker becomes Live.Dialog", func(t *testing.T) {
		screen := rows(
			"{fg=#89b4fa}╭────────────────────────────────────────────────────────╮",
			"{fg=#89b4fa}│ {fg=#cdd6f4}? Get started                                          {fg=#89b4fa}│",
			"{fg=#89b4fa}│   How would you like to authenticate for this project? {fg=#89b4fa}│",
			"{fg=#89b4fa}│     1. Sign in with browser                            {fg=#89b4fa}│",
			"{fg=#89b4fa}│   ● 2. Use API Key                                     {fg=#89b4fa}│",
			"{fg=#89b4fa}│   (Use Enter to select)                                {fg=#89b4fa}│",
			"{fg=#89b4fa}╰────────────────────────────────────────────────────────╯",
		)
		d := ParseUniversal(nil, screen, false)
		if len(d.Turns) != 0 || d.Live == nil || len(d.Live.Dialog) == 0 {
			t.Fatalf("bordered auth picker should become Live.Dialog: turns=%d live=%+v\n%s", len(d.Turns), d.Live, outline(d))
		}
	})

	t.Run("dark theme shaded user band separates turns statically without epoch changes", func(t *testing.T) {
		pad := func(bg, fg, s string) string {
			if len(s) < 90 {
				s += strings.Repeat(" ", 90-len(s))
			}
			return "{fg=" + fg + ",bg=" + bg + "}" + s
		}
		screen := rows(
			pad("#213b49", "#dee0e1", "First prompt"),
			"",
			"I will inspect the file.",
			pad("#254131", "#dee0e1", "$ cat probe.txt"),
			pad("#254131", "#a9b1d6", "probe-file-content-42"),
			"",
			"All done.",
			"",
			pad("#213b49", "#dee0e1", "Second prompt"),
			"",
			"Follow-up summary.",
			"",
			"{a=2}"+strings.Repeat("─", 90),
			"{a=32} ",
			"{a=2}"+strings.Repeat("─", 90),
			"{a=2}/tmp/work",
		)
		// Force every row to Epoch=1 to prove static visual user separation.
		for i := range screen {
			screen[i].Epoch = 1
		}
		d := ParseUniversal(nil, screen, false)
		if len(d.Turns) != 2 || d.Turns[0].User == nil || d.Turns[0].User.Text != "First prompt" ||
			d.Turns[1].User == nil || d.Turns[1].User.Text != "Second prompt" {
			t.Fatalf("static shaded user separation failed: turns=%d\n%s", len(d.Turns), outline(d))
		}
		if len(d.Turns[0].Items) != 3 || d.Turns[0].Items[1].Kind != KindTool || d.Turns[0].Items[1].Tool != "Bash" {
			t.Fatalf("expected green tool card inside turn 1:\n%s", outline(d))
		}
	})

	t.Run("whitespace-gutter split pane with triple-colon editor, chromatic user bar, cross table, and clock footer", func(t *testing.T) {
		splitRow := func(left, right string) string {
			w := width(spansText(spansOf(left)))
			if w < 89 {
				left += strings.Repeat(" ", 89-w)
			}
			return left + right
		}
		screen := rows(
			splitRow(" {fg=#6b50ff}│ {fg=#bfbcc8}Inspect probe.txt.", "{fg=#6b50ff}╱╱╱╱╱╱╱╱╱╱╱╱╱╱╱╱╱╱╱╱"),
			splitRow("", "{fg=#ff60ff}Brand v1.0.0"),
			splitRow("   {fg=#12c78f}✓ {fg=#bfbcc8}Bash Read probe file (took=1s)", "{fg=#858392}/tmp/work"),
			splitRow("", "{fg=#858392}0% (150) $0.00"),
			splitRow("     {fg=#bfbcc8}cat probe.txt", "{fg=#605f6b}Modified Files ────"),
			splitRow("      {fg=#bfbcc8}probe-file-content-42", "{fg=#605f6b}None"),
			splitRow("", "{fg=#605f6b}LSPs ──────────────"),
			splitRow("   {fg=#e8fe96,bg=#6b50ff,a=1} Probe Heading", "{fg=#605f6b}None"),
			splitRow("", "{fg=#605f6b}MCPs ──────────────"),
			splitRow("   {fg=#bfbcc8}│ quoted result", "{fg=#605f6b}None"),
			splitRow("", "{fg=#605f6b}Skills ────────────"),
			splitRow("    {fg=#bfbcc8}Key             │ Val", "{fg=#12c78f}● {fg=#858392}tool-a"),
			splitRow("   ─────────────────┼─────────────────", "{fg=#12c78f}● {fg=#858392}tool-b"),
			splitRow("    {fg=#bfbcc8}answer          │ 42", "{fg=#12c78f}● {fg=#858392}tool-c"),
			splitRow("", ""),
			splitRow("   {fg=#605f6b}◇ {fg=#858392}Probe Model {fg=#605f6b}via bench in 1s • 22:51 {fg=#3a3943}──────────", ""),
			splitRow("", ""),
			splitRow(" {fg=#6b50ff}│ {fg=#bfbcc8}Followup verification.", ""),
			splitRow("   {fg=#00a4ff,a=1}## Follow-up", ""),
			splitRow("   {fg=#bfbcc8}1. Read probe.txt.", ""),
			splitRow("   {fg=#605f6b}◇ {fg=#858392}Probe Model {fg=#605f6b}via bench in 0s • 22:52 {fg=#3a3943}──────────", ""),
			splitRow(" {fg=#201f26,bg=#e8ff27,a=1} !  {fg=#605f6b}Go crazy", ""),
			splitRow(" {fg=#e8fe96}:::", ""),
			splitRow(" {fg=#e8fe96}:::", ""),
			" {fg=#201f26,bg=#e8ff27,a=1}▼ YOLO {fg=#858392}tab focus chat • shift+tab mode • ctrl+p commands",
		)
		d := ParseUniversal(nil, screen, true)
		if len(d.Turns) != 2 || d.Turns[0].User == nil || d.Turns[0].User.Text != "Inspect probe.txt." ||
			d.Turns[1].User == nil || d.Turns[1].User.Text != "Followup verification." {
			t.Fatalf("split pane turns=%d\n%s", len(d.Turns), outline(d))
		}
		if d.Live == nil || d.Live.Draft != "" || len(d.Live.Dialog) != 0 {
			t.Fatalf("split pane live=%+v", d.Live)
		}
		out := outline(d)
		for _, want := range []string{"[Bash]", "probe-file-content-42", "## Probe Heading", "> quoted result", "| Key | Val |", "= Probe Model via bench in 1s • 22:51"} {
			if !strings.Contains(out, want) {
				t.Fatalf("missing %q in outline:\n%s", want, out)
			}
		}

		// Same badge-prompt + ":::" editor with an unsubmitted typed draft must surface Live.Draft.
		draftScreen := make([]termlog.Row, len(screen))
		copy(draftScreen, screen)
		draftScreen[len(draftScreen)-4] = rows(splitRow(" {fg=#201f26,bg=#e8ff27,a=1} !  {fg=#ecebf0}draft_iter6_unsubmitted_42", ""))[0]
		draftDoc := ParseUniversal(nil, draftScreen, true)
		if draftDoc.Live == nil || draftDoc.Live.Draft != "draft_iter6_unsubmitted_42" || len(draftDoc.Live.Dialog) != 0 {
			t.Fatalf("typed draft on badge-prompt editor lost: live=%+v", draftDoc.Live)
		}
		if len(draftDoc.Turns) != 2 {
			t.Fatalf("typed draft should not alter turns: turns=%d", len(draftDoc.Turns))
		}
	})

	t.Run("Tracker matches static parsing across alt-screen overlay transitions", func(t *testing.T) {
		pad := func(s string) string {
			w := width(spansText(spansOf(s)))
			if w < 120 {
				return s + "{fg=#ffffff,bg=#080808}" + strings.Repeat(" ", 120-w)
			}
			return s
		}
		frame1 := rows(
			pad("{fg=#ffffff,bg=#080808}"),
			pad("{fg=#ffffff,bg=#080808}                       {fg=#7699fe,bg=#080808}┃{fg=#ffffff,bg=#202020}  hello draft"+strings.Repeat(" ", 61)),
			pad("{fg=#ffffff,bg=#080808}                       {fg=#7699fe,bg=#080808}╹{fg=#202020,bg=#080808}"+strings.Repeat("▀", 74)),
			pad("{fg=#ffffff,bg=#080808}                       {fg=#808080,bg=#080808}/tmp/work  ctrl+p commands"),
		)
		frame2 := rows(
			pad("{fg=#ffffff,bg=#080808}                                  Connect an integration               esc"),
			pad("{fg=#ffffff,bg=#080808}                                  Search"),
			pad("{fg=#ffffff,bg=#080808}                                  Popular"),
			pad("{fg=#ffffff,bg=#080808}                                  Choose a provider"),
			pad("{fg=#ffffff,bg=#080808}                                  enter confirm • ↑/↓ choose"),
		)
		tr := NewTracker("", nil, termlog.Snapshot{})
		var vp Viewport
		for idx, fr := range [][]termlog.Row{frame1, frame2, frame1} {
			ids := make([]termlog.RowID, len(fr))
			for i, r := range fr {
				ids[i] = r.ID
			}
			tr.Apply(termlog.Op{Type: "frame", Alt: true, Rows: fr, Screen: ids})
			vp.Push(fr)
			var staticDoc Doc
			if vp.Active(false) {
				vs, vsc := vp.State()
				staticDoc = ParseUniversal(vs, vsc, false)
				if staticDoc.Live != nil {
					staticDoc.Live.Alt = true
				}
			} else {
				staticDoc = ParseUniversal(nil, fr, true)
			}
			if staticDoc.Live == nil {
				staticDoc.Live = &Live{Alt: true}
			}
			if !reflect.DeepEqual(tr.Doc(), staticDoc) {
				t.Fatalf("frame %d parity mismatch:\ntracker=%+v\nstatic=%+v", idx+1, tr.Doc(), staticDoc)
			}
			if idx == 1 && (tr.Doc().Live == nil || len(tr.Doc().Live.Dialog) == 0) {
				t.Fatalf("frame 2 overlay should emit Live.Dialog: %+v", tr.Doc().Live)
			}
			if idx == 2 && (tr.Doc().Live == nil || tr.Doc().Live.Draft != "hello draft" || len(tr.Doc().Live.Dialog) != 0) {
				t.Fatalf("frame 3 should restore composer draft: %+v", tr.Doc().Live)
			}
		}
	})

	t.Run("bullet heading with later box table never fabricates tool, and half-block composer never fabricates user", func(t *testing.T) {
		screen := rows(
			"{fg=#5f5f5f}"+strings.Repeat("▄", 90),
			"{bg=#5f5f5f} {fg=#d7afff,bg=#5f5f5f}> {fg=#ffffff,bg=#5f5f5f}Inspect probe.txt."+strings.Repeat(" ", 70),
			"{fg=#5f5f5f}"+strings.Repeat("▀", 90),
			"{fg=#d7afff}✦ {fg=#87afff,a=1}Probe Heading",
			"",
			"  {fg=#ffffff}A paragraph with {fg=#d7afff}inline_code{fg=#ffffff} and {fg=#ffffff,a=1}bold words{fg=#ffffff}.",
			"",
			"  {fg=#ffffff}> quoted result",
			"",
			"  {fg=#878787}┌────────┬─────┐",
			"  {fg=#878787}│ {fg=#87afff,a=1}Key    {fg=#878787}│ {fg=#87afff,a=1}Val {fg=#878787}│",
			"  {fg=#878787}├────────┼─────┤",
			"  {fg=#878787}│ {fg=#ffffff}answer {fg=#878787}│ {fg=#ffffff}42  {fg=#878787}│",
			"  {fg=#878787}└────────┴─────┘",
			"",
			"  {fg=#ffffff}Final probe sentence.",
			"                                                                   {fg=#afafaf}? for shortcuts",
			"{fg=#878787,a=2}"+strings.Repeat("─", 90),
			" {fg=#ff87af}YOLO{fg=#afafaf} Ctrl+Y",
			"{fg=#5f5f5f}"+strings.Repeat("▄", 90),
			"{bg=#5f5f5f} {fg=#ff87af,bg=#5f5f5f}* {bg=#5f5f5f,a=32} {fg=#afafaf,bg=#5f5f5f} Type your message or @path/to/file"+strings.Repeat(" ", 50),
			"{fg=#5f5f5f}"+strings.Repeat("▀", 90),
			" {fg=#afafaf}workspace (/directory)               sandbox            /model",
			" {fg=#ffffff}/tmp/work                            {fg=#ff87af}no sandbox         {fg=#ffffff}probe-model",
		)
		d := ParseUniversal(nil, screen, false)
		if len(d.Turns) != 1 || d.Turns[0].User == nil || d.Turns[0].User.Text != "Inspect probe.txt." {
			t.Fatalf("turns=%d\n%s", len(d.Turns), outline(d))
		}
		for _, it := range d.Turns[0].Items {
			if it.Kind == KindTool {
				t.Fatalf("box table fabricated tool item: %+v\n%s", it, outline(d))
			}
		}
		if d.Live == nil || d.Live.Draft != "" || len(d.Live.Dialog) != 0 {
			t.Fatalf("idle half-block composer leaked into live=%+v", d.Live)
		}
		out := outline(d)
		for _, want := range []string{"## Probe Heading", "> quoted result", "| Key | Val |"} {
			if !strings.Contains(out, want) {
				t.Fatalf("missing %q in outline:\n%s", want, out)
			}
		}
	})

	t.Run("mode-prefixed prompt, heavy heading box, shaded code block, simple/borderless tables, and dotless ordered list", func(t *testing.T) {
		screen := rows(
			"ToolCLI v0.86.2",
			"Model: openai/probe-model with ask edit format",
			"",
			"{fg=#00cc00}"+strings.Repeat("─", 80),
			"{fg=p40}ask> First question.",
			"",
			"┏"+strings.Repeat("━", 78)+"┓",
			"┃ {fg=#0088ff,a=9}Probe Heading"+strings.Repeat(" ", 64)+"┃",
			"┗"+strings.Repeat("━", 78)+"┛",
			"",
			"{fg=#0088ff}A paragraph with {fg=#000000,bg=#f8f8f8}inline_code{fg=#0088ff}.",
			"",
			"{fg=p6} Key    Val ",
			"{fg=p6} ─────────── ",
			"{fg=#0088ff} answer  42 ",
			"",
			"{bg=#f8f8f8}"+strings.Repeat(" ", 80),
			"{fg=#008000,bg=#f8f8f8}print{fg=#000000,bg=#f8f8f8}({fg=#ba2121,bg=#f8f8f8}\"ok\"{fg=#000000,bg=#f8f8f8}){bg=#f8f8f8}"+strings.Repeat(" ", 69),
			"{bg=#f8f8f8}"+strings.Repeat(" ", 80),
			"",
			"Tokens: 90 sent, 62 received.",
			"{fg=#00cc00}"+strings.Repeat("─", 80),
			"{fg=p40}ask> Second question.",
			"",
			"{fg=p5,a=8}Follow-up",
			"",
			"{fg=p6} 1 {fg=#0088ff}Read probe.txt.",
			"{fg=p6} 2 {fg=#0088ff}Confirm tool-proof-42.",
			"",
			"{a=1}ColA     {a=1}ColB",
			"val1     val2",
			"",
			"Tokens: 170 sent, 28 received.",
			"{fg=#00cc00}"+strings.Repeat("─", 80),
			"{fg=p40}ask> ",
		)
		d := ParseUniversal(nil, screen, false)
		if len(d.Turns) != 2 || d.Turns[0].User == nil || d.Turns[0].User.Text != "First question." ||
			d.Turns[1].User == nil || d.Turns[1].User.Text != "Second question." {
			t.Fatalf("mode-prompt turns=%d\n%s", len(d.Turns), outline(d))
		}
		if d.Turns[0].Footer == nil || d.Turns[1].Footer == nil {
			t.Fatalf("expected both token footers: t0=%+v t1=%+v", d.Turns[0].Footer, d.Turns[1].Footer)
		}
		out := outline(d)
		for _, want := range []string{"# Probe Heading", "| Key | Val |", "```", "## Follow-up", "1. Read probe.txt.", "2. Confirm tool-proof-42.", "| ColA | ColB |"} {
			if !strings.Contains(out, want) {
				t.Fatalf("missing %q in outline:\n%s", want, out)
			}
		}
	})
}
