# Findings

Measured behaviour of the coding agent CLIs that the design rests on. Unless a section says otherwise, the CLIs were Claude Code 2.1.340 and Codex 0.175.0 on Linux x86_64, run on a PTY of 120 × 40 with `TERM=xterm-256color`, with the variables of any hosting agent (`CLAUDE*`, `CODEX_*`), tmux and `TERM_PROGRAM*` removed, and measured in December 2026. Where a fact comes from a one-off reproduction, the section says how many runs showed it.

## 1. OSC 7501 is the status source

A report is `OSC 7501 ; state=<state>[:app=<app>][:kind=<kind>][:msg=<base64>][:id=<child id>]`. Every report except `clear` carried `app`. States seen: `idle`, `working`, `blocked`, `done`, `clear`; the only kind seen was `permission`.

| | Claude Code | Codex |
|---|---|---|
| When it reports | only after the terminal answers `ESC ] 7501 ; ? BEL`; a run that answered every other query but not this one got no report | always, with no query and nothing answered |
| Terminator, app | BEL, `app=claude-code` | ST, `app=codex` |
| First report | `idle` 10 ms after the probe reply, or when a dialog closes | `idle` 0.16–0.42 s after a warm start |
| Prompt submitted | `working` 13–15 ms after the Enter byte | `working` within 1 ms |
| Tool running | `working` with `msg` ("Creating empty probe file") | no `msg` seen |
| Approval needed | `blocked`, `kind=permission`, `msg` "approve Bash: touch probe-blocked.txt" | `blocked`, `kind=permission` |
| Turn finished | `done` | `done` |
| From `done` to `idle` | never before the next prompt, through focus changes, keys and 60 s idle | at the next input |
| Esc on a blocked prompt | `idle` 10 ms later | `working`, then `idle` |
| Exit | `state=clear`, sent twice | `state=clear` |

- Codex reports its folder-trust screen only as a child record, `state=blocked:app=codex:kind=permission:id=startup/trust`, cleared by `state=clear:id=startup/trust`; no root record comes with it.
- Claude Code's first root report in an untrusted folder is `blocked`, `msg` "trust this folder".
- Claude Code's onboarding, login and bypass-warning screens and Codex's login screen report nothing. Older releases (Claude Code 2.1.311, Codex 0.167.2) report nothing at their folder-trust dialogs either.
- While a Claude Code background task lives (a Bash command run with `run_in_background`), the root report stays `working`, with `msg` "1 shell still running", after the turn's final answer, and the stop key changes nothing (3 reproductions). With `CLAUDE_CODE_DISABLE_BACKGROUND_TASKS=1` the Bash tool has no `run_in_background` and the status returns to `done` after a turn.
- A slash command that only opens local UI reports nothing: `/help` opened Claude Code's dialog and a message typed after it got no report; Codex's `/clear` reported nothing either. In a build that typed the next message anyway, `/help`'s dialog swallowed every later message until a person closed it, and `/model`'s picker took the next message's Enter as its choice and saved it as the default model.
- A turn that ends within a moment can go unreported: Claude Code took a message right after the previous `done`, a scripted model answered at once ("Brewed for 0s"), and no report came for it, neither `working` nor `done` (in 1–2 of 5 runs under load; never with Codex).
- No OSC 133, OSC 9 or 777 notification, or BEL came from either CLI. OSC 0 titles carry human text (spinners, generated titles).

Design: status comes only from OSC 7501. The effective state is `blocked` if any record is blocked, else the root record's; `ready` is the first root report that is not blocked; `done` takes input like `idle`. A first-run screen that reports nothing surfaces as `ready_timeout` after 60 s. The claude preset turns background tasks off. A message is typed only after a report has come since the previous delivery, so slash commands go through the TUI view, and a silent turn holds the next GUI message until the next report.

## 2. Startup queries, and what happens when nobody answers

Claude Code:

- Round 1, in one write, about 0.11–0.24 s after a warm spawn: XTVERSION `CSI > 0 q`, the kitty keyboard query `CSI ? u`, `OSC 7501 ; ? BEL` and DA1 `CSI c` as a sentinel.
- Round 2, only after an XTVERSION reply: DECRQM `?2026`, the kitty graphics query, `CSI 16 t`, DECRQM `?1016` and DA1 again.
- Every screen it mounts probes again.
- With nothing answered it does not hang, but it loses OSC 7501 status, the kitty keyboard and synchronized output.

