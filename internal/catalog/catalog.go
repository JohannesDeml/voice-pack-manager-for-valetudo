// Package catalog reads the list of official voice packs that the Roborock
// app offers, and downloads packs and their preview sounds from it.
//
// The list is a JSON file on Xiaomi's file server. Each entry names a pack
// file (.pkg) with its MD5 checksum. The voices built into the robot
// (English and the two Mandarin ones) are listed without a file, but their
// packs are on the server next to the others, named after their "lang"
// (package3/en.pkg); see guessPackURLs.
package catalog

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// DefaultURL is the catalog the Roborock app uses.
const DefaultURL = "https://cnbj2.fds.api.xiaomi.com/rubys/app/voice-pkg/info"

const (
	// MaxPackSize is the largest pack file downloaded. Official packs are
	// about 10 MB.
	MaxPackSize = 200 << 20
	// maxListSize limits the catalog itself (about 16 KB today).
	maxListSize = 4 << 20
	// maxPreviewSize limits a preview sound.
	maxPreviewSize = 20 << 20
	// freshFor is how long a fetched catalog is used before asking again.
	freshFor = 10 * time.Minute
	// retryAfter is how long after a failed fetch the next one is tried
	// (sooner when asked to refresh).
	retryAfter = 30 * time.Second
	// listTimeout limits fetching the list; downloads may take longer.
	listTimeout = 15 * time.Second
)

// Entry is one voice in the catalog.
type Entry struct {
	ID      int `json:"id"`
	Version int `json:"version"`
	// Language is a language code like "de"; empty for special voices.
	Language string `json:"language,omitempty"`
	// Name is an English name, like "German"; Title and Subtitle are the
	// catalog's own words, in the voice's language.
	Name     string `json:"name"`
	Title    string `json:"title"`
	Subtitle string `json:"subtitle,omitempty"`
	// Slug is the folder name the pack gets in the library: the pack file's
	// name, like "de" or "feichuan". Empty if there is no pack file.
	Slug    string `json:"slug,omitempty"`
	PackURL string `json:"-"`
	MD5     string `json:"-"`
	// Unlisted is set when the catalog names no pack file and PackURL is
	// where the pack was found for other entries like this one.
	Unlisted   bool   `json:"-"`
	PreviewURL string `json:"-"`
}

// Downloadable reports whether the entry has a pack file.
func (e Entry) Downloadable() bool { return e.PackURL != "" && e.Slug != "" }

// List is the catalog as fetched.
type List struct {
	Entries []Entry
	Fetched time.Time
	// Stale is set when the catalog could not be fetched and this is the
	// copy saved last time. Err says why.
	Stale bool
	Err   error
}

// Client fetches the catalog and the files it names. Its methods are safe for
// concurrent use.
type Client struct {
	// URL is the catalog's address (DefaultURL if empty). Pack and preview
	// files are only fetched from the same host.
	URL string
	// CacheDir keeps the last catalog and the preview sounds, for use
	// offline. Empty: no cache.
	CacheDir string
	// HTTP is the client to use; nil uses one with sensible timeouts.
	HTTP *http.Client

	mu       sync.Mutex
	list     *List
	failedAt time.Time
	failErr  error
}

func (c *Client) url() string {
	if c.URL == "" {
		return DefaultURL
	}
	return c.URL
}

func (c *Client) http() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: 5 * time.Minute}
}

// List returns the catalog, fetching it if the copy in memory is older than
// a few minutes or refresh is set. If fetching fails, the copy saved last
// time is returned with Stale set; an error is returned only when there is
// no copy at all.
func (c *Client) List(ctx context.Context, refresh bool) (*List, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !refresh && c.list != nil && !c.list.Stale && time.Since(c.list.Fetched) < freshFor {
		return c.list, nil
	}
	if !refresh && c.failErr != nil && time.Since(c.failedAt) < retryAfter {
		// Failed a moment ago: don't make every request wait for the
		// server again.
		if c.list == nil {
			return nil, c.failErr
		}
		return c.list, nil
	}
	fetchCtx, cancel := context.WithTimeout(ctx, listTimeout)
	defer cancel()
	data, err := c.get(fetchCtx, c.url(), maxListSize)
	if err == nil {
		var entries []Entry
		if entries, err = Parse(data); err == nil {
			c.list = &List{Entries: entries, Fetched: time.Now()}
			c.failErr = nil
			c.saveCache(data)
			return c.list, nil
		}
	}
	fetchErr := err
	c.failErr, c.failedAt = fetchErr, time.Now()
	if c.list == nil {
		if cached, when, err := c.loadCache(); err == nil {
			c.list = &List{Entries: cached, Fetched: when}
		}
	}
	if c.list == nil {
		return nil, fetchErr
	}
	stale := *c.list
	stale.Stale, stale.Err = true, fetchErr
	c.list = &stale
	return c.list, nil
}

