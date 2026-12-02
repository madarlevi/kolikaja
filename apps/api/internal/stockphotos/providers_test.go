// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

package stockphotos

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

// fakeNet answers requests by host without any network access and records them.
type fakeNet struct {
	mu       sync.Mutex
	requests []*http.Request
	handle   func(r *http.Request) (int, http.Header, []byte)
}

func (f *fakeNet) RoundTrip(r *http.Request) (*http.Response, error) {
	f.mu.Lock()
	f.requests = append(f.requests, r)
	f.mu.Unlock()
	status, hdr, body := f.handle(r)
	if hdr == nil {
		hdr = http.Header{}
	}
	return &http.Response{StatusCode: status, Header: hdr, Body: io.NopCloser(bytes.NewReader(body)), Request: r}, nil
}

func (f *fakeNet) client() *http.Client { return &http.Client{Transport: f} }

func (f *fakeNet) hosts() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]string, 0, len(f.requests))
	for _, r := range f.requests {
		out = append(out, r.URL.Host)
	}
	return out
}

func jsonBody(t *testing.T, v any) (int, http.Header, []byte) {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return 200, http.Header{"Content-Type": {"application/json"}}, b
}

func testJPEG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for x := range w {
		for y := range h {
			img.Set(x, y, color.RGBA{uint8(x), uint8(y), 80, 255})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

const testUA = "KoliKaja/test (+https://example.test/source)"

func wmFile(id int64, title, license, short, artist string) map[string]any {
	return map[string]any{
		"pageid": id, "title": title, "index": id,
		"imageinfo": []map[string]any{{
			"width": 1600, "height": 1200, "mime": "image/jpeg",
			"thumburl":       "https://upload.wikimedia.org/wikipedia/commons/thumb/a/ab/x.jpg/1080px-x.jpg",
			"descriptionurl": "https://commons.wikimedia.org/wiki/" + url.PathEscape(title),
			"extmetadata": map[string]any{
				"License":          map[string]string{"value": license},
				"LicenseShortName": map[string]string{"value": short},
				"LicenseUrl":       map[string]string{"value": "https://creativecommons.org/licenses/by-sa/4.0"},
				"Artist":           map[string]string{"value": artist},
			},
		}},
	}
}

func TestWikimediaLicenseFilter(t *testing.T) {
	net := &fakeNet{handle: func(r *http.Request) (int, http.Header, []byte) {
		if r.URL.Host != wikimediaHost || r.URL.Path != "/w/api.php" {
			return 404, nil, nil
		}
		q := r.URL.Query()
		if q.Get("gsrsearch") != "Gulyásleves filetype:bitmap" || q.Get("gsrnamespace") != "6" {
			t.Errorf("query = %v", q)
		}
		return jsonBody(t, map[string]any{"query": map[string]any{"pages": []any{
			wmFile(1, "File:Gulyásleves tányérban.jpg", "cc-by-sa-4.0", "CC BY-SA 4.0", `<a href="//commons.wikimedia.org/wiki/User:Kati">Kati &amp; Co</a>`),
			wmFile(2, "File:NC.jpg", "cc-by-nc-2.0", "CC BY-NC 2.0", "Someone"),
			wmFile(3, "File:ND.jpg", "cc-by-nd-4.0", "CC BY-ND 4.0", "Someone"),
			wmFile(4, "File:GFDL.jpg", "gfdl", "GFDL", "Someone"),
			wmFile(5, "File:Unknown.jpg", "", "", "Someone"),
			wmFile(6, "File:CC0.jpg", "cc0", "CC0", "Somebody"),
			wmFile(7, "File:PD.jpg", "pd", "Public domain", "Old Master"),
			wmFile(8, "File:NoAuthor.jpg", "cc-by-4.0", "CC BY 4.0", "<span></span>"),
		}}})
	}}
	w := newWikimedia(testUA, net.client())
	got, err := w.Search(context.Background(), "Gulyásleves", "", 10)
	if err != nil {
		t.Fatal(err)
	}
	ids := []string{}
	for _, p := range got {
		ids = append(ids, p.ID+":"+p.LicenseName)
	}
	if strings.Join(ids, ",") != "1:CC BY-SA 4.0,6:CC0,7:Public domain" {
		t.Fatalf("accepted = %v", ids)
	}
	if got[0].AuthorName != "Kati & Co" || got[0].Title != "Gulyásleves tányérban" || got[0].Source != SourceWikimedia {
		t.Errorf("photo = %+v", got[0])
	}
	if got[0].LicenseURL == nil || *got[0].LicenseURL != "https://creativecommons.org/licenses/by-sa/4.0" {
		t.Errorf("license url = %v", got[0].LicenseURL)
	}
	if ua := net.requests[0].Header.Get("User-Agent"); ua != testUA {
		t.Errorf("User-Agent = %q", ua)
	}
}

func TestAcceptedLicense(t *testing.T) {
	for _, c := range []struct {
		code, short, want string
		ok                bool
	}{
		{"cc0", "", "CC0", true},
		{"pdm", "", "Public domain", true},
		{"pd-old-70", "Public domain", "Public domain", true},
		{"cc-by-4.0", "CC BY 4.0", "CC BY 4.0", true},
		{"cc-by-sa-3.0", "", "CC BY-SA 3.0", true},
		{"cc-by-sa-3.0", "CC BY-SA 3.0", "CC BY-SA 3.0", true},
		{"cc-by-nc-sa-2.0", "CC BY-NC-SA 2.0", "", false},
		{"cc-by-nd-4.0", "", "", false},
		{"", "CC BY-NC 4.0", "", false},
		{"gfdl", "GFDL", "", false},
		{"", "", "", false},
		{"all rights reserved", "Copyrighted", "", false},
	} {
		got, ok := acceptedLicense(c.code, c.short)
		if ok != c.ok || got != c.want {
			t.Errorf("acceptedLicense(%q, %q) = %q, %v; want %q, %v", c.code, c.short, got, ok, c.want, c.ok)
		}
	}
}

func TestOpenverse(t *testing.T) {
	id := "4bc43a04-ef46-4544-a0c1-63c63f56e276"
	img := testJPEG(t, 64, 48)
	net := &fakeNet{handle: func(r *http.Request) (int, http.Header, []byte) {
		switch {
		case r.URL.Host != openverseHost:
			return 502, nil, nil
		case r.URL.Path == "/v1/images/":
			q := r.URL.Query()
			if q.Get("license") != "cc0,pdm,by,by-sa" || q.Get("mature") != "false" || q.Get("q") != "goulash soup" {
				t.Errorf("query = %v", q)
			}
			if r.Header.Get("Authorization") != "" {
				t.Error("Openverse is used anonymously")
			}
			return jsonBody(t, map[string]any{"results": []any{
				map[string]any{"id": id, "title": "Goulash", "foreign_landing_url": "https://www.flickr.com/photos/x/1",
					"creator": "Anna", "creator_url": "https://www.flickr.com/people/x", "license": "by",
					"license_version": "2.0", "license_url": "https://creativecommons.org/licenses/by/2.0/",
					"width": 1024, "height": 768},
				map[string]any{"id": "5bc43a04-ef46-4544-a0c1-63c63f56e276", "foreign_landing_url": "https://x.test/",
					"creator": "B", "license": "by-nc", "license_version": "2.0", "width": 1024, "height": 768},
				map[string]any{"id": "6bc43a04-ef46-4544-a0c1-63c63f56e276", "foreign_landing_url": "https://x.test/",
					"creator": "C", "license": "by", "license_version": "2.0", "width": 1024, "height": 768, "mature": true},
			}})
		case r.URL.Path == "/v1/images/"+id+"/thumb/":
			return 200, http.Header{"Content-Type": {"image/jpeg"}}, img
		}
		return 404, nil, nil
	}}
	o := newOpenverse(testUA, net.client())
	got, err := o.Search(context.Background(), "goulash soup", "", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != id || got[0].LicenseName != "CC BY 2.0" || got[0].AuthorName != "Anna" {
		t.Fatalf("results = %+v", got)
	}
	if got[0].ThumbURL != "https://api.openverse.org/v1/images/"+id+"/thumb/" || got[0].ImageURL != got[0].ThumbURL {
		t.Errorf("image links = %q %q", got[0].ImageURL, got[0].ThumbURL)
	}
	data, err := o.Image(context.Background(), got[0].ThumbURL)
	if err != nil || !bytes.Equal(data, img) {
		t.Fatalf("thumb = %d bytes, %v", len(data), err)
	}
	// Only the thumbnail endpoint: the original (on a foreign host) and other API paths are refused.
	for _, u := range []string{"https://live.staticflickr.com/1/x.jpg", "https://api.openverse.org/v1/images/?q=x"} {
		if _, err := o.Image(context.Background(), u); !errors.Is(err, ErrUnusable) {
			t.Errorf("Image(%q) = %v", u, err)
		}
	}
	for _, h := range net.hosts() {
		if h != openverseHost {
			t.Errorf("request to %s", h)
		}
	}
}

func TestPexelsKeyOnlyToAPI(t *testing.T) {
	img := testJPEG(t, 32, 32)
	net := &fakeNet{handle: func(r *http.Request) (int, http.Header, []byte) {
		switch r.URL.Host {
		case pexelsHost:
			if r.Header.Get("Authorization") != "pexels_test_key" {
				return 401, nil, nil
			}
			return jsonBody(t, map[string]any{"photos": []any{map[string]any{
				"id": 123, "width": 4000, "height": 3000, "url": "https://www.pexels.com/photo/soup-123/",
				"photographer": "Péter", "photographer_url": "https://www.pexels.com/@peter", "avg_color": "#AABBCC",
				"alt": "Soup", "src": map[string]string{
					"large": "https://images.pexels.com/photos/123/a.jpeg?h=650", "medium": "https://images.pexels.com/photos/123/a.jpeg?h=350"},
			}}})
		case pexelsImageHost:
			if r.Header.Get("Authorization") != "" {
				t.Error("the Pexels key was sent to the image host")
			}
			return 200, http.Header{"Content-Type": {"image/jpeg"}}, img
		}
		return 502, nil, nil
	}}
	p := newPexels("pexels_test_key", testUA, net.client())
	got, err := p.Search(context.Background(), "soup", "", 5)
	if err != nil || len(got) != 1 {
		t.Fatalf("search = %v, %v", got, err)
	}
	if got[0].LicenseName != "Pexels License" || got[0].AuthorURL != "https://www.pexels.com/@peter" || got[0].Color == nil {
		t.Errorf("photo = %+v", got[0])
	}
	if _, err := p.Image(context.Background(), got[0].ImageURL); err != nil {
		t.Fatal(err)
	}
}

func TestPixabaySafeSearch(t *testing.T) {
	net := &fakeNet{handle: func(r *http.Request) (int, http.Header, []byte) {
		q := r.URL.Query()
		if q.Get("safesearch") != "true" || q.Get("key") != "pixabay_test_key" || q.Get("image_type") != "photo" {
			t.Errorf("query = %v", q)
		}
		if q.Get("id") == "999" {
			return 400, nil, []byte("[ERROR 400] Invalid or missing API key")
		}
		return jsonBody(t, map[string]any{"hits": []any{
			map[string]any{"id": 77, "pageURL": "https://pixabay.com/photos/soup-77/", "tags": "soup, food",
				"webformatURL": "https://pixabay.com/get/abc_640.jpg", "imageWidth": 1920, "imageHeight": 1280,
				"user": "cook", "user_id": 5},
			map[string]any{"id": 78, "pageURL": "https://pixabay.com/photos/x-78/",
				"webformatURL": "https://evil.example/x.jpg", "imageWidth": 1920, "imageHeight": 1280, "user": "x", "user_id": 6},
		}})
	}}
	p := newPixabay("pixabay_test_key", testUA, net.client())
	got, err := p.Search(context.Background(), "soup", "", 5)
	if err != nil || len(got) != 1 || got[0].ID != "77" {
		t.Fatalf("search = %+v, %v", got, err)
	}
	if got[0].AuthorURL != "https://pixabay.com/users/cook-5/" || got[0].LicenseName != "Pixabay Content License" {
		t.Errorf("photo = %+v", got[0])
	}
	_, err = p.Photo(context.Background(), "999")
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown id = %v", err)
	}
	if strings.Contains(err.Error(), "pixabay_test_key") {
		t.Error("the key leaked into an error")
	}
}

func TestWebRefusesForeignHostsAndRedirects(t *testing.T) {
	net := &fakeNet{handle: func(r *http.Request) (int, http.Header, []byte) {
		switch r.URL.Path {
		case "/away":
			return 302, http.Header{"Location": {"https://evil.example/steal"}}, nil
		case "/plain":
			return 302, http.Header{"Location": {"http://upload.wikimedia.org/x.jpg"}}, nil
		case "/inside":
			return 302, http.Header{"Location": {"https://upload.wikimedia.org/ok.jpg"}}, nil
		case "/ok.jpg":
			return 200, http.Header{"Content-Type": {"image/jpeg"}}, []byte("jpeg")
		case "/html":
			return 200, http.Header{"Content-Type": {"text/html"}}, []byte("<html>")
		case "/big":
			return 200, http.Header{"Content-Type": {"image/jpeg"}}, make([]byte, maxDownload+1)
		case "/gone":
			return 410, nil, nil
		}
		return 404, nil, nil
	}}
	w := newWeb(SourceWikimedia, testUA, net.client(), wikimediaHost, wikimediaImageHost)
	img := []string{wikimediaImageHost}
	ctx := context.Background()
	if _, err := w.getImage(ctx, "https://evil.example/x.jpg", img); !errors.Is(err, ErrUnusable) {
		t.Errorf("foreign host = %v", err)
	}
	if _, err := w.getImage(ctx, "http://upload.wikimedia.org/x.jpg", img); !errors.Is(err, ErrUnusable) {
		t.Errorf("plain http = %v", err)
	}
	if _, err := w.getImage(ctx, "https://user:pw@upload.wikimedia.org/x.jpg", img); !errors.Is(err, ErrUnusable) {
		t.Errorf("credentials = %v", err)
	}
	if n := len(net.hosts()); n != 0 {
		t.Fatalf("%d requests sent for refused URLs", n)
	}
	for _, path := range []string{"/away", "/plain"} {
		if _, err := w.getImage(ctx, "https://upload.wikimedia.org"+path, img); err == nil || strings.Contains(err.Error(), "evil") {
			t.Errorf("redirect %s = %v", path, err)
		}
	}
	if data, err := w.getImage(ctx, "https://upload.wikimedia.org/inside", img); err != nil || string(data) != "jpeg" {
		t.Errorf("redirect inside = %q, %v", data, err)
	}
	if _, err := w.getImage(ctx, "https://upload.wikimedia.org/html", img); !errors.Is(err, ErrUnusable) {
		t.Errorf("html = %v", err)
	}
	if _, err := w.getImage(ctx, "https://upload.wikimedia.org/big", img); !errors.Is(err, ErrUnusable) {
		t.Errorf("too big = %v", err)
	}
	if _, err := w.getImage(ctx, "https://upload.wikimedia.org/gone", img); !errors.Is(err, ErrNotFound) {
		t.Errorf("gone = %v", err)
	}
	for _, h := range net.hosts() {
		if h != wikimediaImageHost {
			t.Errorf("request to %s", h)
		}
	}
}

func TestPlan(t *testing.T) {
	all := []string{SourceWikimedia, SourceOpenverse, SourceUnsplash}
	show := func(as []attempt) string {
		parts := make([]string, 0, len(as))
		for _, a := range as {
			parts = append(parts, a.src+":"+a.query+":"+a.lang+":"+a.match)
		}
		return strings.Join(parts, " | ")
	}
	words := "beef goulash"
	for _, c := range []struct {
		name  string
		words *string
		eff   []string
		want  string
	}{
		// Wikimedia Commons only with English words, and its titles must match them.
		{"Gulyásleves", nil, all, "wikimedia:goulash soup::goulash soup | openverse:goulash soup:: | unsplash:goulash soup::"},
		{"Gulyásleves", &words, all, "wikimedia:beef goulash::beef goulash | openverse:beef goulash:: | unsplash:beef goulash::"},
		{"Xyzzy", nil, all, "unsplash:Xyzzy:hu: | unsplash:Xyzzy food:: | openverse:Xyzzy::Xyzzy"},
		{"Xyzzy", nil, []string{SourcePexels}, ""},
		{"Tej", nil, []string{SourceUnsplash}, "unsplash:milk::"},
	} {
		if got := show(plan(c.name, c.words, c.eff)); got != c.want {
			t.Errorf("plan(%q) = %s\nwant %s", c.name, got, c.want)
		}
	}
}

func TestCandidates(t *testing.T) {
	list := []Photo{
		{ID: "portrait", Width: 1000, Height: 1500, Title: "Gulyásleves"},
		{ID: "small", Width: 500, Height: 300, Title: "Gulyásleves"},
		{ID: "landscape", Width: 1600, Height: 1200, Title: "Gulyásleves bográcsban"},
		{ID: "other", Width: 1600, Height: 1200, Title: "Halászlé"},
		{ID: "part", Width: 1600, Height: 1200, Title: "Gulyáslevesek"},
	}
	ids := func(ps []Photo) string {
		out := []string{}
		for _, p := range ps {
			out = append(out, p.ID)
		}
		return strings.Join(out, ",")
	}
	if got := ids(candidates(list, "")); got != "landscape,other,part,portrait" {
		t.Errorf("no match = %s", got)
	}
	if got := ids(candidates(list, "Gulyásleves")); got != "landscape,part,portrait" {
		t.Errorf("match = %s", got)
	}
}

func TestPreviewSignature(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	s := New(nil, Options{Sources: []string{}, Now: func() time.Time { return now }})
	d := uuid.MustParse("01900000-0000-7000-8000-000000000001")
	p := Photo{Source: SourceWikimedia, ThumbURL: "https://upload.wikimedia.org/a.jpg"}
	link, err := url.Parse(s.previewURL(d, p))
	if err != nil || link.Path != "/api/v1/dormitories/"+d.String()+"/stock-photos/preview" {
		t.Fatalf("link = %v, %v", link, err)
	}
	q := link.Query()
	exp := now.Add(previewTTL).Unix()
	if q.Get("u") != p.ThumbURL || q.Get("e") == "" || q.Get("sig") != s.previewSig(d, SourceWikimedia, p.ThumbURL, exp) {
		t.Fatalf("query = %v", q)
	}
	if s.previewSig(d, SourceWikimedia, p.ThumbURL+"x", exp) == q.Get("sig") ||
		s.previewSig(uuid.New(), SourceWikimedia, p.ThumbURL, exp) == q.Get("sig") ||
		s.previewSig(d, SourceWikimedia, p.ThumbURL, exp+1) == q.Get("sig") {
		t.Error("the signature does not cover the URL, dormitory and expiry")
	}
	other := New(nil, Options{Sources: []string{}, Now: func() time.Time { return now }})
	if other.previewSig(d, SourceWikimedia, p.ThumbURL, exp) == q.Get("sig") {
		t.Error("the signing key is not random per process")
	}
	for raw, want := range map[string]string{
		"https://upload.wikimedia.org/x.jpg": SourceWikimedia, "https://cdn.pixabay.com/x.jpg": SourcePixabay,
		"https://images.pexels.com/x.jpg": SourcePexels, "https://api.openverse.org/v1/images/x/thumb/": SourceOpenverse,
		"https://images.unsplash.com/x": "", "http://upload.wikimedia.org/x.jpg": "", "https://evil.example/x": "",
	} {
		if got, _ := sourceOfImage(raw); got != want {
			t.Errorf("sourceOfImage(%q) = %q, want %q", raw, got, want)
		}
	}
}

func TestImageStore(t *testing.T) {
	st, err := openImageStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.close() })
	id := uuid.New()
	if err := st.save(id, map[string][]byte{"medium": []byte("m"), "thumb": []byte("t")}); err != nil {
		t.Fatal(err)
	}
	if !st.exists(id) {
		t.Fatal("missing after save")
	}
	f, err := st.open(id, "thumb")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(f)
	_ = f.Close()
	if string(b) != "t" {
		t.Errorf("thumb = %q", b)
	}
	if _, err := st.open(id, "../../etc/passwd"); err == nil {
		t.Error("variant outside the list opened")
	}
	old, err := st.older(time.Now().Add(time.Hour))
	if err != nil || len(old) != 1 || old[0] != id {
		t.Errorf("older = %v, %v", old, err)
	}
	if err := st.remove(id); err != nil || st.exists(id) {
		t.Errorf("remove = %v", err)
	}
	if _, err := openImageStore(""); err == nil {
		t.Error("empty DATA_DIR accepted")
	}
}