Codex:

- `CSI ? 2004 h` is its first output. At about 0.07–0.09 s, in one burst: `CSI > 4 ; 0 m`, the kitty push `CSI > 7 u`, `CSI ? u`, DECRQM, DA1, CPR `CSI 6 n`, `OSC 10 ; ?` and `OSC 11 ; ?`.
- With nothing answered it waits about 0.26 s, then runs normally and still reports OSC 7501.
- Answering OSC 10/11 starts a colour-dependent animation that redraws about 7 times a second for about 15 s. Quiet output is no sign of readiness.
- CPR comes once, before anything is drawn; none follows a resize.

Design: `internal/vt` answers DA1, CPR, XTVERSION, the kitty keyboard query, DECRQM, size reports and the OSC 7501 query next to the PTY, in stream order. OSC 10/11 stay unanswered. A terminal behind tmux loses the status: tmux answers XTVERSION and DA1 but not the OSC 7501 probe.

## 3. First-run dialogs

| Dialog | Claude Code | Codex |
|---|---|---|
| Folder trust | per git root; the default answer "No, exit" makes a bare Enter exit, printing "Claude Code didn't start because this folder isn't trusted."; reported as a root `blocked` record | in an untrusted folder; Enter on "1. Trust and continue" saves the trust; reported as the child record `startup/trust` |
| Hook trust | — | when the user's configuration holds hooks that are new or changed: "Hooks need review" with "Continue without trusting" as an option |
| Onboarding and login, fresh home | a text-style picker, then "Select login method"; no OSC 7501 | an alternate-screen sign-in; no OSC 7501 |

Design: nothing is pre-seeded. The dialogs are answered through the needs-you card, whose keys go to the terminal, or in the TUI view.

## 4. Modes and input

| | Claude Code | Codex |
|---|---|---|
| Screen | alternate screen `?1049h`, none with `CLAUDE_CODE_DISABLE_ALTERNATE_SCREEN=1` | an inline viewport with history inserted above it; `-c tui.alternate_screen="never"` keeps every view inline |
| Bracketed paste | `?2004h` | `?2004h` |
| Synchronized output | `?2026`, only if DECRQM 2026 was answered | around every frame |
| Keyboard | kitty `CSI > 5 u`, only if `CSI ? u` was answered | kitty `CSI > 7 u`, unconditionally |

- A bracketed paste followed by Enter is submitted by both, also in one write; a message of about 3,000 characters on 20 lines was submitted intact by both.
- Codex opens its file picker on a paste that ends in an @-mention, and an Enter 200 ms later picks the file instead of submitting (2 of 2). The paste and its Enter in one write are submitted intact.
- Claude Code given input 0.05 s after spawn, before its first report, kept the text but lost the Enter; the next paste was submitted joined to it.
- Keys under the kitty protocol: both accepted `CSI 27 u` (Esc) and `CSI 99 ; 5 u` (Ctrl+C).
- Keys typed into Codex 10 ms apart, then Enter, did not submit (a paste burst); typed at a person's speed they did.

Design: nothing is typed before `ready`; a delivery is one write, the paste and its Enter; the stop key is `CSI 27 u` when kitty flag 1 is pushed, else ESC. A person's keys in the TUI hold GUI deliveries for 60 s, or 3 s after Enter or Ctrl+C.

## 5. Quitting

- Claude Code: two Ctrl+C 0.3 s apart on an empty prompt exit with code 0; `/exit` exits within a second.
- Codex: one Ctrl+C on an empty composer exits with code 0 about 7 s later.

Design: terminate hangs up, waits up to 10 s, then kills the process group and session.

## 6. Tool commands leave the agent's session

The Bash tool shell of a running Claude Code had PGID = SID = its own PID and no controlling tty, while its parent sat in the terminal's session. A kill by process group and session therefore misses every tool command and whatever it left running. Codex's helper processes stayed in the PTY session.

Design: every program and its tools inherit `TUIDOC_SESSION_ID=<id>`; terminate, a self-exit and a new Host kill every same-user process whose environment holds it.

## 7. Late viewers

