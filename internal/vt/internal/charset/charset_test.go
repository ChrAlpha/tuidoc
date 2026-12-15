// Ported from Ghostty src/terminal/charsets.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package charset

import "testing"

// zig: terminal/charsets.zig: (anonymous 1)
func TestTable(t *testing.T) {
	for _, c := range []Charset{ASCII, British, DECSpecial} {
		if n := len(c.Table()); n != 256 {
			t.Fatal(c, n)
		}
	}
}
