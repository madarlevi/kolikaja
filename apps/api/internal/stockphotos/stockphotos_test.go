// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

package stockphotos

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/madarlevi/kolikaja/apps/api/internal/stockphotos/stockphotostest"
)

func TestKey(t *testing.T) {
	for in, want := range map[string]string{
		"Rántott  Csirke":               "rántott csirke",
		"  GULYÁSLEVES ":                "gulyásleves",
		"Rántott csirke":               "rántott csirke", // decomposed á becomes NFC
		strings.Repeat("a", 250):        strings.Repeat("a", 200),
		"Paprikás\tkrumpli\nkolbásszal": "paprikás krumpli kolbásszal",
	} {
		if got := Key(in); got != want {
			t.Errorf("Key(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestBudget(t *testing.T) {
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	b := newBudget(4, func() time.Time { return now })
	for i := 0; i < 2; i++ {
		if ok, _ := b.take(); !ok {
			t.Fatalf("take %d refused", i)
		}
	}
	ok, wait := b.take()
	if ok || wait < 30*time.Minute {
		t.Fatalf("empty background half: ok=%v wait=%v", ok, wait)
	}
	now = now.Add(31 * time.Minute) // 2 per hour = one every 30 minutes
	if ok, _ := b.take(); !ok {
		t.Fatal("budget did not refill")
	}
}

func TestModeratorReserve(t *testing.T) {
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }

	// The background search used up its half: moderators still have their reserve (the
	// situation after the v0.6.1 re-search, which locked moderators out before).
	b := newBudget(10, clock)
	for {
		if ok, _ := b.take(); !ok {
			break
		}
	}
	for i := 0; i < 5; i++ {
		if ok, _ := b.takeModerator(); !ok {
			t.Fatalf("moderator take %d refused after background work", i)
		}
	}
	if ok, wait := b.takeModerator(); ok || wait <= 0 {
		t.Fatalf("the whole budget was exceeded: ok=%v wait=%v", ok, wait)
	}

	// Without background work moderators may use the whole budget, and no more.
	b = newBudget(10, clock)
	for i := 0; i < 10; i++ {
		if ok, _ := b.takeModerator(); !ok {
			t.Fatalf("moderator take %d refused", i)
		}
	}
	if ok, _ := b.takeModerator(); ok {
		t.Fatal("the whole budget was exceeded")
	}
	if ok, _ := b.take(); ok {
		t.Fatal("background took from an empty budget")
	}
	now = now.Add(13 * time.Minute) // each half refills 5 per hour: one more each after 12 minutes
	if ok, _ := b.takeModerator(); !ok {
		t.Fatal("the moderator reserve did not refill")
	}
	if ok, _ := b.take(); !ok {
		t.Fatal("the background half did not refill")
	}

	// An allowance of 1 still gives moderators a request.
	if ok, _ := newBudget(1, clock).takeModerator(); !ok {
		t.Fatal("allowance 1: moderator refused")
	}
}

func TestFairQueue(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	q := newFairQueue(5)
	for _, k := range []string{"a1", "a2", "a3"} {
		if !q.push(job{DormitoryID: a, Key: k}) {
			t.Fatalf("push %s refused", k)
		}
	}
	if q.push(job{DormitoryID: a, Key: "a1"}) {
		t.Fatal("a queued job was queued twice")
	}
	q.push(job{DormitoryID: b, Key: "b1"})
	q.push(job{DormitoryID: b, Key: "b2"})
	if q.push(job{DormitoryID: b, Key: "b3"}) {
		t.Fatal("the queue grew past its limit")
	}
	var got []string
	for {
		j, ok := q.pop()
		if !ok {
			break
		}
		got = append(got, j.Key)
	}
	if want := "a1 b1 a2 b2 a3"; strings.Join(got, " ") != want {
		t.Fatalf("order %v, want %s (dormitories take turns)", got, want)
	}
	if !q.push(job{DormitoryID: a, Key: "a1"}) {
		t.Fatal("a processed job cannot be queued again")
	}
}

func fakeClient(t *testing.T) (*stockphotostest.Fake, *Client) {
	t.Helper()
	f := stockphotostest.New()
	t.Cleanup(f.Close)
	f.AddPhoto("goulash1", "Anna Kovács")
	f.AddPhoto("goulash2", "Béla Nagy")
	return f, newClient(stockphotostest.Key, f.Client())
}

func TestClient(t *testing.T) {
	f, c := fakeClient(t)
	ctx := context.Background()
	photos, err := c.Search(ctx, "gulyásleves", "hu", 10)
	if err != nil || len(photos) != 2 {
		t.Fatalf("search: %v %d", err, len(photos))
	}
	p := photos[0]
	if p.ID != "goulash1" || p.ImageURL != stockphotostest.ImageURL("goulash1", 1080) || p.ThumbURL != stockphotostest.ImageURL("goulash1", 400) ||
		p.AuthorName != "Anna Kovács" || p.AuthorUsername != "user_goulash1" || p.PageURL != "https://unsplash.com/photos/goulash1" ||
		p.Color == nil || *p.Color != "#a0522d" || p.Width != 3000 || p.Height != 4000 {
		t.Errorf("photo: %+v", p)
	}
	if err := c.CheckImage(ctx, p.ThumbURL); err != nil {
		t.Errorf("working image: %v", err)
	}
	f.ImageStatus("goulash1", http.StatusServiceUnavailable)
	if err := c.CheckImage(ctx, p.ThumbURL); err == nil || Gone(err) {
		t.Errorf("unavailable image host must be transient: %v", err)
	}
	f.ImageStatus("goulash1", http.StatusTooManyRequests)
	if err := c.CheckImage(ctx, p.ThumbURL); err == nil || Gone(err) {
		t.Errorf("429 from the image host must be transient: %v", err)
	}
	f.ImageStatus("goulash1", 0)
	f.Break("goulash1", true)
	if err := c.CheckImage(ctx, p.ThumbURL); !errors.Is(err, ErrNotFound) || !Gone(err) {
		t.Errorf("broken image must be gone: %v", err)
	}
	if _, err := c.Photo(ctx, "unknown"); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown photo: %v", err)
	}
	if _, err := c.Photo(ctx, "../search"); !errors.Is(err, ErrNotFound) {
		t.Errorf("malformed id: %v", err)
	}
	if err := c.TrackDownload(ctx, "https://api.unsplash.com/photos/goulash2/download?ixid=fake"); err != nil {
		t.Errorf("download: %v", err)
	}
	if d := f.Downloads(); len(d) != 1 || d[0] != "goulash2" {
		t.Errorf("downloads: %v", d)
	}
	if f.KeyLeaked() {
		t.Error("the access key was sent to the image host")
	}

	f.FailAPI(true)
	var up upstreamError
	if _, err := c.Search(ctx, "x", "", 10); !errors.As(err, &up) || Gone(err) || strings.Contains(err.Error(), stockphotostest.Key) {
		t.Errorf("upstream error: %v", err)
	}
	if _, err := c.Photo(ctx, "goulash2"); err == nil || Gone(err) {
		t.Errorf("unavailable API must be transient: %v", err)
	}
}

func TestHostAllowlist(t *testing.T) {
	f, c := fakeClient(t)
	ctx := context.Background()
	for _, u := range []string{
		"https://evil.example/photo-goulash1",
		"http://images.unsplash.com/photo-goulash1",
		"https://images.unsplash.com.evil.example/photo-goulash1",
		"https://user@images.unsplash.com/photo-goulash1",
		"https://api.unsplash.com/photos/goulash1",
	} {
		if err := c.CheckImage(ctx, u); !errors.Is(err, ErrUnusable) {
			t.Errorf("CheckImage(%q) = %v, want refused", u, err)
		}
	}
	for _, u := range []string{"https://evil.example/download", "https://images.unsplash.com/photos/x/download", "http://api.unsplash.com/x"} {
		if err := c.TrackDownload(ctx, u); !errors.Is(err, ErrUnusable) {
			t.Errorf("TrackDownload(%q) = %v, want refused", u, err)
		}
	}
	f.RedirectSearchesTo(true)
	if _, err := c.Search(ctx, "gulyás", "", 10); err == nil || !strings.Contains(err.Error(), "foreign host") {
		t.Errorf("redirect to a foreign host: %v", err)
	}
}

func TestConvertRejectsForeignHosts(t *testing.T) {
	good := func() apiPhoto {
		var p apiPhoto
		p.ID, p.Width, p.Height = "abc", 3, 4
		p.URLs.Regular, p.URLs.Small = "https://images.unsplash.com/photo-abc?w=1080", "https://images.unsplash.com/photo-abc?w=400"
		p.Links.HTML, p.Links.DownloadLocation = "https://unsplash.com/photos/abc?x=1", "https://api.unsplash.com/photos/abc/download"
		p.User.Name, p.User.Username = "Anna", "anna"
		return p
	}
	if p, ok := convert(good()); !ok || p.PageURL != "https://unsplash.com/photos/abc" {
		t.Fatalf("good photo: %v %+v", ok, p)
	}
	for name, mutate := range map[string]func(*apiPhoto){
		"image host":   func(p *apiPhoto) { p.URLs.Regular = "https://evil.example/x" },
		"thumb scheme": func(p *apiPhoto) { p.URLs.Small = "http://images.unsplash.com/x" },
		"download":     func(p *apiPhoto) { p.Links.DownloadLocation = "https://evil.example/d" },
		"page":         func(p *apiPhoto) { p.Links.HTML = "https://evil.example/p" },
		"id":           func(p *apiPhoto) { p.ID = "a/b" },
		"username":     func(p *apiPhoto) { p.User.Username = "a b<script>" },
		"size":         func(p *apiPhoto) { p.Width = 0 },
		"name":         func(p *apiPhoto) { p.User.Name = " " },
	} {
		p := good()
		mutate(&p)
		if _, ok := convert(p); ok {
			t.Errorf("%s: accepted", name)
		}
	}
	p := good()
	bad := "red"
	p.Color = &bad
	if c, ok := convert(p); !ok || c.Color != nil {
		t.Errorf("invalid color must be dropped: %v %v", ok, c.Color)
	}
}

func TestAttribution(t *testing.T) {
	a, p := attribution("kolikaja", "anna", "https://unsplash.com/photos/abc")
	if a != "https://unsplash.com/@anna?utm_source=kolikaja&utm_medium=referral" ||
		p != "https://unsplash.com/photos/abc?utm_source=kolikaja&utm_medium=referral" {
		t.Errorf("attribution: %s %s", a, p)
	}
}

func TestNilServiceOffersNothing(t *testing.T) {
	var s *Service
	if s.Available() {
		t.Fatal("nil service available")
	}
	if m, err := s.Lookup(context.Background(), nil, [16]byte{}, []string{"x"}); m != nil || err != nil {
		t.Fatalf("nil lookup: %v %v", m, err)
	}
	if New(nil, Options{}).Available() {
		t.Fatal("service without a key available")
	}
}

func TestBudgetErrorIs429WithRetryAfter(t *testing.T) {
	h := NewHandler(nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/x", nil)
	h.fail(rec, req, ErrBudget{RetryAfter: 90 * time.Second})
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") != "90" ||
		!strings.Contains(rec.Body.String(), `"rate_limited"`) {
		t.Fatalf("budget error: %d %q %s", rec.Code, rec.Header().Get("Retry-After"), rec.Body.String())
	}
}

func TestSearchCache(t *testing.T) {
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	c := newSearchCache()
	milk := []Photo{{Source: SourceWikimedia, ID: "File:Milk.jpg"}}
	c.put(SourceWikimedia, "", "milk", milk, now)
	c.put(SourceWikimedia, "", "nothing", nil, now)
	if got, ok := c.get(SourceWikimedia, "", "milk", now.Add(59*time.Minute)); !ok || len(got) != 1 {
		t.Fatalf("cached answer: %v %v", got, ok)
	}
	if got, ok := c.get(SourceWikimedia, "", "nothing", now); !ok || len(got) != 0 {
		t.Errorf("an empty answer is cached too: %v %v", got, ok)
	}
	if _, ok := c.get(SourceOpenverse, "", "milk", now); ok {
		t.Error("answers are per source")
	}
	if _, ok := c.get(SourceWikimedia, "hu", "milk", now); ok {
		t.Error("answers are per language")
	}
	if p, ok := c.photo(SourceWikimedia, "File:Milk.jpg", now); !ok || p.ID != "File:Milk.jpg" {
		t.Errorf("photo from a cached answer: %+v %v", p, ok)
	}
	if _, ok := c.photo(SourceOpenverse, "File:Milk.jpg", now); ok {
		t.Error("photo lookup is per source")
	}
	if _, ok := c.get(SourceWikimedia, "", "milk", now.Add(searchCacheTTL)); ok {
		t.Error("an answer older than an hour was used")
	}
	if _, ok := c.photo(SourceWikimedia, "File:Milk.jpg", now.Add(searchCacheTTL)); ok {
		t.Error("a photo from an expired answer was used")
	}
	for i := range searchCacheEntries + 1 {
		c.put(SourcePexels, "", fmt.Sprint(i), nil, now)
	}
	if _, ok := c.get(SourcePexels, "", "0", now); ok {
		t.Error("the least recently used answer was kept beyond the limit")
	}
	if _, ok := c.get(SourcePexels, "", fmt.Sprint(searchCacheEntries), now); !ok {
		t.Error("the newest answer was dropped")
	}
}
