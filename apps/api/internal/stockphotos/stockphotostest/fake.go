// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

// Package stockphotostest is a fake Unsplash and Wikimedia Commons for tests. Its HTTP client
// routes requests for their API and image hosts to an httptest server while the URLs keep their
// real hosts, so the production host checks stay in force.
package stockphotostest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
)

// Key is the fake access key the fake expects.
const Key = "fake_unsplash_access_key_0123456789" //nolint:gosec // #nosec G101 -- test fixture, not a credential.

// Fake answers like Unsplash.
type Fake struct {
	Server *httptest.Server

	mu         sync.Mutex
	photos     map[string]string // id -> author name
	order      []string
	results    map[string][]string // query -> ids (missing query: all photos)
	broken     map[string]bool
	status     map[string]int // id -> image status (transient failures)
	redirect   bool
	failAPI    bool
	failDL     bool
	downloads  []string
	apiCalls   int
	imageCalls int
	keyLeaked  bool
	queries    []string

	wiki        map[int64]WikiFile
	wikiOrder   []int64
	wikiResults map[string][]int64
	wikiQueries []string
	wikiImages  int
	userAgents  map[string]bool
}

// WikiFile is a file of the fake Wikimedia Commons.
type WikiFile struct {
	Title   string // "File:..." title
	Author  string // Artist (HTML allowed)
	License string // license code, e.g. "cc-by-sa-4.0"
	Short   string // LicenseShortName, e.g. "CC BY-SA 4.0"
	Width   int
	Height  int
	Gone    bool // the image host answers 404
}

const origHost = "X-Fake-Orig-Host"

// New starts a fake; stop it with Close.
func New() *Fake {
	f := &Fake{photos: map[string]string{}, results: map[string][]string{}, broken: map[string]bool{}, status: map[string]int{},
		wiki: map[int64]WikiFile{}, wikiResults: map[string][]int64{}, userAgents: map[string]bool{}}
	f.Server = httptest.NewServer(http.HandlerFunc(f.serve))
	return f
}

// Close stops the fake.
func (f *Fake) Close() { f.Server.Close() }

type rewrite struct {
	target *url.URL
	base   http.RoundTripper
}

func (t rewrite) RoundTrip(r *http.Request) (*http.Response, error) {
	r2 := r.Clone(r.Context())
	r2.Header.Set(origHost, r.URL.Host)
	r2.URL.Scheme, r2.URL.Host, r2.Host = t.target.Scheme, t.target.Host, t.target.Host
	return t.base.RoundTrip(r2)
}

// Client returns the HTTP client to pass as stockphotos.Options.HTTPClient.
func (f *Fake) Client() *http.Client {
	u, _ := url.Parse(f.Server.URL)
	return &http.Client{Transport: rewrite{target: u, base: http.DefaultTransport}}
}

// AddPhoto adds a photo that every search returns (unless SetResults says otherwise).
func (f *Fake) AddPhoto(id, author string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.photos[id] = author
	f.order = append(f.order, id)
}

// SetResults makes a query return exactly these photo IDs (nil: no results).
func (f *Fake) SetResults(query string, ids ...string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.results[query] = ids
}

// Break makes a photo's image links answer 404.
func (f *Fake) Break(id string, broken bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.broken[id] = broken
}

// ImageStatus makes a photo's image links answer status (0: normal), e.g. 503 for a transient
// failure.
func (f *Fake) ImageStatus(id string, status int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.status[id] = status
}

// FailDownloads makes the download_location endpoint answer 503.
func (f *Fake) FailDownloads(on bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.failDL = on
}

// RedirectSearchesTo makes searches answer with a redirect to a foreign host.
func (f *Fake) RedirectSearchesTo(on bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.redirect = on
}

// FailAPI makes every API request answer 503.
func (f *Fake) FailAPI(on bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.failAPI = on
}

// Downloads returns the photo IDs whose download_location was called.
func (f *Fake) Downloads() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.downloads...)
}

