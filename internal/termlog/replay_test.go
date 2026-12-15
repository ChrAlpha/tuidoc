package termlog

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"io"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/ChrAlpha/tuidoc/internal/vt"
)

// inline plays an inline TUI on a terminal h rows high, as the Host hands it
// to the log: the program prints history above its composer, the rows that
// leave the top are sealed, and a frame follows each print.
type inline struct {
	l        *Log
	h        int
	rows     []vt.Line // the history on screen
	composer []vt.Line
}

func (s *inline) print(rows ...vt.Line) {
	s.rows = append(s.rows, rows...)
	if over := len(s.rows) + len(s.composer) - s.h; over > 0 {
		s.l.Seal(s.rows[:over])
		s.rows = slices.Clone(s.rows[over:])
	}
	s.l.Frame(slices.Concat(s.rows, s.composer), false)
}

// reprint erases the screen and the scrollback, and prints rows from the top.
func (s *inline) reprint(rows ...vt.Line) {
	s.rows = nil
	s.l.EraseScrollback()
	s.print(rows...)
}

// onBg returns a row in the background color of a prompt, padded to 40
// columns, as Codex and Claude Code draw a prompt; "" is a band of the color.
func onBg(text string) vt.Line {
	return vt.Line{Spans: []vt.Span{{Text: text + strings.Repeat(" ", 40-len([]rune(text))), Style: vt.Style{Bg: vt.Color{Kind: vt.ColorPalette, Index: 238}}}}}
}

// heading returns a bold row; split styles the spaces between its words
// apart, as Claude Code does when it reprints a conversation.
func heading(text string, split bool) vt.Line {
	bold := vt.Style{Bold: true}
	if !split {
		return vt.Line{Spans: []vt.Span{{Text: "  "}, {Text: text, Style: bold}}}
	}
	line := vt.Line{Spans: []vt.Span{{Text: "  "}}}
	for i, w := range strings.Fields(text) {
		if i > 0 {
			line.Spans = append(line.Spans, vt.Span{Text: " "})
		}
		line.Spans = append(line.Spans, vt.Span{Text: w, Style: bold})
	}
	return line
}

// looks returns the texts and styles of rows, without their IDs and epochs.
func looks(rows []Row) [][]Span {
	out := make([][]Span, len(rows))
	for i, r := range rows {
		out[i] = r.Spans
	}
	return out
}

// TestReplayCodexReprintsMidSession erases the scrollback in the middle of a
// turn and reprints the whole history from its first row, as Codex 0.175.0
// did in corpus codex-real (epoch 6), then goes on with rows that repeat
// earlier ones, and a later prompt comes on screen before the agent reports
// working. The log holds what it holds without the erase: the reprint is
// dropped, and the blank rows, the prompts' bands and the repeated lines of
// what follows are kept.
func TestReplayCodexReprintsMidSession(t *testing.T) {
	banner := codexBanner("try /review")
	explored := lines("• Explored", "  └ Read README.md", "")
	run := func(erase bool) []Row {
		l, _ := newLog(t)
		s := &inline{l: l, h: 12, composer: lines("› Ask Codex to do anything", "  gpt-6.2-sol · ~/work")}
		l.Begin(false, "codex")
		s.print(banner...)
		shown := slices.Clone(banner) // what Codex reprints
		show := func(rows ...vt.Line) {
			s.print(rows...)
			shown = append(shown, rows...)
		}
		for _, p := range []string{"Read README.md.", "Read it again."} {
			l.OpenEpoch(OriginGUI, "", p)
			l.Working()
			show(codexPrompt(p)...)
			show(explored...)
			show(codexAnswer("It describes a scratch project.")...)
		}
		l.OpenEpoch(OriginGUI, "", "Once more.")
		l.Working()
		show(codexPrompt("Once more.")...)
		show(explored...)
		if erase {
			s.reprint(shown...)
		}
		show(explored...)
		show(codexAnswer("It describes a scratch project.")...)
		// The next prompt comes on screen before the agent reports working.
		l.OpenEpoch(OriginGUI, "", "Read README.md.")
		show(codexPrompt("Read README.md.")...)
		l.Working()
		show(codexAnswer("Same as before.")...)
		l.End()
		return snapshot(l).Sealed
	}
	got, want := run(true), run(false)
	if !reflect.DeepEqual(looks(got), looks(want)) {
		t.Errorf("sealed with the reprint:\n%q\nwant, as without it:\n%q", texts(got), texts(want))
	}
}

