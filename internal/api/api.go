// Package api is the HTTP interface between the browser UI and the library.
//
// It listens on localhost only. Because any web page the user visits could
// still send requests to localhost, every request must name localhost as its
// host (which defeats DNS rebinding), and requests that change something must
// come from the app's own origin.
package api

import (
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/johannesdeml/voice-pack-manager-for-valetudo/internal/library"
	"github.com/johannesdeml/voice-pack-manager-for-valetudo/internal/sounds"
)

// MaxPackSize is the largest .pkg upload accepted. Official packs are about
// 10 MB.
const MaxPackSize = 200 << 20

// Server serves the API and the UI.
type Server struct {
	Library *library.Library
	// UI is the built web UI; nil serves a hint page instead.
	UI      fs.FS
	Version string
	Log     *slog.Logger
}

// Handler returns the server's HTTP handler.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/info", s.info)
	mux.HandleFunc("GET /api/packs", s.listPacks)
	mux.HandleFunc("POST /api/packs/import", s.importPack)
	mux.HandleFunc("GET /api/packs/{kind}/{slug}", s.getPack)
	mux.HandleFunc("GET /api/packs/{kind}/{slug}/sounds/{name}", s.getSound)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, "no such API endpoint")
	})
	if s.UI != nil {
		mux.Handle("/", http.FileServerFS(s.UI))
	} else {
		mux.HandleFunc("/", noUI)
	}
	return s.guard(mux)
}

// guard rejects requests that don't come from the app on localhost.
func (s *Server) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isLocalHost(r.Host) {
			writeError(w, http.StatusForbidden, "only localhost may use this server")
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			if o := r.Header.Get("Origin"); o != "" && o != "http://"+r.Host {
				writeError(w, http.StatusForbidden, "cross-origin request refused")
				return
			}
		}
		start := time.Now()
		next.ServeHTTP(w, r)
		if s.Log != nil {
			s.Log.Debug("request", "method", r.Method, "path", r.URL.Path, "took", time.Since(start))
		}
	})
}

func isLocalHost(hostport string) bool {
	host, _, err := net.SplitHostPort(hostport)
	if err != nil {
		host = hostport
	}
	switch strings.ToLower(strings.Trim(host, "[]")) {
	case "localhost", "127.0.0.1", "::1":
		return true
	}
	return false
}

type infoJSON struct {
	Version string `json:"version"`
	DataDir string `json:"dataDir"`
}

func (s *Server) info(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, infoJSON{Version: s.Version, DataDir: s.Library.Root()})
}

type packJSON struct {
	Kind         library.Kind `json:"kind"`
	Slug         string       `json:"slug"`
	Name         string       `json:"name"`
	Language     string       `json:"language,omitempty"`
	Base         *library.Ref `json:"base,omitempty"`
	Source       string       `json:"source,omitempty"`
	Created      time.Time    `json:"created"`
	Updated      time.Time    `json:"updated"`
	SoundCount   int          `json:"soundCount"`
	ChangedCount int          `json:"changedCount"`
}

type soundJSON struct {
	Name          string              `json:"name"`
	Title         string              `json:"title"`
	Category      string              `json:"category"`
	Status        library.SoundStatus `json:"status"`
	Duration      float64             `json:"duration"`
	SampleRate    int                 `json:"sampleRate"`
	Channels      int                 `json:"channels"`
	BitsPerSample int                 `json:"bitsPerSample"`
	Size          int64               `json:"size"`
	FormatError   string              `json:"formatError,omitempty"`
}

type packDetailJSON struct {
	packJSON
	Sounds     []soundJSON       `json:"sounds"`
	Categories []sounds.Category `json:"categories"`
}

func (s *Server) summary(p *library.Pack, list []library.Sound) packJSON {
	return packJSON{
		Kind: p.Kind, Slug: p.Slug, Name: p.Name, Language: p.Language, Base: p.Base,
		Source: p.Source, Created: p.Created, Updated: p.Updated,
		SoundCount: len(list), ChangedCount: len(p.Sounds),
	}
}