func TestCopyImageReencodes(t *testing.T) {
	src := testJPEG(t, 1200, 800)
	net := &fakeNet{handle: func(r *http.Request) (int, http.Header, []byte) {
		return 200, http.Header{"Content-Type": {"image/jpeg"}}, src
	}}
	s := New(nil, Options{Sources: []string{SourceWikimedia}, DataDir: t.TempDir(), HTTPClient: net.client(), UserAgent: testUA})
	t.Cleanup(func() { _ = s.Close() })
	if !s.Available() || strings.Join(s.Sources(), ",") != SourceWikimedia {
		t.Fatalf("sources = %v", s.Sources())
	}
	id, w, h, err := s.copyImage(context.Background(), Photo{Source: SourceWikimedia, ImageURL: "https://upload.wikimedia.org/a.jpg"})
	if err != nil {
		t.Fatal(err)
	}
	if w != 1080 || h != 720 {
		t.Errorf("size = %dx%d", w, h)
	}
	f, err := s.store.open(id, "thumb")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	cfg, err := jpeg.DecodeConfig(f)
	if err != nil || cfg.Width != 400 {
		t.Errorf("thumb = %+v, %v", cfg, err)
	}
	if _, _, _, err := s.copyImage(context.Background(), Photo{Source: SourceWikimedia, ImageURL: "https://evil.example/a.jpg"}); !Gone(err) {
		t.Errorf("foreign host = %v", err)
	}
}

