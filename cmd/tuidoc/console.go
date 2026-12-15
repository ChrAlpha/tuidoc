package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ChrAlpha/tuidoc/internal/arbiter"
	"github.com/ChrAlpha/tuidoc/internal/session"
	"github.com/ChrAlpha/tuidoc/internal/tuipreset"
	"github.com/ChrAlpha/tuidoc/internal/vt"
	"github.com/ChrAlpha/tuidoc/web"
)

// validID is the form of a session ID. The Host uses session IDs as file
// names, so the console checks them once, here at its boundary.
var validID = regexp.MustCompile(`^[A-Za-z0-9._-]{1,128}$`)

// logLimit is how many of a session's newest events the console keeps for
// replay.
const logLimit = 10000

// titleLen is the most characters of a session's title.
const titleLen = 60

// presetConfig is what the page offers for one preset.
type presetConfig struct {
	Name      string `json:"name"`
	Bin       string `json:"bin"`
	Installed bool   `json:"installed"` // Bin is found on PATH
	Notes     string `json:"notes"`
}

// console keeps, for one Host, what a chat front end keeps of each session:
// its metadata (preset, cwd and title), the input queue and the terminal
// fan-out. It serves them, with the Host's calls, as an HTTP API and a page.
// The metadata lives in StateDir/console, one file per session.
type console struct {
	host *session.Host
	dir  string // where the metadata files are
	cwd  string // the cwd the page offers a new session

	mu       sync.Mutex
	sessions map[session.ID]*chat
}

// newConsole loads the metadata in stateDir/console.
func newConsole(stateDir, cwd string) (*console, error) {
	c := &console{dir: filepath.Join(stateDir, "console"), cwd: cwd, sessions: map[session.ID]*chat{}}
	if err := os.MkdirAll(c.dir, 0o700); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(c.dir)
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		id, ok := strings.CutSuffix(e.Name(), ".json")
		if !ok || !validID.MatchString(id) {
			continue
		}
		b, err := os.ReadFile(filepath.Join(c.dir, e.Name()))
		if err != nil {
			return nil, err
		}
		m := new(meta)
		if err := json.Unmarshal(b, m); err != nil {
			return nil, fmt.Errorf("session metadata %s: %w", e.Name(), err)
		}
		c.sessionLocked(session.ID(id)).meta = m
	}
	return c, nil
}

// meta is what the console stores of a session, from its first successful
// start on.
type meta struct {
	Title   string    `json:"title"`
	Preset  string    `json:"preset"`
	Cwd     string    `json:"cwd"`
	Created time.Time `json:"created"`
	Updated time.Time `json:"updated"` // the last start or input
}

// chat is what the console keeps of one session.
type chat struct {
	c    *console
	id   session.ID
	term *fanout
	kick chan struct{} // an offer of the queue's head is due

	// offer serializes offers with stops, so that no offer the stop did not
	// see lands after it.
	offer sync.Mutex
	// ctl serializes starts, and every change of meta with its write, so
	// that the file and the program follow the same order of changes.
	ctl sync.Mutex

	// Guarded by c.mu.
	meta    *meta           // nil until the console first started the session
	queue   []message       // the input queue, oldest first
	ids     map[string]bool // every command ID ever queued: a repeated send is dropped
	stopped bool            // a stop came after the last send: offer nothing
	log     []entry         // the newest events, in Seq order
	grew    chan struct{}   // closed when log grows
}

type message struct {
	CommandID string `json:"command_id"`
	Text      string `json:"text"`
}

// entry is a logged event, encoded once for every reader.
type entry struct {
	seq  uint64
	data []byte
}

// session returns the console's state of session id, creating it.
func (c *console) session(id session.ID) *chat {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.sessionLocked(id)
}

