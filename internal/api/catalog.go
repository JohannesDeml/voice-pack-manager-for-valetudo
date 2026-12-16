package api

import (
	"bytes"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/johannesdeml/voice-pack-manager-for-valetudo/internal/catalog"
	"github.com/johannesdeml/voice-pack-manager-for-valetudo/internal/library"
)

type catalogEntryJSON struct {
	catalog.Entry
	Downloadable bool `json:"downloadable"`
	Previewable  bool `json:"previewable"`
	// Pack is the official pack in the library made from this entry, if any.
	Pack *library.Ref `json:"pack,omitempty"`
	// UpdateAvailable says the catalog has a newer version than the library.
	UpdateAvailable bool `json:"updateAvailable"`
}

type catalogJSON struct {
	Entries []catalogEntryJSON `json:"entries"`
	Fetched time.Time          `json:"fetched"`
	// Offline is set when the catalog could not be fetched and the copy
	// saved last time is shown; Error says why.
	Offline bool   `json:"offline"`
	Error   string `json:"error,omitempty"`
}

// listCatalog returns the official packs that can be downloaded, and which
// of them are in the library. ?refresh=1 fetches the catalog anew.
func (s *Server) listCatalog(w http.ResponseWriter, r *http.Request) {
	if s.Catalog == nil {
		writeError(w, http.StatusNotImplemented, "downloading official packs is turned off")
		return
	}
	list, err := s.Catalog.List(r.Context(), r.URL.Query().Get("refresh") != "")
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	packs, err := s.Library.List()
	if err != nil {
		s.fail(w, err)
		return
	}
	official := map[string]*library.Pack{}
	for _, p := range packs {
		if p.Kind == library.Official {
			official[p.Slug] = p
		}
	}
	out := catalogJSON{Entries: []catalogEntryJSON{}, Fetched: list.Fetched, Offline: list.Stale}
	if list.Err != nil {
		out.Error = list.Err.Error()
	}
	for _, e := range list.Entries {
		j := catalogEntryJSON{Entry: e, Downloadable: e.Downloadable(), Previewable: e.PreviewURL != ""}
		if p, ok := official[e.Slug]; ok && e.Downloadable() {
			j.Pack = &library.Ref{Kind: p.Kind, Slug: p.Slug}
			j.UpdateAvailable = p.Catalog != nil && p.Catalog.ID == e.ID && p.Catalog.Version < e.Version
		}
		out.Entries = append(out.Entries, j)
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) catalogEntry(w http.ResponseWriter, r *http.Request) (catalog.Entry, bool) {
	if s.Catalog == nil {
		writeError(w, http.StatusNotImplemented, "downloading official packs is turned off")
		return catalog.Entry{}, false
	}
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "no such official pack")
		return catalog.Entry{}, false
	}
	e, err := s.Catalog.Entry(r.Context(), id)
	switch {
	case errors.Is(err, catalog.ErrNotFound):
		writeError(w, http.StatusNotFound, "no such official pack")
		return e, false
	case err != nil:
		writeError(w, http.StatusBadGateway, err.Error())
		return e, false
	}
	return e, true
}

// downloadCatalogPack downloads an official pack into the library, or
// replaces the one there with a newer version.
func (s *Server) downloadCatalogPack(w http.ResponseWriter, r *http.Request) {
	e, ok := s.catalogEntry(w, r)
	if !ok {
		return
	}
	if !e.Downloadable() {
		writeError(w, http.StatusConflict, e.Name+" is built into the robot and can't be downloaded")
		return
	}
	existing, err := s.Library.Get(library.Ref{Kind: library.Official, Slug: e.Slug})
	if err == nil && (existing.Catalog == nil || existing.Catalog.Version >= e.Version) {
		writeError(w, http.StatusConflict, "this official pack is already in the library")
		return
	}
	data, err := s.Catalog.Download(r.Context(), e)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	p, err := s.Library.Import(bytes.NewReader(data), library.ImportOptions{
		Kind:     library.Official,
		Slug:     e.Slug,
		Language: e.Language,
		Name:     e.Name,
		Source:   e.PackURL,
		Catalog:  &library.CatalogInfo{ID: e.ID, Version: e.Version, MD5: e.MD5},
		Replace:  existing != nil,
	})
	if err != nil {
		if errors.Is(err, library.ErrExists) {
			writeError(w, http.StatusConflict, "this official pack is already in the library")
			return
		}
		s.fail(w, err)
		return
	}
	s.packResponse(w, http.StatusCreated, p)
}

// catalogPreview plays an official pack's preview sound, cached on disk.
func (s *Server) catalogPreview(w http.ResponseWriter, r *http.Request) {
	e, ok := s.catalogEntry(w, r)
	if !ok {
		return
	}
	path, err := s.Catalog.Preview(r.Context(), e)
	if err != nil {
		if errors.Is(err, catalog.ErrNotFound) {
			writeError(w, http.StatusNotFound, "this pack has no preview")
			return
		}
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	w.Header().Set("Content-Type", "audio/wav")
	http.ServeFile(w, r, path)
}
