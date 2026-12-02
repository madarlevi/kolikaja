// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

package stockphotos

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Hosts the client talks to. Requests to any other host are refused (SSRF guard): photo data
// comes from a third party, so every URL in it is checked before the server fetches it.
const (
	apiBase   = "https://api.unsplash.com"
	apiHost   = "api.unsplash.com"
	imageHost = "images.unsplash.com"
	siteHost  = "unsplash.com"

	requestTimeout = 10 * time.Second
	maxBody        = 1 << 20
	maxImageBody   = 4 << 10
	maxURLLength   = 2048
	// maxPageURL leaves room for the referral parameters added to the photo page link.
	maxPageURL   = 1900
	maxRedirects = 3
)

var (
	idPattern       = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
	usernamePattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
	colorPattern    = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)
)

// License of every Unsplash photo.
const (
	unsplashLicense    = "Unsplash License"
	unsplashLicenseURL = "https://unsplash.com/license"
)

func ptr[T any](v T) *T { return &v }

// ErrNotFound is returned when a source does not know a photo ID (404/410): definitely gone.
var ErrNotFound = errors.New("stockphotos: photo not found")

// ErrUnusable is returned when a photo's data or image does not pass the checks: definitely
// unusable (foreign host, invalid data, unaccepted license, not an image).
var ErrUnusable = errors.New("stockphotos: photo not usable")

// Gone reports whether err means the photo is definitely gone or unusable, as opposed to a
// transient problem (network, timeout, 5xx, 429) that is retried later.
func Gone(err error) bool { return errors.Is(err, ErrNotFound) || errors.Is(err, ErrUnusable) }

// upstreamError is an unexpected answer from Unsplash. Its text never contains the key.
type upstreamError struct{ status int }

func (e upstreamError) Error() string {
	return "stockphotos: the source answered " + strconv.Itoa(e.status)
}

// Photo is a validated photo of a source as stored in the dictionary (Unsplash links without
// utm parameters). For sources other than Unsplash ImageURL and ThumbURL are the source's image
// links the server downloads from; they are never stored or shown.
type Photo struct {
	Source           string
	ID               string
	ImageURL         string
	ThumbURL         string
	Width, Height    int
	Color            *string
	AuthorName       string
	AuthorUsername   string // Unsplash
	AuthorURL        string // other sources: the author's or the photo's page
	PageURL          string
	DownloadLocation string // Unsplash
	LicenseName      string
	LicenseURL       *string
	// Title is the photo's title at the source (only for matching, never stored).
	Title string
}

type apiPhoto struct {
	ID     string  `json:"id"`
	Width  int     `json:"width"`
	Height int     `json:"height"`
	Color  *string `json:"color"`
	URLs   struct {
		Regular string `json:"regular"`
		Small   string `json:"small"`
	} `json:"urls"`
	Links struct {
		HTML             string `json:"html"`
		DownloadLocation string `json:"download_location"`
	} `json:"links"`
	User struct {
		Name     string `json:"name"`
		Username string `json:"username"`
	} `json:"user"`
}

// Client calls the Unsplash API with the operator's access key.
type Client struct {
	key  string
	http *http.Client
	ua   string
}

// newClient returns a client. hc is only replaced in tests (a transport that answers like
// Unsplash); the host checks stay in force either way.
func newClient(key string, hc *http.Client) *Client {
	if hc == nil {
		hc = &http.Client{Timeout: requestTimeout}
	}
	c := *hc
	if c.Timeout == 0 {
		c.Timeout = requestTimeout
	}
	c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= maxRedirects {
			return errors.New("stockphotos: too many redirects")
		}
		if req.URL.Scheme != "https" || (req.URL.Host != apiHost && req.URL.Host != imageHost) {
			return errors.New("stockphotos: redirect to a foreign host refused")
		}
		return nil
	}
	return &Client{key: key, http: &c}
}