A fresh xterm.js that gets only the mode preamble and then live output stays blank or garbled: a resize nudge makes neither CLI redraw when the two sizes come back to back, and Codex's redraw after a resize clears the screen and the scrollback (`ESC [ 2 J ESC [ 3 J`) of every viewer. A paint of the terminal core's current screen (`PaintANSI`) matched a continuously attached view in every state tried on both CLIs. A paint taken while the output ends inside an escape sequence or a UTF-8 character ends with that unfinished sequence, so that the rest of it completes it.

Design: a viewer starts from `PaintANSI` at an output offset and continues from there without gap or overlap. No viewer resizes the session.

## 8. The row log

Measured over PTY traces of both CLIs (`testdata/traces`) answering a scripted model with a 3,000-line tool output and a 60-part answer, and over the real CLIs in the console.

- Inline, the rows that scroll off the top of the screen hold the whole turn in order: the prompt, the preface, the tool call, all 60 answer parts and the final line. The tool output is there only as the CLIs show it, three rows and "… +397 lines (ctrl+o to expand)" (Claude Code) or "+2997 lines" (Codex). On the alternate screen nothing scrolls off.
- OSC 7501 brackets those rows: the prompt row scrolled off after `working` and the last answer part before `done`; the last screenful was still on screen at `done`. Design: epochs open at the input and are marked at `working`.
- Codex reprints its whole history on every resize: over 20 resize steps, sealed rows grew from 2,336 to 12,319 and held each answer part five times. Design: a session keeps its size.
- Sending only the screen rows that changed costs about what the terminal output costs once a scroll keeps a row's identity: per turn, 1,330 KB against 1,293 KB of output for Claude Code and 1,084 KB against 1,575 KB for Codex at 33 ms frames. Without identity it costs two to four times the output. Design: rows keep their IDs across a scroll.
- Claude Code resumed with `--resume` reprints the conversation, and Codex erased its scrollback and reprinted about its last 1,000 rows in the middle of a real session. Design: rows that repeat the sealed history in order are dropped, aligned row by row, blank rows included, until the agent reports `working`.

## 9. The screen document

Scored against the vendors' transcripts of the same sessions, which serve only as ground truth: sessions the parser's rules were written from, and held-out sessions with Markdown, prompts and commands none of the first ones had.

- Prose: word-level F1 0.996–1.000 in every session.
- Structure, held out (Claude / Codex scripted / Codex real model): headings 4/4, 4/4, n/a; list items 1/5, 5/5, 7/7 (Claude's ordered list starting at 3 with a nested a. b. list was flattened); code blocks 2/2, 2/2, n/a; tables 1/1 each; inline code 17/17, 17/17, 41/41; links 1/3, 3/3, 0/18 (Codex shows a local file link's text without its address).
- Tools, held out: names 4/4, 3/4, 4/7, commands or paths 3/4, 4/4, 6/7; Claude Code folds a listing or a read into a summary row ("Read 1 file") without the command. Output lines recovered against the full output: 0.08, 0.12, 0.02 (the TUIs show three lines and "+N lines").
- User messages matched exactly in 30 of 32 turns; the misses held literal Markdown characters and an emoji.
- Parsing 10,000 rows takes 12–14 ms; one frame's update on a 10,000-row history 0.3–0.4 ms.
- Across 11 CLIs (Claude Code 2.1.345, Codex 0.177.1, Pi 1.8.0, omp 18.18.6, OpenCode 1.19.5 and 2.4.3, Goose 1.61.1, Aider 0.86.2, Qwen Code 0.29.9, Gemini CLI 0.73.0, Crush 1.0.0) on 120 × 40 PTYs against local synthetic model services, the launch presets moved 7 of 7 comparable variants to inline scrollback, raised two-turn user-message recovery from 4/7 to 7/7, full shell command and output visibility from 3/7 to 5/7, and six-category Markdown block recovery from 3/7 to 7/7. The incremental tracker matched a full parse on every frame of 93 captures (2,149 frames).
- Known limits of what the renderers draw: OpenCode's mini mode strips fences and styling on single-line snippets, which read as paragraphs; OpenCode 2's mini mode omits completed tool detail; Qwen Code's `--screen-reader` is inline but flattens headings, code and tool cards.
- Known parser defects: a Claude Code answer that opens with a heading (`## Plan`) is read as a tool call named after it, because the tool rule does not use the bullet's colour; text the terminal itself wrapped (only seen before a TUI starts) is joined with a space inside a word.
