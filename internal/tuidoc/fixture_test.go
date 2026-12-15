package tuidoc

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/ChrAlpha/tuidoc/internal/termlog"
)

// journal reads the sealed rows of a row log's journal (testdata/*.jsonl).
func journal(t testing.TB, path string) []termlog.Row {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var rows []termlog.Row
	for _, ln := range bytes.Split(bytes.TrimSpace(b), []byte("\n")) {
		var rec struct {
			Row *termlog.Row `json:"row"`
		}
		if err := json.Unmarshal(ln, &rec); err != nil {
			t.Fatal(err)
		}
		if rec.Row != nil {
			rows = append(rows, *rec.Row)
		}
	}
	return rows
}

// capture is a row log stream as the console's /log route sends it.
type capture struct {
	snap termlog.Snapshot
	ops  []termlog.Op
}

// readCapture reads a /log event stream (testdata/*.sse).
func readCapture(t testing.TB, path string) capture {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var c capture
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 16<<20)
	var event string
	for sc.Scan() {
		line := sc.Text()
		switch {
		case strings.HasPrefix(line, "event: "):
			event = strings.TrimPrefix(line, "event: ")
		case strings.HasPrefix(line, "data: "):
			data := []byte(strings.TrimPrefix(line, "data: "))
			if event == "snapshot" {
				if err := json.Unmarshal(data, &c.snap); err != nil {
					t.Fatal(err)
				}
				continue
			}
			var op termlog.Op
			if err := json.Unmarshal(data, &op); err != nil {
				t.Fatal(err)
			}
			c.ops = append(c.ops, op)
		}
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	return c
}

// screens replays a capture: after the snapshot and after each op, the
// sealed rows, the screen and whether it is the alternate screen.
type frame struct {
	sealed, screen []termlog.Row
	alt            bool
}

func (c capture) frames() []frame {
	sealed := append([]termlog.Row(nil), c.snap.Sealed...)
	byID := map[termlog.RowID]termlog.Row{}
	var ids []termlog.RowID
	for _, r := range c.snap.Screen {
		byID[r.ID] = r
		ids = append(ids, r.ID)
	}
	alt := c.snap.Alt
	out := []frame{{sealed, rowsByID(ids, byID), alt}}
	for _, op := range c.ops {
		if op.Type == "frame" {
			sealed = append(sealed[:len(sealed):len(sealed)], op.Seal...)
			for _, r := range op.Rows {
				byID[r.ID] = r
			}
			ids, alt = op.Screen, op.Alt
		}
		out = append(out, frame{sealed, rowsByID(ids, byID), alt})
	}
	return out
}

func rowsByID(ids []termlog.RowID, byID map[termlog.RowID]termlog.Row) []termlog.Row {
	out := make([]termlog.Row, len(ids))
	for i, id := range ids {
		out[i] = byID[id]
	}
	return out
}
