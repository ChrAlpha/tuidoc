package termlog

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"slices"
)

// entry is a line of the journal: a sealed row, or an epoch. An epoch line
// with a number seen before replaces that epoch.
type entry struct {
	Row   *Row   `json:"row,omitempty"`
	Epoch *Epoch `json:"epoch,omitempty"`
}

// Open opens the log whose journal is at path, loading the journal if it
// exists, and appends after it. A torn last line, a write that was cut short,
// is dropped.
func Open(path string) (*Log, error) {
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return nil, fmt.Errorf("termlog: %w", err)
	}
	l := &Log{f: f, nextID: 1, sealedAt: map[RowID]int{}, replayed: map[RowID]bool{}}
	if err := l.load(); err != nil {
		f.Close()
		return nil, fmt.Errorf("termlog: %s: %w", path, err)
	}
	return l, nil
}

func (l *Log) load() error {
	data, err := io.ReadAll(l.f)
	if err != nil {
		return err
	}
	end := bytes.LastIndexByte(data, '\n') + 1
	if end < len(data) {
		// Cut it off, or the next line would be appended to it.
		if err := l.f.Truncate(int64(end)); err != nil {
			return err
		}
	}
	n := 0
	for line := range bytes.Lines(data[:end]) {
		n++
		var e entry
		if err := json.Unmarshal(line, &e); err != nil {
			return fmt.Errorf("line %d: %w", n, err)
		}
		switch {
		case e.Row != nil:
			l.add(*e.Row)
			l.nextID = max(l.nextID, e.Row.ID+1)
		case e.Epoch != nil:
			if i := slices.IndexFunc(l.epochs, func(x Epoch) bool { return x.N == e.Epoch.N }); i >= 0 {
				l.epochs[i] = *e.Epoch
			} else {
				l.epochs = append(l.epochs, *e.Epoch)
			}
		default:
			return fmt.Errorf("line %d: neither a row nor an epoch", n)
		}
	}
	return nil
}

// journal appends entries to the journal in one write. Writes are not synced.
// The first error is kept for Close, and the journal is not written after it,
// since a line cut short would run into the next; the log goes on in memory.
func (l *Log) journal(entries ...entry) {
	if len(entries) == 0 || l.err != nil {
		return
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	for _, e := range entries {
		if err := enc.Encode(e); err != nil {
			l.err = fmt.Errorf("termlog: %w", err)
			return
		}
	}
	if _, err := l.f.Write(b.Bytes()); err != nil {
		l.err = fmt.Errorf("termlog: %w", err)
	}
}

// Close closes the journal. It returns the first error the journal met.
func (l *Log) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := l.f.Close(); err != nil && l.err == nil {
		l.err = fmt.Errorf("termlog: %w", err)
	}
	return l.err
}
