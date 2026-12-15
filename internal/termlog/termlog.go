// Package termlog keeps the log of a session's terminal rows that a GUI
// renders. Each row a terminal shows gets an identity, a [RowID], which it
// keeps while it stays on the screen unchanged; the screen itself is mutable,
// and a row that changes there is a new row. A row that scrolls off the top of
// the primary screen is sealed: it is final, stays in memory and is appended
// to the session's journal, a JSONL file that the next [Open] loads. Rows are
// grouped into epochs, the stretches of a session that a run's start or
// resume, a message from the GUI or an Enter typed in the terminal opens; an
// epoch is marked once the agent reports working during it.
//
// The log sees no bytes. Its owner hands it the terminal's rows as [vt.Line]s:
// the rows that leave the top of the primary screen ([Log.Seal]) and the
// screen at each frame ([Log.Frame]), and tells it when a run begins and ends
// and when an input opens an epoch. A subscriber gets a snapshot and then the
// operations that keep it current, in order ([Log.Subscribe]). The live screen
// is never stored: when a run ends, what its primary screen shows is sealed
// ([Log.End]).
//
// An agent that resumes a conversation reprints it, and so may one that erases
// its scrollback: Codex then reprints its history from the first row, or from
// a notice that earlier messages are in its transcript. From such a start
// ([Log.Begin] resumed, [Log.EraseScrollback]) until the agent reports working
// ([Log.Working]), the replay window is open, and the rows it seals are
// aligned with the history, the rows sealed when it opened: a cursor walks the
// history in order, and a row is dropped when it is the next row of the
// history the reprint repeats. Rows that came on screen while the window was
// open follow the same alignment when they seal later, as the last screenful
// of a reprint does once the next turn pushes it off. What does not align, a
// banner line that changed, a notice, the rows the screen showed when the
// scrollback was erased and everything after the reprint, is kept, its blank
// rows and repeated lines included.
package termlog

import (
	"os"
	"slices"
	"sync"
	"time"

	"github.com/ChrAlpha/tuidoc/internal/vt"
)

const (
	// snapshotRows is how many of the newest sealed rows a snapshot holds;
	// older ones are read with Page.
	snapshotRows = 3000
	// pageRows caps the rows of one page.
	pageRows = 2000
)

// RowID identifies a row. IDs are not reused; a row keeps its ID while it
// stays on the screen unchanged and when it is sealed.
type RowID uint64

// Row is the wire form of a row.
type Row struct {
	ID    RowID `json:"id"`
	Epoch int   `json:"e"`
	// Wrap is set when the row is soft-wrapped: the next row continues it.
	Wrap  bool   `json:"w,omitempty"`
	Spans []Span `json:"s,omitempty"`
}

// Span is text in one style.
type Span struct {
	T  string `json:"t"`
	Fg string `json:"fg,omitempty"` // "" default, "p<0-255>" palette, "#rrggbb" rgb
	Bg string `json:"bg,omitempty"`
	A  uint16 `json:"a,omitempty"` // bits: 1 bold, 2 faint, 4 italic, 8 underline (any kind), 16 blink, 32 inverse, 64 invisible, 128 strikethrough
}

// Origin is what opened an epoch.
type Origin string

const (
	OriginStart    Origin = "start"    // a run started
	OriginResume   Origin = "resume"   // a run resumed its vendor session
	OriginGUI      Origin = "gui"      // the GUI delivered a message
	OriginTerminal Origin = "terminal" // an Enter was typed in the terminal at rest
)

// Epoch is a stretch of a session that an input opened.
type Epoch struct {
	N         int    `json:"n"`
	Origin    Origin `json:"origin"`
	CommandID string `json:"command_id,omitempty"`
	// Text is the message for OriginGUI, and the run's label for OriginStart
	// and OriginResume, such as "claude-code · opus · high".
	Text string    `json:"text,omitempty"`
	At   time.Time `json:"at"`
	// Turn is set once the agent reported working during the epoch.
	Turn bool `json:"turn"`
}

