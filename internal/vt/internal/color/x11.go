// Ported from Ghostty src/terminal/x11_color.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package color

import (
	_ "embed"
	"strconv"
	"strings"
	"sync"
)

// rgbTxt is rgb.txt from the X11 project,
// https://gitlab.freedesktop.org/xorg/app/rgb. Its license is in
// third_party/x11-rgb/COPYING.
//
//go:embed rgb.txt
var rgbTxt string

// X11Entry is a named X11 color.
type X11Entry struct {
	Name  string
	Color RGB
}

// X11Entries returns all X11 colors in rgb.txt order. The result is shared and
// must not be modified.
var X11Entries = sync.OnceValue(func() []X11Entry {
	var entries []X11Entry
	for line := range strings.Lines(rgbTxt) {
		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			continue
		}
		entries = append(entries, X11Entry{
			Name: strings.Trim(line[12:], " \t"),
			Color: RGB{
				R: mustChannel(line[0:3]),
				G: mustChannel(line[4:7]),
				B: mustChannel(line[8:11]),
			},
		})
	}
	return entries
})

// mustChannel parses a decimal channel of the embedded file, which the tests
// check in full.
func mustChannel(s string) uint8 {
	n, err := strconv.ParseUint(strings.Trim(s, " "), 10, 8)
	if err != nil {
		panic("color: invalid embedded rgb.txt: " + err.Error())
	}
	return uint8(n)
}

var x11Map = sync.OnceValue(func() map[string]RGB {
	entries := X11Entries()
	m := make(map[string]RGB, len(entries))
	for _, e := range entries {
		m[asciiLower(e.Name)] = e.Color
	}
	return m
})

// X11 looks up an X11 color by name, ignoring ASCII case.
func X11(name string) (RGB, bool) {
	c, ok := x11Map()[asciiLower(name)]
	return c, ok
}

func asciiLower(s string) string {
	for i := 0; i < len(s); i++ {
		if s[i] >= 'A' && s[i] <= 'Z' {
			b := []byte(s)
			for j := i; j < len(b); j++ {
				if b[j] >= 'A' && b[j] <= 'Z' {
					b[j] += 'a' - 'A'
				}
			}
			return string(b)
		}
	}
	return s
}
