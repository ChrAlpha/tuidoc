// Ported from Ghostty src/terminal/osc.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package osc

// Command is a parsed operating system command. Its dynamic type is one of the
// command types in this package. Commands do not refer to parser memory.
type Command interface{ isCommand() }

// Terminator is how a program ended a sequence. Replies should end the same
// way, since that is most likely to be accepted.
type Terminator uint8

const (
	// ST is ESC followed by a backslash.
	ST Terminator = iota
	// BEL is the bell character.
	BEL
)

// terminatorOf returns the terminator for the last byte of a sequence.
func terminatorOf(c byte) Terminator {
	if c == 0x07 {
		return BEL
	}
	return ST
}

// String returns the bytes of the terminator.
func (t Terminator) String() string {
	if t == BEL {
		return "\x07"
	}
	return "\x1b\\"
}

type (
	// ChangeWindowTitle sets the window title (OSC 0 and 2).
	ChangeWindowTitle string

	// ChangeWindowIcon sets the window icon name (OSC 1).
	ChangeWindowIcon string

	// ReportPwd reports the working directory (OSC 7 and 1337). Value
	// should be a file URL but is not checked.
	ReportPwd struct{ Value string }

	// MouseShape sets the mouse shape (OSC 22).
	MouseShape struct{ Value string }

	// ColorOperation sets, resets, or reports colors (OSC 4, 5, 10 to 19, 104,
	// 105 and 110 to 119).
	ColorOperation struct {
		Op         ColorOp
		Requests   []ColorRequest
		Terminator Terminator
	}

	// ShowDesktopNotification shows a notification (OSC 9 and 777).
	ShowDesktopNotification struct{ Title, Body string }

	// HyperlinkStart starts a hyperlink (OSC 8). ID is empty if there is none.
	HyperlinkStart struct{ ID, URI string }

	// HyperlinkEnd ends a hyperlink (OSC 8).
	HyperlinkEnd struct{}

	// Unknown is a sequence whose number is not implemented. It is only
	// returned when [Parser.UnknownMaxBytes] is not zero.
	Unknown struct {
		// Content is every byte of the sequence, including its number.
		Content string
		// Truncated is true if Content is only the beginning.
		Truncated  bool
		Terminator Terminator
	}
)

func (ChangeWindowTitle) isCommand()       {}
func (ChangeWindowIcon) isCommand()        {}
func (ReportPwd) isCommand()               {}
func (MouseShape) isCommand()              {}
func (ColorOperation) isCommand()          {}
func (ShowDesktopNotification) isCommand() {}
func (HyperlinkStart) isCommand()          {}
func (HyperlinkEnd) isCommand()            {}
func (Unknown) isCommand()                 {}
