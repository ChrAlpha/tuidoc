// Package tuidoc de-renders a coding agent's terminal into a document: the
// rows a TUI printed, as [termlog] keeps them, become turns of a user
// message, the agent's prose as a Markdown-like block tree, tool calls,
// notices and a footer, plus the live parts of the screen (the status line,
// the composer's draft and any dialog). It is the screen-side counterpart of
// the transcript's commits: it sees no bytes and knows each vendor only by
// what its TUI draws, as recorded from Claude Code 2.1.340 and Codex 0.175.0.
//
// Each agent has a grammar of glyphs, indents and styles. Chrome (the
// composer box and the status lines under it, spinners) never becomes an
// item; a row no grammar rule recognizes becomes a raw item that keeps the
// terminal row, so nothing the screen showed is dropped. [Parse] turns rows
// into a [Doc]; a [Tracker] keeps one up to date with a row log's ops,
// re-parsing only the turns that can still change.
package tuidoc

import (
	"encoding/json"

	"github.com/ChrAlpha/tuidoc/internal/termlog"
)

// Doc is a session's terminal as a document.
type Doc struct {
	Agent  string  `json:"agent"`
	Header *Header `json:"header,omitempty"`
	Turns  []Turn  `json:"turns"`
	// Live is nil when no run is attached: the screen is empty.
	Live *Live `json:"live"`
}

// Header is what the agent's banner says.
type Header struct {
	Product string   `json:"product"`
	Version string   `json:"version,omitempty"`
	Model   string   `json:"model,omitempty"`
	Cwd     string   `json:"cwd,omitempty"`
	Notes   []string `json:"notes,omitempty"`
}

// Turn is a user message and what the agent printed after it, up to the next
// one. The rows before the first user message make a turn without one, when
// they hold more than the banner.
type Turn struct {
	// ID is "t" and the ID of the turn's first row.
	ID     string  `json:"id"`
	User   *User   `json:"user,omitempty"`
	Items  []Item  `json:"items"`
	Footer *Footer `json:"footer,omitempty"`
	// Live is set while some of the turn's rows are on the screen.
	Live bool `json:"live"`
}

// User is a user message as the TUI echoed it.
type User struct {
	Text string `json:"text"`
	// Collapsed is the TUI's own placeholder for what it folded, such as
	// "[Pasted text #1 +25 lines]".
	Collapsed string `json:"collapsed,omitempty"`
}

// Footer is the line that closes a turn, such as "Brewed for 1s · done
// 2:47 PM" or "Worked for 8s • 14:48".
type Footer struct {
	Text     string `json:"text"`
	Duration string `json:"duration,omitempty"`
}

// Kind is the kind of an [Item].
type Kind string

const (
	KindText   Kind = "text"   // the agent's prose
	KindTool   Kind = "tool"   // a tool call
	KindNotice Kind = "notice" // a line the TUI adds, such as an interruption
	KindRaw    Kind = "raw"    // rows no rule recognized
)

// Status is how a tool call went.
type Status string

const (
	StatusOK      Status = "ok"
	StatusError   Status = "error"
	StatusRunning Status = "running"
)

// Level is how much a notice matters.
type Level string

const (
	LevelInfo  Level = "info"
	LevelWarn  Level = "warn"
	LevelError Level = "error"
)

// Item is one thing a turn shows. Kind says which fields are set.
type Item struct {
	Kind Kind `json:"kind"`
	// ID is "i" and the ID of the item's first row.
	ID string `json:"id"`

	// KindText.
	Blocks []Block `json:"blocks,omitempty"`

	// KindTool. Tool is a canonical name (Bash, Read, List, Search, Edit,
	// Write, Explore, Plan, Task, Fetch) or the vendor's word; Verb is what
	// the screen says, such as "Ran" or "Listed 1 directory".
	Tool   string           `json:"tool,omitempty"`
	Verb   string           `json:"verb,omitempty"`
	Target string           `json:"target,omitempty"`
	Status Status           `json:"status,omitempty"`
	Output [][]termlog.Span `json:"output,omitempty"`
	More   *More            `json:"more,omitempty"`
	Diff   []DiffLine       `json:"diff,omitempty"`
	Steps  []Step           `json:"steps,omitempty"`

	// KindNotice.
	Level Level  `json:"level,omitempty"`
	Text  string `json:"text,omitempty"`

	// KindRaw.
	Rows []termlog.Row `json:"rows,omitempty"`
}

