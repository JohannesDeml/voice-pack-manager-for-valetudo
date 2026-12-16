package api

import (
	"bufio"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/johannesdeml/voice-pack-manager-for-valetudo/internal/library"
)

func TestPresenceAndQuit(t *testing.T) {
	lib, err := library.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	presence := NewPresence()
	quit := make(chan struct{})
	srv := httptest.NewServer((&Server{Library: lib, Presence: presence, Quit: func() { close(quit) }}).Handler())
	defer srv.Close()

	if presence.Idle() <= 0 {
		t.Fatal("not idle without tabs")
	}
	// A tab opens the event stream; srv.URL is 127.0.0.1, which counts as
	// localhost.
	res, err := http.Get(srv.URL + "/api/events")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	events := bufio.NewReader(res.Body)
	readEvent := func() string {
		for {
			line, err := events.ReadString('\n')
			if err != nil {
				t.Fatalf("reading events: %v", err)
			}
			if name, ok := strings.CutPrefix(strings.TrimSpace(line), "event: "); ok {
				return name
			}
		}
	}
	if e := readEvent(); e != "hello" {
		t.Fatalf("first event %q", e)
	}
	if presence.Tabs() != 1 || presence.Idle() != 0 {
		t.Fatalf("tabs %d idle %v", presence.Tabs(), presence.Idle())
	}

	req, _ := http.NewRequest("POST", srv.URL+"/api/quit", nil)
	req.Header.Set("Origin", srv.URL)
	qres, err := http.DefaultClient.Do(req)
	if err != nil || qres.StatusCode != http.StatusNoContent {
		t.Fatalf("quit: %v %v", qres.Status, err)
	}
	if e := readEvent(); e != "quit" {
		t.Fatalf("event after quit %q", e)
	}
	select {
	case <-quit:
	case <-time.After(2 * time.Second):
		t.Fatal("Quit was not called")
	}
	res.Body.Close()
	deadline := time.Now().Add(2 * time.Second)
	for presence.Tabs() != 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if presence.Tabs() != 0 {
		t.Fatal("tab still counted after its stream closed")
	}
}

func TestQuitFromOtherSiteRefused(t *testing.T) {
	h := (&Server{Library: nil, Quit: func() { t.Fatal("quit by another site") }}).Handler()
	req := httptest.NewRequest("POST", "http://localhost:8737/api/quit", nil)
	req.Header.Set("Origin", "https://evil.example")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("cross-origin quit: %d", rec.Code)
	}
}
