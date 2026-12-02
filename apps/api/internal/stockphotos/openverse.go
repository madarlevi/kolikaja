// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

package stockphotos

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// Openverse (anonymous API). The original images live on many hosts, so the server never
// fetches them: previews and copies come only from Openverse's own thumbnail endpoint.
const (
	openverseAPI  = "https://api.openverse.org/v1/images/"
	openverseHost = "api.openverse.org"
	// openverseLicenses are the licenses the search asks for (checked again per result).
	openverseLicenses = "cc0,pdm,by,by-sa"
)

var openverseIDPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

type openverse struct{ web *web }

func newOpenverse(ua string, hc *http.Client) *openverse {
	return &openverse{web: newWeb(SourceOpenverse, ua, hc, openverseHost)}
}

type ovImage struct {
	ID                string `json:"id"`
	Title             string `json:"title"`
	ForeignLandingURL string `json:"foreign_landing_url"`
	Creator           string `json:"creator"`
	CreatorURL        string `json:"creator_url"`
	License           string `json:"license"`
	LicenseVersion    string `json:"license_version"`
	LicenseURL        string `json:"license_url"`
	Width             int    `json:"width"`
	Height            int    `json:"height"`
	Mature            bool   `json:"mature"`
}

// Search returns images with an accepted license, without mature content.
func (o *openverse) Search(ctx context.Context, query, _ string, n int) ([]Photo, error) {
	q := url.Values{}
	q.Set("q", query)
	q.Set("license", openverseLicenses)
	q.Set("mature", "false")
	q.Set("page_size", strconv.Itoa(min(max(n, 1), 20)))
	var out struct {
		Results []ovImage `json:"results"`
	}
	if err := o.web.getJSON(ctx, openverseAPI+"?"+q.Encode(), nil, &out); err != nil {
		return nil, err
	}
	photos := make([]Photo, 0, len(out.Results))
	for _, r := range out.Results {
		if p, ok := convertOpenverse(r); ok {
			photos = append(photos, p)
		}
	}
	return photos, nil
}

// Photo looks an image up by its Openverse ID.
func (o *openverse) Photo(ctx context.Context, id string) (Photo, error) {
	if !openverseIDPattern.MatchString(id) {
		return Photo{}, ErrNotFound
	}
	var r ovImage
	if err := o.web.getJSON(ctx, openverseAPI+id+"/", nil, &r); err != nil {
		return Photo{}, err
	}
	p, ok := convertOpenverse(r)
	if !ok || p.ID != id {
		return Photo{}, ErrUnusable
	}
	return p, nil
}

// Image downloads from Openverse's thumbnail endpoint only.
func (o *openverse) Image(ctx context.Context, rawURL string) ([]byte, error) {
	u, ok := allowedHost(rawURL, openverseHost)
	if !ok || !strings.HasPrefix(u.Path, "/v1/images/") || !strings.HasSuffix(u.Path, "/thumb/") {
		return nil, ErrUnusable
	}
	return o.web.getImage(ctx, rawURL, []string{openverseHost})
}

func openverseThumb(id string) string { return openverseAPI + id + "/thumb/" }

func convertOpenverse(r ovImage) (Photo, bool) {
	if !openverseIDPattern.MatchString(r.ID) || r.Mature || r.Width <= 0 || r.Height <= 0 {
		return Photo{}, false
	}
	var code string
	switch r.License {
	case "cc0", "pdm":
		code = r.License
	case "by", "by-sa":
		code = "cc-" + r.License + "-" + r.LicenseVersion
	default:
		return Photo{}, false
	}
	short := ""
	if strings.HasPrefix(code, "cc-") {
		short = "CC " + strings.ToUpper(r.License) + " " + r.LicenseVersion
	}
	license, ok := acceptedLicense(code, strings.TrimSpace(short))
	if !ok {
		return Photo{}, false
	}
	page := httpsURL(r.ForeignLandingURL)
	if page == "" || len(page) > maxPageURL {
		return Photo{}, false
	}
	author := plainText(r.Creator, 200)
	if author == "" {
		if code != "cc0" && code != "pdm" {
			return Photo{}, false
		}
		author = "Unknown"
	}
	authorURL := httpsURL(r.CreatorURL)
	if authorURL == "" {
		authorURL = page
	}
	var licenseURL *string
	if u := httpsURL(r.LicenseURL); u != "" {
		licenseURL = &u
	}
	thumb := openverseThumb(r.ID)
	return Photo{
		Source: SourceOpenverse, ID: r.ID, ImageURL: thumb, ThumbURL: thumb, Width: r.Width, Height: r.Height,
		AuthorName: author, AuthorURL: authorURL, PageURL: page, LicenseName: license, LicenseURL: licenseURL,
		Title: plainText(r.Title, 200),
	}, true
}
