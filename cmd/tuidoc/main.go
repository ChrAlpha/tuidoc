// Command tuidoc runs a coding agent CLI on a Linux PTY and reads its screen
// back as a conversation. serve runs CLIs behind a local page that shows each
// session as a chat (GUI) next to the real terminal (TUI); probe runs one CLI (or parse replays a saved
// capture or trace) through internal/vt, internal/termlog and the
// vendor-agnostic tuidoc parser, printing adaptation metrics and saving
// inspectable artifacts.
package main

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ChrAlpha/tuidoc/internal/pty"
	"github.com/ChrAlpha/tuidoc/internal/termlog"
	"github.com/ChrAlpha/tuidoc/internal/tuidoc"
	"github.com/ChrAlpha/tuidoc/internal/tuipreset"
	"github.com/ChrAlpha/tuidoc/internal/vt"
)

type multiFlag []string

func (m *multiFlag) String() string { return strings.Join(*m, ",") }
func (m *multiFlag) Set(v string) error {
	*m = append(*m, v)
	return nil
}

type frameRecord struct {
	TSMs   int64         `json:"ts_ms"`
	Alt    bool          `json:"alt,omitempty"`
	Seal   []termlog.Row `json:"seal,omitempty"`
	Screen []termlog.Row `json:"screen,omitempty"`
}

type metrics struct {
	Mode              string         `json:"mode"`
	Profile           tuidoc.Profile `json:"profile"`
	OSC7501States     []string       `json:"osc7501_states,omitempty"`
	Frames            int            `json:"frames"`
	SealedRows        int            `json:"sealed_rows"`
	ScreenRows        int            `json:"screen_rows"`
	Turns             int            `json:"turns"`
	UserMsgs          int            `json:"user_msgs"`
	TextItems         int            `json:"text_items"`
	ToolItems         int            `json:"tool_items"`
	NoticeItems       int            `json:"notice_items"`
	RawItems          int            `json:"raw_items"`
	RawRows           int            `json:"raw_rows"`
	NonBlankTotalRows int            `json:"nonblank_total_rows"`
	RawRatio          float64        `json:"raw_ratio"`
	HasHeader         bool           `json:"has_header"`
	HasLiveStatus     bool           `json:"has_live_status"`
	HasLiveDraft      bool           `json:"has_live_draft"`
	HasLiveDialog     bool           `json:"has_live_dialog"`
	Blocks            map[string]int `json:"blocks"`
}

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "serve":
		err = cmdServe(os.Args[2:])
	case "probe":
		err = cmdProbe(os.Args[2:])
	case "parse":
		err = cmdParse(os.Args[2:])
	case "presets":
		err = cmdPresets(os.Args[2:])
	default:
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "tuidoc: %v\n", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, `usage:
  tuidoc serve [--state-dir DIR] [--listen ADDR] [--cwd DIR]
  tuidoc probe [flags] -- <cmd> [args...]
  tuidoc parse [--json] [--outline] [--out DIR] <frames.jsonl | termlog.jsonl | capture.sse | trace.gz>
  tuidoc presets [--json]`)
}

