// Ported from Ghostty src/terminal/ScreenSet.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package screen

import (
	"testing"
)

// zig: terminal/ScreenSet.zig: ScreenSet
func TestScreenSet(t *testing.T) {
	set := NewSet(DefaultOptions())
	expectEq(t, set.ActiveKey(), Primary)
	expectEq(t, set.Generation(Primary), 0)
	expectEq(t, set.Generation(Alternate), 0)

	// Initialize a secondary screen
	_ = set.GetInit(Alternate, DefaultOptions())
	expectEq(t, set.Generation(Alternate), 0)
	set.Switch(Alternate)
	expectEq(t, set.ActiveKey(), Alternate)
}

// zig: terminal/ScreenSet.zig: ScreenSet generations
func TestGenerations(t *testing.T) {
	set := NewSet(DefaultOptions())
	expectEq(t, set.Generation(Primary), 0)
	expectEq(t, set.Generation(Alternate), 0)

	// A no-op removal doesn't change the generation.
	set.Remove(Alternate)
	expectEq(t, set.Generation(Alternate), 0)

	// Initializing a screen doesn't change the generation.
	_ = set.GetInit(Alternate, DefaultOptions())
	expectEq(t, set.Generation(Alternate), 0)
	alternateGeneration := set.Generation(Alternate)
	set.Remove(Alternate)
	expectEq(t, set.Generation(Alternate), alternateGeneration+1)

	// Reinitializing keeps the generation from the last removal, so stale
	// handles can distinguish the new screen from the destroyed screen.
	_ = set.GetInit(Alternate, DefaultOptions())
	expectEq(t, set.Generation(Alternate), alternateGeneration+1)
	expectEq(t, set.Generation(Primary), 0)
}