// Op is what a subscriber gets after its snapshot.
type Op struct {
	Type string `json:"type"` // "frame" or "epoch"
	// Seal holds the rows sealed since the last frame, oldest first. A row whose
	// ID is on screen leaves the screen.
	Seal []Row `json:"seal,omitempty"`
	// Screen holds the IDs on screen, top to bottom.
	Screen []RowID `json:"screen"`
	// Rows holds the screen rows the subscriber has not seen: those not on
	// the screen of the last frame.
	Rows []Row `json:"rows,omitempty"`
	// Alt is set when the screen is the alternate screen.
	Alt bool `json:"alt,omitempty"`
	// Epoch is an epoch that opened, or whose Turn became true.
	Epoch *Epoch `json:"epoch,omitempty"`
}

// Snapshot is the state of a log that ops then bring up to date.
type Snapshot struct {
	Epochs []Epoch `json:"epochs"`
	// Sealed holds the newest 3000 sealed rows, oldest first.
	Sealed []Row `json:"sealed"`
	// More is set when older sealed rows exist: see Page.
	More   bool  `json:"more"`
	Screen []Row `json:"screen"`
	Alt    bool  `json:"alt"`
	// Live is set while a run is attached: between Begin and End.
	Live bool `json:"live"`
}

// Log is the row log of one session. Its methods are safe for concurrent
// use.
type Log struct {
	mu  sync.Mutex
	f   *os.File
	err error // the first journal error, which Close returns

	nextID   RowID
	epochs   []Epoch
	sealed   []Row
	sealedAt map[RowID]int // index in sealed
	// pending holds the rows sealed since the last frame op: the tail of
	// sealed that subscribers have not been sent.
	pending []Row
	replay  bool
	// replayed holds the IDs of the primary screen's rows that came on screen
	// while the replay window was open: they are aligned whenever they seal.
	replayed map[RowID]bool
	// align is the alignment of the last replay window, kept while the window
	// is open or rows it marked replayed are on screen.
	align *alignment
	// firstNew is the first ID the current frame may give out.
	firstNew RowID
	live     bool

	// screens holds the last frame of the primary [0] and the alternate [1]
	// screen, without the rows sealed since.
	screens [2][]Row
	// shown and shownAlt are the screen of the last frame op.
	shown    []Row
	shownAlt bool
	subs     []subscriber
	nextSub  int
}

type subscriber struct {
	id int
	fn func(Op)
}

// Begin starts a run: the screen state starts afresh, the log is live, and an
// epoch "start", or "resume" when resumed, opens with label as its text. A
// resumed run opens the replay window.
func (l *Log) Begin(resumed bool, label string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.screens = [2][]Row{}
	l.replayed = map[RowID]bool{}
	l.live = true
	l.replay, l.align = resumed, nil
	origin := OriginStart
	if resumed {
		origin = OriginResume
		l.align = newAlignment(l.sealed)
	}
	l.openEpoch(origin, "", label)
}

// Seal records the rows that left the top of the primary screen, oldest
// first. A row equal to one of the last primary frame takes over its ID and
// epoch and leaves the screen; the rows are matched top-down, each after the
// last one matched. A row that was never on screen is new. In the replay
// window, and for rows that came on screen in it, a row that aligns with the
// history is dropped, though it still leaves the screen. The sealed rows go to
// the journal at once and to subscribers with the next frame.
func (l *Log) Seal(lines []vt.Line) {
	rows := make([]Row, len(lines))
	for i, line := range lines {
		rows[i] = rowOf(line)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.seal(rows)
}

func (l *Log) seal(rows []Row) {
	screen := l.screens[0]
	left := make([]bool, len(screen))
	var kept []Row
	j := 0
	for _, r := range rows {
		on := -1
		for i := j; i < len(screen); i++ {
			if r.same(screen[i]) {
				on = i
				break
			}
		}
		if on >= 0 {
			left[on] = true
			j = on + 1
		}
		replayed := l.replay || on >= 0 && l.replayed[screen[on].ID]
		if replayed && l.align.reprinted(r.key()) {
			continue
		}
		if on >= 0 {
			r.ID, r.Epoch = screen[on].ID, screen[on].Epoch
		} else {
			r.ID, r.Epoch = l.newID(), l.epoch()
		}
		l.add(r)
		l.pending = append(l.pending, r)
		kept = append(kept, r)
	}
	// A new slice: the old one may be the screen of the last frame op.
	var rest []Row
	for i, r := range screen {
		if !left[i] {
			rest = append(rest, r)
		}
	}
	l.screens[0] = rest
	entries := make([]entry, len(kept))
	for i := range kept {
		entries[i].Row = &kept[i]
	}
	l.journal(entries...)
}

// add appends a sealed row to memory.
func (l *Log) add(r Row) {
	l.sealedAt[r.ID] = len(l.sealed)
	l.sealed = append(l.sealed, r)
}

// EraseScrollback opens the replay window: the agent erased the scrollback
// and may reprint what it held. A reprint starts a new alignment, from the
// first row of the history.
func (l *Log) EraseScrollback() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.replay, l.align = true, newAlignment(l.sealed)
}