func (c *console) sessionLocked(id session.ID) *chat {
	s := c.sessions[id]
	if s == nil {
		s = &chat{
			c: c, id: id, term: &fanout{c: c, id: id, tabs: map[*feed[chunk]]bool{}}, kick: make(chan struct{}, 1),
			ids: map[string]bool{}, grew: make(chan struct{}),
		}
		c.sessions[id] = s
		go s.offers()
	}
	return s
}

// metadata returns the session's metadata; ok is false until the console
// first started the session.
func (s *chat) metadata() (m meta, ok bool) {
	s.c.mu.Lock()
	defer s.c.mu.Unlock()
	if s.meta == nil {
		return meta{}, false
	}
	return *s.meta, true
}

// store writes m as the session's metadata, replacing the file whole. Its
// caller holds ctl.
func (s *chat) store(m meta) error {
	b, _ := json.Marshal(m) // strings and times
	path := filepath.Join(s.c.dir, string(s.id)+".json")
	if err := os.WriteFile(path+".tmp", b, 0o600); err != nil {
		return err
	}
	if err := os.Rename(path+".tmp", path); err != nil {
		return err
	}
	s.c.mu.Lock()
	s.meta = &m
	s.c.mu.Unlock()
	return nil
}

// sink takes every event of the Host and logs it. Input, status, ready and
// exited events wake the session's offers. The sink never calls the Host,
// which calls it.
func (c *console) sink(e session.Event) {
	b, _ := json.Marshal(e)
	c.mu.Lock()
	defer c.mu.Unlock()
	s := c.sessionLocked(e.Session)
	switch e.Kind {
	case session.EvInput:
		if e.Phase == session.PhaseTyped {
			s.queue = slices.DeleteFunc(s.queue, func(m message) bool { return m.CommandID == e.CommandID })
		}
		s.wake()
	case session.EvStatus, session.EvReady:
		s.wake()
	case session.EvExited:
		s.wake()
		s.term.end()
	}
	s.log = append(s.log, entry{e.Seq, b})
	if len(s.log) > logLimit {
		s.log = s.log[1:]
	}
	close(s.grew)
	s.grew = make(chan struct{})
}

func (s *chat) wake() {
	select {
	case s.kick <- struct{}{}:
	default:
	}
}

// offers hands the Host the queue's head whenever it is woken, unless a stop
// came after the last send. The Host holds one message at a time: while it
// holds or awaits one, the offer fails with ErrBusy and the next input event
// wakes this again; while the program is not running, its next ready does.
func (s *chat) offers() {
	for range s.kick {
		s.offer.Lock()
		s.c.mu.Lock()
		var head message
		ok := len(s.queue) > 0 && !s.stopped
		if ok {
			head = s.queue[0]
		}
		s.c.mu.Unlock()
		if ok {
			_, _ = s.c.host.Send(context.Background(), s.id, head.CommandID, head.Text)
		}
		s.offer.Unlock()
	}
}

func (c *console) routes() http.Handler {
	mux := http.NewServeMux()
	page := http.FileServerFS(web.Assets)
	mux.Handle("GET /{$}", page)
	mux.Handle("GET /js/{file}", page)
	mux.Handle("GET /app.css", page)
	mux.HandleFunc("GET /api/config", c.config)
	mux.HandleFunc("GET /api/sessions", c.list)
	mux.HandleFunc("POST /api/sessions", c.start)
	c.handle(mux, "GET /api/sessions/{id}/events", c.events)
	c.handle(mux, "GET /api/sessions/{id}/log", c.rowLog)
	c.handle(mux, "GET /api/sessions/{id}/log/page", c.rowPage)
	c.handle(mux, "GET /api/sessions/{id}/doc", c.doc)
	c.handle(mux, "POST /api/sessions/{id}/input", c.input)
	c.handle(mux, "POST /api/sessions/{id}/stop", c.stop)
	c.handle(mux, "POST /api/sessions/{id}/terminate", c.terminate)
	c.handle(mux, "GET /api/sessions/{id}/terminal", c.terminal)
	c.handle(mux, "POST /api/sessions/{id}/keys", c.keys)
	return mux
}

