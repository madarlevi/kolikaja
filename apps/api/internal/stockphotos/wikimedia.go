// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

package stockphotos

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Wikimedia Commons (MediaWiki API, anonymous). Files are searched in the File: namespace and
// limited to bitmaps; thumbnails come from upload.wikimedia.org.
const (
	wikimediaAPI       = "https://commons.wikimedia.org/w/api.php"
	wikimediaHost      = "commons.wikimedia.org"
	wikimediaImageHost = "upload.wikimedia.org"
	wikimediaThumb     = 1080
)

var wikimediaIDPattern = regexp.MustCompile(`^[0-9]{1,12}$`)

type wikimedia struct{ web *web }

func newWikimedia(ua string, hc *http.Client) *wikimedia {
	return &wikimedia{web: newWeb(SourceWikimedia, ua, hc, wikimediaHost, wikimediaImageHost)}
}

type wmValue struct {
	Value string `json:"value"`
}

type wmPage struct {
	PageID    int64  `json:"pageid"`
	Title     string `json:"title"`
	Index     int    `json:"index"`
	Missing   bool   `json:"missing"`
	ImageInfo []struct {
		Width          int    `json:"width"`
		Height         int    `json:"height"`
		ThumbURL       string `json:"thumburl"`
		ThumbWidth     int    `json:"thumbwidth"`
		ThumbHeight    int    `json:"thumbheight"`
		DescriptionURL string `json:"descriptionurl"`
		Mime           string `json:"mime"`
		ExtMetadata    struct {
			LicenseShortName wmValue `json:"LicenseShortName"`
			LicenseURL       wmValue `json:"LicenseUrl"`
			License          wmValue `json:"License"`
			Artist           wmValue `json:"Artist"`
		} `json:"extmetadata"`
	} `json:"imageinfo"`
}

func (w *wikimedia) query(ctx context.Context, q url.Values) ([]Photo, error) {
	q.Set("action", "query")
	q.Set("format", "json")
	q.Set("formatversion", "2")
	q.Set("prop", "imageinfo")
	q.Set("iiprop", "url|size|mime|extmetadata")
	q.Set("iiurlwidth", strconv.Itoa(wikimediaThumb))
	q.Set("iiextmetadatafilter", "LicenseShortName|LicenseUrl|License|Artist")
	var out struct {
		Query struct {
			Pages []wmPage `json:"pages"`
		} `json:"query"`
	}
	if err := w.web.getJSON(ctx, wikimediaAPI+"?"+q.Encode(), nil, &out); err != nil {
		return nil, err
	}
	pages := out.Query.Pages
	sort.SliceStable(pages, func(i, j int) bool { return pages[i].Index < pages[j].Index })
	photos := make([]Photo, 0, len(pages))
	for _, p := range pages {
		if ph, ok := convertWikimedia(p); ok {
			photos = append(photos, ph)
		}
	}
	return photos, nil
}

// Search searches bitmap files on Commons (relevance order).
func (w *wikimedia) Search(ctx context.Context, query, _ string, n int) ([]Photo, error) {
	q := url.Values{}
	q.Set("generator", "search")
	q.Set("gsrsearch", query+" filetype:bitmap")
	q.Set("gsrnamespace", "6")
	q.Set("gsrlimit", strconv.Itoa(min(max(n, 1), 50)))
	return w.query(ctx, q)
}

// Photo looks a file up by its page ID.
func (w *wikimedia) Photo(ctx context.Context, id string) (Photo, error) {
	if !wikimediaIDPattern.MatchString(id) {
		return Photo{}, ErrNotFound
	}
	q := url.Values{}
	q.Set("pageids", id)
	photos, err := w.query(ctx, q)
	if err != nil {
		return Photo{}, err
	}
	if len(photos) != 1 || photos[0].ID != id {
		// Deleted files come back as "missing"; files that no longer pass the checks (for
		// example a license change) are unusable.
		return Photo{}, ErrNotFound
	}
	return photos[0], nil
}

// Image downloads a thumbnail from upload.wikimedia.org.
func (w *wikimedia) Image(ctx context.Context, rawURL string) ([]byte, error) {
	return w.web.getImage(ctx, rawURL, []string{wikimediaImageHost})
}

// convertWikimedia validates a file: an accepted license, a named author, links on the
// expected hosts.
func convertWikimedia(p wmPage) (Photo, bool) {
	if p.Missing || p.PageID <= 0 || len(p.ImageInfo) == 0 {
		return Photo{}, false
	}
	ii := p.ImageInfo[0]
	switch ii.Mime {
	case "image/jpeg", "image/png", "image/webp", "image/tiff":
	default:
		return Photo{}, false
	}
	if ii.Width <= 0 || ii.Height <= 0 {
		return Photo{}, false
	}
	if _, ok := allowedHost(ii.ThumbURL, wikimediaImageHost); !ok {
		return Photo{}, false
	}
	page, ok := allowedHost(ii.DescriptionURL, wikimediaHost)
	if !ok || len(page.String()) > maxPageURL {
		return Photo{}, false
	}
	m := ii.ExtMetadata
	license, ok := acceptedLicense(m.License.Value, m.LicenseShortName.Value)
	if !ok {
		return Photo{}, false
	}
	author := plainText(m.Artist.Value, 200)
	if author == "" {
		return Photo{}, false
	}
	var licenseURL *string
	if u := httpsURL(m.LicenseURL.Value); u != "" {
		licenseURL = &u
	} else if u := httpsURL(strings.Replace(m.LicenseURL.Value, "http://", "https://", 1)); u != "" &&
		strings.HasPrefix(u, "https://creativecommons.org/") {
		licenseURL = &u
	}
	title := strings.TrimPrefix(p.Title, "File:")
	if i := strings.LastIndex(title, "."); i > 0 {
		title = title[:i]
	}
	return Photo{
		Source: SourceWikimedia, ID: strconv.FormatInt(p.PageID, 10), ImageURL: ii.ThumbURL, ThumbURL: ii.ThumbURL,
		Width: ii.Width, Height: ii.Height, AuthorName: author, AuthorURL: page.String(), PageURL: page.String(),
		LicenseName: license, LicenseURL: licenseURL, Title: title,
	}, true
}