// Entry returns the catalog entry with the given id.
func (c *Client) Entry(ctx context.Context, id int) (Entry, error) {
	list, err := c.List(ctx, false)
	if err != nil {
		return Entry{}, err
	}
	for _, e := range list.Entries {
		if e.ID == id {
			return e, nil
		}
	}
	return Entry{}, ErrNotFound
}

var (
	ErrNotFound = errors.New("catalog: no such voice pack")
	// ErrChecksum is returned when a download does not match its checksum.
	ErrChecksum = errors.New("catalog: the download is damaged (wrong checksum); try again")
)

// Download fetches an entry's pack file and checks it against the MD5
// checksum in the catalog.
func (c *Client) Download(ctx context.Context, e Entry) ([]byte, error) {
	if !e.Downloadable() {
		return nil, fmt.Errorf("catalog: %q has no pack to download", e.Title)
	}
	if err := c.sameHost(e.PackURL); err != nil {
		return nil, err
	}
	data, err := c.get(ctx, e.PackURL, MaxPackSize)
	if err != nil {
		return nil, err
	}
	if e.MD5 != "" {
		sum := md5.Sum(data)
		if !strings.EqualFold(hex.EncodeToString(sum[:]), e.MD5) {
			return nil, ErrChecksum
		}
	}
	return data, nil
}

// Preview returns the path of an entry's preview sound (a WAV file),
// downloading it into the cache folder first if needed.
func (c *Client) Preview(ctx context.Context, e Entry) (string, error) {
	if e.PreviewURL == "" {
		return "", ErrNotFound
	}
	if c.CacheDir == "" {
		return "", errors.New("catalog: no cache folder for previews")
	}
	if err := c.sameHost(e.PreviewURL); err != nil {
		return "", err
	}
	file := filepath.Join(c.CacheDir, "previews", fmt.Sprintf("%d-%d.wav", e.ID, e.Version))
	if _, err := os.Stat(file); err == nil {
		return file, nil
	}
	data, err := c.get(ctx, e.PreviewURL, maxPreviewSize)
	if err != nil {
		return "", err
	}
	if err := writeFile(file, data); err != nil {
		return "", err
	}
	return file, nil
}