// handle routes pattern to h with the session its path names. Only a start
// makes a session: a route that names one the console does not know answers
// 404 and keeps no state, so that requests for made-up IDs, which any web
// page can send as simple GETs, cost nothing.
func (c *console) handle(mux *http.ServeMux, pattern string, h func(http.ResponseWriter, *http.Request, *chat)) {
	mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if !validID.MatchString(id) {
			http.Error(w, "invalid session ID", http.StatusBadRequest)
			return
		}
		c.mu.Lock()
		s := c.sessions[session.ID(id)]
		c.mu.Unlock()
		if s == nil {
			http.Error(w, "unknown session", http.StatusNotFound)
			return
		}
		h(w, r, s)
	})
}

// config is what the page offers: the presets, the cwd of a new session and
// the size of every session's terminal.
func (c *console) config(w http.ResponseWriter, _ *http.Request) {
	presets := []presetConfig{}
	for _, p := range tuipreset.List() {
		_, err := exec.LookPath(p.Bin)
		presets = append(presets, presetConfig{Name: p.Name, Bin: p.Bin, Installed: err == nil, Notes: p.Notes})
	}
	writeJSON(w, struct {
		Cwd     string         `json:"cwd"`
		Cols    uint16         `json:"cols"`
		Rows    uint16         `json:"rows"`
		Presets []presetConfig `json:"presets"`
	}{c.cwd, session.Size.Cols, session.Size.Rows, presets})
}

type startRequest struct {
	Session session.ID `json:"session"`
	Preset  string     `json:"preset"`
	Cwd     string     `json:"cwd"`
}

// start starts a session, starts an ended one again, or restates a running
// one, and answers with its ID; a request without one starts a new session.
// The Host refuses another preset or cwd than the session's.
func (c *console) start(w http.ResponseWriter, r *http.Request) {
	var req startRequest
	if !decode(w, r, &req) {
		return
	}
	if req.Session == "" {
		req.Session = session.ID(rand.Text())
	}
	p, ok := tuipreset.Lookup(req.Preset)
	switch {
	case !validID.MatchString(string(req.Session)):
		http.Error(w, "invalid session ID", http.StatusBadRequest)
		return
	case !ok:
		http.Error(w, "unknown preset", http.StatusBadRequest)
		return
	case !filepath.IsAbs(req.Cwd):
		http.Error(w, "cwd must be an absolute path", http.StatusBadRequest)
		return
	}
	s := c.session(req.Session)
	s.ctl.Lock()
	defer s.ctl.Unlock()
	now := time.Now()
	m, ok := s.metadata()
	if !ok {
		m = meta{Created: now}
	}
	m.Preset, m.Cwd, m.Updated = p.Name, req.Cwd, now
	err := c.host.Start(r.Context(), session.StartRequest{Session: s.id, Preset: m.Preset, Cwd: m.Cwd})
	if err != nil {
		httpError(w, err)
		return
	}
	if err := s.store(m); err != nil {
		httpError(w, err)
		return
	}
	writeJSON(w, map[string]session.ID{"session": req.Session})
}

// list lists the sessions the console started, the most recently updated
// first, each with its metadata, the Host's state of it, and the inputs the
// console has yet to deliver.
func (c *console) list(w http.ResponseWriter, _ *http.Request) {
	type item struct {
		Session session.ID `json:"session"`
		meta
		Running bool                 `json:"running"`
		Ready   bool                 `json:"ready"`
		State   arbiter.ProgramState `json:"state"`
		Blocked vt.BlockedKind       `json:"blocked,omitempty"`
		Msg     string               `json:"msg,omitempty"`
		Pending []message            `json:"pending"`
	}
	infos := map[session.ID]session.Info{}
	for _, info := range c.host.Sessions() {
		infos[info.Session] = info
	}
	items := []item{}
	c.mu.Lock()
	for id, s := range c.sessions {
		if s.meta == nil {
			continue
		}
		info := infos[id]
		items = append(items, item{
			Session: id, meta: *s.meta,
			Running: info.Running, Ready: info.Ready, State: info.State, Blocked: info.Blocked, Msg: info.Msg,
			Pending: append([]message{}, s.queue...),
		})
	}
	c.mu.Unlock()
	slices.SortFunc(items, func(a, b item) int {
		if n := b.Updated.Compare(a.Updated); n != 0 {
			return n
		}
		return strings.Compare(string(a.Session), string(b.Session))
	})
	writeJSON(w, items)
}