// More is what a tool's output left out: a count of lines, a key hint.
type More struct {
	Lines int    `json:"lines,omitempty"`
	Hint  string `json:"hint,omitempty"`
}

// Step is one call of a group, such as a line under Codex's "Explored".
type Step struct {
	Verb   string `json:"verb"`
	Target string `json:"target"`
	Status Status `json:"status,omitempty"`
}

// DiffLine is a line of a diff the TUI shows: its number, if shown, its
// operation (' ', '+' or '-') and its text.
type DiffLine struct {
	N    int    `json:"n,omitempty"`
	Op   string `json:"op"`
	Text string `json:"text"`
}

// BlockType is the type of a [Block].
type BlockType string

const (
	BlockParagraph BlockType = "p"
	BlockHeading   BlockType = "h"
	BlockList      BlockType = "ul"
	BlockOrdered   BlockType = "ol"
	BlockCode      BlockType = "code"
	BlockQuote     BlockType = "quote"
	BlockTable     BlockType = "table"
	BlockRule      BlockType = "hr"
)

// Block is a block of prose, Markdown's: T says which fields are set, and
// only those go on the wire.
type Block struct {
	T      BlockType
	C      []Inline         // p, h
	Level  int              // h: 1 to 6
	Items  [][]Block        // ul, ol: each item's blocks
	Start  int              // ol
	Lines  [][]termlog.Span // code, with the TUI's token colors
	Blocks []Block          // quote
	Head   [][]Inline       // table: a cell per column
	Rows   [][][]Inline     // table
	Align  []string         // table: "l", "c", "r" or "" per column
}

// MarshalJSON writes the fields of the block's type.
func (b Block) MarshalJSON() ([]byte, error) {
	switch b.T {
	case BlockParagraph:
		return json.Marshal(struct {
			T BlockType `json:"t"`
			C []Inline  `json:"c"`
		}{b.T, b.C})
	case BlockHeading:
		return json.Marshal(struct {
			T     BlockType `json:"t"`
			Level int       `json:"level"`
			C     []Inline  `json:"c"`
		}{b.T, b.Level, b.C})
	case BlockList:
		return json.Marshal(struct {
			T     BlockType `json:"t"`
			Items [][]Block `json:"items"`
		}{b.T, b.Items})
	case BlockOrdered:
		return json.Marshal(struct {
			T     BlockType `json:"t"`
			Start int       `json:"start"`
			Items [][]Block `json:"items"`
		}{b.T, b.Start, b.Items})
	case BlockCode:
		return json.Marshal(struct {
			T     BlockType        `json:"t"`
			Lines [][]termlog.Span `json:"lines"`
		}{b.T, b.Lines})
	case BlockQuote:
		return json.Marshal(struct {
			T      BlockType `json:"t"`
			Blocks []Block   `json:"blocks"`
		}{b.T, b.Blocks})
	case BlockTable:
		return json.Marshal(struct {
			T     BlockType    `json:"t"`
			Head  [][]Inline   `json:"head"`
			Rows  [][][]Inline `json:"rows"`
			Align []string     `json:"align,omitempty"`
		}{b.T, b.Head, b.Rows, b.Align})
	}
	return json.Marshal(struct {
		T BlockType `json:"t"`
	}{b.T})
}

// InlineType is the type of an [Inline].
type InlineType string

const (
	InlineText   InlineType = "text"
	InlineStrong InlineType = "strong"
	InlineEm     InlineType = "em"
	InlineCode   InlineType = "code"
	InlineLink   InlineType = "link"
)

// Inline is a run of text in one style.
type Inline struct {
	T    InlineType `json:"t"`
	V    string     `json:"v"`
	Href string     `json:"href,omitempty"`
}

// Live is what the screen shows besides the transcript.
type Live struct {
	// Status is the spinner or progress line, without its glyph.
	Status string `json:"status,omitempty"`
	// Draft is the composer's text; a placeholder is not a draft.
	Draft string `json:"draft,omitempty"`
	// Dialog holds the rows of a dialog, a picker or the full-screen view.
	Dialog []termlog.Row `json:"dialog,omitempty"`
	// Alt is set when the screen is the alternate screen.
	Alt bool `json:"alt"`
}
