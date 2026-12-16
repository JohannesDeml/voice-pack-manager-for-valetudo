package api

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/johannesdeml/voice-pack-manager-for-valetudo/internal/library"
)

func newServer(t *testing.T) http.Handler {
	t.Helper()
	lib, err := library.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return (&Server{Library: lib, Version: "test"}).Handler()
}

// do sends a request as the UI would: to localhost, from its own origin.
func do(t *testing.T, h http.Handler, method, target string, body []byte) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, "http://localhost:8737"+target, bytes.NewReader(body))
	if method != http.MethodGet {
		req.Header.Set("Origin", "http://localhost:8737")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.NewDecoder(rec.Body).Decode(&v); err != nil {
		t.Fatalf("decoding %q: %v", rec.Body.String(), err)
	}
	return v
}

func dummy(t *testing.T) []byte {
	data, err := os.ReadFile("../voicepack/testdata/dummy.pkg")
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestImportListAndPlay(t *testing.T) {
	h := newServer(t)

	rec := do(t, h, "POST", "/api/packs/import?kind=official&language=de&name=German&source=de.pkg", dummy(t))
	if rec.Code != http.StatusCreated {
		t.Fatalf("import: %d %s", rec.Code, rec.Body)
	}
	created := decode[packJSON](t, rec)
	if created.Slug != "de" || created.SoundCount != 5 {
		t.Fatalf("created %+v", created)
	}

	rec = do(t, h, "GET", "/api/packs", nil)
	list := decode[[]packJSON](t, rec)
	if len(list) != 1 || list[0].Name != "German" {
		t.Fatalf("list %+v", list)
	}

	rec = do(t, h, "GET", "/api/packs/official/de", nil)
	detail := decode[packDetailJSON](t, rec)
	if len(detail.Sounds) != 5 || len(detail.Categories) == 0 {
		t.Fatalf("detail %+v", detail)
	}
	cf := detail.Sounds[1]
	if cf.Name != "clean_finish.wav" || cf.Title != "Cleaning finished" || cf.Category != "cleaning" ||
		cf.SampleRate != 44100 || cf.Status != library.Original {
		t.Errorf("clean_finish: %+v", cf)
	}

	rec = do(t, h, "GET", "/api/packs/official/de/sounds/start.wav", nil)
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "audio/wav" ||
		!bytes.HasPrefix(rec.Body.Bytes(), []byte("RIFF")) {
		t.Fatalf("sound: %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}

	rec = do(t, h, "POST", "/api/packs/import?kind=official&language=de", dummy(t))
	if rec.Code != http.StatusConflict {
		t.Errorf("second import: %d", rec.Code)
	}
}

func TestErrors(t *testing.T) {
	h := newServer(t)
	for _, tc := range []struct {
		method, target string
		body           []byte
		want           int
	}{
		{"GET", "/api/packs/official/xx", nil, 404},
		{"GET", "/api/packs/nope/de", nil, 404},
		{"GET", "/api/packs/official/de/sounds/start.wav", nil, 404},
		{"GET", "/api/nothing", nil, 404},
		{"POST", "/api/packs/import?kind=remix&name=x", []byte("garbage"), 400},
		{"POST", "/api/packs/import?kind=remix", dummy(t), 400},
	} {
		rec := do(t, h, tc.method, tc.target, tc.body)
		if rec.Code != tc.want {
			t.Errorf("%s %s: %d, want %d (%s)", tc.method, tc.target, rec.Code, tc.want, rec.Body)
		}
		if !strings.Contains(rec.Header().Get("Content-Type"), "json") {
			t.Errorf("%s %s: error is not JSON", tc.method, tc.target)
		}
	}
}

// Encoded slashes and dots must not reach outside the pack.
func TestTraversal(t *testing.T) {
	h := newServer(t)
	do(t, h, "POST", "/api/packs/import?kind=official&language=de", dummy(t))
	for _, target := range []string{
		"/api/packs/official/de/sounds/..%2Fpack.json",
		"/api/packs/official/de/sounds/%2E%2E",
		"/api/packs/official/..%2Fremixes/sounds/start.wav",
	} {
		rec := do(t, h, "GET", target, nil)
		if rec.Code == http.StatusOK {
			t.Errorf("%s: 200, body %q", target, rec.Body.String()[:min(40, rec.Body.Len())])
		}
	}
}

func TestGuard(t *testing.T) {
	h := newServer(t)
	send := func(method, host, origin string) int {
		req := httptest.NewRequest(method, "http://"+host+"/api/packs/import?kind=remix&name=x", io.NopCloser(bytes.NewReader(nil)))
		if method == "GET" {
			req = httptest.NewRequest(method, "http://"+host+"/api/packs", nil)
		}
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	// DNS rebinding: a foreign host name pointing at 127.0.0.1.
	if code := send("GET", "evil.example:8737", ""); code != http.StatusForbidden {
		t.Errorf("foreign host: %d", code)
	}
	for _, host := range []string{"localhost:8737", "127.0.0.1:8737", "[::1]:8737"} {
		if code := send("GET", host, ""); code != http.StatusOK {
			t.Errorf("GET via %s: %d", host, code)
		}
	}
	// Another web page posting to the app.
	if code := send("POST", "localhost:8737", "https://evil.example"); code != http.StatusForbidden {
		t.Errorf("cross-origin POST: %d", code)
	}
	if code := send("POST", "localhost:8737", "http://localhost:8737"); code == http.StatusForbidden {
		t.Errorf("same-origin POST refused")
	}
}

func TestNoUIHint(t *testing.T) {
	h := newServer(t)
	rec := do(t, h, "GET", "/", nil)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "not built") {
		t.Errorf("/: %d %q", rec.Code, rec.Body)
	}
}