// events streams the session's logged events with a Seq above ?after= as
// server-sent events, then every later one. A reader that fell behind the log
// goes on with the oldest event still kept.
func (c *console) events(w http.ResponseWriter, r *http.Request, s *chat) {
	var after uint64
	if v := r.URL.Query().Get("after"); v != "" {
		var err error
		if after, err = strconv.ParseUint(v, 10, 64); err != nil {
			http.Error(w, "after must be a Seq", http.StatusBadRequest)
			return
		}
	}
	rc := http.NewResponseController(w)
	streamHeaders(w)
	for {
		c.mu.Lock()
		batch := s.log[sort.Search(len(s.log), func(i int) bool { return s.log[i].seq > after }):]
		grew := s.grew
		c.mu.Unlock()
		for _, e := range batch {
			fmt.Fprintf(w, "data: %s\n\n", e.data)
			after = e.seq
		}
		if rc.Flush() != nil {
			return
		}
		select {
		case <-grew:
		case <-r.Context().Done():
			return
		}
	}
}

// input queues a message, unless its command ID was queued before, and ends
// a stop: the queue's head is offered again. The first input of a session
// without a title gives it one: its first line.
func (c *console) input(w http.ResponseWriter, r *http.Request, s *chat) {
	var m message
	if !decode(w, r, &m) {
		return
	}
	if m.CommandID == "" {
		http.Error(w, "command_id is required", http.StatusBadRequest)
		return
	}
	s.ctl.Lock()
	md, ok := s.metadata()
	if ok {
		if md.Title == "" {
			md.Title = titleOf(m.Text)
		}
		md.Updated = time.Now()
		if err := s.store(md); err != nil {
			s.ctl.Unlock()
			httpError(w, err)
			return
		}
	}
	s.ctl.Unlock()
	c.mu.Lock()
	if !s.ids[m.CommandID] {
		s.ids[m.CommandID] = true
		s.queue = append(s.queue, m)
	}
	s.stopped = false
	c.mu.Unlock()
	s.wake()
	w.WriteHeader(http.StatusAccepted)
}

// titleOf returns the title a message gives a session: its first line, at
// most titleLen characters.
func titleOf(text string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	line = strings.TrimSpace(line)
	if r := []rune(line); len(r) > titleLen {
		line = string(r[:titleLen])
	}
	return line
}

// stop is the cooperative stop: the queue offers nothing more until the next
// send, and the Host types the stop key if the program works or shows a
// dialog, releasing a held message, which stays queued.
func (c *console) stop(w http.ResponseWriter, r *http.Request, s *chat) {
	s.offer.Lock()
	c.mu.Lock()
	s.stopped = true
	c.mu.Unlock()
	sent, err := c.host.Stop(r.Context(), s.id)
	s.offer.Unlock()
	if err != nil {
		httpError(w, err)
		return
	}
	writeJSON(w, map[string]bool{"sent": sent})
}

func (c *console) terminate(w http.ResponseWriter, r *http.Request, s *chat) {
	if err := c.host.Terminate(r.Context(), s.id); err != nil {
		httpError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func httpError(w http.ResponseWriter, err error) {
	code := http.StatusInternalServerError
	switch {
	case errors.Is(err, session.ErrNotRunning):
		code = http.StatusConflict
	case errors.Is(err, session.ErrUnknownSession):
		code = http.StatusNotFound
	}
	http.Error(w, err.Error(), code)
}

func streamHeaders(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
}
