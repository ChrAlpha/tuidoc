package vt_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ChrAlpha/tuidoc/internal/vt"
)

// TestReplyFixtures checks the replies to what Claude Code 2.1.340 and Codex
// 0.175.0 ask a terminal at startup. A fixture holds a program's output
// records from the raw.jsonl of the R5 probe (claude-start-b, with both query
// rounds, and codex-start-b), unchanged, up to its last startup query; the
// probe ran at 120 columns and 40 rows. The terminal is set up as a session
// sets it up: replies and program status, no default colors. The goldens were
// recorded at 38bef14; a golden changes only by a decision about that reply.
func TestReplyFixtures(t *testing.T) {
	for _, name := range []string{"claude-code-2.1.340-startup", "codex-0.175.0-startup"} {
		t.Run(name, func(t *testing.T) {
			got := fixtureReplies(t, filepath.Join("testdata", name+".jsonl"))
			want, err := os.ReadFile(filepath.Join("testdata", name+".golden"))
			if err != nil {
				t.Fatal(err)
			}
			if got != string(want) {
				t.Fatalf("replies:\n%s\nwant:\n%s", got, want)
			}
		})
	}
}

// fixtureReplies writes the records of a fixture to a terminal one at a time,
// as a session reads them from the PTY, and returns one line per reply: the
// number of the fixture line whose write gave it, and the reply, quoted.
func fixtureReplies(t *testing.T, fixture string) string {
	t.Helper()
	data, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	line := 0
	tm, err := vt.New(vt.Options{
		Size: vt.Size{Cols: 120, Rows: 40},
		Events: vt.Events{
			Reply:         func(p []byte) { fmt.Fprintf(&b, "%d %q\n", line, p) },
			ProgramStatus: func(vt.ProgramStatus) {},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	for record := range strings.Lines(string(data)) {
		line++
		var r struct {
			Output []byte `json:"b64"`
		}
		if err := json.Unmarshal([]byte(record), &r); err != nil {
			t.Fatalf("%s:%d: %v", fixture, line, err)
		}
		_, _ = tm.Write(r.Output)
	}
	return b.String()
}