func cmdPresets(args []string) error {
	fs := flag.NewFlagSet("presets", flag.ExitOnError)
	asJSON := fs.Bool("json", false, "output presets as JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	list := tuipreset.List()
	if *asJSON {
		b, _ := json.MarshalIndent(list, "", "  ")
		fmt.Println(string(b))
		return nil
	}
	for _, p := range list {
		fmt.Printf("%-12s mode=%-10s sub=%q args=%q env=%v\n", p.Name, p.ScreenMode, p.Subcommand, p.Args, p.Env)
	}
	return nil
}

func cmdProbe(args []string) error {
	fs := flag.NewFlagSet("probe", flag.ExitOnError)
	cols := fs.Int("cols", 120, "PTY columns")
	rows := fs.Int("rows", 40, "PTY rows")
	cwd := fs.String("cwd", "", "working directory")
	outDir := fs.String("out", "", "directory to save capture artifacts")
	duration := fs.Duration("duration", 20*time.Second, "maximum total run duration")
	waitReady := fs.Duration("wait", 4*time.Second, "max wait before first prompt")
	turnWait := fs.Duration("turn-wait", 8*time.Second, "quiet settle wait after each prompt")
	keyDelay := fs.Duration("key-delay", 1*time.Second, "delay after each --key")
	rawPaste := fs.Bool("raw-paste", false, "write prompt directly without bracketed paste")
	presetName := fs.String("preset", "", "apply declarative TUI presentation preset from internal/tuipreset")
	showOutline := fs.Bool("outline", false, "also print parsed document outline")
	var sends, keys, envs, unsets multiFlag
	fs.Var(&sends, "send", "prompt to send (repeatable)")
	fs.Var(&keys, "key", "key to send before prompts: enter, esc, up, down, tab, ctrl+c (repeatable)")
	fs.Var(&envs, "env", "extra K=V environment variable (repeatable)")
	fs.Var(&unsets, "unset", "environment variable to unset (repeatable)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	cmdArgs := fs.Args()
	if len(cmdArgs) == 0 {
		return errors.New("missing command after --")
	}
	extraEnvs := []string(envs)
	if *presetName != "" {
		preset, ok := tuipreset.Lookup(*presetName)
		if !ok {
			return fmt.Errorf("unknown preset %q (run 'tuidoc presets' to list)", *presetName)
		}
		cmdArgs, extraEnvs = preset.Apply(cmdArgs, extraEnvs)
	}

	if *outDir != "" {
		if err := os.MkdirAll(*outDir, 0o755); err != nil {
			return err
		}
	}
	journalPath := filepath.Join(os.TempDir(), fmt.Sprintf("tuidoc-probe-%d.jsonl", time.Now().UnixNano()))
	if *outDir != "" {
		journalPath = filepath.Join(*outDir, "termlog.jsonl")
		_ = os.Remove(journalPath)
	} else {
		defer os.Remove(journalPath)
	}
	tlog, err := termlog.Open(journalPath)
	if err != nil {
		return err
	}
	defer tlog.Close()

	env := buildEnv(os.Environ(), extraEnvs, unsets)
	term, err := pty.Start(pty.Command{
		Path: cmdArgs[0],
		Args: cmdArgs[1:],
		Dir:  *cwd,
		Env:  env,
		Size: pty.Size{Cols: uint16(*cols), Rows: uint16(*rows)},
	})
	if err != nil {
		return err
	}
	defer term.Shutdown(2 * time.Second)

	var (
		mu          sync.Mutex
		pendingSeal []vt.Line
		erased      bool
		states      []string
		lastState   string
		lastOutput  = time.Now()
		replies     []byte // what vt answered during the current Write, under mu
		writeMu     sync.Mutex
	)
	writePTY := func(b []byte) {
		writeMu.Lock()
		defer writeMu.Unlock()
		_ = term.SetWriteDeadline(time.Now().Add(2 * time.Second))
		_, _ = term.Write(b)
	}

	v, err := vt.New(vt.Options{
		Size: vt.Size{Cols: *cols, Rows: *rows},
		Events: vt.Events{
			Reply: func(b []byte) { replies = append(replies, b...) },
			ProgramStatus: func(ps vt.ProgramStatus) {
				st := stateName(ps.State)
				if ps.ID != "" {
					st += ":" + ps.ID
				}
				states = append(states, st)
				if ps.ID == "" {
					lastState = stateName(ps.State)
				}
			},
			Sealed: func(ls []vt.Line) {
				pendingSeal = append(pendingSeal, ls...)
			},
			EraseScrollback: func() {
				erased = true
			},
		},
	})
	if err != nil {
		return err
	}

	tlog.Begin(false, strings.Join(cmdArgs, " "))
	var frames []frameRecord
	var framesMu sync.Mutex
	startTime := time.Now()
	snap, unsub := tlog.Subscribe(func(op termlog.Op) {
		if op.Type != "frame" {
			return
		}
		framesMu.Lock()
		defer framesMu.Unlock()
		frames = append(frames, frameRecord{
			TSMs: time.Since(startTime).Milliseconds(),
			Alt:  op.Alt,
			Seal: op.Seal,
		})
	})
	_ = snap
	defer unsub()

	// Pump PTY stdout into VT.
	readDone := make(chan struct{})
	go func() {
		defer close(readDone)
		buf := make([]byte, 32*1024)
		for {
			n, rerr := term.Read(buf)
			if n > 0 {
				// The answers go back in one write, in the order of the
				// queries: Claude Code takes the DA1 answer as the end of
				// its round and counts the rest as unanswered.
				mu.Lock()
				_, _ = v.Write(buf[:n])
				lastOutput = time.Now()
				out := replies
				replies = nil
				mu.Unlock()
				if len(out) > 0 {
					writePTY(out)
				}
			}
			if rerr != nil {
				return
			}
		}
	}()

	// Periodic frame sampler (50ms, deferred while synchronized output is active).
	var recorded []frameRecord
	var recMu sync.Mutex
	var vp tuidoc.Viewport

	sampleFrame := func(force bool) {
		mu.Lock()
		if !force && v.Synchronized() {
			mu.Unlock()
			return
		}
		seals := pendingSeal
		pendingSeal = nil
		wasErased := erased
		erased = false
		lines := v.Lines()
		alt := v.AltScreen()
		mu.Unlock()

		if len(seals) > 0 {
			tlog.Seal(seals)
		}
		if wasErased {
			tlog.EraseScrollback()
		}
		tlog.Frame(lines, alt)

		// Capture full rows for portable offline replay in frames.jsonl.
		curSnap, cancel := tlog.Subscribe(func(termlog.Op) {})
		cancel()
		var sealRows []termlog.Row
		if len(seals) > 0 {
			// Take newly appended tail from curSnap.Sealed.
			recMu.Lock()
			prevN := 0
			for _, fr := range recorded {
				prevN += len(fr.Seal)
			}
			if len(curSnap.Sealed) > prevN {
				sealRows = append([]termlog.Row(nil), curSnap.Sealed[prevN:]...)
			}
			recMu.Unlock()
		}
		if alt && len(curSnap.Screen) > 0 {
			vp.Push(curSnap.Screen)
		}
		recMu.Lock()
		if len(recorded) == 0 || len(sealRows) > 0 || alt != recorded[len(recorded)-1].Alt || !rowsEqual(curSnap.Screen, recorded[len(recorded)-1].Screen) {
			recorded = append(recorded, frameRecord{
				TSMs:   time.Since(startTime).Milliseconds(),
				Alt:    alt,
				Seal:   sealRows,
				Screen: curSnap.Screen,
			})
		}
		recMu.Unlock()
	}

	stopSampler := make(chan struct{})
	samplerDone := make(chan struct{})
	go func() {
		defer close(samplerDone)
		tk := time.NewTicker(50 * time.Millisecond)
		defer tk.Stop()
		for {
			select {
			case <-tk.C:
				sampleFrame(false)
			case <-stopSampler:
				sampleFrame(true)
				return
			}
		}
	}()

	// Drive optional keys and prompts.
	deadline := time.Now().Add(*duration)
	waitUntilReady := func(maxWait time.Duration) {
		end := time.Now().Add(maxWait)
		if end.After(deadline) {
			end = deadline
		}
		for time.Now().Before(end) {
			select {
			case <-readDone:
				return
			case <-time.After(100 * time.Millisecond):
			}
			mu.Lock()
			st := lastState
			quiet := time.Since(lastOutput)
			mu.Unlock()
			if st == "idle" || st == "done" {
				time.Sleep(300 * time.Millisecond)
				return
			}
			if len(states) == 0 && quiet >= 1500*time.Millisecond && time.Since(startTime) >= 1500*time.Millisecond {
				return
			}
		}
	}

	if len(keys) > 0 || len(sends) > 0 {
		waitUntilReady(*waitReady)
	}
	for _, k := range keys {
		if time.Now().After(deadline) {
			break
		}
		if b := decodeKey(k); len(b) > 0 {
			writePTY(b)
			time.Sleep(*keyDelay)
		}
	}
	for _, prompt := range sends {
		if time.Now().After(deadline) {
			break
		}
		mu.Lock()
		var payload []byte
		if *rawPaste {
			payload = append([]byte(prompt), '\r')
		} else {
			p, perr := v.EncodePaste(prompt)
			if perr != nil {
				payload = append([]byte(prompt), '\r')
			} else {
				payload = append(p, '\r')
			}
		}
		mu.Unlock()
		tlog.OpenEpoch(termlog.OriginGUI, "", prompt)
		writePTY(payload)
		sentAt := time.Now()
		sawWorking := false
		for time.Now().Before(deadline) {
			select {
			case <-readDone:
				goto doneDriving
			case <-time.After(150 * time.Millisecond):
			}
			mu.Lock()
			st := lastState
			quiet := time.Since(lastOutput)
			mu.Unlock()
			if st == "working" {
				sawWorking = true
				tlog.Working()
			}
			if sawWorking && (st == "done" || st == "idle") && quiet >= 1*time.Second {
				break
			}
			if !sawWorking && quiet >= *turnWait && time.Since(sentAt) >= *turnWait {
				break
			}
			if sawWorking && quiet >= *turnWait+4*time.Second {
				break
			}
		}
	}
doneDriving:
	if len(sends) == 0 && len(keys) == 0 {
		rem := time.Until(deadline)
		if rem > 0 {
			select {
			case <-readDone:
			case <-time.After(rem):
			}
		}
	}

	close(stopSampler)
	<-samplerDone

	// Final snapshot before shutting down child so live screen is preserved.
	finalSnap, cancelFinal := tlog.Subscribe(func(termlog.Op) {})
	cancelFinal()
	for more := finalSnap.More; more && len(finalSnap.Sealed) > 0; {
		pg := tlog.Page(finalSnap.Sealed[0].ID, 2000)
		if len(pg) == 0 {
			break
		}
		finalSnap.Sealed = append(pg, finalSnap.Sealed...)
	}

	mu.Lock()
	oscStates := append([]string(nil), states...)
	mu.Unlock()

	recMu.Lock()
	allFrames := append([]frameRecord(nil), recorded...)
	recMu.Unlock()

	if *outDir != "" && len(allFrames) > 0 {
		var buf bytes.Buffer
		enc := json.NewEncoder(&buf)
		for _, fr := range allFrames {
			_ = enc.Encode(fr)
		}
		_ = os.WriteFile(filepath.Join(*outDir, "frames.jsonl"), buf.Bytes(), 0o644)
	}

	mode, doc, prof, sealedUsed, screenUsed := evaluateCapture(finalSnap.Sealed, finalSnap.Screen, finalSnap.Alt, &vp)
	m := computeMetrics(mode, doc, prof, oscStates, len(allFrames), sealedUsed, screenUsed)

	if *outDir != "" {
		if err := writeArtifacts(*outDir, allFrames, sealedUsed, screenUsed, finalSnap.Alt, doc, m); err != nil {
			return err
		}
	}
	b, _ := json.MarshalIndent(m, "", "  ")
	fmt.Println(string(b))
	if *showOutline {
		fmt.Println("\n--- OUTLINE ---")
		fmt.Print(renderOutline(doc))
	}
	return nil
}

func cmdParse(args []string) error {
	fs := flag.NewFlagSet("parse", flag.ExitOnError)
	asJSON := fs.Bool("json", false, "output full Doc JSON")
	showOutline := fs.Bool("outline", false, "output human-readable Doc outline")
	outDir := fs.String("out", "", "optional directory to save parsed artifacts")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("expected exactly one input file path")
	}
	path := fs.Arg(0)

	var (
		mode       string
		doc        tuidoc.Doc
		prof       tuidoc.Profile
		sealedUsed []termlog.Row
		screenUsed []termlog.Row
		altFinal   bool
		frameCount int
		oscStates  []string
		err        error
	)
	switch {
	case strings.HasSuffix(path, ".trace.gz"):
		mode, doc, prof, sealedUsed, screenUsed, altFinal, frameCount, oscStates, err = parseTraceGZ(path)
	case strings.HasSuffix(path, ".sse"):
		mode, doc, prof, sealedUsed, screenUsed, altFinal, frameCount, err = parseSSE(path)
	default:
		mode, doc, prof, sealedUsed, screenUsed, altFinal, frameCount, err = parseJSONL(path)
	}
	if err != nil {
		return err
	}
	m := computeMetrics(mode, doc, prof, oscStates, frameCount, sealedUsed, screenUsed)
	if *outDir != "" {
		if err := os.MkdirAll(*outDir, 0o755); err != nil {
			return err
		}
		if err := writeArtifacts(*outDir, nil, sealedUsed, screenUsed, altFinal, doc, m); err != nil {
			return err
		}
	}
	if *asJSON {
		b, _ := json.MarshalIndent(doc, "", "  ")
		fmt.Println(string(b))
		return nil
	}
	b, _ := json.MarshalIndent(m, "", "  ")
	fmt.Println(string(b))
	if *showOutline {
		fmt.Println("\n--- OUTLINE ---")
		fmt.Print(renderOutline(doc))
	}
	return nil
}

func evaluateCapture(sealed, screen []termlog.Row, alt bool, vp *tuidoc.Viewport) (string, tuidoc.Doc, tuidoc.Profile, []termlog.Row, []termlog.Row) {
	if alt && vp != nil && vp.Active(len(sealed) > 0) {
		vSealed, vScreen := vp.State()
		allSealed := append(append([]termlog.Row(nil), sealed...), vSealed...)
		doc, prof := tuidoc.ParseWithProfile(allSealed, vScreen, false)
		if doc.Live != nil {
			doc.Live.Alt = true
		}
		return "alt-screen-viewport", doc, prof, allSealed, vScreen
	}
	doc, prof := tuidoc.ParseWithProfile(sealed, screen, alt)
	mode := "inline"
	if alt {
		if len(doc.Turns) > 0 {
			mode = "alt-screen-live"
		} else {
			mode = "alt-screen-dialog"
		}
	}
	return mode, doc, prof, sealed, screen
}

func parseJSONL(path string) (string, tuidoc.Doc, tuidoc.Profile, []termlog.Row, []termlog.Row, bool, int, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", tuidoc.Doc{}, tuidoc.Profile{}, nil, nil, false, 0, err
	}
	var sealed []termlog.Row
	var screen []termlog.Row
	var alt bool
	var vp tuidoc.Viewport
	frames := 0
	for _, ln := range bytes.Split(bytes.TrimSpace(b), []byte("\n")) {
		if len(bytes.TrimSpace(ln)) == 0 {
			continue
		}
		var probe struct {
			Row    *termlog.Row  `json:"row"`
			Screen []termlog.Row `json:"screen"`
			Seal   []termlog.Row `json:"seal"`
			Alt    bool          `json:"alt"`
			TSMs   *int64        `json:"ts_ms"`
		}
		if err := json.Unmarshal(ln, &probe); err != nil {
			return "", tuidoc.Doc{}, tuidoc.Profile{}, nil, nil, false, 0, err
		}
		if probe.Row != nil {
			sealed = append(sealed, *probe.Row)
			continue
		}
		if probe.TSMs != nil || probe.Screen != nil || probe.Seal != nil {
			frames++
			if len(probe.Seal) > 0 {
				sealed = append(sealed, probe.Seal...)
			}
			screen, alt = probe.Screen, probe.Alt
			if alt && len(screen) > 0 {
				vp.Push(screen)
			}
		}
	}
	mode, doc, prof, su, scu := evaluateCapture(sealed, screen, alt, &vp)
	return mode, doc, prof, su, scu, alt, frames, nil
}

