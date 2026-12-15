package terminal

import (
	"testing"

	"github.com/ChrAlpha/tuidoc/internal/vt/internal/formatter"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/screen"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/stream"
)

// fed is a terminal of which tests only need the active screen. It does not
// follow if another one becomes active.
type fed struct {
	*screen.Screen
	tm *Terminal
	s  *stream.Stream
}

func newFed(t *testing.T, cols, rows, bytes int) *fed {
	t.Helper()
	tm := newTermScrollback(t, cols, rows, bytes)
	return &fed{tm.Screen(), tm, newStream(tm)}
}

func (f *fed) feed(text string) { f.s.NextSlice([]byte(text)) }

func (f *fed) write(text string) { panicErr(f.tm.PrintString(text)) }

func runPage(f formatter.PageFormatter) (string, formatter.TrailingState) {
	b, state := f.Append(nil)
	return string(b), state
}