func TestNewSources(t *testing.T) {
	dir := t.TempDir()
	for _, c := range []struct {
		o    Options
		want string
	}{
		{Options{}, ""},
		{Options{AccessKey: "k"}, "unsplash"},
		{Options{Sources: []string{}, AccessKey: "k"}, ""},
		{Options{Sources: []string{"wikimedia", "openverse", "pexels", "pixabay", "unsplash"}, DataDir: dir}, "wikimedia,openverse"},
		{Options{Sources: []string{"pixabay", "pexels", "unsplash"}, DataDir: dir, PexelsKey: "p", PixabayKey: "x", AccessKey: "k"}, "unsplash,pexels,pixabay"},
		// Without storage for copies only Unsplash (hotlinked) can be used.
		{Options{Sources: []string{"wikimedia", "unsplash"}, AccessKey: "k"}, "unsplash"},
	} {
		s := New(nil, c.o)
		if got := strings.Join(s.Sources(), ","); got != c.want {
			t.Errorf("New(%+v).Sources() = %q, want %q", c.o.Sources, got, c.want)
		}
		_ = s.Close()
	}
}

func TestTitleMatches(t *testing.T) {
	for _, c := range []struct {
		title, query string
		want         bool
	}{
		{"Goulash soup in Szeged", "goulash soup", true},
		{"Hungarian goulash soups", "goulash soup", true},
		{"GOULASH-SOUP.jpg", "Goulash soup", true},
		{"Soup kitchen", "goulash soup", false},
		{"Goulash", "goulash soup", false},
		{"Túrós csusza tepertővel", "túrós csusza", true},
		{"Turos csusza", "túrós csusza", false},
		{"Anything", "a of", false}, // no word of three letters: no match
		{"", "soup", false},
	} {
		if got := titleMatches(c.title, c.query); got != c.want {
			t.Errorf("titleMatches(%q, %q) = %v", c.title, c.query, got)
		}
	}
}