func parseSSE(path string) (string, tuidoc.Doc, tuidoc.Profile, []termlog.Row, []termlog.Row, bool, int, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", tuidoc.Doc{}, tuidoc.Profile{}, nil, nil, false, 0, err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 16<<20)
	var event string
	var sealed []termlog.Row
	byID := map[termlog.RowID]termlog.Row{}
	var ids []termlog.RowID
	var alt bool
	var vp tuidoc.Viewport
	frames := 0
	for sc.Scan() {
		line := sc.Text()
		switch {
		case strings.HasPrefix(line, "event: "):
			event = strings.TrimPrefix(line, "event: ")
		case strings.HasPrefix(line, "data: "):
			data := []byte(strings.TrimPrefix(line, "data: "))
			if event == "snapshot" {
				var snap termlog.Snapshot
				if err := json.Unmarshal(data, &snap); err != nil {
					return "", tuidoc.Doc{}, tuidoc.Profile{}, nil, nil, false, 0, err
				}
				sealed = append(sealed, snap.Sealed...)
				ids = ids[:0]
				for _, r := range snap.Screen {
					byID[r.ID] = r
					ids = append(ids, r.ID)
				}
				alt = snap.Alt
				frames++
				if alt && len(snap.Screen) > 0 {
					vp.Push(snap.Screen)
				}
				continue
			}
			var op termlog.Op
			if err := json.Unmarshal(data, &op); err != nil {
				return "", tuidoc.Doc{}, tuidoc.Profile{}, nil, nil, false, 0, err
			}
			if op.Type == "frame" {
				frames++
				sealed = append(sealed, op.Seal...)
				for _, r := range op.Rows {
					byID[r.ID] = r
				}
				ids, alt = op.Screen, op.Alt
				if alt && len(ids) > 0 {
					cur := make([]termlog.Row, len(ids))
					for i, id := range ids {
						cur[i] = byID[id]
					}
					vp.Push(cur)
				}
			}
		}
	}
	if err := sc.Err(); err != nil {
		return "", tuidoc.Doc{}, tuidoc.Profile{}, nil, nil, false, 0, err
	}
	screen := make([]termlog.Row, len(ids))
	for i, id := range ids {
		screen[i] = byID[id]
	}
	mode, doc, prof, su, scu := evaluateCapture(sealed, screen, alt, &vp)
	return mode, doc, prof, su, scu, alt, frames, nil
}