// Frame records the screen, top to bottom, and sends subscribers a frame op
// when rows were sealed or the IDs on screen changed. The primary and the
// alternate screen are each compared with their own last frame: first under
// the upward shift that keeps the most non-blank rows in place, which keep
// their IDs; then each other row takes the ID of the first equal row of the
// last frame that no row took yet; the remaining rows are new.
func (l *Log) Frame(lines []vt.Line, alt bool) {
	next := make([]Row, len(lines))
	for i, line := range lines {
		next[i] = rowOf(line)
	}
	s := 0
	if alt {
		s = 1
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.firstNew = l.nextID
	l.identify(next, l.screens[s])
	l.screens[s] = next
	if !alt {
		l.markReplayed(next)
	}
	l.frame(next, alt)
}

// markReplayed keeps replayed to the rows on the primary screen, adding the
// new ones while the replay window is open. The alignment goes once the
// window is closed and no row it marked is on screen.
func (l *Log) markReplayed(screen []Row) {
	marked := make(map[RowID]bool, len(l.replayed))
	for _, r := range screen {
		if l.replayed[r.ID] || l.replay && r.ID >= l.firstNew {
			marked[r.ID] = true
		}
	}
	l.replayed = marked
	if !l.replay && len(marked) == 0 {
		l.align = nil
	}
}

// identify gives the rows of a frame their IDs and epochs from prev, the last
// frame of the same screen, or new ones.
func (l *Log) identify(next, prev []Row) {
	blank := make([]bool, len(next))
	for y, r := range next {
		blank[y] = r.blank()
	}
	kept := func(y, k int) bool { return !blank[y] && next[y].same(prev[y+k]) }
	shift, best := 0, 0
	for k := range prev {
		n := 0
		for y := 0; y < len(next) && y+k < len(prev); y++ {
			if kept(y, k) {
				n++
			}
		}
		if n > best {
			shift, best = k, n
		}
	}
	used := make([]bool, len(prev))
	for y := 0; y < len(next) && y+shift < len(prev); y++ {
		if kept(y, shift) {
			next[y].ID, next[y].Epoch = prev[y+shift].ID, prev[y+shift].Epoch
			used[y+shift] = true
		}
	}
	for y := range next {
		if next[y].ID != 0 {
			continue
		}
		for i, p := range prev {
			if !used[i] && next[y].same(p) {
				next[y].ID, next[y].Epoch = p.ID, p.Epoch
				used[i] = true
				break
			}
		}
	}
	for y := range next {
		if next[y].ID == 0 {
			next[y].ID, next[y].Epoch = l.newID(), l.epoch()
		}
	}
}

// frame publishes screen as the screen of a frame op, unless no row was
// sealed and the IDs on screen are those of the last frame op.
func (l *Log) frame(screen []Row, alt bool) {
	sameIDs := func(a, b Row) bool { return a.ID == b.ID }
	if len(l.pending) == 0 && alt == l.shownAlt && slices.EqualFunc(screen, l.shown, sameIDs) {
		return
	}
	seen := make(map[RowID]bool, len(l.shown))
	for _, r := range l.shown {
		seen[r.ID] = true
	}
	op := Op{Type: "frame", Seal: l.pending, Screen: make([]RowID, len(screen)), Alt: alt}
	for y, r := range screen {
		op.Screen[y] = r.ID
		if !seen[r.ID] {
			op.Rows = append(op.Rows, r)
		}
	}
	l.pending = nil
	l.shown, l.shownAlt = screen, alt
	l.publish(op)
}

// OpenEpoch opens an epoch; the rows that are new from now on belong to it.
func (l *Log) OpenEpoch(origin Origin, commandID, text string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.openEpoch(origin, commandID, text)
}

func (l *Log) openEpoch(origin Origin, commandID, text string) {
	e := Epoch{N: l.epoch() + 1, Origin: origin, CommandID: commandID, Text: text, At: time.Now().UTC()}
	l.epochs = append(l.epochs, e)
	l.journal(entry{Epoch: &e})
	l.publish(Op{Type: "epoch", Epoch: &e})
}

// Working records that the agent reported working: the current epoch is
// marked Turn, once, and the replay window closes.
func (l *Log) Working() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.replay = false
	cur := &l.epochs[len(l.epochs)-1]
	if cur.Turn {
		return
	}
	cur.Turn = true
	e := *cur
	l.journal(entry{Epoch: &e})
	l.publish(Op{Type: "epoch", Epoch: &e})
}

