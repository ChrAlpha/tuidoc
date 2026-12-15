# tuidoc

Run a coding agent's own TUI on a terminal, look only at what it draws, and get a chat GUI back.

tuidoc is the companion code of the article [只看屏幕：把 Coding Agent 的 TUI 还原成聊天界面](https://blog.ichr.me/post/agent-tui-vt-gui/) (Chinese). It runs Claude Code, Codex or another coding agent CLI on a Linux PTY, reads the agent's state from its own OSC 7501 reports, keeps the rows its terminal shows as a row log, and de-renders those rows into a conversation document: user messages, Markdown prose, tool calls, diffs, notices and the live status. It never reads a vendor protocol or transcript, so the official TUI stays usable next to the GUI, in the same process.

It is a research demo, not a product: the parser follows what today's TUIs draw, and a new CLI release can change that.

## Try it

Linux only. Go comes from `mise.toml`:

```sh
mise install
go build ./cmd/tuidoc
```

### Replay a recorded session, no agent needed

The repository carries PTY traces and row logs recorded from Claude Code 2.1.340 and Codex 0.175.0 against a scripted model; the prompts end in the scripted model's directives, such as `[[bench:md]]`, which pick its canned answer. `parse` replays one through the terminal core and the parser and prints the document as an outline:

```sh
./tuidoc parse --outline testdata/traces/claude-code-2.1.340-inline.trace.gz
./tuidoc parse --outline internal/tuidoc/testdata/claude-scripted.jsonl
./tuidoc parse --json internal/tuidoc/testdata/codex-scripted.jsonl   # the document itself
```

### Run agents behind the local console

```sh
./tuidoc serve --cwd ~/some/project
# open http://127.0.0.1:8787/
```

Pick a CLI, send the first message, and switch between the GUI (the screen read as a conversation) and the TUI (the real terminal in xterm.js) with Ctrl+J. The CLIs run with your own login and configuration; their first-run dialogs (folder trust, hook trust, permission prompts) show as a "needs you" card whose keys go to the terminal.

| Flag | Default | Meaning |
|---|---|---|
| `--state-dir` | `$XDG_STATE_HOME/tuidoc` or `~/.local/state/tuidoc` | session records, row logs and the console's session metadata |
| `--listen` | `127.0.0.1:8787` | the console's address; it must be a loopback address |
| `--cwd` | `.` | the working directory the page offers a new session |

The console has no authentication and drives programs that run commands as you. It therefore listens on loopback only, answers only requests whose `Host` is a loopback name (a DNS-rebinding page names its own host), and refuses unsafe cross-origin requests, so that a page of another site cannot post input to it.

### Probe any CLI

`probe` runs one CLI on a PTY, optionally sends prompts, prints adaptation metrics and saves the capture for `parse`:

```sh
./tuidoc presets                                   # the launch presets
./tuidoc probe --preset codex --send 'Say hi' --out /tmp/cap -- codex
./tuidoc parse --outline /tmp/cap/frames.jsonl
```

## Presets

A preset launches a CLI in its most linear, highest-signal presentation, using only that CLI's own flags, environment variables and settings: inline scrollback rather than the alternate screen, expanded tool output, a distinct user-message style, quiet startup. `tuidoc presets` lists them: aider, claude, codex, crush, gemini, goose, omp, opencode-v1, opencode-v2, pi and qwen. `serve` applies a preset's arguments and variables; it never writes the CLI's configuration files.

## How it works

```text
agent CLI ──PTY── internal/pty
                   │ bytes
                   ▼
              internal/vt ── answers terminal queries, reports OSC 7501 status
                   │ rows that scroll off the top (sealed) + the screen
                   ▼
            internal/termlog ── row identity, epochs, journal, reprint alignment
                   │ ops
                   ▼
            internal/tuidoc ── self-calibrating parser → conversation document
                   │
                   ▼
            cmd/tuidoc serve ── GUI (document) and TUI (xterm.js) over SSE
```

Input goes the other way through one writer: `internal/arbiter` holds one GUI message and types it, paste and Enter in one write, only when the agent's last OSC 7501 report says it is at rest, a report has come since the previous delivery, and nobody is typing in the TUI.

| Path | What it is |
|---|---|
| `internal/vt` | a trimmed Go port of [vtcore](https://github.com/akazwz/vtcore) (itself a port of Ghostty's terminal core): query replies, OSC 7501, modes, paste encoding, screen lines, sealed rows, ANSI repaint |
| `internal/pty` | Linux PTY: non-blocking master, process group and session kill, an environment-tag sweep for tool processes that leave the session |
| `internal/termlog` | the row log a GUI renders: row identity across frames, sealed rows, epochs, a JSONL journal, alignment of resume and redraw reprints |
| `internal/tuidoc` | the vendor-agnostic screen parser and the incremental tracker |
| `internal/tuipreset` | the launch presets |
| `internal/arbiter` | when the one held message may be typed, and when the stop key may be |
| `internal/session` | one CLI per session behind Start, Send, Stop and Terminate, with a terminal view and a row log |
| `cmd/tuidoc` | `serve`, `probe`, `parse` and `presets` |
| `web` | the console's page: native ES modules typed with JSDoc, no build step, embedded in the binary |
| `docs/findings.md` | the measured CLI behaviour the design rests on |

## Limits

- What the screen does not draw cannot be recovered: a link's address when only its text is shown, tool output folded into "+N lines", a command a TUI summarises as "Read 1 file", and history a full-screen TUI never draws.
- Agent state comes only from OSC 7501. A CLI that does not report it can be used through the TUI view, but messages from the GUI wait for a report and are never typed.
- A local slash command that opens a picker or a dialog (`/help`, `/model`) reports nothing, so the next GUI message waits until the agent reports again. Send slash commands through the TUI view.
- Every session runs at 120 × 40 and no viewer resizes it: Codex reprints its history on every resize.
- Restarting a session starts the CLI afresh. The history in the page stays; the CLI's own memory of the conversation does not, since tuidoc does not use vendor resume.

## Development

```sh
go vet ./... && go test -race -count=1 ./...
```

The tests need no vendor CLI and no network: the session and console tests re-execute the test binary as a fake agent. `AGENTS.md` describes the package boundaries.

## License

MIT, see `LICENSE`. `internal/vt` derives from vtcore and Ghostty, and carries Unicode data; their notices are in `third_party/`.