func parseTraceGZ(path string) (string, tuidoc.Doc, tuidoc.Profile, []termlog.Row, []termlog.Row, bool, int, []string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", tuidoc.Doc{}, tuidoc.Profile{}, nil, nil, false, 0, nil, err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return "", tuidoc.Doc{}, tuidoc.Profile{}, nil, nil, false, 0, nil, err
	}
	defer gz.Close()
	br := bufio.NewReader(gz)
	magic := make([]byte, 8)
	if _, err := io.ReadFull(br, magic); err != nil {
		return "", tuidoc.Doc{}, tuidoc.Profile{}, nil, nil, false, 0, nil, err
	}
	if string(magic) != "BMTRACE\x01" {
		return "", tuidoc.Doc{}, tuidoc.Profile{}, nil, nil, false, 0, nil, fmt.Errorf("unexpected trace magic %q", magic)
	}

	tmp := filepath.Join(os.TempDir(), fmt.Sprintf("tuidoc-trace-%d.jsonl", time.Now().UnixNano()))
	defer os.Remove(tmp)
	tlog, err := termlog.Open(tmp)
	if err != nil {
		return "", tuidoc.Doc{}, tuidoc.Profile{}, nil, nil, false, 0, nil, err
	}
	defer tlog.Close()

	var pending []vt.Line
	var erased bool
	var oscStates []string
	v, err := vt.New(vt.Options{
		Size: vt.Size{Cols: 120, Rows: 40},
		Events: vt.Events{
			ProgramStatus: func(ps vt.ProgramStatus) {
				oscStates = append(oscStates, stateName(ps.State))
			},
			Sealed:          func(ls []vt.Line) { pending = append(pending, ls...) },
			EraseScrollback: func() { erased = true },
		},
	})
	if err != nil {
		return "", tuidoc.Doc{}, tuidoc.Profile{}, nil, nil, false, 0, nil, err
	}
	tlog.Begin(false, filepath.Base(path))
	var vp tuidoc.Viewport
	var elapsedUS, lastFrameUS uint64
	frames := 0
	flushFrame := func() {
		if len(pending) > 0 {
			tlog.Seal(pending)
			pending = nil
		}
		if erased {
			tlog.EraseScrollback()
			erased = false
		}
		alt := v.AltScreen()
		tlog.Frame(v.Lines(), alt)
		frames++
		if alt {
			s, c := tlog.Subscribe(func(termlog.Op) {})
			c()
			if len(s.Screen) > 0 {
				vp.Push(s.Screen)
			}
		}
	}

	for {
		kind, err := br.ReadByte()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return "", tuidoc.Doc{}, tuidoc.Profile{}, nil, nil, false, 0, nil, err
		}
		dt, err := binary.ReadUvarint(br)
		if err != nil {
			return "", tuidoc.Doc{}, tuidoc.Profile{}, nil, nil, false, 0, nil, err
		}
		elapsedUS += dt
		switch kind {
		case 1: // output
			n, err := binary.ReadUvarint(br)
			if err != nil {
				return "", tuidoc.Doc{}, tuidoc.Profile{}, nil, nil, false, 0, nil, err
			}
			buf := make([]byte, n)
			if _, err := io.ReadFull(br, buf); err != nil {
				return "", tuidoc.Doc{}, tuidoc.Profile{}, nil, nil, false, 0, nil, err
			}
			_, _ = v.Write(buf)
			if !v.Synchronized() && elapsedUS-lastFrameUS >= 33_000 {
				flushFrame()
				lastFrameUS = elapsedUS
			}
		case 2: // resize
			cols, _ := binary.ReadUvarint(br)
			rows, _ := binary.ReadUvarint(br)
			_ = v.Resize(vt.Size{Cols: int(cols), Rows: int(rows)})
		case 3: // phase
			n, _ := binary.ReadUvarint(br)
			buf := make([]byte, n)
			_, _ = io.ReadFull(br, buf)
			if string(buf) == "redraw" {
				goto doneTrace
			}
		default:
			return "", tuidoc.Doc{}, tuidoc.Profile{}, nil, nil, false, 0, nil, fmt.Errorf("unknown record kind %d", kind)
		}
	}
