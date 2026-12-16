package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/johannesdeml/voice-pack-manager-for-valetudo/internal/library"
)

func TestPresence(t *testing.T) {
	lib, err := library.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	p := NewPresence()
	clock := time.Now()
	p.now = func() time.Time { return clock }
	h := (&Server{Library: lib, Presence: p}).Handler()

	if p.Seen() || p.Tabs() != 0 {
		t.Fatal("tabs before any heartbeat")
	}
	for _, tab := range []string{"tab-aaaaaaaa", "tab-bbbbbbbb"} {
		if rec := do(t, h, "POST", "/api/heartbeat?tab="+tab, nil); rec.Code != http.StatusNoContent {
			t.Fatalf("heartbeat: %d", rec.Code)
		}
	}
	if p.Tabs() != 2 || p.Idle() != 0 || !p.Seen() {
		t.Fatalf("tabs %d idle %v", p.Tabs(), p.Idle())
	}
	if rec := do(t, h, "POST", "/api/heartbeat?tab=../x", nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad tab id: %d", rec.Code)
	}

	// One tab closes properly, the other goes quiet (crashed browser).
	do(t, h, "POST", "/api/bye?tab=tab-aaaaaaaa", nil)
	clock = clock.Add(time.Minute)
	if p.Tabs() != 1 || p.Idle() != 0 {
		t.Fatalf("after bye: tabs %d idle %v", p.Tabs(), p.Idle())
	}
	clock = clock.Add(TabTimeout) // 1 minute past the quiet tab's timeout
	if p.Tabs() != 0 || p.Idle() != time.Minute {
		t.Fatalf("after timeout: tabs %d idle %v", p.Tabs(), p.Idle())
	}
}

func TestQuit(t *testing.T) {
	lib, err := library.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	quit := make(chan struct{})
	h := (&Server{Library: lib, Quit: func() { close(quit) }}).Handler()
	if rec := do(t, h, "POST", "/api/quit", nil); rec.Code != http.StatusNoContent {
		t.Fatalf("quit: %d", rec.Code)
	}
	select {
	case <-quit:
	case <-time.After(2 * time.Second):
		t.Fatal("Quit was not called")
	}
}

func TestQuitFromOtherSiteRefused(t *testing.T) {
	h := (&Server{Quit: func() { t.Fatal("quit by another site") }}).Handler()
	req := httptest.NewRequest("POST", "http://localhost:8737/api/quit", nil)
	req.Header.Set("Origin", "https://evil.example")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("cross-origin quit: %d", rec.Code)
	}
}
