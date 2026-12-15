package mouse

import (
	"strings"
	"testing"
)

// The tests in this file are not from Ghostty.

func TestShapes(t *testing.T) {
	if _, ok := ParseShape("nope"); ok {
		t.Fatal("unknown shape")
	}
	// The names of CSS are in the order of the shapes.
	css := "default context-menu help pointer progress wait cell crosshair text vertical-text " +
		"alias copy move no-drop not-allowed grab grabbing all-scroll col-resize row-resize " +
		"n-resize e-resize s-resize w-resize ne-resize nw-resize se-resize sw-resize " +
		"ew-resize ns-resize nesw-resize nwse-resize zoom-in zoom-out"
	names := strings.Fields(css)
	if len(names) != int(ZoomOut)+1 || len(shapes) != len(names)+22 {
		t.Fatal(len(names), len(shapes))
	}
	for i, n := range names {
		if s, ok := ParseShape(n); !ok || int(s) != i {
			t.Error(n, s, ok)
		}
	}
	for n, want := range map[string]Shape{
		"hand": Pointer, "hand1": Grab, "fleur": AllScroll, "xterm": Text, "cross": Crosshair,
		"left_side": WResize, "right_side": EResize, "top_side": NResize, "bottom_side": SResize,
		"top_left_corner": NWResize, "top_right_corner": NEResize,
		"bottom_left_corner": SWResize, "bottom_right_corner": SEResize,
		"left_ptr": Default, "left_ptr_watch": Progress, "watch": Wait,
		"question_arrow": Help, "crossed_circle": NotAllowed,
		"dnd-link": Alias, "dnd-copy": Copy, "dnd-move": Move, "dnd-no-drop": NoDrop,
	} {
		if s, ok := ParseShape(n); !ok || s != want {
			t.Error(n, s, ok)
		}
	}
}
