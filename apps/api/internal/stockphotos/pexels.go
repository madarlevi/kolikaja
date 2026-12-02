// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

package stockphotos

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
)

// Pexels (API key in the Authorization header). Images come from images.pexels.com.
const (
	pexelsAPI        = "https://api.pexels.com/v1/"
	pexelsHost       = "api.pexels.com"
	pexelsImageHost  = "images.pexels.com"
	pexelsSiteHost   = "www.pexels.com"
	pexelsLicense    = "Pexels License"
	pexelsLicenseURL = "https://www.pexels.com/license/"
)

var numericIDPattern = regexp.MustCompile(`^[0-9]{1,15}$`)

type pexels struct {
	web *web
	key string
}

func newPexels(key, ua string, hc *http.Client) *pexels {
	return &pexels{web: newWeb(SourcePexels, ua, hc, pexelsHost, pexelsImageHost), key: key}
}

type pxPhoto struct {
	ID              int64  `json:"id"`
	Width           int    `json:"width"`
	Height          int    `json:"height"`
	URL             string `json:"url"`
	Photographer    string `json:"photographer"`
	PhotographerURL string `json:"photographer_url"`
	AvgColor        string `json:"avg_color"`
	Alt             string `json:"alt"`
	Src             struct {
		Large  string `json:"large"`
		Medium string `json:"medium"`
	} `json:"src"`
}

func (p *pexels) header() http.Header {
	return http.Header{"Authorization": []string{p.key}}
}

// Search returns photos in Pexels' relevance order.
func (p *pexels) Search(ctx context.Context, query, _ string, n int) ([]Photo, error) {
	q := url.Values{}
	q.Set("query", query)
	q.Set("per_page", strconv.Itoa(min(max(n, 1), 80)))
	var out struct {
		Photos []pxPhoto `json:"photos"`
	}
	if err := p.web.getJSON(ctx, pexelsAPI+"search?"+q.Encode(), p.header(), &out); err != nil {
		return nil, err
	}
	photos := make([]Photo, 0, len(out.Photos))
	for _, r := range out.Photos {
		if ph, ok := convertPexels(r); ok {
			photos = append(photos, ph)
		}
	}
	return photos, nil
}

// Photo looks a photo up by ID.
func (p *pexels) Photo(ctx context.Context, id string) (Photo, error) {
	if !numericIDPattern.MatchString(id) {
		return Photo{}, ErrNotFound
	}
	var r pxPhoto
	if err := p.web.getJSON(ctx, pexelsAPI+"photos/"+id, p.header(), &r); err != nil {
		return Photo{}, err
	}
	ph, ok := convertPexels(r)
	if !ok || ph.ID != id {
		return Photo{}, ErrUnusable
	}
	return ph, nil
}

// Image downloads from images.pexels.com (the key is never sent there).
func (p *pexels) Image(ctx context.Context, rawURL string) ([]byte, error) {
	return p.web.getImage(ctx, rawURL, []string{pexelsImageHost})
}

func convertPexels(r pxPhoto) (Photo, bool) {
	if r.ID <= 0 || r.Width <= 0 || r.Height <= 0 {
		return Photo{}, false
	}
	if _, ok := allowedHost(r.Src.Large, pexelsImageHost); !ok {
		return Photo{}, false
	}
	if _, ok := allowedHost(r.Src.Medium, pexelsImageHost); !ok {
		return Photo{}, false
	}
	page, ok := allowedHost(r.URL, pexelsSiteHost)
	if !ok || len(page.String()) > maxPageURL {
		return Photo{}, false
	}
	author := plainText(r.Photographer, 200)
	if author == "" {
		return Photo{}, false
	}
	authorURL := page.String()
	if u, ok := allowedHost(r.PhotographerURL, pexelsSiteHost); ok {
		authorURL = u.String()
	}
	var color *string
	if colorPattern.MatchString(r.AvgColor) {
		c := r.AvgColor
		color = &c
	}
	return Photo{
		Source: SourcePexels, ID: strconv.FormatInt(r.ID, 10), ImageURL: r.Src.Large, ThumbURL: r.Src.Medium,
		Width: r.Width, Height: r.Height, Color: color, AuthorName: author, AuthorURL: authorURL, PageURL: page.String(),
		LicenseName: pexelsLicense, LicenseURL: ptr(pexelsLicenseURL), Title: plainText(r.Alt, 200),
	}, true
}