// APICalls returns the number of API requests (images not counted).
func (f *Fake) APICalls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.apiCalls
}

// Queries returns the search queries in order.
func (f *Fake) Queries() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.queries...)
}

// KeyLeaked reports whether a request to the image host carried an Authorization header.
func (f *Fake) KeyLeaked() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.keyLeaked
}

// AddWikiFile adds a Commons file that every search returns (unless SetWikiResults says otherwise).
func (f *Fake) AddWikiFile(pageID int64, file WikiFile) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if file.Width == 0 {
		file.Width, file.Height = 1600, 1200
	}
	if _, ok := f.wiki[pageID]; !ok {
		f.wikiOrder = append(f.wikiOrder, pageID)
	}
	f.wiki[pageID] = file
}

// RemoveWikiFile deletes a Commons file (lookups answer "missing").
func (f *Fake) RemoveWikiFile(pageID int64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.wiki, pageID)
}

// SetWikiResults makes a Commons search (without " filetype:bitmap") return exactly these files.
func (f *Fake) SetWikiResults(query string, ids ...int64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.wikiResults[query] = ids
}

// WikiQueries returns the Commons search queries in order.
func (f *Fake) WikiQueries() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.wikiQueries...)
}

// WikiImageCalls returns the number of downloads from upload.wikimedia.org.
func (f *Fake) WikiImageCalls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.wikiImages
}

// UserAgents returns the User-Agent values the fake saw.
func (f *Fake) UserAgents() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]string, 0, len(f.userAgents))
	for ua := range f.userAgents {
		out = append(out, ua)
	}
	return out
}

func (f *Fake) wikiPage(id int64, index int) map[string]any {
	file, ok := f.wiki[id]
	if !ok {
		return map[string]any{"pageid": id, "missing": true, "index": index}
	}
	return map[string]any{
		"pageid": id, "title": file.Title, "index": index,
		"imageinfo": []map[string]any{{
			"width": file.Width, "height": file.Height, "mime": "image/jpeg",
			"thumburl":       fmt.Sprintf("https://upload.wikimedia.org/wikipedia/commons/thumb/%d.jpg", id),
			"descriptionurl": fmt.Sprintf("https://commons.wikimedia.org/wiki/File:%d", id),
			"extmetadata": map[string]any{
				"License":          map[string]string{"value": file.License},
				"LicenseShortName": map[string]string{"value": file.Short},
				"LicenseUrl":       map[string]string{"value": "https://creativecommons.org/licenses/by-sa/4.0/"},
				"Artist":           map[string]string{"value": file.Author},
			},
		}},
	}
}

func (f *Fake) serveWiki(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if r.URL.Path != "/w/api.php" || q.Get("action") != "query" || q.Get("format") != "json" {
		http.NotFound(w, r)
		return
	}
	var ids []int64
	if pid := q.Get("pageids"); pid != "" {
		var id int64
		if _, err := fmt.Sscanf(pid, "%d", &id); err != nil {
			http.Error(w, "bad pageids", http.StatusBadRequest)
			return
		}
		ids = []int64{id}
	} else {
		query := strings.TrimSuffix(q.Get("gsrsearch"), " filetype:bitmap")
		f.wikiQueries = append(f.wikiQueries, query)
		var ok bool
		if ids, ok = f.wikiResults[query]; !ok {
			ids = f.wikiOrder
		}
	}
	pages := make([]map[string]any, 0, len(ids))
	for i, id := range ids {
		pages = append(pages, f.wikiPage(id, i+1))
	}
	if len(pages) == 0 {
		writeJSON(w, map[string]any{"batchcomplete": true})
		return
	}
	writeJSON(w, map[string]any{"query": map[string]any{"pages": pages}})
}