doneTrace:
	flushFrame()
	snap, cancel := tlog.Subscribe(func(termlog.Op) {})
	cancel()
	for more := snap.More; more && len(snap.Sealed) > 0; {
		pg := tlog.Page(snap.Sealed[0].ID, 2000)
		if len(pg) == 0 {
			break
		}
		snap.Sealed = append(pg, snap.Sealed...)
	}
	mode, doc, prof, su, scu := evaluateCapture(snap.Sealed, snap.Screen, snap.Alt, &vp)
	return mode, doc, prof, su, scu, snap.Alt, frames, oscStates, nil
}

func computeMetrics(mode string, doc tuidoc.Doc, prof tuidoc.Profile, oscStates []string, frames int, sealed, screen []termlog.Row) metrics {
	m := metrics{
		Mode:          mode,
		Profile:       prof,
		OSC7501States: oscStates,
		Frames:        frames,
		SealedRows:    len(sealed),
		ScreenRows:    len(screen),
		Turns:         len(doc.Turns),
		HasHeader:     doc.Header != nil,
		Blocks:        map[string]int{},
	}
	if doc.Live != nil {
		m.HasLiveStatus = doc.Live.Status != ""
		m.HasLiveDraft = doc.Live.Draft != ""
		m.HasLiveDialog = len(doc.Live.Dialog) > 0
	}
	for _, r := range sealed {
		if strings.TrimSpace(rowPlain(r)) != "" {
			m.NonBlankTotalRows++
		}
	}
	for _, r := range screen {
		if strings.TrimSpace(rowPlain(r)) != "" {
			m.NonBlankTotalRows++
		}
	}
	var countBlocks func([]tuidoc.Block)
	countBlocks = func(bs []tuidoc.Block) {
		for _, b := range bs {
			m.Blocks[string(b.T)]++
			for _, it := range b.Items {
				countBlocks(it)
			}
			countBlocks(b.Blocks)
		}
	}
	for _, tn := range doc.Turns {
		if tn.User != nil && strings.TrimSpace(tn.User.Text) != "" {
			m.UserMsgs++
		}
		for _, it := range tn.Items {
			switch it.Kind {
			case tuidoc.KindText:
				m.TextItems++
				countBlocks(it.Blocks)
			case tuidoc.KindTool:
				m.ToolItems++
			case tuidoc.KindNotice:
				m.NoticeItems++
			case tuidoc.KindRaw:
				m.RawItems++
				for _, r := range it.Rows {
					if strings.TrimSpace(rowPlain(r)) != "" {
						m.RawRows++
					}
				}
			}
		}
	}
	if m.NonBlankTotalRows > 0 {
		m.RawRatio = float64(m.RawRows) / float64(m.NonBlankTotalRows)
	}
	return m
}

