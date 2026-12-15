// Ported from Ghostty src/terminal/fraction.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package color

// ParseFraction parses a plain decimal fraction between 0 and 1 inclusive,
// such as "0.5", ".5", "1." or "1", with an optional sign. Exponents and
// hexadecimal floats are not supported. ok is false for invalid syntax and for
// any value outside that range.
//
// Digits past the 15th after the decimal point are validated but ignored.
func ParseFraction(s string) (v float64, ok bool) {
	negative := false
	if s != "" {
		switch s[0] {
		case '+':
			s = s[1:]
		case '-':
			negative = true
			s = s[1:]
		}
	}

	i := 0
	var whole float64
	for ; i < len(s) && s[i] != '.'; i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, false
		}
		whole = float64(whole*10) + float64(s[i]-'0')
	}

	digits := i
	var frac, scale uint64 = 0, 1
	if i < len(s) {
		for i++; i < len(s); i++ {
			if s[i] < '0' || s[i] > '9' {
				return 0, false
			}
			// Stopping at 15 digits keeps frac and scale exact in float64,
			// so the division below rounds only once.
			if scale < 1_000_000_000_000_000 {
				frac = frac*10 + uint64(s[i]-'0')
				scale *= 10
			}
			digits++
		}
	}
	if digits == 0 {
		return 0, false
	}

	v = whole + float64(frac)/float64(scale)
	if negative {
		v = -v
	}
	// Written so that -0 passes and non-finite values fail.
	if !(v >= 0 && v <= 1) {
		return 0, false
	}
	return v, true
}
