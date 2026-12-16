package api

import (
	"fmt"
	"net/http"
	"sync"
	"time"
)

// Presence tracks the browser tabs that have the app open, so the app can
// quit by itself a while after the last one closed. Each tab keeps a
// connection to /api/events open while it is open.
type Presence struct {
	mu    sync.Mutex
	tabs  int
	seen  bool      // whether a tab was ever open
	since time.Time // when the last tab closed, or the start
	quit  chan struct{}
	once  sync.Once
}

// NewPresence returns a Presence with no tabs, idle from now.
func NewPresence() *Presence {
	return &Presence{since: time.Now(), quit: make(chan struct{})}
}

// Idle returns how long no tab has been open; 0 while one is.
func (p *Presence) Idle() time.Duration {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.tabs > 0 {
		return 0
	}
	return time.Since(p.since)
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
	return p.tabs
}

// Quit tells every open tab that the app is closing.
func (p *Presence) Quit() { p.once.Do(func() { close(p.quit) }) }

// Quitting returns a channel that is closed once Quit was called.
func (p *Presence) Quitting() <-chan struct{} { return p.quit }

func (p *Presence) add(n int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.tabs += n
	p.seen = true
	if p.tabs == 0 {
		p.since = time.Now()
	}
}

// pingEvery keeps idle connections from being dropped by anything between
// browser and app, and notices tabs that went away without closing.
const pingEvery = 15 * time.Second

// events is a server-sent event stream that stays open while a tab is. It
// sends "quit" when the app closes.
func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok || s.Presence == nil {
		writeError(w, http.StatusNotImplemented, "events are not supported")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	s.Presence.add(1)
	defer s.Presence.add(-1)

	fmt.Fprint(w, "retry: 2000\nevent: hello\ndata: {}\n\n")
	flusher.Flush()
	tick := time.NewTicker(pingEvery)
	defer tick.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-s.Presence.Quitting():
			fmt.Fprint(w, "event: quit\ndata: {}\n\n")
			flusher.Flush()
			return
		case <-tick.C:
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

// quit closes the app, unless an install is running (?force=1 quits anyway).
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
	if s.Presence != nil {
		s.Presence.Quit()
	}
	go s.Quit()
}
