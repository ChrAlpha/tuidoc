// Ported from Ghostty src/terminal/mouse.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

// Package mouse has the mouse events, formats and shapes.
package mouse

// Event is the kind of events that are reported.
type Event uint8

// Events.
const (
	EventNone   Event = iota
	EventX10          // mode 9
	EventNormal       // mode 1000
	EventButton       // mode 1002
	EventAny          // mode 1003
)

// Format is the format of reports.
type Format uint8

// Formats.
const (
	FormatX10       Format = iota
	FormatUTF8             // mode 1005
	FormatSGR              // mode 1006
	FormatURXVT            // mode 1015
	FormatSGRPixels        // mode 1016
)

// Shape is a shape of the mouse cursor, one of CSS.
type Shape uint8

// Shapes.
const (
	Default Shape = iota
	ContextMenu
	Help
	Pointer
	Progress
	Wait
	Cell
	Crosshair
	Text
	VerticalText
	Alias
	Copy
	Move
	NoDrop
	NotAllowed
	Grab
	Grabbing
	AllScroll
	ColResize
	RowResize
	NResize
	EResize
	SResize
	WResize
	NEResize
	NWResize
	SEResize
	SWResize
	EWResize
	NSResize
	NESWResize
	NWSEResize
	ZoomIn
	ZoomOut
)

// ParseShape returns the shape with a name of CSS, xterm or foot.
func ParseShape(s string) (_ Shape, ok bool) {
	v, ok := shapes[s]
	return v, ok
}

var shapes = map[string]Shape{
	// W3C
	"default":       Default,
	"context-menu":  ContextMenu,
	"help":          Help,
	"pointer":       Pointer,
	"progress":      Progress,
	"wait":          Wait,
	"cell":          Cell,
	"crosshair":     Crosshair,
	"text":          Text,
	"vertical-text": VerticalText,
	"alias":         Alias,
	"copy":          Copy,
	"move":          Move,
	"no-drop":       NoDrop,
	"not-allowed":   NotAllowed,
	"grab":          Grab,
	"grabbing":      Grabbing,
	"all-scroll":    AllScroll,
	"col-resize":    ColResize,
	"row-resize":    RowResize,
	"n-resize":      NResize,
	"e-resize":      EResize,
	"s-resize":      SResize,
	"w-resize":      WResize,
	"ne-resize":     NEResize,
	"nw-resize":     NWResize,
	"se-resize":     SEResize,
	"sw-resize":     SWResize,
	"ew-resize":     EWResize,
	"ns-resize":     NSResize,
	"nesw-resize":   NESWResize,
	"nwse-resize":   NWSEResize,
	"zoom-in":       ZoomIn,
	"zoom-out":      ZoomOut,

	// xterm and foot
	"left_ptr":            Default,
	"question_arrow":      Help,
	"hand":                Pointer,
	"left_ptr_watch":      Progress,
	"watch":               Wait,
	"cross":               Crosshair,
	"xterm":               Text,
	"dnd-link":            Alias,
	"dnd-copy":            Copy,
	"dnd-move":            Move,
	"dnd-no-drop":         NoDrop,
	"crossed_circle":      NotAllowed,
	"hand1":               Grab,
	"right_side":          EResize,
	"top_side":            NResize,
	"top_right_corner":    NEResize,
	"top_left_corner":     NWResize,
	"bottom_side":         SResize,
	"bottom_right_corner": SEResize,
	"bottom_left_corner":  SWResize,
	"left_side":           WResize,
	"fleur":               AllScroll,
}
