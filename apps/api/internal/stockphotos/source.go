// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

package stockphotos

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"mime"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Source names (contract StockPhotoSource), in the contract's order.
const (
	SourceUnsplash  = "unsplash"
	SourceWikimedia = "wikimedia"
	SourceOpenverse = "openverse"
	SourcePexels    = "pexels"
	SourcePixabay   = "pixabay"
)

// SourceNames are the known sources in the contract's order.
var SourceNames = []string{SourceUnsplash, SourceWikimedia, SourceOpenverse, SourcePexels, SourcePixabay}

// sourceLabel returns the constant name of a known source, or "unknown", so log lines never carry
// text from a request.
func sourceLabel(src string) string {
	for _, n := range SourceNames {
		if n == src {
			return n
		}
	}
	return "unknown"
}

// source is one internet photo service. Every implementation checks each URL of its answers
// against its own host allowlist before the server fetches or stores it (SSRF guard).
type source interface {
	// Search returns usable photos for query, best first. lang is a hint ("hu" or empty).
	Search(ctx context.Context, query, lang string, n int) ([]Photo, error)
	// Photo looks one photo up by its ID at the source.
	Photo(ctx context.Context, id string) (Photo, error)
	// Image downloads an image (a preview or the copy the server keeps) from the source's image
	// hosts only.
	Image(ctx context.Context, rawURL string) ([]byte, error)
}

// Limits of every outgoing request.
const (
	maxDownload = 8 << 20 // an image copied or previewed
	// minWidth is the smallest image width the automatic pick accepts.
	minWidth = 600
)

// web is an HTTP client restricted to a fixed set of https hosts: requests to any other host
// are refused before they are sent, and redirects may only lead to the same hosts. Every
// request carries the instance's User-Agent (the services ask for one that identifies the
// software and links to it).
type web struct {
	http  *http.Client
	ua    string
	hosts []string
	name  string
}

// newWeb returns a client for the source name that may talk to hosts. hc is replaced only in
// tests (a transport that answers like the service); the host checks stay in force.
func newWeb(name, ua string, hc *http.Client, hosts ...string) *web {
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
		if req.URL.Scheme != "https" || !slices.Contains(hosts, req.URL.Host) {
			return errors.New("stockphotos: redirect to a foreign host refused")
		}
		return nil
	}
	return &web{http: &c, ua: ua, hosts: hosts, name: name}
}

// allowedHost reports whether raw is an https URL without credentials on one of hosts.
func allowedHost(raw string, hosts ...string) (*url.URL, bool) {
	if len(raw) > maxURLLength {
		return nil, false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || !slices.Contains(hosts, u.Host) {
		return nil, false
	}
	return u, true
}

// hostPattern matches https URLs whose host is exactly one of hosts (no credentials, no port):
// the host must be followed by a path, query, fragment or the end of the URL.
func hostPattern(hosts []string) *regexp.Regexp {
	quoted := make([]string, len(hosts))
	for i, h := range hosts {
		quoted[i] = regexp.QuoteMeta(h)
	}
	return regexp.MustCompile(`^https://(?:` + strings.Join(quoted, "|") + `)(?:[/?#]|$)`)
}

// do sends a GET request. Errors never contain the URL (some services take the key in the
// query string).
func (w *web) do(ctx context.Context, rawURL string, hosts []string, header http.Header) (*http.Response, error) {
	if _, ok := allowedHost(rawURL, hosts...); !ok {
		return nil, ErrUnusable
	}
	// The same host check as a pattern match, which static analysis (CodeQL) recognizes as a
	// request-forgery guard.
	if !hostPattern(hosts).MatchString(rawURL) {
		return nil, ErrUnusable
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, ErrUnusable
	}
	for k, v := range header {
		req.Header[k] = v
	}
	req.Header.Set("User-Agent", w.ua)
	resp, err := w.http.Do(req) //nolint:gosec // #nosec G704 -- host checked above against the source's allowlist.
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return nil, fmt.Errorf("stockphotos: %s request: %w", w.name, err)
	}
	return resp, nil
}