func codexBanner(tip string) []vt.Line {
	return lines("", "", "  >_ OpenAI Codex (v0.175.0)", "  permissions: YOLO mode", "", "  Tip: "+tip, "")
}

// codexPrompt returns a prompt between bands of its background color, and
// the blank row under them.
func codexPrompt(text string) []vt.Line {
	return []vt.Line{onBg(""), onBg("› " + text), onBg(""), {}}
}

func codexAnswer(text string) []vt.Line {
	return lines("• "+text, "", "  Worked for 5s • 14:48", "")
}

// TestReplayCodexResume resumes a conversation whose banner shows another tip
// the second time: the tip is kept, and the blank row and the prompt's band
// under it, which follow the tip of the history, are dropped with the rest of
// the reprint, and so is the composer at the end, which repeats the one the
// first run ended with.
func TestReplayCodexResume(t *testing.T) {
	composer := lines("› Ask Codex to do anything", "  gpt-6.2-sol · ~/work")
	l, _ := newLog(t)
	s := &inline{l: l, h: 10, composer: composer}
	l.Begin(false, "codex")
	s.print(codexBanner("try /review")...)
	turn := slices.Concat(codexPrompt("Read README.md."), codexAnswer("It describes a scratch project."))
	l.OpenEpoch(OriginGUI, "", "Read README.md.")
	l.Working()
	s.print(turn...)
	l.End()

	s.rows = nil // a run starts on a clear screen
	l.Begin(true, "codex")
	s.print(slices.Concat(codexBanner("press ^t for the transcript"), turn)...)
	again := slices.Concat(codexPrompt("Read README.md."), codexAnswer("Same as before."))
	l.OpenEpoch(OriginGUI, "", "Read README.md.")
	l.Working()
	s.print(again...)
	l.End()
	want := slices.Concat(codexBanner("try /review"), turn, composer, lines("  Tip: press ^t for the transcript"), again)
	if got := snapshot(l).Sealed; !reflect.DeepEqual(looks(got), looks(rowsOf(want))) {
		t.Errorf("sealed = %q\nwant %q", texts(got), texts(rowsOf(want)))
	}
}

