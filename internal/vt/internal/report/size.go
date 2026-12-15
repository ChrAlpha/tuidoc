// Ported from Ghostty src/terminal/size_report.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package report

import "fmt"

// SizeStyle is a style of reports of the size.
type SizeStyle uint8

// Styles.
const (
	SizeMode2048 SizeStyle = iota // in-band reports
	SizeCSI14t                    // text area in pixels
	SizeCSI16t                    // cell in pixels
	SizeCSI18t                    // text area in cells
	SizeCSI19t                    // screen in cells
)

// Size is the size of a terminal in cells, and of a cell in pixels.
type Size struct {
	Rows, Columns         uint16
	CellWidth, CellHeight uint32
}

// Append appends the report.
func (s Size) Append(b []byte, style SizeStyle) []byte {
	w := uint64(s.Columns) * uint64(s.CellWidth)
	h := uint64(s.Rows) * uint64(s.CellHeight)
	switch style {
	case SizeMode2048:
		return fmt.Appendf(b, "\x1b[48;%d;%d;%d;%dt", s.Rows, s.Columns, h, w)
	case SizeCSI14t:
		return fmt.Appendf(b, "\x1b[4;%d;%dt", h, w)
	case SizeCSI16t:
		return fmt.Appendf(b, "\x1b[6;%d;%dt", s.CellHeight, s.CellWidth)
	case SizeCSI18t:
		return fmt.Appendf(b, "\x1b[8;%d;%dt", s.Rows, s.Columns)
	}
	// The size of the screen is not known. Like VTE, report the text area.
	return fmt.Appendf(b, "\x1b[9;%d;%dt", s.Rows, s.Columns)
}