// getJSON decodes a JSON answer of at most maxBody bytes. 404 and 410 mean ErrNotFound.
func (w *web) getJSON(ctx context.Context, rawURL string, header http.Header, out any) error {
	resp, err := w.do(ctx, rawURL, w.hosts, header)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	switch {
	case resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone:
		return ErrNotFound
	case resp.StatusCode != http.StatusOK:
		return upstreamError{status: resp.StatusCode}
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(out); err != nil {
		return fmt.Errorf("stockphotos: %s answer: %w", w.name, err)
	}
	return nil
}

// getImage downloads an image from one of hosts: status 200, an image content type and at
// most maxDownload bytes; anything else is unusable (404/410: not found).
func (w *web) getImage(ctx context.Context, rawURL string, hosts []string) ([]byte, error) {
	resp, err := w.do(ctx, rawURL, hosts, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	switch {
	case resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone:
		return nil, ErrNotFound
	case resp.StatusCode != http.StatusOK:
		return nil, upstreamError{status: resp.StatusCode}
	}
	ct, _, err := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if err != nil || !strings.HasPrefix(ct, "image/") {
		return nil, ErrUnusable
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxDownload+1))
	if err != nil {
		return nil, fmt.Errorf("stockphotos: %s image: %w", w.name, err)
	}
	if len(data) > maxDownload {
		return nil, ErrUnusable
	}
	return data, nil
}

var (
	tagPattern   = regexp.MustCompile(`<[^>]*>`)
	spacePattern = regexp.MustCompile(`\s+`)
)

// plainText turns an HTML fragment (Wikimedia's Artist field) into plain text of at most
// maxRunes characters.
func plainText(s string, maxRunes int) string {
	return cleanText(html.UnescapeString(tagPattern.ReplaceAllString(s, " ")), maxRunes)
}

// cleanText collapses white space, drops control and format characters and keeps at most
// maxRunes characters of a plain-text value.
func cleanText(s string, maxRunes int) string {
	s = strings.TrimSpace(spacePattern.ReplaceAllString(s, " "))
	// Control and format characters (bidi overrides and isolates, zero-width characters) are
	// dropped after unescaping, so an author name cannot reorder or hide the credit around it.
	s = strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Cc, r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, s)
	s = strings.TrimSpace(spacePattern.ReplaceAllString(s, " "))
	if utf8.RuneCountInString(s) > maxRunes {
		s = strings.TrimSpace(string([]rune(s)[:maxRunes]))
	}
	return s
}

// httpsURL returns raw when it is a short https URL without credentials, otherwise "".
func httpsURL(raw string) string {
	if len(raw) > maxURLLength {
		return ""
	}
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return ""
	}
	return u.String()
}

// acceptedLicense decides whether a license allows the use as a dish illustration with credit:
// CC0, public domain, CC BY and CC BY-SA (any version). Non-commercial (NC), no-derivatives
// (ND), GFDL-only and unknown licenses are rejected (docs/DECISIONS.md T-74). code is a
// machine-readable code (Wikimedia's License, for example "cc-by-sa-4.0"), short the display
// name (LicenseShortName, for example "CC BY-SA 4.0"). It returns the name to show.
func acceptedLicense(code, short string) (string, bool) {
	c := strings.ToLower(strings.TrimSpace(code))
	s := strings.TrimSpace(plainText(short, 100))
	ls := strings.ToLower(s)
	all := c + " " + ls
	for _, bad := range []string{"-nc", " nc", "nc-", "noncommercial", "non-commercial", "-nd", " nd", "nd-", "noderiv", "no derivatives", "no-derivatives"} {
		if strings.Contains(all, bad) {
			return "", false
		}
	}
	switch {
	case c == "cc0" || strings.HasPrefix(c, "cc-zero") || strings.HasPrefix(c, "cc0-") || ls == "cc0" || strings.HasPrefix(ls, "cc0 "):
		return "CC0", true
	case c == "pd" || strings.HasPrefix(c, "pd-") || c == "pdm" || c == "public domain" || ls == "public domain" ||
		strings.HasPrefix(ls, "public domain "):
		return "Public domain", true
	case strings.HasPrefix(c, "cc-by-sa") || strings.HasPrefix(c, "cc-by") || strings.HasPrefix(ls, "cc by-sa") || strings.HasPrefix(ls, "cc by "):
		if s == "" || !strings.HasPrefix(strings.ToUpper(s), "CC BY") {
			s = strings.ToUpper(strings.ReplaceAll(strings.TrimPrefix(c, "cc-"), "-", " "))
			s = "CC " + strings.Replace(s, "BY SA", "BY-SA", 1)
		}
		return s, true
	}
	return "", false
}
