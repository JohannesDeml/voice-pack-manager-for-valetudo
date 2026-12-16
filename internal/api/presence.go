package api

import (
	"net/http"
	"regexp"
	"sync"
	"time"
)

// TabTimeout is how long a tab counts as open after its last heartbeat.
// Browsers slow down timers in background tabs to about once a minute, so
// this is well above that.
const TabTimeout = 2 * time.Minute

// Presence tracks the browser tabs that have the app open, so the app can
// quit by itself a while after the last one closed. Each tab sends a
// heartbeat every few seconds (a short request: an open connection per tab
// would use up the browser's few connections per server) and says goodbye
// when it closes.
type Presence struct {
	mu    sync.Mutex
	tabs  map[string]time.Time // last heartbeat per tab
	seen  bool                 // whether a tab was ever open
	since time.Time            // when the last tab closed, or the start
	now   func() time.Time
}

// NewPresence returns a Presence with no tabs, idle from now.
func NewPresence() *Presence {
	return &Presence{tabs: map[string]time.Time{}, since: time.Now(), now: time.Now}
}

// expire forgets tabs without a recent heartbeat. Must hold p.mu.
func (p *Presence) expire() {
	now := p.now()
	for id, last := range p.tabs {
		if gone := last.Add(TabTimeout); now.After(gone) {
			delete(p.tabs, id)
			if gone.After(p.since) {
				p.since = gone
			}
		}
	}
}

// Idle returns how long no tab has been open; 0 while one is.
func (p *Presence) Idle() time.Duration {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.expire()
	if len(p.tabs) > 0 {
		return 0
	}
	return p.now().Sub(p.since)
}

// Seen reports whether a tab was ever open.
func (p *Presence) Seen() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.seen
}

// Tabs returns the number of open tabs.
func (p *Presence) Tabs() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.expire()
	return len(p.tabs)
}

func (p *Presence) beat(id string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.tabs[id] = p.now()
	p.seen = true
}

func (p *Presence) leave(id string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, ok := p.tabs[id]; ok {
		delete(p.tabs, id)
		if len(p.tabs) == 0 {
			p.since = p.now()
		}
	}
}

var tabIDRe = regexp.MustCompile(`^[A-Za-z0-9-]{8,64}$`)

func tabID(w http.ResponseWriter, r *http.Request) (string, bool) {
	id := r.URL.Query().Get("tab")
	if !tabIDRe.MatchString(id) {
		writeError(w, http.StatusBadRequest, "missing or bad tab id")
		return "", false
	}
	return id, true
}

// heartbeat says that a tab is open: POST /api/heartbeat?tab=<id>.
func (s *Server) heartbeat(w http.ResponseWriter, r *http.Request) {
	if s.Presence == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if id, ok := tabID(w, r); ok {
		s.Presence.beat(id)
		w.WriteHeader(http.StatusNoContent)
	}
}

// bye says that a tab closed: POST /api/bye?tab=<id>, sent with
// navigator.sendBeacon.
func (s *Server) bye(w http.ResponseWriter, r *http.Request) {
	if s.Presence == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if id, ok := tabID(w, r); ok {
		s.Presence.leave(id)
		w.WriteHeader(http.StatusNoContent)
	}
}

// quit closes the app, unless an install is running (?force=1 quits anyway).
// The answer is sent before the app closes.
func (s *Server) quit(w http.ResponseWriter, r *http.Request) {
	if s.Quit == nil {
		writeError(w, http.StatusNotImplemented, "quitting is not supported here")
		return
	}
	if s.Robot != nil && s.Robot.Busy() && r.URL.Query().Get("force") == "" {
		writeError(w, http.StatusConflict, "a voice pack is being installed; quitting now would stop it")
		return
	}
	w.WriteHeader(http.StatusNoContent)
	if f, ok := w.(http.Flusher); ok {
		f.Flush()
	}
	go s.Quit()
}