// sameHost checks that a file URL from the catalog points to the catalog's
// own server, so a changed catalog can't make the app fetch from anywhere.
func (c *Client) sameHost(raw string) error {
	base, err := url.Parse(c.url())
	if err != nil {
		return err
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != base.Scheme || !strings.EqualFold(u.Host, base.Host) {
		return fmt.Errorf("catalog: refusing to download from %q", raw)
	}
	return nil
}

func (c *Client) get(ctx context.Context, url string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	res, err := c.http().Do(req)
	if err != nil {
		return nil, fmt.Errorf("catalog: can't reach the server of official packs (%w)", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("catalog: the server answered %s for %s", res.Status, path.Base(url))
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil {
		return nil, fmt.Errorf("catalog: download interrupted (%w)", err)
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("catalog: %s is larger than expected", path.Base(url))
	}
	return data, nil
}

func (c *Client) cacheFile() string { return filepath.Join(c.CacheDir, "catalog.json") }

func (c *Client) saveCache(data []byte) {
	if c.CacheDir != "" {
		writeFile(c.cacheFile(), data) // best effort
	}
}

func (c *Client) loadCache() ([]Entry, time.Time, error) {
	if c.CacheDir == "" {
		return nil, time.Time{}, os.ErrNotExist
	}
	info, err := os.Stat(c.cacheFile())
	if err != nil {
		return nil, time.Time{}, err
	}
	data, err := os.ReadFile(c.cacheFile())
	if err != nil {
		return nil, time.Time{}, err
	}
	entries, err := Parse(data)
	return entries, info.ModTime(), err
}

// rawEntry is an entry as the catalog has it.
type rawEntry struct {
	ID         int    `json:"voice_id"`
	Version    int    `json:"version"`
	Lang       string `json:"lang"`
	Title      string `json:"voice_title"`
	Subtitle   string `json:"voice_sub_title"`
	PackURL    string `json:"voice_pkg_url"`
	MD5        string `json:"voice_pkg_md5"`
	PreviewURL string `json:"voice_pre_listen"`
}

var (
	slugRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)
	langRe = regexp.MustCompile(`^[a-z]{2,3}$`)
	md5Re  = regexp.MustCompile(`^[0-9a-fA-F]{32}$`)
)

// Parse reads the catalog's JSON. Entries come sorted: language packs by
// language code, then the special voices in the catalog's order.
func Parse(data []byte) ([]Entry, error) {
	var doc struct {
		List []rawEntry `json:"voice_list"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("catalog: unexpected format: %w", err)
	}
	if len(doc.List) == 0 {
		return nil, errors.New("catalog: the list of official packs is empty")
	}
	var list []Entry
	for _, r := range doc.List {
		e := Entry{
			ID: r.ID, Version: r.Version, Title: strings.TrimSpace(r.Title),
			Subtitle: strings.TrimSpace(r.Subtitle), PreviewURL: r.PreviewURL,
		}
		// "prc" and "tw" are regions the app uses as languages for its
		// Chinese voices; they are not language codes ("tw" would be Twi).
		if langRe.MatchString(r.Lang) && r.Lang != "prc" && r.Lang != "tw" {
			e.Language = r.Lang
		}
		if r.PackURL != "" {
			if u, err := url.Parse(r.PackURL); err == nil {
				slug := strings.ToLower(strings.TrimSuffix(path.Base(u.Path), path.Ext(u.Path)))
				slug = strings.ReplaceAll(slug, "_", "-")
				if !slugRe.MatchString(slug) {
					slug = fmt.Sprintf("voice-%d", r.ID)
				}
				e.Slug, e.PackURL = slug, r.PackURL
				if md5Re.MatchString(r.MD5) {
					e.MD5 = strings.ToLower(r.MD5)
				}
			}
		}
		if e.Title == "" {
			e.Title = e.Slug
		}
		if e.Name = englishName(e.ID, e.Language); e.Name == "" {
			e.Name = e.Title
		}
		list = append(list, e)
	}
	guessPackURLs(list, doc.List)
	sort.SliceStable(list, func(i, j int) bool {
		a, b := list[i], list[j]
		if (a.Language != "") != (b.Language != "") {
			return a.Language != ""
		}
		if a.Language != b.Language {
			return a.Language < b.Language
		}
		return false
	})
	return list, nil
}

// guessPackURLs gives the entries without a pack file the address their pack
// has: <the folder most packs are in>/<lang>.pkg. As of 2026 that is true
// for English ("en"), Mandarin ("prc") and Taiwanese Mandarin ("tw"); the
// catalog lists them without a file because the robot comes with them. They
// have no checksum, but importing checks that the file is a voice pack.
func guessPackURLs(list []Entry, raw []rawEntry) {
	folders := map[string]int{}
	best := ""
	for _, e := range list {
		if e.PackURL == "" {
			continue
		}
		u, err := url.Parse(e.PackURL)
		if err != nil {
			continue
		}
		u.Path, u.RawQuery, u.Fragment = strings.TrimSuffix(path.Dir(u.Path), "/")+"/", "", ""
		dir := u.String()
		folders[dir]++
		if folders[dir] > folders[best] {
			best = dir
		}
	}
	if best == "" {
		return
	}
	lang := map[int]string{}
	for _, r := range raw {
		lang[r.ID] = r.Lang
	}
	for i := range list {
		e := &list[i]
		l := lang[e.ID]
		if e.PackURL != "" || !langRe.MatchString(l) {
			continue
		}
		e.Slug, e.PackURL, e.Unlisted = l, best+l+".pkg", true
	}
}

func writeFile(file string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(file), ".download-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), file)
}
