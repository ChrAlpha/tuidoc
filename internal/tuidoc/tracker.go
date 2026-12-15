package tuidoc

import (
	"reflect"
	"slices"

	"github.com/ChrAlpha/tuidoc/internal/termlog"
)

// Tracker keeps the document of a session's row log up to date with the
// log's ops. Sealed rows are final and a turn ends where the next user
// message starts, so the turns before the last one whose rows are all
// sealed cannot change as long as the terminal width and inferred visual
// profile stay stable: each op re-parses from that turn on.
type Tracker struct {
	agent    string
	sealed   []line
	cols     int
	screen   []termlog.Row
	alt      bool
	attached bool
	viewport *Viewport

	regions []region
	cols0   int
	prof0   Profile
	doc     Doc
}

// Update is what changed in a document.
type Update struct {
	Order  []string `json:"order"`
	Turns  []Turn   `json:"turns,omitempty"`
	Header *Header  `json:"header,omitempty"`
	Live   *Live    `json:"live"`
}

// NewTracker starts from all of a log's sealed rows, oldest first, and the
// snapshot's screen.
func NewTracker(agent string, sealed []termlog.Row, snap termlog.Snapshot) *Tracker {
	t := &Tracker{agent: agent, screen: snap.Screen, alt: snap.Alt, attached: snap.Live}
	t.seal(sealed)
	if t.alt && len(t.screen) > 0 {
		t.viewport = &Viewport{}
		t.viewport.Push(t.screen)
	}
	t.parse(0)
	return t
}

// Doc returns the current document. The caller must not change it.
func (t *Tracker) Doc() Doc { return t.doc }

// Apply brings the document up to date with op and returns what changed;
// false when nothing did.
func (t *Tracker) Apply(op termlog.Op) (Update, bool) {
	if op.Type != "frame" {
		if e := op.Epoch; e == nil || t.attached || (e.Origin != termlog.OriginStart && e.Origin != termlog.OriginResume) {
			return Update{}, false
		}
		t.attached = true
		old := t.doc
		t.parse(len(t.regions) - 1)
		return diff(old, t.doc)
	}
	t.attached = len(op.Screen) > 0
	n := len(t.sealed)
	byID := make(map[termlog.RowID]termlog.Row, len(t.screen)+len(op.Rows))
	for _, r := range t.screen {
		byID[r.ID] = r
	}
	for _, r := range op.Rows {
		byID[r.ID] = r
	}
	t.seal(op.Seal)
	t.screen = make([]termlog.Row, len(op.Screen))
	for i, id := range op.Screen {
		t.screen[i] = byID[id]
	}
	t.alt = op.Alt

	// Native full-screen alt-screen agent: accumulate viewport history and
	// re-evaluate Active per frame during parse so overlay transitions match
	// static parsing identically.
	if t.alt && len(t.screen) > 0 {
		if t.viewport == nil {
			t.viewport = &Viewport{}
		}
		t.viewport.Push(t.screen)
	} else if !t.alt && len(t.sealed) > 0 {
		t.viewport = nil
	}

	k := -1
	for i, r := range t.regions {
		if r.end <= n {
			k = i
		}
	}
	old := t.doc
	t.parse(k)
	return diff(old, t.doc)
}

func (t *Tracker) seal(rows []termlog.Row) {
	for _, r := range rows {
		l := newLine(r, false)
		t.cols = max(t.cols, l.extent)
		t.sealed = append(t.sealed, l)
	}
}

func (t *Tracker) parse(k int) {
	var p *parser
	if t.viewport != nil && t.alt && t.viewport.Active(len(t.sealed) > 0) {
		vSealed, vScreen := t.viewport.State()
		ls := make([]line, 0, len(t.sealed)+len(vSealed))
		cols := t.cols
		ls = append(ls, t.sealed...)
		for _, r := range vSealed {
			l := newLine(r, false)
			cols = max(cols, l.extent)
			ls = append(ls, l)
		}
		p = newParser(ls, cols, vScreen, false)
		p.alt = true
		k = 0
		t.regions = nil
	} else {
		p = newParser(t.sealed, t.cols, t.screen, t.alt)
	}
	if k < 0 || p.cols != t.cols0 || p.prof != t.prof0 {
		k = 0
		t.regions = nil
	}
	from := 0
	if k < len(t.regions) {
		from = t.regions[k].start
	}
	regions, live := p.parse(from)
	t.regions = append(t.regions[:min(k, len(t.regions))], regions...)
	t.cols0 = p.cols
	t.prof0 = p.prof
	if live == nil && t.attached {
		live = &Live{Alt: t.alt}
	}
	d := p.doc(t.regions, live)
	d.Agent = t.agent
	t.doc = d
}

func diff(old, d Doc) (Update, bool) {
	u := Update{Order: make([]string, len(d.Turns)), Live: d.Live}
	changed := !reflect.DeepEqual(old.Live, d.Live) || !reflect.DeepEqual(old.Header, d.Header)
	if !reflect.DeepEqual(old.Header, d.Header) {
		u.Header = d.Header
	}
	before := make(map[string]*Turn, len(old.Turns))
	for i := range old.Turns {
		before[old.Turns[i].ID] = &old.Turns[i]
	}
	for i, tn := range d.Turns {
		u.Order[i] = tn.ID
		if o := before[tn.ID]; o == nil || !reflect.DeepEqual(*o, tn) {
			u.Turns = append(u.Turns, tn)
		}
	}
	oldOrder := make([]string, len(old.Turns))
	for i, tn := range old.Turns {
		oldOrder[i] = tn.ID
	}
	changed = changed || len(u.Turns) > 0 || !slices.Equal(oldOrder, u.Order)
	return u, changed
}
