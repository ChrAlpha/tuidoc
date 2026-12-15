package main

import (
	"path/filepath"
	"testing"
)

func TestParseRecordedInputs(t *testing.T) {
	root := filepath.Join("..", "..")
	for _, tc := range []struct {
		name      string
		path      string
		wantTurns int
		maxRaw    float64
	}{
		{"claude-scripted jsonl", filepath.Join(root, "internal/tuidoc/testdata/claude-scripted.jsonl"), 5, 0.01},
		{"codex-scripted jsonl", filepath.Join(root, "internal/tuidoc/testdata/codex-scripted.jsonl"), 5, 0.01},
		{"codex-real jsonl", filepath.Join(root, "internal/tuidoc/testdata/codex-real.jsonl"), 5, 0.01},
		{"claude-inline trace", filepath.Join(root, "testdata/traces/claude-code-2.1.340-inline.trace.gz"), 1, 0.05},
		{"codex-inline trace", filepath.Join(root, "testdata/traces/codex-0.175.0-inline.trace.gz"), 1, 0.05},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var (
				m   metrics
				err error
			)
			if filepath.Ext(tc.path) == ".gz" {
				mode, doc, prof, su, scu, _, frames, osc, e := parseTraceGZ(tc.path)
				err = e
				m = computeMetrics(mode, doc, prof, osc, frames, su, scu)
			} else {
				mode, doc, prof, su, scu, _, frames, e := parseJSONL(tc.path)
				err = e
				m = computeMetrics(mode, doc, prof, nil, frames, su, scu)
			}
			if err != nil {
				t.Fatal(err)
			}
			if m.Turns < tc.wantTurns {
				t.Errorf("turns=%d, want >= %d (metrics=%+v)", m.Turns, tc.wantTurns, m)
			}
			if m.RawRatio > tc.maxRaw {
				t.Errorf("raw_ratio=%.3f > %.3f (raw=%d/%d)", m.RawRatio, tc.maxRaw, m.RawRows, m.NonBlankTotalRows)
			}
		})
	}
}
