package catalog

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
)

// fakeServer serves testdata/catalog.json, with its placeholders filled in,
// and the dummy pack for every .pkg. down makes it fail.
type fakeServer struct {
	*httptest.Server
	down     atomic.Bool
	requests atomic.Int32
}

func newFakeServer(t *testing.T) *fakeServer {
	t.Helper()
	tmpl, err := os.ReadFile("testdata/catalog.json")
	if err != nil {
		t.Fatal(err)
	}
	pkg, err := os.ReadFile("../voicepack/testdata/dummy.pkg")
	if err != nil {
		t.Fatal(err)
	}
	sum := md5.Sum(pkg)
	f := &fakeServer{}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.requests.Add(1)
		if f.down.Load() {
			http.Error(w, "down", http.StatusServiceUnavailable)
			return
		}
		switch {
		case r.URL.Path == "/info":
			s := strings.NewReplacer("{{base}}", f.URL, "{{md5}}", hex.EncodeToString(sum[:])).Replace(string(tmpl))
			w.Write([]byte(s))
		case strings.HasSuffix(r.URL.Path, ".pkg"):
			w.Write(pkg)
		case strings.HasSuffix(r.URL.Path, ".wav"):
			w.Write([]byte("RIFF preview"))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(f.Close)
	return f
}

func TestListDownloadAndPreview(t *testing.T) {
	srv := newFakeServer(t)
	c := &Client{URL: srv.URL + "/info", CacheDir: t.TempDir()}
	ctx := context.Background()

	list, err := c.List(ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range list.Entries {
		got = append(got, e.Slug+":"+e.Language)
	}
	// Language packs by code, then voices without a language.
	if want := "de:de,en:en,fr:fr,ru:ru,special-voice:"; strings.Join(got, ",") != want {
		t.Fatalf("entries %v, want %s", got, want)
	}
	if !list.Entries[0].Downloadable() || list.Entries[0].Unlisted {
		t.Fatal("German should be downloadable")
	}
	// English is listed without a file: it is looked for in the folder most
	// packs are in (not example.com, where only one is).
	en := list.Entries[1]
	if !en.Downloadable() || !en.Unlisted || en.PackURL != srv.URL+"/package/en.pkg" || en.MD5 != "" {
		t.Fatalf("English: %+v", en)
	}
	if data, err := c.Download(ctx, en); err != nil || len(data) == 0 {
		t.Fatalf("download English: %v", err)
	}

	de, err := c.Entry(ctx, 103)
	if err != nil {
		t.Fatal(err)
	}
	data, err := c.Download(ctx, de)
	if err != nil || len(data) == 0 {
		t.Fatalf("download: %v", err)
	}

	ru, _ := c.Entry(ctx, 102)
	if _, err := c.Download(ctx, ru); !errors.Is(err, ErrChecksum) {
		t.Fatalf("bad checksum: %v", err)
	}
	fr, _ := c.Entry(ctx, 9)
	if _, err := c.Download(ctx, fr); err == nil || !strings.Contains(err.Error(), "refusing") {
		t.Fatalf("other host: %v", err)
	}
	if _, err := c.Entry(ctx, 4711); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown id: %v", err)
	}

	path, err := c.Preview(ctx, de)
	if err != nil {
		t.Fatal(err)
	}
	before := srv.requests.Load()
	if again, err := c.Preview(ctx, de); err != nil || again != path {
		t.Fatalf("cached preview: %q %v", again, err)
	}
	if srv.requests.Load() != before {
		t.Fatal("preview was downloaded twice")
	}
}

func TestListFallsBackToCache(t *testing.T) {
	srv := newFakeServer(t)
	cache := t.TempDir()
	ctx := context.Background()

	if _, err := (&Client{URL: srv.URL + "/info", CacheDir: cache}).List(ctx, false); err != nil {
		t.Fatal(err)
	}
	srv.down.Store(true)

	// A new client (the app started again) while offline.
	c := &Client{URL: srv.URL + "/info", CacheDir: cache}
	list, err := c.List(ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	if !list.Stale || list.Err == nil || len(list.Entries) != 5 {
		t.Fatalf("stale list %+v", list)
	}
	// Asking again right away doesn't wait for the server again.
	before := srv.requests.Load()
	if list, err = c.List(ctx, false); err != nil || !list.Stale || srv.requests.Load() != before {
		t.Fatalf("second stale list: %+v %v, %d requests", list, err, srv.requests.Load()-before)
	}
	// Once the server is back, a refresh gets a fresh list.
	srv.down.Store(false)
	if list, err = c.List(ctx, true); err != nil || list.Stale {
		t.Fatalf("after recovery: %+v %v", list, err)
	}

	// Without a cache, being offline is an error.
	srv.down.Store(true)
	if _, err := (&Client{URL: srv.URL + "/info"}).List(ctx, false); err == nil {
		t.Fatal("no error without cache")
	}
}

func TestParseRealCatalogShape(t *testing.T) {
	// Field names and the null-ish lang of special voices, as in the real
	// catalog.
	entries, err := Parse([]byte(`{"voice_list":[
		{"voice_id":1,"version":1,"lang":"prc","voice_title":"Mandarin"},
		{"voice_id":2,"version":3,"lang":"tw","voice_title":"Taiwan"},
		{"voice_id":3001,"version":1,"voice_title":"X","voice_pkg_url":"https://h/p/rubys_xiaozhan.pkg","voice_pkg_md5":"39A45001B89C4E3B4616B610D3E48348"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Language != "" {
			t.Errorf("%d: language %q", e.ID, e.Language)
		}
	}
	last := entries[len(entries)-1]
	if last.Slug != "rubys-xiaozhan" || last.MD5 != "39a45001b89c4e3b4616b610d3e48348" {
		t.Fatalf("entry %+v", last)
	}
	if _, err := Parse([]byte(`<html>`)); err == nil {
		t.Fatal("no error for HTML")
	}
}