// TestReplayClaudeResume resumes a conversation twice, as Claude Code
// 2.1.340 does with --resume (verify/snap-claude2.txt): it reprints its
// banner, whose effort line changed the first time, and the conversation,
// with the spaces between bold words styled apart, and the reprint's last
// screenful is still on screen when the next prompt comes, before the agent
// reports working. The reprints are dropped, the composer of the first resume
// too, as it repeats the one the first run ended with; the changed banner
// line, the prompts, one of them a repeat, and the blank rows and repeated
// lines of the new turns are kept.
func TestReplayClaudeResume(t *testing.T) {
	banner := func(effort string) []vt.Line {
		return lines(" ▐▛███▜▌   Claude Code v2.1.340", "▝▜█████▛▘  Opus 5.5 with "+effort+" effort", "  ▘▘ ▝▝    ~/work", "")
	}
	turn := func(prompt string, split bool, done string) []vt.Line {
		return slices.Concat([]vt.Line{onBg("❯ " + prompt), {}},
			lines("● Here is a quick look at the workspace.", ""),
			[]vt.Line{heading("What I checked", split), {}},
			lines("  - The default branch is main.", "", "✻ "+done, ""))
	}
	composer := lines("────────────────────", "❯ ", "────────────────────", "  ⏵⏵ bypass permissions on")
	l, _ := newLog(t)
	s := &inline{l: l, h: 12, composer: composer}
	ask := func(prompt string, split bool, done string) []vt.Line {
		rows := turn(prompt, split, done)
		l.OpenEpoch(OriginGUI, "", prompt)
		s.print(rows[:2]...) // the prompt shows before the agent reports working
		l.Working()
		s.print(rows[2:]...)
		return rows
	}

	l.Begin(false, "claude-code · opus · high")
	s.print(banner("high")...)
	first := ask("Take a look.", false, "Baked for 1s")
	l.End()
	want := slices.Concat(banner("high"), first, composer)
	if got := snapshot(l).Sealed; !reflect.DeepEqual(looks(got), looks(rowsOf(want))) {
		t.Fatalf("sealed after the first run = %q", texts(got))
	}

	s.rows = nil // a run starts on a clear screen
	l.Begin(true, "claude-code · opus · max")
	s.print(slices.Concat(banner("max"), turn("Take a look.", true, "Baked for 1s"))...)
	second := ask("Take a look.", false, "Brewed for 2s")
	l.End()
	want = slices.Concat(want, banner("max")[1:2], second)
	if got := snapshot(l).Sealed; !reflect.DeepEqual(looks(got), looks(rowsOf(want))) {
		t.Errorf("sealed after the first resume = %q\nwant %q", texts(got), texts(rowsOf(want)))
	}

	// The banner line with the new effort is in the history now, after the
	// first conversation: the second resume's reprint opens with it.
	s.rows = nil
	l.Begin(true, "claude-code · opus · max")
	s.print(slices.Concat(banner("max"), turn("Take a look.", true, "Baked for 1s"), turn("Take a look.", true, "Brewed for 2s"))...)
	third := ask("Thanks.", false, "Done in 1s")
	l.End()
	want = slices.Concat(want, third, composer)
	if got := snapshot(l).Sealed; !reflect.DeepEqual(looks(got), looks(rowsOf(want))) {
		t.Errorf("sealed after the second resume = %q\nwant %q", texts(got), texts(rowsOf(want)))
	}
}

// rowsOf returns lines in their wire form.
func rowsOf(lines []vt.Line) []Row {
	out := make([]Row, len(lines))
	for i, line := range lines {
		out[i] = rowOf(line)
	}
	return out
}

// TestReplayRowsOnScreenWhenTheWindowCloses seals, after the agent reported
// working, rows that came on screen while the replay window was open: the
// reprint's last rows, which are dropped, and a new prompt that repeats an
// earlier one with the blank row under it, which are kept.
func TestReplayRowsOnScreenWhenTheWindowCloses(t *testing.T) {
	l, _ := newLog(t)
	l.Begin(false, "codex")
	l.Frame(lines("question", "", "answer", "", "> "), false)
	l.End()

	l.Begin(true, "codex")
	l.Frame(lines("question", "", "answer", "", "question", "", "> "), false)
	l.Working()
	l.Seal(lines("question", "", "answer", "", "question", ""))
	l.Frame(lines("reply", "", "> "), false)
	want := []string{"question", "", "answer", "", "> ", "question", ""}
	if got := texts(snapshot(l).Sealed); !reflect.DeepEqual(got, want) {
		t.Errorf("sealed = %q, want %q", got, want)
	}
	// At the end the composer, on screen since the window was open, aligns
	// with the one the history ends with, while the rows of the turn do not.
	l.End()
	want = append(want, "reply", "")
	if got := texts(snapshot(l).Sealed); !reflect.DeepEqual(got, want) {
		t.Errorf("sealed at the end = %q, want %q", got, want)
	}
}

