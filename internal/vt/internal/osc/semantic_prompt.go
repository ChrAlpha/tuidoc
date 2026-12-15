// Ported from Ghostty src/terminal/osc/parsers/semantic_prompt.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package osc

import (
	"strings"

	"github.com/ChrAlpha/tuidoc/internal/vt/internal/num"
)

// SemanticPrompt is a semantic prompt command (OSC 133). See
// https://gitlab.freedesktop.org/Per_Bothner/specifications/blob/master/proposals/semantic-prompts.md.
//
// The methods read options, and return ok false if an option is unset or
// invalid. Any command may have options, since the specification says to
// ignore unknown ones.
type SemanticPrompt struct {
	Action PromptAction

	// Options are the unvalidated options.
	Options string
}

func (SemanticPrompt) isCommand() {}

// PromptAction is the action of a [SemanticPrompt].
type PromptAction uint8

// The actions, with their letter.
const (
	FreshLine                       PromptAction = iota // L
	FreshLineNewPrompt                                  // A
	NewCommand                                          // N
	PromptStart                                         // P
	EndPromptStartInput                                 // B
	EndPromptStartInputTerminateEOL                     // I
	EndInputStartOutput                                 // C
	EndCommand                                          // D
)

// ClickEvents is how click events are reported to a shell.
type ClickEvents uint8

const (
	// ClickAbsolute reports absolute coordinates.
	ClickAbsolute ClickEvents = iota
	// ClickRelative reports coordinates relative to the prompt.
	ClickRelative
)

// Click is which cursor key sequences an application handles to move the
// cursor on click.
type Click uint8

const (
	// ClickLine allows motion within one input line with left and right.
	ClickLine Click = iota
	// ClickMultiple allows motion between lines with left and right.
	ClickMultiple
	// ClickConservativeVertical also allows up and down, after moving to the
	// start of the line.
	ClickConservativeVertical
	// ClickSmartVertical is like ClickConservativeVertical, but the editor
	// keeps its column when lines have different lengths.
	ClickSmartVertical
)

// PromptKind is the kind of a prompt.
type PromptKind uint8

// The kinds of prompts.
const (
	PromptInitial PromptKind = iota
	PromptRight
	PromptContinuation
	PromptSecondary
)

// Redraw is whether a shell redraws its prompt on resize. The option comes
// from kitty, and Ghostty added RedrawLast for Bash.
type Redraw uint8

const (
	// RedrawTrue means the whole prompt is redrawn. It is the default.
	RedrawTrue Redraw = iota
	// RedrawFalse means the prompt is not redrawn.
	RedrawFalse
	// RedrawLast means only the last line of the prompt is redrawn.
	RedrawLast
)

// option returns the first value of a key.
func (c SemanticPrompt) option(key string) (string, bool) {
	for full := range strings.SplitSeq(c.Options, ";") {
		if k, v, ok := strings.Cut(full, "="); ok && k == key {
			return v, true
		}
	}
	return "", false
}

// Aid is the aid option.
func (c SemanticPrompt) Aid() (string, bool) { return c.option("aid") }

// Err is the err option.
func (c SemanticPrompt) Err() (string, bool) { return c.option("err") }

// Cmdline is the command line encoded like printf %q.
func (c SemanticPrompt) Cmdline() (string, bool) { return c.option("cmdline") }

// CmdlineURL is the command line in URL percent encoding.
func (c SemanticPrompt) CmdlineURL() (string, bool) { return c.option("cmdline_url") }

// Cl is the cl option.
func (c SemanticPrompt) Cl() (Click, bool) {
	v, _ := c.option("cl")
	switch v {
	case "line":
		return ClickLine, true
	case "m":
		return ClickMultiple, true
	case "v":
		return ClickConservativeVertical, true
	case "w":
		return ClickSmartVertical, true
	}
	return 0, false
}

// PromptKind is the k option.
func (c SemanticPrompt) PromptKind() (PromptKind, bool) {
	v, _ := c.option("k")
	switch v {
	case "i":
		return PromptInitial, true
	case "r":
		return PromptRight, true
	case "c":
		return PromptContinuation, true
	case "s":
		return PromptSecondary, true
	}
	return 0, false
}

// Redraw is the redraw option.
func (c SemanticPrompt) Redraw() (Redraw, bool) {
	v, _ := c.option("redraw")
	switch v {
	case "0":
		return RedrawFalse, true
	case "1":
		return RedrawTrue, true
	case "last":
		return RedrawLast, true
	}
	return 0, false
}

// SpecialKey is whether to move the cursor with a special key instead of arrow
// keys.
func (c SemanticPrompt) SpecialKey() (v, ok bool) {
	s, _ := c.option("special_key")
	return s == "1", s == "0" || s == "1"
}

// ClickEvents is how to report clicks to the shell.
func (c SemanticPrompt) ClickEvents() (ClickEvents, bool) {
	v, _ := c.option("click_events")
	switch v {
	case "1":
		return ClickAbsolute, true
	case "2":
		return ClickRelative, true
	}
	return 0, false
}

// ExitCode is the first option, which has no key.
func (c SemanticPrompt) ExitCode() (int32, bool) {
	s, _, _ := strings.Cut(c.Options, ";")
	n, err := num.Int32(s)
	return n, err == nil
}

// CommandLine is the decoded command line, or empty if there is none.
func (c SemanticPrompt) CommandLine() (string, error) {
	if s, ok := c.Cmdline(); ok {
		return decodePrintfQ(s)
	}
	if s, ok := c.CmdlineURL(); ok {
		return decodePercent(s)
	}
	return "", nil
}

// parseSemanticPrompt parses OSC 133.
func (p *Parser) parseSemanticPrompt(byte) Command {
	data, ok := p.data()
	if !ok {
		return nil
	}
	if len(data) == 0 {
		return p.invalid()
	}
	var cmd SemanticPrompt
	switch data[0] {
	case 'L':
		// This is the only command that can't have options.
		if len(data) > 1 {
			return p.invalid()
		}
		cmd.Action = FreshLine
	case 'A':
		cmd.Action = FreshLineNewPrompt
	case 'N':
		cmd.Action = NewCommand
	case 'P':
		cmd.Action = PromptStart
	case 'B':
		cmd.Action = EndPromptStartInput
	case 'I':
		cmd.Action = EndPromptStartInputTerminateEOL
	case 'C':
		cmd.Action = EndInputStartOutput
	case 'D':
		cmd.Action = EndCommand
	default:
		return p.invalid()
	}
	if len(data) > 1 {
		if data[1] != ';' {
			return p.invalid()
		}
		cmd.Options = string(data[2:])
	}
	return cmd
}
