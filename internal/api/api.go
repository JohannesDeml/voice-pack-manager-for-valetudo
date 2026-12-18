// Package api is the HTTP interface between the browser UI and the library.
//
// It listens on localhost only. Because any web page the user visits could
// still send requests to localhost, every request must name localhost as its
// host (which defeats DNS rebinding), and requests that change something must
// come from the app's own origin.
package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/johannesdeml/voice-pack-manager-for-valetudo/internal/catalog"
	"github.com/johannesdeml/voice-pack-manager-for-valetudo/internal/library"
	"github.com/johannesdeml/voice-pack-manager-for-valetudo/internal/robot"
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
	// Licenses is the text GET /api/licenses shows: the program's license
	// and those of the third-party software in it.
	Licenses string
	Log      *slog.Logger
	// OpenFolder shows a folder in the file manager (platform.OpenFolder).
	OpenFolder func(path string) error
	// Catalog lists and downloads official packs; nil turns that off.
	Catalog *catalog.Client
	// Robot installs packs on the robot; nil turns that off.
	Robot *robot.Installer
	// Presence tracks the open tabs (POST /api/heartbeat); nil turns that off.
	Presence *Presence
	// Quit closes the app (POST /api/quit); nil turns that off.
	Quit func()
}

// AppID is in /api/info, so a second start of the app can tell that the
// server on its port is the app.
const AppID = "voice-pack-manager"

// Handler returns the server's HTTP handler.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/info", s.info)
	mux.HandleFunc("GET /api/licenses", s.licenses)
	mux.HandleFunc("POST /api/heartbeat", s.heartbeat)
	mux.HandleFunc("POST /api/bye", s.bye)
	mux.HandleFunc("POST /api/quit", s.quit)
	mux.HandleFunc("GET /api/packs", s.listPacks)
	mux.HandleFunc("POST /api/packs/import", s.importPack)
	mux.HandleFunc("POST /api/library/reveal", s.revealLibrary)
	mux.HandleFunc("GET /api/packs/{kind}/{slug}", s.getPack)
	mux.HandleFunc("PATCH /api/packs/{kind}/{slug}", s.renamePack)
	mux.HandleFunc("DELETE /api/packs/{kind}/{slug}", s.deletePack)
	mux.HandleFunc("POST /api/packs/{kind}/{slug}/remix", s.remixPack)
	mux.HandleFunc("GET /api/packs/{kind}/{slug}/export", s.exportPack)
	mux.HandleFunc("POST /api/packs/{kind}/{slug}/reveal", s.revealPack)
	mux.HandleFunc("GET /api/packs/{kind}/{slug}/sounds/{name}", s.getSound)
	mux.HandleFunc("PUT /api/packs/{kind}/{slug}/sounds/{name}", s.putSound)
	mux.HandleFunc("POST /api/packs/{kind}/{slug}/sounds/{name}/revert", s.revertSound)
	mux.HandleFunc("GET /api/catalog", s.listCatalog)
	mux.HandleFunc("POST /api/catalog/{id}/download", s.downloadCatalogPack)
	mux.HandleFunc("GET /api/catalog/{id}/preview", s.catalogPreview)
	mux.HandleFunc("GET /api/robot", s.getRobot)
	mux.HandleFunc("PUT /api/robot", s.putRobot)
	mux.HandleFunc("POST /api/robot/check", s.checkRobot)
	mux.HandleFunc("POST /api/robot/locate", s.locateRobot)
	mux.HandleFunc("POST /api/packs/{kind}/{slug}/install", s.installPack)
	mux.HandleFunc("GET /api/install", s.installStatus)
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

// InfoJSON is the answer to GET /api/info.
type InfoJSON struct {
	App     string `json:"app"`
	Version string `json:"version"`
	DataDir string `json:"dataDir"`
	// CanQuit says whether the UI should offer a Quit button.
	CanQuit bool `json:"canQuit"`
}

func (s *Server) info(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, InfoJSON{App: AppID, Version: s.Version, DataDir: s.Library.Root(), CanQuit: s.Quit != nil})
}

