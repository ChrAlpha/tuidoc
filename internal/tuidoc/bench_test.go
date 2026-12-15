package tuidoc

import (
	"testing"

	"github.com/ChrAlpha/tuidoc/internal/termlog"
)

// history repeats a session's rows, with fresh IDs, to at least n rows.
func history(b *testing.B, name string, n int) []termlog.Row {
	src := journal(b, "testdata/"+name+".jsonl")
	var out []termlog.Row
	for id := termlog.RowID(1); len(out) < n; {
		for _, r := range src {
			r.ID = id
			id++
			out = append(out, r)
		}
	}
	return out
}

// A 10,000-row history parses whole in well under 50 ms.
func BenchmarkParse10k(b *testing.B) {
	for _, s := range sessions[:2] {
		rows := history(b, s.name, 10000)
		b.Run(s.name, func(b *testing.B) {
			for b.Loop() {
				Parse(s.agent, rows, nil, false)
			}
		})
	}
}

// A frame op on a 10,000-row history re-parses only the turns that can
// still change.
func BenchmarkApply10k(b *testing.B) {
	for _, s := range sessions[:2] {
		rows := history(b, s.name, 10040)
		sealed, screen := rows[:10000], rows[10000:]
		b.Run(s.name, func(b *testing.B) {
			tr := NewTracker(s.agent, sealed, termlog.Snapshot{Screen: screen})
			ids := make([]termlog.RowID, len(screen))
			for i, r := range screen {
				ids[i] = r.ID
			}
			for b.Loop() {
				tr.Apply(termlog.Op{Type: "frame", Screen: ids, Rows: screen[:1]})
			}
		})
	}
}