// TestReplayCodexTrace replays the startup and the turn of the Codex 0.175.0
// inline trace, then its last redraw at 120 × 40, the output from its last
// ED 3 until it is idle, twice. The redraw erases the scrollback and reprints
// the last thousand rows of the history after a notice that earlier messages
// are in the transcript, so the reprint starts in the middle of a history
// whose 60 parts repeat the same lines. The log holds each history row once,
// the notice once, and at the end the rows the screen showed before the
// first redraw.
func TestReplayCodexTrace(t *testing.T) {
	outs, redraw, idle := codexTrace(t, "../../testdata/traces/codex-0.175.0-inline.trace.gz")
	last := -1
	for i, out := range outs[:idle] {
		if bytes.Contains(out, []byte("\x1b[3J")) {
			last = i
		}
	}
	if last < redraw {
		t.Fatal("no ED 3 in the redraw")
	}
	l, _ := newLog(t)
	var sealed []vt.Line
	erased := -1
	term, err := vt.New(vt.Options{Size: vt.Size{Cols: 120, Rows: 40}, Events: vt.Events{
		Sealed: func(lines []vt.Line) { sealed = append(sealed, lines...) },
		EraseScrollback: func() {
			if erased < 0 {
				erased = len(sealed)
			}
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
	// Each output is a frame, split at an erased scrollback as the Host's are.
	feed := func(outs [][]byte) {
		for _, out := range outs {
			term.Write(out)
			if erased >= 0 {
				l.Seal(sealed[:erased])
				l.EraseScrollback()
				sealed = sealed[erased:]
			}
			l.Seal(sealed)
			sealed, erased = nil, -1
			l.Frame(term.Lines(), term.AltScreen())
		}
	}
	l.Begin(false, "codex")
	feed(outs[:redraw])
	history := texts(l.sealed)
	shown := slices.Clone(l.screens[0])
	for len(shown) > 0 && shown[len(shown)-1].blank() {
		shown = shown[:len(shown)-1]
	}
	const notice = "Earlier messages are available — press ^t to view the full transcript"
	want := append(slices.Clone(history), notice)
	for i := range 2 {
		feed(outs[last:idle])
		if got := texts(l.sealed); !reflect.DeepEqual(got, want) {
			t.Fatalf("after redraw %d, %d rows sealed, want %d: the rows sealed before it and the notice", i+1, len(got), len(want))
		}
	}
	l.End()
	if got := l.sealed[len(want):]; !reflect.DeepEqual(looks(got), looks(shown)) {
		t.Errorf("sealed at the end:\n%q\nwant the screen before the redraw:\n%q", texts(got), texts(shown))
	}
	var parts int
	for _, text := range texts(l.sealed) {
		if strings.HasPrefix(text, "  ## Part ") {
			parts++
		}
	}
	if parts != 60 {
		t.Errorf("%d parts of the answer sealed, want each of the 60 once", parts)
	}
}

// codexTrace reads the outputs of a recorded PTY trace (a gzip
// stream of the magic, then records: a kind, microseconds since the record
// before, and an output, a size or a phase) and the indexes in them of the
// phases "redraw" and "idle". Resizes are left out: the redraw is replayed
// at the size the trace starts and ends with.
func codexTrace(t *testing.T, path string) (outs [][]byte, redraw, idle int) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	br := bufio.NewReader(gz)
	magic := make([]byte, 8)
	if _, err := io.ReadFull(br, magic); err != nil || string(magic) != "BMTRACE\x01" {
		t.Fatalf("%s: no trace header", path)
	}
	read := func() uint64 {
		n, err := binary.ReadUvarint(br)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		return n
	}
	data := func() []byte {
		b := make([]byte, read())
		if _, err := io.ReadFull(br, b); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		return b
	}
	redraw, idle = -1, -1
	for {
		kind, err := br.ReadByte()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		read() // the time since the record before
		switch kind {
		case 1:
			outs = append(outs, data())
		case 2:
			read()
			read()
		case 3:
			switch string(data()) {
			case "redraw":
				redraw = len(outs)
			case "idle":
				idle = len(outs)
			}
		default:
			t.Fatalf("%s: record kind %d", path, kind)
		}
	}
	if redraw < 0 || idle < redraw {
		t.Fatalf("%s: phases redraw %d, idle %d", path, redraw, idle)
	}
	return outs, redraw, idle
}