func (f *Fake) serveWikiImage(w http.ResponseWriter, r *http.Request) {
	f.wikiImages++
	var id int64
	if _, err := fmt.Sscanf(r.URL.Path, "/wikipedia/commons/thumb/%d.jpg", &id); err != nil {
		http.NotFound(w, r)
		return
	}
	file, ok := f.wiki[id]
	if !ok || file.Gone {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	_, _ = w.Write(JPEG(1080, 1080*file.Height/file.Width))
}

// JPEG returns a small generated JPEG image.
func JPEG(width, height int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for x := range width {
		for y := range height {
			img.Set(x, y, color.RGBA{uint8(x % 256), uint8(y % 256), 120, 255}) //nolint:gosec // #nosec G115 -- values below 256.
		}
	}
	var buf bytes.Buffer
	_ = jpeg.Encode(&buf, img, nil)
	return buf.Bytes()
}

// ImageURL is the fake's image link for a photo and width.
func ImageURL(id string, width int) string {
	return fmt.Sprintf("https://images.unsplash.com/photo-%s?ixid=fake&w=%d", id, width)
}

func (f *Fake) photoJSON(id string) map[string]any {
	return map[string]any{
		"id": id, "width": 3000, "height": 4000, "color": "#a0522d",
		"urls": map[string]string{"regular": ImageURL(id, 1080), "small": ImageURL(id, 400)},
		"links": map[string]string{
			"html":              "https://unsplash.com/photos/" + id,
			"download_location": "https://api.unsplash.com/photos/" + id + "/download?ixid=fake",
		},
		"user": map[string]any{"name": f.photos[id], "username": "user_" + id},
	}
}

func (f *Fake) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.userAgents[r.Header.Get("User-Agent")] = true
	switch r.Header.Get(origHost) {
	case "commons.wikimedia.org":
		f.serveWiki(w, r)
		return
	case "upload.wikimedia.org":
		f.serveWikiImage(w, r)
		return
	case "images.unsplash.com":
		f.imageCalls++
		if r.Header.Get("Authorization") != "" {
			f.keyLeaked = true
		}
		id := strings.TrimPrefix(r.URL.Path, "/photo-")
		if _, ok := f.photos[id]; !ok || f.broken[id] {
			http.NotFound(w, r)
			return
		}
		if st := f.status[id]; st != 0 {
			http.Error(w, "unavailable", st)
			return
		}
		w.Header().Set("Content-Type", "image/jpeg")
		w.WriteHeader(http.StatusOK)
		return
	case "api.unsplash.com":
	default:
		http.Error(w, "unknown host", http.StatusBadGateway)
		return
	}
	f.apiCalls++
	if r.Header.Get("Authorization") != "Client-ID "+Key || r.Header.Get("Accept-Version") != "v1" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if f.failAPI {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
		return
	}
	path := r.URL.Path
	switch {
	case path == "/search/photos":
		if f.redirect {
			http.Redirect(w, r, "https://evil.example/steal", http.StatusFound)
			return
		}
		q := r.URL.Query().Get("query")
		f.queries = append(f.queries, q)
		ids, ok := f.results[q]
		if !ok {
			ids = f.order
		}
		results := make([]map[string]any, 0, len(ids))
		for _, id := range ids {
			results = append(results, f.photoJSON(id))
		}
		writeJSON(w, map[string]any{"total": len(results), "total_pages": 1, "results": results})
	case strings.HasPrefix(path, "/photos/") && strings.HasSuffix(path, "/download"):
		if f.failDL {
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return
		}
		id := strings.TrimSuffix(strings.TrimPrefix(path, "/photos/"), "/download")
		f.downloads = append(f.downloads, id)
		writeJSON(w, map[string]string{"url": ImageURL(id, 0)})
	case strings.HasPrefix(path, "/photos/"):
		id := strings.TrimPrefix(path, "/photos/")
		if _, ok := f.photos[id]; !ok {
			http.NotFound(w, r)
			return
		}
		writeJSON(w, f.photoJSON(id))
	default:
		http.NotFound(w, r)
	}
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}