// allowed reports whether raw is an https URL on exactly the given host.
func allowed(raw, host string) (*url.URL, bool) {
	if len(raw) > maxURLLength {
		return nil, false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host != host || u.User != nil {
		return nil, false
	}
	return u, true
}

func (c *Client) apiGet(ctx context.Context, rawURL string, out any) error {
	if _, ok := allowed(rawURL, apiHost); !ok {
		return ErrUnusable
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Client-ID "+c.key)
	req.Header.Set("Accept-Version", "v1")
	if c.ua != "" {
		req.Header.Set("User-Agent", c.ua)
	}
	resp, err := c.http.Do(req) //nolint:gosec // #nosec G704 -- host checked above: api.unsplash.com only.
	if err != nil {
		return fmt.Errorf("stockphotos: unsplash request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	switch {
	case resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone:
		return ErrNotFound
	case resp.StatusCode != http.StatusOK:
		return upstreamError{status: resp.StatusCode}
	case out == nil:
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxBody))
		return nil
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(out); err != nil {
		return fmt.Errorf("stockphotos: unsplash answer: %w", err)
	}
	return nil
}

// Search returns usable photos for query, best first (Unsplash relevance order). lang may be
// empty.
func (c *Client) Search(ctx context.Context, query, lang string, perPage int) ([]Photo, error) {
	q := url.Values{}
	q.Set("query", query)
	q.Set("per_page", strconv.Itoa(perPage))
	q.Set("content_filter", "high")
	if lang != "" {
		q.Set("lang", lang)
	}
	var out struct {
		Results []apiPhoto `json:"results"`
	}
	if err := c.apiGet(ctx, apiBase+"/search/photos?"+q.Encode(), &out); err != nil {
		return nil, err
	}
	photos := make([]Photo, 0, len(out.Results))
	for _, p := range out.Results {
		if ph, ok := convert(p); ok {
			photos = append(photos, ph)
		}
	}
	return photos, nil
}

// Photo returns one photo by ID.
func (c *Client) Photo(ctx context.Context, id string) (Photo, error) {
	if !idPattern.MatchString(id) {
		return Photo{}, ErrNotFound
	}
	var p apiPhoto
	if err := c.apiGet(ctx, apiBase+"/photos/"+id, &p); err != nil {
		return Photo{}, err
	}
	ph, ok := convert(p)
	if !ok {
		return Photo{}, ErrUnusable
	}
	return ph, nil
}

// Image is never used for Unsplash: its photos are loaded from images.unsplash.com (the API
// guidelines require hotlinking).
func (c *Client) Image(context.Context, string) ([]byte, error) { return nil, ErrUnusable }

// TrackDownload tells Unsplash that a photo was chosen (required by the API guidelines when
// an application uses a photo).
func (c *Client) TrackDownload(ctx context.Context, location string) error {
	return c.apiGet(ctx, location, nil)
}

// CheckImage verifies that an image link works: https on images.unsplash.com, status 200/206
// and an image content type. 404/410 and a non-image answer are definite (ErrNotFound,
// ErrUnusable); anything else is transient. At most 4 KiB of a body is read. The access key is
// never sent to the image host.
func (c *Client) CheckImage(ctx context.Context, rawURL string) error {
	if _, ok := allowed(rawURL, imageHost); !ok {
		return ErrUnusable
	}
	for _, method := range []string{http.MethodHead, http.MethodGet} {
		req, err := http.NewRequestWithContext(ctx, method, rawURL, nil)
		if err != nil {
			return err
		}
		if method == http.MethodGet {
			req.Header.Set("Range", "bytes=0-1023")
		}
		if c.ua != "" {
			req.Header.Set("User-Agent", c.ua)
		}
		resp, err := c.http.Do(req) //nolint:gosec // #nosec G704 -- host checked above: images.unsplash.com only.
		if err != nil {
			return fmt.Errorf("stockphotos: image check: %w", err)
		}
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxImageBody))
		_ = resp.Body.Close()
		if method == http.MethodHead && (resp.StatusCode == http.StatusMethodNotAllowed || resp.StatusCode == http.StatusForbidden) {
			continue
		}
		switch {
		case resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone:
			return ErrNotFound
		case resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent:
			return upstreamError{status: resp.StatusCode}
		}
		ct, _, err := mime.ParseMediaType(resp.Header.Get("Content-Type"))
		if err != nil || !strings.HasPrefix(ct, "image/") {
			return ErrUnusable
		}
		return nil
	}
	return ErrUnusable
}

// convert validates a photo from Unsplash; anything unexpected makes it unusable.
func convert(p apiPhoto) (Photo, bool) {
	if !idPattern.MatchString(p.ID) || p.Width <= 0 || p.Height <= 0 {
		return Photo{}, false
	}
	if _, ok := allowed(p.URLs.Regular, imageHost); !ok {
		return Photo{}, false
	}
	if _, ok := allowed(p.URLs.Small, imageHost); !ok {
		return Photo{}, false
	}
	if _, ok := allowed(p.Links.DownloadLocation, apiHost); !ok {
		return Photo{}, false
	}
	page, ok := allowed(p.Links.HTML, siteHost)
	if !ok {
		return Photo{}, false
	}
	page.RawQuery, page.Fragment = "", ""
	if len(page.String()) > maxPageURL {
		return Photo{}, false
	}
	name := strings.TrimSpace(p.User.Name)
	if name == "" || !usernamePattern.MatchString(p.User.Username) {
		return Photo{}, false
	}
	if r := []rune(name); len(r) > 200 {
		name = string(r[:200])
	}
	var color *string
	if p.Color != nil && colorPattern.MatchString(*p.Color) {
		color = p.Color
	}
	return Photo{
		Source: SourceUnsplash, ID: p.ID, ImageURL: p.URLs.Regular, ThumbURL: p.URLs.Small, Width: p.Width, Height: p.Height,
		Color: color, AuthorName: name, AuthorUsername: p.User.Username, PageURL: page.String(),
		DownloadLocation: p.Links.DownloadLocation, LicenseName: unsplashLicense, LicenseURL: ptr(unsplashLicenseURL),
	}, true
}

// attribution returns the author and photo links with Unsplash's required referral parameters.
func attribution(app, username, pageURL string) (authorURL, photoURL string) {
	ref := "?utm_source=" + url.QueryEscape(app) + "&utm_medium=referral"
	return "https://unsplash.com/@" + username + ref, pageURL + ref
}
