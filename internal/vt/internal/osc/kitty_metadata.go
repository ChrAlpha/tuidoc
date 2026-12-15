// Ported from Ghostty src/terminal/osc/kitty_metadata.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package osc

import "strings"

const asciiWhitespace = " \t\n\r\v\f"

// ValueIterator iterates over the values of one key in the metadata of OSC
// 7501, which is colon-separated key=value fields. Whitespace around keys and
// values is trimmed. Malformed fields are skipped.
type ValueIterator struct {
	key   string
	valid string
	rest  string
}

// newValueIterator returns an iterator over the values of key. If valid is not
// empty, values containing other bytes are skipped.
func newValueIterator(key, valid, metadata string) *ValueIterator {
	return &ValueIterator{key, valid, metadata}
}

// Next returns the next value.
func (it *ValueIterator) Next() (string, bool) {
	for it.rest != "" {
		var field string
		field, it.rest, _ = strings.Cut(it.rest, ":")
		key, value, ok := strings.Cut(field, "=")
		if !ok || strings.Trim(key, asciiWhitespace) != it.key {
			continue
		}
		value = strings.Trim(value, asciiWhitespace)
		if it.valid != "" && !onlyBytes(value, it.valid) {
			continue
		}
		return value, true
	}
	return "", false
}

// onlyBytes reports whether every byte of s is in set, which is ASCII.
func onlyBytes(s, set string) bool {
	for i := range len(s) {
		if strings.IndexByte(set, s[i]) < 0 {
			return false
		}
	}
	return true
}
