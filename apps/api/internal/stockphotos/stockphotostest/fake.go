// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

// Package stockphotostest is a fake Unsplash for tests. Its HTTP client routes requests for
// api.unsplash.com and images.unsplash.com to an httptest server while the URLs keep their
// real hosts, so the production host checks stay in force.
package stockphotostest

import (
	"encoding/json"
	"fmt"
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
}

const origHost = "X-Fake-Orig-Host"

// New starts a fake; stop it with Close.
func New() *Fake {
	f := &Fake{photos: map[string]string{}, results: map[string][]string{}, broken: map[string]bool{}, status: map[string]int{}}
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
	switch r.Header.Get(origHost) {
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