func writeArtifacts(dir string, frames []frameRecord, sealed, screen []termlog.Row, alt bool, doc tuidoc.Doc, m metrics) error {
	if len(frames) > 0 {
		var fb bytes.Buffer
		enc := json.NewEncoder(&fb)
		for _, fr := range frames {
			if err := enc.Encode(fr); err != nil {
				return err
			}
		}
		if err := os.WriteFile(filepath.Join(dir, "frames.jsonl"), fb.Bytes(), 0o644); err != nil {
			return err
		}
	}
	var plain, styled strings.Builder
	fmt.Fprintf(&plain, "=== SEALED (%d rows) ===\n", len(sealed))
	fmt.Fprintf(&styled, "=== SEALED (%d rows) ===\n", len(sealed))
	for i, r := range sealed {
		fmt.Fprintf(&plain, "%04d | %s\n", i, rowPlain(r))
		fmt.Fprintf(&styled, "%04d | %s\n", i, rowStyled(r))
	}
	fmt.Fprintf(&plain, "=== LIVE SCREEN (%d rows, alt=%v) ===\n", len(screen), alt)
	fmt.Fprintf(&styled, "=== LIVE SCREEN (%d rows, alt=%v) ===\n", len(screen), alt)
	for i, r := range screen {
		fmt.Fprintf(&plain, "%04d | %s\n", i, rowPlain(r))
		fmt.Fprintf(&styled, "%04d | %s\n", i, rowStyled(r))
	}
	if err := os.WriteFile(filepath.Join(dir, "screen.txt"), []byte(plain.String()), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "screen-styled.txt"), []byte(styled.String()), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "outline.txt"), []byte(renderOutline(doc)), 0o644); err != nil {
		return err
	}
	db, _ := json.MarshalIndent(doc, "", "  ")
	if err := os.WriteFile(filepath.Join(dir, "doc.json"), append(db, '\n'), 0o644); err != nil {
		return err
	}
	mb, _ := json.MarshalIndent(m, "", "  ")
	return os.WriteFile(filepath.Join(dir, "metrics.json"), append(mb, '\n'), 0o644)
}