// End records that the run ended: the rows of the last primary frame are
// sealed down to its last non-blank row, subscribers get a frame with an
// empty screen, and the log is no longer live.
func (l *Log) End() {
	l.mu.Lock()
	defer l.mu.Unlock()
	screen := l.screens[0]
	last := len(screen) - 1
	for last >= 0 && screen[last].blank() {
		last--
	}
	l.seal(screen[:last+1])
	l.screens = [2][]Row{}
	l.live = false
	l.frame([]Row{}, false)
}

// Subscribe returns the log's snapshot and registers fn for the ops that
// follow it, both at once, and returns a function that cancels the
// subscription. fn is called in order with the log's lock held: it must not
// block or call the log.
func (l *Log) Subscribe(fn func(Op)) (Snapshot, func()) {
	l.mu.Lock()
	defer l.mu.Unlock()
	sent := l.sealed[:len(l.sealed)-len(l.pending)]
	from := max(0, len(sent)-snapshotRows)
	s := Snapshot{
		Epochs: append([]Epoch{}, l.epochs...),
		Sealed: append([]Row{}, sent[from:]...),
		More:   from > 0,
		Screen: append([]Row{}, l.shown...),
		Alt:    l.shownAlt,
		Live:   l.live,
	}
	id := l.nextSub
	l.nextSub++
	l.subs = append(l.subs, subscriber{id: id, fn: fn})
	return s, func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		l.subs = slices.DeleteFunc(l.subs, func(s subscriber) bool { return s.id == id })
	}
}

func (l *Log) publish(op Op) {
	for _, s := range l.subs {
		s.fn(op)
	}
}

// Page returns the rows sealed before the sealed row before: the newest limit
// of them, at most 2000, oldest first. It returns none when before is not a
// sealed row. Rows are paged by the order they were sealed in rather than by
// ID, since a row keeps the ID it got on screen, and a row lower on the screen
// can be newer than the one above it.
func (l *Log) Page(before RowID, limit int) []Row {
	l.mu.Lock()
	defer l.mu.Unlock()
	i, ok := l.sealedAt[before]
	if !ok {
		return []Row{}
	}
	from := max(0, i-min(max(limit, 0), pageRows))
	return append([]Row{}, l.sealed[from:i]...)
}

func (l *Log) newID() RowID {
	id := l.nextID
	l.nextID++
	return id
}

// epoch returns the number of the current epoch, or 0 before the first.
func (l *Log) epoch() int {
	if len(l.epochs) == 0 {
		return 0
	}
	return l.epochs[len(l.epochs)-1].N
}
