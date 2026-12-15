// Ported from Ghostty src/terminal/x11_color.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package color

import "testing"

// zig: terminal/x11_color.zig: (anonymous 1)
func TestX11(t *testing.T) {
	if _, ok := X11("nosuchcolor"); ok {
		t.Fatal("found nosuchcolor")
	}
	for name, want := range map[string]RGB{
		"white":               {255, 255, 255},
		"medium spring green": {0, 250, 154},
		"ForestGreen":         {34, 139, 34},
		"FoReStGReen":         {34, 139, 34},
		"black":               {0, 0, 0},
		"red":                 {255, 0, 0},
		"green":               {0, 255, 0},
		"blue":                {0, 0, 255},
		"lawngreen":           {124, 252, 0},
		"mediumspringgreen":   {0, 250, 154},
		"forestgreen":         {34, 139, 34},
	} {
		if got, ok := X11(name); !ok || got != want {
			t.Errorf("%s: got %v %v, want %v", name, got, ok, want)
		}
	}
}

// zig: terminal/x11_color.zig: entries
func TestX11Entries(t *testing.T) {
	entries := X11Entries()
	if len(entries) <= 700 {
		t.Fatalf("got %d entries", len(entries))
	}
	for _, e := range entries {
		if got, ok := X11(e.Name); !ok || got != e.Color {
			t.Errorf("%s: got %v %v, want %v", e.Name, got, ok, e.Color)
		}
	}
	if entries[0].Name != "snow" {
		t.Errorf("first entry is %s", entries[0].Name)
	}
}
