package vt

import (
	"errors"

	"github.com/ChrAlpha/tuidoc/internal/vt/internal/mode"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/paste"
)

// ErrUnsafePaste means that pasted text could run commands: it has newlines
// and the program did not ask for bracketed paste, or it has the end of a
// bracketed paste.
var ErrUnsafePaste = errors.New("vt: unsafe paste")

// EncodePaste returns what pastes text into the program, and sends nothing:
// bracketed if the program asked for it (mode 2004), with control characters
// that could act, ESC among them, replaced by spaces. If the error is
// [ErrUnsafePaste], it returns nothing.
func (t *Terminal) EncodePaste(text string) ([]byte, error) {
	bracketed := t.terminal.Modes.Get(mode.BracketedPaste)
	if !paste.IsSafe(text, bracketed) {
		return nil, ErrUnsafePaste
	}
	return paste.Append(nil, text, bracketed), nil
}
