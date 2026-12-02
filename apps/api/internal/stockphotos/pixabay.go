// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

package stockphotos

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
)

// Pixabay (API key in the query string, safe search on). Pixabay forbids hotlinking, so images
// are always copied to the server; they come from pixabay.com and cdn.pixabay.com.
const (
	pixabayAPI        = "https://pixabay.com/api/"
	pixabayHost       = "pixabay.com"
	pixabayCDNHost    = "cdn.pixabay.com"
	pixabayLicense    = "Pixabay Content License"
	pixabayLicenseURL = "https://pixabay.com/service/license-summary/"
)

type pixabay struct {
	web *web
	key string
}

func newPixabay(key, ua string, hc *http.Client) *pixabay {
	return &pixabay{web: newWeb(SourcePixabay, ua, hc, pixabayHost, pixabayCDNHost), key: key}
}

type pbHit struct {
	ID           int64  `json:"id"`
	PageURL      string `json:"pageURL"`
	Tags         string `json:"tags"`
	WebformatURL string `json:"webformatURL"`
	ImageWidth   int    `json:"imageWidth"`
	ImageHeight  int    `json:"imageHeight"`
	User         string `json:"user"`
	UserID       int64  `json:"user_id"`
}

func (p *pixabay) query(ctx context.Context, q url.Values) ([]Photo, error) {
	q.Set("key", p.key)
	q.Set("image_type", "photo")
	q.Set("safesearch", "true")
	var out struct {
		Hits []pbHit `json:"hits"`
	}
	// Errors of web never contain the URL (and so never the key).
	if err := p.web.getJSON(ctx, pixabayAPI+"?"+q.Encode(), nil, &out); err != nil {
		return nil, err
	}
	photos := make([]Photo, 0, len(out.Hits))
	for _, h := range out.Hits {
		if ph, ok := convertPixabay(h); ok {
			photos = append(photos, ph)
		}
	}
	return photos, nil
}

// Search returns photos in Pixabay's relevance order.
func (p *pixabay) Search(ctx context.Context, query, _ string, n int) ([]Photo, error) {
	q := url.Values{}
	q.Set("q", query)
	q.Set("per_page", strconv.Itoa(min(max(n, 3), 200)))
	return p.query(ctx, q)
}

// Photo looks a photo up by ID (Pixabay answers 400 for unknown IDs).
func (p *pixabay) Photo(ctx context.Context, id string) (Photo, error) {
	if !numericIDPattern.MatchString(id) {
		return Photo{}, ErrNotFound
	}
	q := url.Values{}
	q.Set("id", id)
	photos, err := p.query(ctx, q)
	var up upstreamError
	if errors.As(err, &up) && up.status == http.StatusBadRequest {
		return Photo{}, ErrNotFound
	}
	if err != nil {
		return Photo{}, err
	}
	if len(photos) != 1 || photos[0].ID != id {
		return Photo{}, ErrNotFound
	}
	return photos[0], nil
}

// Image downloads from Pixabay's image hosts (the key is never sent there).
func (p *pixabay) Image(ctx context.Context, rawURL string) ([]byte, error) {
	return p.web.getImage(ctx, rawURL, []string{pixabayHost, pixabayCDNHost})
}

func convertPixabay(h pbHit) (Photo, bool) {
	if h.ID <= 0 || h.ImageWidth <= 0 || h.ImageHeight <= 0 {
		return Photo{}, false
	}
	if _, ok := allowedHost(h.WebformatURL, pixabayHost, pixabayCDNHost); !ok {
		return Photo{}, false
	}
	page, ok := allowedHost(h.PageURL, pixabayHost)
	if !ok || len(page.String()) > maxPageURL {
		return Photo{}, false
	}
	author := plainText(h.User, 100)
	if author == "" || !usernamePattern.MatchString(author) || h.UserID <= 0 {
		return Photo{}, false
	}
	return Photo{
		Source: SourcePixabay, ID: strconv.FormatInt(h.ID, 10), ImageURL: h.WebformatURL, ThumbURL: h.WebformatURL,
		Width: h.ImageWidth, Height: h.ImageHeight, AuthorName: author,
		AuthorURL:   "https://pixabay.com/users/" + author + "-" + strconv.FormatInt(h.UserID, 10) + "/",
		PageURL:     page.String(),
		LicenseName: pixabayLicense, LicenseURL: ptr(pixabayLicenseURL), Title: plainText(h.Tags, 200),
	}, true
}
