package api

import (
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/johannesdeml/voice-pack-manager-for-valetudo/internal/catalog"
	"github.com/johannesdeml/voice-pack-manager-for-valetudo/internal/library"
)

// fakeCatalog serves a catalog with German (version *deVersion) and a voice
// built into the robot, and the dummy pack as de.pkg.
func fakeCatalog(t *testing.T, deVersion *atomic.Int32) *httptest.Server {
	pkg := dummy(t)
	sum := md5.Sum(pkg)
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/info":
			fmt.Fprintf(w, `{"voice_list":[
				{"voice_id":3,"version":1,"lang":"en","voice_title":"English"},
				{"voice_id":103,"version":%d,"lang":"de","voice_title":"Deutsch",
				 "voice_pkg_url":"%[2]s/de.pkg","voice_pkg_md5":"%[3]s","voice_pre_listen":"%[2]s/de.wav"}]}`,
				deVersion.Load(), srv.URL, hex.EncodeToString(sum[:]))
		case "/de.pkg", "/en.pkg":
			w.Write(pkg)
		case "/de.wav":
			w.Write([]byte("RIFFpreview"))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestCatalogDownloadAndUpdate(t *testing.T) {
	var deVersion atomic.Int32
	deVersion.Store(4)
	cat := fakeCatalog(t, &deVersion)
	lib, err := library.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	client := &catalog.Client{URL: cat.URL + "/info", CacheDir: t.TempDir()}
	h := (&Server{Library: lib, Catalog: client}).Handler()

	list := decode[catalogJSON](t, do(t, h, "GET", "/api/catalog", nil))
	if len(list.Entries) != 2 || list.Offline {
		t.Fatalf("catalog %+v", list)
	}
	de := list.Entries[0]
	if de.ID != 103 || de.Name != "German" || !de.Downloadable || de.Pack != nil || !list.Entries[1].Downloadable {
		t.Fatalf("entries %+v", list.Entries)
	}

	// English is listed without a file, but found next to the others.
	if rec := do(t, h, "POST", "/api/catalog/3/download", nil); rec.Code != http.StatusCreated {
		t.Fatalf("built-in voice: %d %s", rec.Code, rec.Body)
	} else if p := decode[packJSON](t, rec); p.Slug != "en" {
		t.Fatalf("English pack: %+v", p)
	}
	rec := do(t, h, "POST", "/api/catalog/103/download", nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("download: %d %s", rec.Code, rec.Body)
	}
	p := decode[packJSON](t, rec)
	if p.Kind != library.Official || p.Slug != "de" || p.Name != "German" || p.SoundCount != 5 {
		t.Fatalf("pack %+v", p)
	}
	if rec := do(t, h, "POST", "/api/catalog/103/download", nil); rec.Code != http.StatusConflict {
		t.Fatalf("second download: %d", rec.Code)
	}

	list = decode[catalogJSON](t, do(t, h, "GET", "/api/catalog", nil))
	if list.Entries[0].Pack == nil || list.Entries[0].UpdateAvailable {
		t.Fatalf("after download %+v", list.Entries[0])
	}

	// A newer version appears in the catalog.
	deVersion.Store(5)
	list = decode[catalogJSON](t, do(t, h, "GET", "/api/catalog?refresh=1", nil))
	if !list.Entries[0].UpdateAvailable {
		t.Fatalf("no update offered: %+v", list.Entries[0])
	}
	if rec := do(t, h, "POST", "/api/catalog/103/download", nil); rec.Code != http.StatusCreated {
		t.Fatalf("update: %d %s", rec.Code, rec.Body)
	}
	got, err := lib.Get(library.Ref{Kind: library.Official, Slug: "de"})
	if err != nil || got.Catalog.Version != 5 {
		t.Fatalf("after update: %+v %v", got, err)
	}

	rec = do(t, h, "GET", "/api/catalog/103/preview", nil)
	if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Body.String(), "RIFF") {
		t.Fatalf("preview: %d %q", rec.Code, rec.Body)
	}
	if rec := do(t, h, "GET", "/api/catalog/3/preview", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("preview without one: %d", rec.Code)
	}
	if rec := do(t, h, "GET", "/api/catalog/x/preview", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("bad id: %d", rec.Code)
	}
}
