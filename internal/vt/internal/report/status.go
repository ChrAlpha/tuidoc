// Ported from Ghostty src/terminal/device_status.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package report

// ColorScheme is the color scheme, the reply to CSI ? 996 n.
type ColorScheme uint8

// Color schemes.
const (
	Light ColorScheme = iota
	Dark
)

// Append appends the report.
func (c ColorScheme) Append(b []byte) []byte {
	if c == Dark {
		return append(b, "\x1b[?997;1n"...)
	}
	return append(b, "\x1b[?997;2n"...)
}

// Visibility is the reply to CSI ? 998 n, and is sent on changes in mode 2033.
type Visibility uint8

// Visibilities.
const (
	PotentiallyVisible Visibility = iota
	NotVisible
)

// Append appends the report.
func (v Visibility) Append(b []byte) []byte {
	if v == PotentiallyVisible {
		return append(b, "\x1b[?999;1n"...)
	}
	return append(b, "\x1b[?999;2n"...)
}

// StatusRequest is a device status request.
type StatusRequest uint8

// Requests.
const (
	OperatingStatus        StatusRequest = iota // CSI 5 n
	CursorPosition                              // CSI 6 n
	CursorPositionExtended                      // CSI ? 6 n, with a page number
	ColorSchemeStatus                           // CSI ? 996 n
	VisibilityStatus                            // CSI ? 998 n
)

// ParseStatusRequest returns the request with a parameter.
func ParseStatusRequest(v uint16, question bool) (_ StatusRequest, ok bool) {
	switch {
	case v == 5 && !question:
		return OperatingStatus, true
	case v == 6 && !question:
		return CursorPosition, true
	case v == 6 && question:
		return CursorPositionExtended, true
	case v == 996 && question:
		return ColorSchemeStatus, true
	case v == 998 && question:
		return VisibilityStatus, true
	}
	return 0, false
}