func rowPlain(r termlog.Row) string {
	var b strings.Builder
	for _, s := range r.Spans {
		b.WriteString(s.T)
	}
	return strings.TrimRight(b.String(), " ")
}

func rowStyled(r termlog.Row) string {
	var b strings.Builder
	for _, s := range r.Spans {
		var parts []string
		if s.Fg != "" {
			parts = append(parts, "fg="+s.Fg)
		}
		if s.Bg != "" {
			parts = append(parts, "bg="+s.Bg)
		}
		if s.A != 0 {
			parts = append(parts, "a="+strconv.Itoa(int(s.A)))
		}
		if len(parts) > 0 {
			b.WriteString("{" + strings.Join(parts, ",") + "}")
		}
		b.WriteString(s.T)
	}
	return b.String()
}

func renderOutline(d tuidoc.Doc) string {
	var b strings.Builder
	if d.Header != nil {
		fmt.Fprintf(&b, "HEADER: product=%q version=%q model=%q cwd=%q notes=%q\n",
			d.Header.Product, d.Header.Version, d.Header.Model, d.Header.Cwd, d.Header.Notes)
	}
	for idx, tn := range d.Turns {
		fmt.Fprintf(&b, "\n--- TURN %d (%s, live=%v) ---\n", idx+1, tn.ID, tn.Live)
		if tn.User != nil {
			b.WriteString("> " + strings.ReplaceAll(tn.User.Text, "\n", " / ") + "\n")
		}
		for _, it := range tn.Items {
			switch it.Kind {
			case tuidoc.KindText:
				for _, bl := range it.Blocks {
					writeBlock(&b, bl, "")
				}
			case tuidoc.KindTool:
				fmt.Fprintf(&b, "[%s] %s %s (%s)", it.Tool, it.Verb, it.Target, it.Status)
				if it.More != nil {
					fmt.Fprintf(&b, " +%d(%s)", it.More.Lines, it.More.Hint)
				}
				b.WriteByte('\n')
				for _, o := range it.Output {
					b.WriteString("  | " + spansPlain(o) + "\n")
				}
				for _, st := range it.Steps {
					fmt.Fprintf(&b, "  - %s %s (%s)\n", st.Verb, st.Target, st.Status)
				}
				for _, dl := range it.Diff {
					fmt.Fprintf(&b, "  %d%s%s\n", dl.N, dl.Op, dl.Text)
				}
			case tuidoc.KindNotice:
				fmt.Fprintf(&b, "! %s: %s\n", it.Level, it.Text)
			case tuidoc.KindRaw:
				for _, r := range it.Rows {
					b.WriteString("~ " + rowPlain(r) + "\n")
				}
			}
		}
		if tn.Footer != nil {
			fmt.Fprintf(&b, "= %s (%s)\n", tn.Footer.Text, tn.Footer.Duration)
		}
	}
	if d.Live != nil {
		fmt.Fprintf(&b, "\nLIVE: alt=%v status=%q draft=%q dialog_rows=%d\n",
			d.Live.Alt, d.Live.Status, d.Live.Draft, len(d.Live.Dialog))
		for _, r := range d.Live.Dialog {
			b.WriteString("  ? " + rowPlain(r) + "\n")
		}
	}
	return b.String()
}