func TestPlainTextDropsControlAndFormat(t *testing.T) {
	for in, want := range map[string]string{
		"<b>Kati</b> &amp; Co":         "Kati & Co",
		"Anna\u202e evil\u202c":        "Anna evil",
		"Zero\u200bwidth\u2066x\u2069": "Zerowidthx",
		"tab\there\r\nnew  line":       "tab here new line",
		"&#x202E;reversed":             "reversed",
		"soft\u00adhyphen\ufeff":       "softhyphen",
		"   ":                          "",
		"<span>\u0007bell</span>":      "bell",
		"Ünnepi &lt;script&gt; név":    "Ünnepi <script> név",
		strings.Repeat("é", 250):       strings.Repeat("é", 200),
	} {
		if got := plainText(in, 200); got != want {
			t.Errorf("plainText(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPreviewCache(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	c := newPreviewCache(10)
	c.put("a", []byte("aaaa"), now)
	c.put("b", []byte("bbbb"), now)
	if _, ok := c.get("a", now); !ok {
		t.Fatal("a missing")
	}
	c.put("c", []byte("cccc"), now) // over 10 bytes: the least recently used (b) goes
	if _, ok := c.get("b", now); ok {
		t.Error("b kept beyond the byte limit")
	}
	if _, ok := c.get("a", now); !ok {
		t.Error("a (recently used) dropped")
	}
	if _, ok := c.get("c", now.Add(previewTTL)); ok {
		t.Error("expired entry served")
	}
	c.put("big", make([]byte, 11), now)
	if _, ok := c.get("big", now); ok || c.bytes > c.max {
		t.Errorf("oversized entry cached (%d bytes)", c.bytes)
	}
	if previewKey("wikimedia", "https://x") == previewKey("pexels", "https://x") {
		t.Error("the key does not include the source")
	}
}

func TestPreviewDownloadsAreCachedAndBudgeted(t *testing.T) {
	src := testJPEG(t, 800, 600)
	var downloads int
	net := &fakeNet{handle: func(r *http.Request) (int, http.Header, []byte) {
		downloads++
		return 200, http.Header{"Content-Type": {"image/jpeg"}}, src
	}}
	now := time.Unix(1_800_000_000, 0)
	s := New(nil, Options{Sources: []string{SourceWikimedia}, DataDir: t.TempDir(), HTTPClient: net.client(),
		Budgets: map[string]int{SourceWikimedia: 1}, Now: func() time.Time { return now }})
	t.Cleanup(func() { _ = s.Close() })
	// Previews do not use the source's API budget (here 1 an hour), only the preview budget.
	s.previewBudget = newBudget(2, s.now)
	fetch := func(u string) error {
		_, err := s.previewImage(context.Background(), SourceWikimedia, u)
		return err
	}
	for range 5 {
		if err := fetch("https://upload.wikimedia.org/a.jpg"); err != nil {
			t.Fatal(err)
		}
	}
	if downloads != 1 {
		t.Errorf("%d downloads for one replayed preview", downloads)
	}
	_ = fetch("https://upload.wikimedia.org/b.jpg")
	var budget ErrBudget
	if err := fetch("https://upload.wikimedia.org/c.jpg"); !errors.As(err, &budget) {
		t.Errorf("third distinct preview with a preview budget of 2: %v", err)
	}
}

func TestPreviewDownloadsAreBounded(t *testing.T) {
	s := New(nil, Options{Sources: []string{SourceWikimedia}, DataDir: t.TempDir(), HTTPClient: (&fakeNet{handle: func(*http.Request) (int, http.Header, []byte) {
		t.Error("downloaded while every slot was taken")
		return 500, nil, nil
	}}).client()})
	t.Cleanup(func() { _ = s.Close() })
	for range previewSlots {
		s.slots <- struct{}{}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := s.previewImage(ctx, SourceWikimedia, "https://upload.wikimedia.org/a.jpg"); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("with all slots taken: %v", err)
	}
}

// The pattern guard in web.do must accept exactly what allowedHost accepts.
func TestHostPatternMatchesAllowedHost(t *testing.T) {
	hosts := []string{"upload.wikimedia.org", "api.openverse.org"}
	re := hostPattern(hosts)
	for _, u := range []string{
		"https://upload.wikimedia.org/a.jpg",
		"https://upload.wikimedia.org",
		"https://api.openverse.org/v1/images/?q=x",
		"https://upload.wikimedia.org?x=1",
		"http://upload.wikimedia.org/a.jpg",
		"https://upload.wikimedia.org.evil.example/a.jpg",
		"https://upload.wikimedia.org@evil.example/a.jpg",
		"https://user@upload.wikimedia.org/a.jpg",
		"https://upload.wikimedia.org:8443/a.jpg",
		"https://uploadxwikimedia.org/a.jpg",
		"https://evil.example/upload.wikimedia.org",
	} {
		_, ok := allowedHost(u, hosts...)
		if got := re.MatchString(u); got != ok {
			t.Errorf("%s: pattern %v, allowedHost %v", u, got, ok)
		}
	}
}