func (s *Server) listPacks(w http.ResponseWriter, r *http.Request) {
	packs, err := s.Library.List()
	if err != nil {
		s.fail(w, err)
		return
	}
	out := make([]packJSON, 0, len(packs))
	for _, p := range packs {
		list, err := s.Library.Sounds(p)
		if err != nil {
			s.fail(w, err)
			return
		}
		out = append(out, s.summary(p, list))
	}
	writeJSON(w, http.StatusOK, out)
}

func ref(r *http.Request) library.Ref {
	return library.Ref{Kind: library.Kind(r.PathValue("kind")), Slug: r.PathValue("slug")}
}

func (s *Server) getPack(w http.ResponseWriter, r *http.Request) {
	p, err := s.Library.Get(ref(r))
	if err != nil {
		s.fail(w, err)
		return
	}
	list, err := s.Library.Sounds(p)
	if err != nil {
		s.fail(w, err)
		return
	}
	out := packDetailJSON{packJSON: s.summary(p, list), Sounds: make([]soundJSON, 0, len(list)), Categories: sounds.Categories}
	for _, snd := range list {
		info := sounds.Lookup(snd.Name)
		out.Sounds = append(out.Sounds, soundJSON{
			Name: snd.Name, Title: info.Title, Category: info.Category, Status: snd.Status,
			Duration: snd.Format.Duration(), SampleRate: snd.Format.SampleRate,
			Channels: snd.Format.Channels, BitsPerSample: snd.Format.BitsPerSample,
			Size: snd.Size, FormatError: snd.FormatErr,
		})
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) getSound(w http.ResponseWriter, r *http.Request) {
	path, err := s.Library.SoundPath(ref(r), r.PathValue("name"))
	if err != nil {
		s.fail(w, err)
		return
	}
	f, err := os.Open(path)
	if err != nil {
		s.fail(w, err)
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		s.fail(w, err)
		return
	}
	w.Header().Set("Content-Type", "audio/wav")
	// Sounds change when the user replaces them; let the browser revalidate.
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeContent(w, r, info.Name(), info.ModTime(), f)
}

// importPack adds an uploaded .pkg. The body is the raw file; the query says
// what it is: kind=official&language=de, or kind=remix&name=My+pack. source
// is an optional note on where it came from, like the file name.
func (s *Server) importPack(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	opts := library.ImportOptions{
		Kind:     library.Kind(q.Get("kind")),
		Name:     q.Get("name"),
		Language: q.Get("language"),
		Source:   q.Get("source"),
	}
	body := http.MaxBytesReader(w, r.Body, MaxPackSize)
	p, err := s.Library.Import(body, opts)
	if err != nil {
		var tooBig *http.MaxBytesError
		switch {
		case errors.As(err, &tooBig):
			writeError(w, http.StatusRequestEntityTooLarge, "the file is too large for a voice pack")
		case errors.Is(err, library.ErrExists):
			writeError(w, http.StatusConflict, "this official pack is already in the library")
		case errors.Is(err, library.ErrInvalid):
			writeError(w, http.StatusBadRequest, err.Error())
		default:
			s.fail(w, err)
		}
		return
	}
	list, err := s.Library.Sounds(p)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, s.summary(p, list))
}

// fail answers with the right status for a library error.
func (s *Server) fail(w http.ResponseWriter, err error) {
	if errors.Is(err, library.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	if s.Log != nil {
		s.Log.Error("request failed", "err", err)
	}
	writeError(w, http.StatusInternalServerError, err.Error())
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func noUI(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	io.WriteString(w, `<!doctype html><meta charset="utf-8"><title>Voice Pack Manager</title>
<body style="font-family:system-ui;max-width:40em;margin:4em auto;line-height:1.5">
<h1>The UI is not built into this binary</h1>
<p>Run <code>just build</code>, or during development open the Vite dev server
(<code>just dev</code>) instead. The API is running at <code>/api/</code>.</p>`)
}