func writeBlock(b *strings.Builder, bl tuidoc.Block, ind string) {
	switch bl.T {
	case tuidoc.BlockParagraph:
		b.WriteString(ind + inlinesPlain(bl.C) + "\n")
	case tuidoc.BlockHeading:
		b.WriteString(ind + strings.Repeat("#", bl.Level) + " " + inlinesPlain(bl.C) + "\n")
	case tuidoc.BlockList, tuidoc.BlockOrdered:
		for k, item := range bl.Items {
			m := "- "
			if bl.T == tuidoc.BlockOrdered {
				m = strconv.Itoa(bl.Start+k) + ". "
			}
			for j, sub := range item {
				if j == 0 && sub.T == tuidoc.BlockParagraph {
					b.WriteString(ind + m + inlinesPlain(sub.C) + "\n")
					continue
				}
				writeBlock(b, sub, ind+"  ")
			}
		}
	case tuidoc.BlockCode:
		b.WriteString(ind + "```\n")
		for _, l := range bl.Lines {
			b.WriteString(ind + spansPlain(l) + "\n")
		}
		b.WriteString(ind + "```\n")
	case tuidoc.BlockQuote:
		for _, sub := range bl.Blocks {
			writeBlock(b, sub, ind+"> ")
		}
	case tuidoc.BlockTable:
		row := func(cells [][]tuidoc.Inline) string {
			parts := make([]string, len(cells))
			for i, c := range cells {
				parts[i] = inlinesPlain(c)
			}
			return ind + "| " + strings.Join(parts, " | ") + " |\n"
		}
		b.WriteString(row(bl.Head))
		if len(bl.Align) > 0 {
			b.WriteString(ind + "|" + strings.Join(bl.Align, "|") + "|\n")
		}
		for _, r := range bl.Rows {
			b.WriteString(row(r))
		}
	case tuidoc.BlockRule:
		b.WriteString(ind + "---\n")
	}
}

func inlinesPlain(in []tuidoc.Inline) string {
	var b strings.Builder
	for _, x := range in {
		switch x.T {
		case tuidoc.InlineStrong:
			b.WriteString("**" + x.V + "**")
		case tuidoc.InlineEm:
			b.WriteString("*" + x.V + "*")
		case tuidoc.InlineCode:
			b.WriteString("`" + x.V + "`")
		case tuidoc.InlineLink:
			b.WriteString("[" + x.V + "](" + x.Href + ")")
		default:
			b.WriteString(x.V)
		}
	}
	return b.String()
}

func spansPlain(spans []termlog.Span) string {
	var b strings.Builder
	for _, s := range spans {
		b.WriteString(s.T)
	}
	return b.String()
}

func rowsEqual(a, b []termlog.Row) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Wrap != b[i].Wrap || !slices.Equal(a[i].Spans, b[i].Spans) {
			return false
		}
	}
	return true
}

func buildEnv(base, extras, unsets []string) []string {
	drop := map[string]bool{
		"TMUX": true, "TMUX_PANE": true, "TERM_PROGRAM": true, "TERM_PROGRAM_VERSION": true,
	}
	for _, u := range unsets {
		drop[u] = true
	}
	overrides := map[string]string{
		"TERM": "xterm-256color",
	}
	for _, kv := range extras {
		if k, v, ok := strings.Cut(kv, "="); ok {
			overrides[k] = v
		}
	}
	var out []string
	seen := map[string]bool{}
	for _, kv := range base {
		k, _, _ := strings.Cut(kv, "=")
		if drop[k] {
			continue
		}
		if v, ok := overrides[k]; ok {
			out = append(out, k+"="+v)
			seen[k] = true
			continue
		}
		out = append(out, kv)
	}
	for k, v := range overrides {
		if !seen[k] {
			out = append(out, k+"="+v)
		}
	}
	return out
}

func stateName(s vt.ProgramState) string {
	switch s {
	case vt.ProgramIdle:
		return "idle"
	case vt.ProgramWorking:
		return "working"
	case vt.ProgramDone:
		return "done"
	case vt.ProgramBlocked:
		return "blocked"
	case vt.ProgramError:
		return "error"
	case vt.ProgramClear:
		return "clear"
	default:
		return strconv.Itoa(int(s))
	}
}

func decodeKey(k string) []byte {
	switch strings.ToLower(k) {
	case "enter", "return":
		return []byte("\r")
	case "esc", "escape":
		return []byte("\x1b")
	case "up":
		return []byte("\x1b[A")
	case "down":
		return []byte("\x1b[B")
	case "left":
		return []byte("\x1b[D")
	case "right":
		return []byte("\x1b[C")
	case "tab":
		return []byte("\t")
	case "ctrl+c", "^c":
		return []byte{3}
	case "ctrl+d", "^d":
		return []byte{4}
	default:
		return []byte(k)
	}
}