// licenses shows the license texts as a plain page, opened in its own tab.
func (s *Server) licenses(w http.ResponseWriter, r *http.Request) {
	if s.Licenses == "" {
		writeError(w, http.StatusNotFound, "no license texts in this build")
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	io.WriteString(w, s.Licenses)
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
	// Version changes whenever the file does; the UI adds it to the sound's
	// URL so the browser doesn't play a cached old version.
	Version int64 `json:"version"`
}

func toSoundJSON(snd library.Sound) soundJSON {
	info := sounds.Lookup(snd.Name)
	return soundJSON{
		Name: snd.Name, Title: info.Title, Category: info.Category, Status: snd.Status,
		Duration: snd.Format.Duration(), SampleRate: snd.Format.SampleRate,
		Channels: snd.Format.Channels, BitsPerSample: snd.Format.BitsPerSample,
		Size: snd.Size, FormatError: snd.FormatErr, Version: snd.ModTime.UnixMilli(),
	}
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
		out.Sounds = append(out.Sounds, toSoundJSON(snd))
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
	var tooBig *http.MaxBytesError
	switch {
	case errors.Is(err, library.ErrNotFound):
		writeError(w, http.StatusNotFound, "not found")
		return
	case errors.Is(err, library.ErrInvalid):
		writeError(w, http.StatusBadRequest, err.Error())
		return
	case errors.As(err, &tooBig):
		writeError(w, http.StatusRequestEntityTooLarge, "the upload is too large")
		return
	case errors.Is(err, library.ErrReadOnly), errors.Is(err, library.ErrNoBase), errors.Is(err, library.ErrExists):
		writeError(w, http.StatusConflict, strings.TrimPrefix(err.Error(), "library: "))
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

// readJSON decodes a small JSON request body into v.
func readJSON(w http.ResponseWriter, r *http.Request, v any) error {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(v); err != nil {
		return fmt.Errorf("%w: request body: %v", library.ErrInvalid, err)
	}
	return nil
}

func (s *Server) packResponse(w http.ResponseWriter, status int, p *library.Pack) {
	list, err := s.Library.Sounds(p)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, status, s.summary(p, list))
}

// remixPack makes a remix of an official pack, or a duplicate of a remix.
func (s *Server) remixPack(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name string `json:"name"`
	}
	if err := readJSON(w, r, &body); err != nil {
		s.fail(w, err)
		return
	}
	p, err := s.Library.Remix(ref(r), body.Name)
	if err != nil {
		s.fail(w, err)
		return
	}
	s.packResponse(w, http.StatusCreated, p)
}

func (s *Server) renamePack(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name string `json:"name"`
	}
	if err := readJSON(w, r, &body); err != nil {
		s.fail(w, err)
		return
	}
	p, err := s.Library.Rename(ref(r), body.Name)
	if err != nil {
		s.fail(w, err)
		return
	}
	s.packResponse(w, http.StatusOK, p)
}

func (s *Server) deletePack(w http.ResponseWriter, r *http.Request) {
	if err := s.Library.Delete(ref(r)); err != nil {
		s.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// exportPack sends the pack as a .pkg download. It is built in memory first
// (about 10 MB), so a failure can still be reported as an error.
func (s *Server) exportPack(w http.ResponseWriter, r *http.Request) {
	var buf bytes.Buffer
	if err := s.Library.Export(ref(r), &buf); err != nil {
		s.fail(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.pkg"`, r.PathValue("slug")))
	w.Header().Set("Content-Length", strconv.Itoa(buf.Len()))
	w.Write(buf.Bytes())
}

func (s *Server) revealPack(w http.ResponseWriter, r *http.Request) {
	dir, err := s.Library.PackDir(ref(r))
	if err != nil {
		s.fail(w, err)
		return
	}
	s.reveal(w, dir)
}

func (s *Server) revealLibrary(w http.ResponseWriter, r *http.Request) {
	s.reveal(w, s.Library.Root())
}

func (s *Server) reveal(w http.ResponseWriter, dir string) {
	if s.OpenFolder == nil {
		writeError(w, http.StatusNotImplemented, "opening folders is not supported here")
		return
	}
	if err := s.OpenFolder(dir); err != nil {
		s.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// putSound replaces a sound of a remix. The body is a WAV file in the
// sound's format; ?status=recorded marks it as recorded (default: replaced).
func (s *Server) putSound(w http.ResponseWriter, r *http.Request) {
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, library.MaxSoundSize+1))
	if err != nil {
		s.fail(w, err)
		return
	}
	status := library.SoundStatus(r.URL.Query().Get("status"))
	if status == "" {
		status = library.Replaced
	}
	snd, err := s.Library.ReplaceSound(ref(r), r.PathValue("name"), data, status)
	if err != nil {
		s.fail(w, err)
		return
	}
	s.soundResponse(w, ref(r), snd)
}

func (s *Server) revertSound(w http.ResponseWriter, r *http.Request) {
	snd, err := s.Library.RevertSound(ref(r), r.PathValue("name"))
	if err != nil {
		s.fail(w, err)
		return
	}
	s.soundResponse(w, ref(r), snd)
}

// soundResponse answers with the sound as listed, so its version is the
// file's new modification time.
func (s *Server) soundResponse(w http.ResponseWriter, rf library.Ref, snd library.Sound) {
	if p, err := s.Library.Get(rf); err == nil {
		if list, err := s.Library.Sounds(p); err == nil {
			for _, l := range list {
				if l.Name == snd.Name {
					snd = l
				}
			}
		}
	}
	writeJSON(w, http.StatusOK, toSoundJSON(snd))
}
