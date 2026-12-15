# AGENTS.md

Guide for agents working in this repository.

## Goal

tuidoc runs a coding agent CLI on a Linux PTY and reads its screen back as a conversation, without vendor protocols or transcripts. `README.md` explains the pipeline and the commands; `docs/findings.md` holds the measured CLI behaviour the design rests on.

## Hard constraints

1. Linux only.
2. `internal/vt` is [vtcore](https://github.com/akazwz/vtcore) trimmed into an internal package; upstream notices stay in `third_party/`.
3. Agent state comes only from the agent's OSC 7501 reports, never from screen text, titles or output timing.
4. History comes only from what the terminal shows: no transcript, hook or vendor session protocol.
5. `internal/tuidoc` never branches on a vendor or agent name and hardcodes no theme colour; launch-side differences belong in `internal/tuipreset`.
6. The module depends on the Go standard library and `github.com/creack/pty` only.
7. No mechanism, state, option or defence without an explicit constraint or a reproduced failure, cited in `docs/findings.md`. Do not add an option to avoid choosing a default.

## Layout and ownership

| Package | Owns | Must not |
|---|---|---|
| `pty` | spawn on a PTY at a size, read, write with a deadline, `Shutdown(grace)`, `KillTagged` | know about agents or what the terminal shows |
| `vt` | parse output, answer queries (via `Events.Reply`), report OSC 7501, keep modes and the kitty stack, `EncodePaste`, `KittyKeyboardFlags`, `PaintANSI`, the screen as `Lines`, the rows that leave the primary screen (`Events.Sealed`), ED 3 (`Events.EraseScrollback`) | write to the PTY itself |
| `termlog` | row identity across frames, sealed rows, epochs and their turn mark, the replay window, the journal of one session, snapshots and ordered ops for subscribers, pages of sealed rows | see bytes or terminals; decide when a frame is taken |
| `tuidoc` | the self-calibrating screen parser, the alt-screen viewport stitcher, the document wire form, the tracker that keeps a document current from row-log ops | see bytes; drop a row it does not recognize |
| `tuipreset` | declarative launch presets (inline scrollback, tool detail, user contrast, quiet startup): flags, variables and the settings files a person may apply | start processes; write the user's configuration; use vendor protocols, hooks or transcripts |
| `arbiter` | the one held message, the ready gate, the at-rest gate, "a report since the last delivery", draft wait and notes quiet, the outcome mark, interrupt gating, one typing slot | see bytes or terminals; queue messages |
| `session` | session records, start and the refusal of another preset or cwd, the pump, the single PTY writer, status records, one terminal consumer, each session's row log and its frame loop, the child environment, tag sweeps, events | listen on the network, queue input, store events, authenticate callers |
| console (`cmd/tuidoc` serve, `web`) | HTTP routes, the page, session metadata, the input queue, fan-out of the terminal, row log and document, ID validation and the loopback and cross-origin guard at the boundary | contain runtime logic a session needs |

## Conventions

- Conventional Commits (`type(scope): summary`). No AI co-author or `Generated-by` trailers.
- Go from `mise.toml`. Code is gofmt-formatted and `go vet`-clean; code and comments are plain English.
- The page (`web`) is native ES modules typed with JSDoc: no build step and no dependency besides xterm.js. `npx -p typescript tsc -p web/jsconfig.json` checks it.
- Errors are wrapped with `%w`. Required dependencies are wired in constructors, without nil guards.
- Tests are deterministic and pass under `-race`. Timing logic is tested with `testing/synctest`, not sleeps.
- A new measurement goes into `docs/findings.md` with the CLI versions and how it was observed. When behaviour, commands or layout change, update `README.md`, `AGENTS.md` and `docs/findings.md` in the same change.

## Verification

1. `go vet ./... && go test -race -count=1 ./...`: no vendor CLI or network; the session and console tests re-execute the test binary as a fake agent.
2. `tuidoc parse` over the captures in `testdata/traces` and `internal/tuidoc/testdata`.
3. `tuidoc serve` with real CLIs, walked in a browser: GUI and TUI views, a first-run dialog through the needs-you card, a delivery, a stop.
